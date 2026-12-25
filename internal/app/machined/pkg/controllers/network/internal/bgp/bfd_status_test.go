// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package bgp_test

import (
	"errors"
	"io"
	"net"
	"net/netip"
	"syscall"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	bfdpacket "github.com/osrg/gobgp/v4/pkg/packet/bfd"
	bgppacket "github.com/osrg/gobgp/v4/pkg/packet/bgp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"golang.org/x/net/ipv4"
	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	netctrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/network"
	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

// bfdPeerIP is the neighbor's address: on lo, so the BGP and BFD packets stay in the test's namespace.
const bfdPeerIP = "127.0.0.3"

type BFDStatusSuite struct {
	ctest.DefaultSuite
}

// TestBFDUpAfterEstablished brings BFD up only once the session is Established and published,
// so no GoBGP event follows: the controller must still publish the BFD state.
func (suite *BFDStatusSuite) TestBFDUpAfterEstablished() {
	speaker, err := (&net.ListenConfig{}).Listen(suite.Ctx(), "tcp4", net.JoinHostPort(bfdPeerIP, "179"))
	suite.Require().NoError(err)

	suite.T().Cleanup(func() { suite.Require().NoError(speaker.Close()) })

	fabric := network.NewBGPInstanceConfig("fabric")
	*fabric.TypedSpec() = network.BGPInstanceConfigSpec{
		LocalASN: 65001,
		RouterID: netip.MustParseAddr("10.0.0.1"),
		VRFTable: nethelpers.TableMain,
		Neighbors: []network.BGPNeighborConfigSpec{
			{
				Address: netip.MustParseAddr(bfdPeerIP),
				PeerASN: 65002,
				BFD:     &network.BGPBFDConfigSpec{},
			},
		},
	}
	suite.Create(fabric)

	connection, err := speaker.Accept()
	suite.Require().NoError(err)

	suite.T().Cleanup(func() { suite.Require().NoError(connection.Close()) })

	open, err := bgppacket.NewBGPOpenMessage(65002, 90, netip.MustParseAddr("192.0.2.99"), nil)
	suite.Require().NoError(err)

	for _, message := range []*bgppacket.BGPMessage{open, bgppacket.NewBGPKeepAliveMessage()} {
		wire, serializeErr := message.Serialize()
		suite.Require().NoError(serializeErr)

		_, err = connection.Write(wire)
		suite.Require().NoError(err)
	}

	go func() { _, _ = io.Copy(io.Discard, connection) }() //nolint:errcheck // Drain BGP messages until the test closes the connection.

	id := "fabric/" + bfdPeerIP

	// nothing answers BFD yet
	rtestutils.AssertResource(suite.Ctx(), suite.T(), suite.State(), id, func(res *network.BGPPeerStatus, asrt *assert.Assertions) {
		asrt.Equal(nethelpers.BGPSessionStateEstablished, res.TypedSpec().State)
		asrt.Equal("down", res.TypedSpec().BFDState)
	}, rtestutils.WithNamespace(network.NamespaceName))

	suite.respondBFD()

	rtestutils.AssertResource(suite.Ctx(), suite.T(), suite.State(), id, func(res *network.BGPPeerStatus, asrt *assert.Assertions) {
		asrt.Equal("up", res.TypedSpec().BFDState, "a BFD session coming up after the last GoBGP event must still be published")
	}, rtestutils.WithNamespace(network.NamespaceName))
}

// respondBFD answers the instance's BFD control packets as the neighbor until the test ends.
func (suite *BFDStatusSuite) respondBFD() {
	// GoBGP's own listener holds the wildcard address with SO_REUSEADDR; the more specific bind
	// receives the packets addressed to the neighbor
	lc := net.ListenConfig{
		Control: func(_, _ string, c syscall.RawConn) error {
			var sockErr error

			if err := c.Control(func(fd uintptr) {
				sockErr = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_REUSEADDR, 1)
			}); err != nil {
				return err
			}

			return sockErr
		},
	}

	packets, err := lc.ListenPacket(suite.Ctx(), "udp4", net.JoinHostPort(bfdPeerIP, "3784"))
	suite.Require().NoError(err)

	suite.T().Cleanup(func() { suite.Require().NoError(packets.Close()) })

	// single-hop BFD drops packets that may have been forwarded (RFC 5881 Section 5)
	suite.Require().NoError(ipv4.NewPacketConn(packets).SetTTL(255))

	go func() {
		buffer := make([]byte, 512)

		for {
			n, source, readErr := packets.ReadFrom(buffer)
			if errors.Is(readErr, net.ErrClosed) {
				return
			}

			var received bfdpacket.BFDHeader

			if readErr != nil || received.UnmarshalBinary(buffer[:n]) != nil {
				continue
			}

			// Down -> Init -> Up, RFC 5880 Section 6.2
			state := bfdpacket.StateUp
			if received.State == bfdpacket.StateDown {
				state = bfdpacket.StateInit
			}

			reply, marshalErr := (&bfdpacket.BFDHeader{
				Version:               1,
				State:                 state,
				Final:                 received.Poll,
				DetectTimeMultiplier:  3,
				MyDiscriminator:       1,
				YourDiscriminator:     received.MyDiscriminator,
				DesiredMinTxInterval:  300_000,
				RequiredMinRxInterval: 300_000,
			}).MarshalBinary()
			if marshalErr != nil {
				continue
			}

			// control packets always go to the BFD port, not back to the source port
			destination := &net.UDPAddr{IP: source.(*net.UDPAddr).IP, Port: 3784} //nolint:forcetypeassert

			_, _ = packets.WriteTo(reply, destination) //nolint:errcheck // A lost reply only delays the session.
		}
	}()
}

// TestBFDStatusSuite is not parallel: GoBGP servers in other tests listen on the wildcard BGP port.
func TestBFDStatusSuite(t *testing.T) {
	suite.Run(t, &BFDStatusSuite{
		Timeout: 15 * time.Second,
		AfterSetup: func(s *ctest.DefaultSuite) {
			// never accept: the instance connects to the neighbor's listener
			s.Require().NoError(s.Runtime().RegisterController(&netctrl.BGPController{ListenPort: -1}))
		},
	})
}
