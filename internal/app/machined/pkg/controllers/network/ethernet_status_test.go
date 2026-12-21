// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package network_test

import (
	"net"
	"os"
	"testing"
	"time"

	"github.com/jsimonetti/rtnetlink/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"golang.org/x/sys/unix"

	networkadapter "github.com/siderolabs/talos/internal/app/machined/pkg/adapters/network"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	netctrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/network"
	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	runtimeres "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

type EthernetStatusSuite struct {
	ctest.DefaultSuite
}

func (suite *EthernetStatusSuite) TestVethInterface() {
	if os.Geteuid() != 0 {
		suite.T().Skip("requires root")
	}

	name := uniqueDummyInterface()
	peerName := uniqueDummyInterface()

	conn, err := rtnetlink.Dial(nil)
	suite.Require().NoError(err)

	defer conn.Close() //nolint:errcheck

	data, err := networkadapter.VethSpec(&network.VethSpec{PeerName: peerName}).Encode()
	suite.Require().NoError(err)
	suite.Require().NoError(conn.Link.New(&rtnetlink.LinkMessage{
		Type: unix.ARPHRD_ETHER,
		Attributes: &rtnetlink.LinkAttributes{
			Name: name,
			Info: &rtnetlink.LinkInfo{
				Kind: network.LinkKindVeth,
				Data: &rtnetlink.LinkData{Name: network.LinkKindVeth, Data: data},
			},
		},
	}))

	iface, err := net.InterfaceByName(name)
	suite.Require().NoError(err)

	defer conn.Link.Delete(uint32(iface.Index)) //nolint:errcheck

	// bring the link up to generate an ethtool notification, which triggers the controller
	suite.Require().NoError(conn.Link.Set(&rtnetlink.LinkMessage{
		Index:  uint32(iface.Index),
		Flags:  unix.IFF_UP,
		Change: unix.IFF_UP,
	}))

	for _, id := range []string{name, peerName} {
		ctest.AssertResource(suite, id, func(r *network.EthernetStatus, asrt *assert.Assertions) {
			asrt.Equal(nethelpers.TwistedPair, r.TypedSpec().Port)
			asrt.Equal(nethelpers.Full, r.TypedSpec().Duplex)
			asrt.NotEmpty(r.TypedSpec().Features)
		})
	}

	// loopback doesn't support ethtool link settings
	ctest.AssertNoResource[*network.EthernetStatus](suite, "lo")
}

func TestEthernetStatusSuite(t *testing.T) {
	suite.Run(t, &EthernetStatusSuite{
		Timeout: 15 * time.Second,
		AfterSetup: func(s *ctest.DefaultSuite) {
			// create fake device ready status
			deviceStatus := runtimeres.NewDevicesStatus(runtimeres.NamespaceName, runtimeres.DevicesID)
			deviceStatus.TypedSpec().Ready = true
			s.Require().NoError(s.State().Create(s.Ctx(), deviceStatus))

			s.Require().NoError(s.Runtime().RegisterController(&netctrl.EthernetStatusController{}))
		},
	})
}
