// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package operator_test

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cosi-project/runtime/pkg/state"
	"github.com/cosi-project/runtime/pkg/state/impl/inmem"
	"github.com/insomniacslk/dhcp/dhcpv6"
	"github.com/insomniacslk/dhcp/dhcpv6/nclient6"
	"github.com/insomniacslk/dhcp/iana"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/network/operator"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

var (
	dhcp6ServerID = &dhcpv6.DUIDLL{HWType: iana.HWTypeEthernet, LinkLayerAddr: net.HardwareAddr{0x02, 0, 0, 0, 0, 0xfe}}
	dhcp6HWAddr   = net.HardwareAddr{0x02, 0, 0, 0, 0, 0x01}
)

// fakeDHCP6Server answers SOLICITs with rapid commit, and sends the options only if the client requested them.
type fakeDHCP6Server struct {
	mu       sync.Mutex
	received []*dhcpv6.Message
}

func (srv *fakeDHCP6Server) stats() []*dhcpv6.Message {
	srv.mu.Lock()
	defer srv.mu.Unlock()

	return append([]*dhcpv6.Message(nil), srv.received...)
}

func (srv *fakeDHCP6Server) handle(req *dhcpv6.Message) *dhcpv6.Message {
	srv.mu.Lock()
	defer srv.mu.Unlock()

	srv.received = append(srv.received, req)

	if req.MessageType != dhcpv6.MessageTypeSolicit {
		return nil
	}

	iaNA := &dhcpv6.OptIANA{IaId: req.Options.OneIANA().IaId, T1: 5 * time.Minute, T2: 8 * time.Minute}

	for _, addr := range []string{"2001:db8:1:2::20", "fd00:1:2:3::20"} {
		iaNA.Options.Add(&dhcpv6.OptIAAddress{
			IPv6Addr:          net.ParseIP(addr),
			PreferredLifetime: 10 * time.Minute,
			ValidLifetime:     10 * time.Minute,
		})
	}

	mods := []dhcpv6.Modifier{
		dhcpv6.WithServerID(dhcp6ServerID),
		dhcpv6.WithOption(iaNA),
	}

	oro := req.Options.RequestedOptions()

	if oro.Contains(dhcpv6.OptionDNSRecursiveNameServer) {
		mods = append(mods, dhcpv6.WithDNS(net.ParseIP("2001:db8::53")))
	}

	if oro.Contains(dhcpv6.OptionDomainSearchList) {
		mods = append(mods, dhcpv6.WithDomainSearchList("example.com"))
	}

	if oro.Contains(dhcpv6.OptionNTPServer) {
		mods = append(mods, dhcpv6.WithOption(&dhcpv6.OptNTPServer{
			Suboptions: dhcpv6.Options{new(dhcpv6.NTPSuboptionSrvAddr(net.ParseIP("2001:db8::123")))},
		}))
	}

	// RFC 4704, section 6
	if req.Options.FQDN() != nil && oro.Contains(dhcpv6.OptionFQDN) {
		mods = append(mods, dhcpv6.WithFQDN(req.Options.FQDN().Flags, "node1.example.com"))
	}

	resp, err := dhcpv6.NewReplyFromMessage(req, mods...)
	if err != nil {
		panic(err)
	}

	return resp
}

// newClient implements operator.DHCP6ClientFactory.
func (srv *fakeDHCP6Server) newClient(string, ...nclient6.ClientOpt) (*nclient6.Client, error) {
	return nclient6.NewWithConn(&fakeDHCP6Conn{
		srv:    srv,
		rx:     make(chan []byte, 16),
		closed: make(chan struct{}),
	}, dhcp6HWAddr)
}

// fakeDHCP6Conn delivers the packets to the fake server in memory, so that it works in a synctest bubble.
type fakeDHCP6Conn struct {
	srv *fakeDHCP6Server

	rx        chan []byte
	closeOnce sync.Once
	closed    chan struct{}
}

func (c *fakeDHCP6Conn) ReadFrom(b []byte) (int, net.Addr, error) {
	select {
	case p := <-c.rx:
		return copy(b, p), &net.UDPAddr{IP: net.ParseIP("fe80::fe"), Port: dhcpv6.DefaultServerPort}, nil
	case <-c.closed:
		return 0, nil, net.ErrClosed
	}
}

func (c *fakeDHCP6Conn) WriteTo(b []byte, _ net.Addr) (int, error) {
	req, err := dhcpv6.MessageFromBytes(b)
	if err != nil {
		return 0, err
	}

	if resp := c.srv.handle(req); resp != nil {
		c.rx <- resp.ToBytes()
	}

	return len(b), nil
}

func (c *fakeDHCP6Conn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })

	return nil
}

func (c *fakeDHCP6Conn) LocalAddr() net.Addr {
	return &net.UDPAddr{IP: net.IPv6unspecified, Port: dhcpv6.DefaultClientPort}
}

func (c *fakeDHCP6Conn) SetDeadline(time.Time) error      { return nil }
func (c *fakeDHCP6Conn) SetReadDeadline(time.Time) error  { return nil }
func (c *fakeDHCP6Conn) SetWriteDeadline(time.Time) error { return nil }

// runDHCP6 runs the operator against the fake server.
func runDHCP6(t *testing.T, srv *fakeDHCP6Server, spec network.DHCP6OperatorSpec) (*operator.DHCP6, <-chan struct{}) {
	t.Helper()

	st := state.WrapCore(inmem.NewState())

	// the link doesn't exist, so the operator doesn't wait for the IPv6 link-local address
	d := operator.NewDHCP6(zaptest.NewLogger(t), "dhcp6test0", spec, st, srv.newClient)

	ctx, cancel := context.WithCancel(t.Context())
	notifyCh := make(chan struct{})

	var wg sync.WaitGroup

	wg.Go(func() { d.Run(ctx, notifyCh) })

	t.Cleanup(func() {
		cancel()
		wg.Wait()
	})

	return d, notifyCh
}

// TestDHCP6Lease verifies the options sent to the server, the DUID being stable across renewals, and the parsed lease.
func TestDHCP6Lease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := &fakeDHCP6Server{}
		d, notifyCh := runDHCP6(t, srv, network.DHCP6OperatorSpec{})

		for range 3 {
			<-notifyCh
		}

		assert.Equal(
			t,
			[]netip.Prefix{netip.MustParsePrefix("2001:db8:1:2::20/128"), netip.MustParsePrefix("fd00:1:2:3::20/128")},
			[]netip.Prefix{d.AddressSpecs()[0].Address, d.AddressSpecs()[1].Address},
		)

		require.Len(t, d.ResolverSpecs(), 1)
		assert.Equal(t, []network.NameServerSpec{{Addr: netip.MustParseAddr("2001:db8::53")}}, d.ResolverSpecs()[0].NameServers)
		assert.Equal(t, []string{"example.com"}, d.ResolverSpecs()[0].SearchDomains)

		require.Len(t, d.TimeServerSpecs(), 1)
		assert.Equal(t, []string{"2001:db8::123"}, d.TimeServerSpecs()[0].NTPServers)

		require.Len(t, d.HostnameSpecs(), 1)
		assert.Equal(t, "node1", d.HostnameSpecs()[0].Hostname)
		assert.Equal(t, "example.com", d.HostnameSpecs()[0].Domainname)

		received := srv.stats()
		require.Len(t, received, 3)

		clientID := received[0].Options.ClientID()
		assert.True(t, clientID.Equal(&dhcpv6.DUIDLL{HWType: iana.HWTypeEthernet, LinkLayerAddr: dhcp6HWAddr}), "unexpected DUID %s", clientID)

		for _, req := range received {
			assert.Equal(t, dhcpv6.MessageTypeSolicit, req.MessageType)
			assert.True(t, clientID.Equal(req.Options.ClientID()), "DUID should not change: %s != %s", clientID, req.Options.ClientID())

			fqdn := req.Options.FQDN()
			require.NotNil(t, fqdn)
			assert.Equal(t, uint8(1<<2), fqdn.Flags, "the N bit should be set")
			assert.Empty(t, fqdn.DomainName.Labels)
		}

		// renewed at T1
		time.Sleep(5*time.Minute - time.Second)
		synctest.Wait()
		assert.Len(t, srv.stats(), 3)

		<-notifyCh
		assert.Len(t, srv.stats(), 4)
	})
}

// TestDHCP6SkipHostnameRequest verifies that the hostname is not requested if disabled.
func TestDHCP6SkipHostnameRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := &fakeDHCP6Server{}
		d, notifyCh := runDHCP6(t, srv, network.DHCP6OperatorSpec{SkipHostnameRequest: true})

		<-notifyCh

		assert.Len(t, d.AddressSpecs(), 2)
		assert.Len(t, d.TimeServerSpecs(), 1)
		assert.Empty(t, d.HostnameSpecs())

		received := srv.stats()
		require.Len(t, received, 1)

		assert.Nil(t, received[0].Options.FQDN())
		assert.False(t, received[0].Options.RequestedOptions().Contains(dhcpv6.OptionFQDN))
	})
}

// TestDHCP6StableDUIDAcrossRestarts verifies that the default DUID doesn't change when the operator is restarted (e.g. on link flap).
func TestDHCP6StableDUIDAcrossRestarts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := &fakeDHCP6Server{}

		_, notifyCh := runDHCP6(t, srv, network.DHCP6OperatorSpec{})
		<-notifyCh

		// a DUID-LLT would be stamped with a different time
		time.Sleep(time.Minute)

		_, notifyCh = runDHCP6(t, srv, network.DHCP6OperatorSpec{})
		<-notifyCh

		received := srv.stats()
		require.Len(t, received, 2)

		assert.True(t, received[0].Options.ClientID().Equal(received[1].Options.ClientID()),
			"DUID should not change: %s != %s", received[0].Options.ClientID(), received[1].Options.ClientID())
	})
}
