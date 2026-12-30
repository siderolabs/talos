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
	"github.com/insomniacslk/dhcp/dhcpv4"
	"github.com/insomniacslk/dhcp/dhcpv4/nclient4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/network/operator"
	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

var (
	dhcpServerID = net.IPv4(192, 168, 50, 1).To4()
	dhcpFirstIP  = net.IPv4(192, 168, 50, 101).To4()
	dhcpSecondIP = net.IPv4(192, 168, 50, 150).To4()
	dhcpHWAddr   = net.HardwareAddr{0x02, 0, 0, 0, 0, 0x01}
)

// fakeDHCPServer offers the reserved address, ACKs requests for it and NAKs everything else.
type fakeDHCPServer struct {
	mu           sync.Mutex
	reservation  net.IP
	serverID     net.IP
	leaseTime    time.Duration
	t1, t2       time.Duration
	silent       bool
	naks         int
	received     []*dhcpv4.DHCPv4
	destinations []*net.UDPAddr
}

func (srv *fakeDHCPServer) setLease(serverID net.IP, leaseTime, t1, t2 time.Duration) {
	srv.mu.Lock()
	defer srv.mu.Unlock()

	srv.serverID, srv.leaseTime, srv.t1, srv.t2 = serverID, leaseTime, t1, t2
}

func (srv *fakeDHCPServer) setReservation(ip net.IP) {
	srv.mu.Lock()
	defer srv.mu.Unlock()

	srv.reservation = ip
}

func (srv *fakeDHCPServer) setSilent(silent bool) {
	srv.mu.Lock()
	defer srv.mu.Unlock()

	srv.silent = silent
}

func (srv *fakeDHCPServer) stats() (received []*dhcpv4.DHCPv4, naks int) {
	srv.mu.Lock()
	defer srv.mu.Unlock()

	return append([]*dhcpv4.DHCPv4(nil), srv.received...), srv.naks
}

// packetDestinations returns the destination of every packet written to
// the fake server, in the same order as the packets returned by stats.
func (srv *fakeDHCPServer) packetDestinations() []*net.UDPAddr {
	srv.mu.Lock()
	defer srv.mu.Unlock()

	return append([]*net.UDPAddr(nil), srv.destinations...)
}

func (srv *fakeDHCPServer) recordDestination(addr net.Addr) {
	srv.mu.Lock()
	defer srv.mu.Unlock()

	if udpAddr, ok := addr.(*net.UDPAddr); ok {
		srv.destinations = append(srv.destinations, udpAddr)
	} else {
		srv.destinations = append(srv.destinations, nil)
	}
}

func (srv *fakeDHCPServer) handle(req *dhcpv4.DHCPv4) *dhcpv4.DHCPv4 {
	srv.mu.Lock()
	defer srv.mu.Unlock()

	srv.received = append(srv.received, req)

	if srv.silent {
		return nil
	}

	var mods []dhcpv4.Modifier

	switch req.MessageType() { //nolint:exhaustive
	case dhcpv4.MessageTypeDiscover:
		mods = append(mods, dhcpv4.WithMessageType(dhcpv4.MessageTypeOffer), dhcpv4.WithYourIP(srv.reservation))
	case dhcpv4.MessageTypeRequest:
		requested := req.RequestedIPAddress()
		if requested == nil { // RENEWING
			requested = req.ClientIPAddr
		}

		if requested.Equal(srv.reservation) {
			mods = append(mods, dhcpv4.WithMessageType(dhcpv4.MessageTypeAck), dhcpv4.WithYourIP(srv.reservation))
		} else {
			srv.naks++

			mods = append(mods, dhcpv4.WithMessageType(dhcpv4.MessageTypeNak))
		}
	default:
		return nil
	}

	serverID := srv.serverID
	if serverID == nil {
		serverID = dhcpServerID
	}

	if srv.t1 != 0 {
		mods = append(mods, dhcpv4.WithOption(dhcpv4.OptRenewTimeValue(srv.t1)))
	}

	if srv.t2 != 0 {
		mods = append(mods, dhcpv4.WithOption(dhcpv4.OptRebindingTimeValue(srv.t2)))
	}

	leaseTime := srv.leaseTime
	if leaseTime == 0 {
		leaseTime = 10 * time.Minute
	}

	resp, err := dhcpv4.NewReplyFromRequest(req, append(
		mods,
		dhcpv4.WithServerIP(serverID),
		dhcpv4.WithOption(dhcpv4.OptServerIdentifier(serverID)),
		dhcpv4.WithOption(dhcpv4.OptSubnetMask(net.CIDRMask(24, 32))),
		dhcpv4.WithOption(dhcpv4.OptIPAddressLeaseTime(leaseTime)),
		dhcpv4.WithRouter(dhcpServerID),
	)...)
	if err != nil {
		panic(err)
	}

	return resp
}

// newClient implements operator.DHCP4ClientFactory.
//
// The factory only receives the destination settings: a renewal really is
// addressed to the leasing server while discovery and rebinding stay
// broadcast. No socket is created here; the fake connection records every
// destination for the tests.
func (srv *fakeDHCPServer) newClient(_ string, serverAddr, _ *net.UDPAddr) (*nclient4.Client, error) {
	conn := &fakeDHCPConn{
		srv:    srv,
		rx:     make(chan []byte, 16),
		closed: make(chan struct{}),
	}

	if serverAddr != nil {
		return nclient4.NewWithConn(conn, dhcpHWAddr, nclient4.WithServerAddr(serverAddr))
	}

	return nclient4.NewWithConn(conn, dhcpHWAddr)
}

// fakeDHCPConn delivers the packets to the fake server in memory, so that it works in a synctest bubble.
type fakeDHCPConn struct {
	srv *fakeDHCPServer

	rx        chan []byte
	closeOnce sync.Once
	closed    chan struct{}
}

func (c *fakeDHCPConn) ReadFrom(b []byte) (int, net.Addr, error) {
	select {
	case p := <-c.rx:
		return copy(b, p), &net.UDPAddr{IP: dhcpServerID, Port: nclient4.ServerPort}, nil
	case <-c.closed:
		return 0, nil, net.ErrClosed
	}
}

func (c *fakeDHCPConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	c.srv.recordDestination(addr)

	req, err := dhcpv4.FromBytes(b)
	if err != nil {
		return 0, err
	}

	if resp := c.srv.handle(req); resp != nil {
		c.rx <- resp.ToBytes()
	}

	return len(b), nil
}

func (c *fakeDHCPConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })

	return nil
}

func (c *fakeDHCPConn) LocalAddr() net.Addr {
	return &net.UDPAddr{IP: net.IPv4zero, Port: nclient4.ClientPort}
}

func (c *fakeDHCPConn) SetDeadline(time.Time) error      { return nil }
func (c *fakeDHCPConn) SetReadDeadline(time.Time) error  { return nil }
func (c *fakeDHCPConn) SetWriteDeadline(time.Time) error { return nil }

type testPlatform struct {
	runtime.Platform
}

func (testPlatform) Name() string { return "metal" }

// runDHCP4 runs the operator against the fake server, and reports the network as ready for the given addresses.
func runDHCP4(t *testing.T, srv *fakeDHCPServer, readyAddresses ...string) (*operator.DHCP4, <-chan struct{}) {
	t.Helper()

	d, notifyCh, _ := runDHCP4WithState(t, srv, readyAddresses...)

	return d, notifyCh
}

// runDHCP4WithState is runDHCP4, but also returns the state, so that tests
// can publish the resources the operator watches.
func runDHCP4WithState(t *testing.T, srv *fakeDHCPServer, readyAddresses ...string) (*operator.DHCP4, <-chan struct{}, state.State) {
	t.Helper()

	st := state.WrapCore(inmem.NewState())

	for _, addr := range readyAddresses {
		require.NoError(t, st.Create(t.Context(), network.NewAddressStatus(network.NamespaceName, network.AddressID("eth0", netip.MustParsePrefix(addr)))))
	}

	status := network.NewStatus(network.NamespaceName, network.StatusID)
	status.TypedSpec().AddressReady = true
	status.TypedSpec().ConnectivityReady = true
	require.NoError(t, st.Create(t.Context(), status))

	d := operator.NewDHCP4(zaptest.NewLogger(t), "eth0", network.DHCP4OperatorSpec{}, testPlatform{}, st, srv.newClient)

	ctx, cancel := context.WithCancel(t.Context())
	notifyCh := make(chan struct{})

	var wg sync.WaitGroup

	wg.Go(func() { d.Run(ctx, notifyCh) })

	t.Cleanup(func() {
		cancel()
		wg.Wait()
	})

	return d, notifyCh, st
}

func assertDHCP4Address(t *testing.T, d *operator.DHCP4, expected string) {
	t.Helper()

	addresses := d.AddressSpecs()

	require.Len(t, addresses, 1)
	assert.Equal(t, netip.MustParsePrefix(expected), addresses[0].Address)
	assert.NotEmpty(t, d.RouteSpecs())
}

func TestDHCP4RenewalTimers(t *testing.T) {
	for _, tc := range []struct {
		name         string
		t1, t2, want time.Duration
	}{
		{"server timers", time.Minute, 8 * time.Minute, time.Minute},
		{"T1 only", 2 * time.Minute, 0, 2 * time.Minute},
		{"late T1", 9 * time.Minute, 0, 9 * time.Minute},
		{"T2 only", 0, 8 * time.Minute, 5 * time.Minute},
		{"early T2", 0, 4 * time.Minute, 2 * time.Minute},
		{"no timers", 0, 0, 5 * time.Minute},
		{"out of order", 3 * time.Minute, 2 * time.Minute, 5 * time.Minute},
		{"T1 after expiry", 11 * time.Minute, 0, 5 * time.Minute},
		{"T2 at expiry", time.Minute, 10 * time.Minute, 5 * time.Minute},
		{"minimum interval", time.Second, time.Minute, 5 * time.Second},
		{"T2 before minimum interval", time.Second, 3 * time.Second, 5 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				srv := &fakeDHCPServer{reservation: dhcpFirstIP, t1: tc.t1, t2: tc.t2}
				_, notifyCh := runDHCP4(t, srv, "192.168.50.101/24")

				<-notifyCh
				start := time.Now()
				<-notifyCh
				assert.Equal(t, tc.want, time.Since(start))

				received, _ := srv.stats()
				require.Len(t, received, 3)

				for _, req := range received {
					assert.True(t, req.ParameterRequestList().Has(dhcpv4.OptionRenewTimeValue))
					assert.True(t, req.ParameterRequestList().Has(dhcpv4.OptionRebindingTimeValue))
				}

				assert.Equal(t, dhcpv4.MessageTypeRequest, received[2].MessageType())
				assert.Equal(t, dhcpFirstIP, received[2].ClientIPAddr.To4())
			})
		})
	}
}

func TestDHCP4RenewalWithPendingAddress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := &fakeDHCPServer{reservation: dhcpFirstIP, t1: time.Minute}
		_, notifyCh := runDHCP4(t, srv)

		<-notifyCh
		start := time.Now()

		// No ready address is published. Waiting for it must not postpone T1.
		<-notifyCh
		assert.Equal(t, time.Minute, time.Since(start))
	})
}

func TestDHCP4Rebind(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// T2 interrupts the original server's in-flight renewal.
		srv := &fakeDHCPServer{reservation: dhcpFirstIP, t1: time.Minute, t2: 70 * time.Second}
		d, notifyCh := runDHCP4(t, srv, "192.168.50.101/24")

		<-notifyCh
		start := time.Now()

		// Replies from a different server are only acceptable once T2 has elapsed.
		srv.setLease(net.IPv4(192, 168, 50, 2).To4(), 10*time.Minute, 2*time.Minute, 8*time.Minute)
		<-notifyCh
		assert.Equal(t, 70*time.Second, time.Since(start))
		assertDHCP4Address(t, d, "192.168.50.101/24")

		received, _ := srv.stats()
		rebind := received[len(received)-1]
		assert.Equal(t, dhcpv4.MessageTypeRequest, rebind.MessageType())
		assert.Equal(t, dhcpFirstIP, rebind.ClientIPAddr.To4())
		assert.Nil(t, rebind.ServerIdentifier())
		assert.Nil(t, rebind.RequestedIPAddress())

		// Destinations, not just timing: the T1 renewal went unicast to the
		// leasing server, the T2 rebind went to the broadcast address.
		destinations := srv.packetDestinations()
		require.Len(t, destinations, len(received))
		assert.True(t, destinations[2].IP.Equal(dhcpServerID), "renewal destination = %v", destinations[2])
		assert.Equal(t, nclient4.ServerPort, destinations[2].Port)
		assert.True(t, destinations[len(destinations)-1].IP.Equal(net.IPv4bcast), "rebind destination = %v", destinations[len(destinations)-1])
		assert.Equal(t, nclient4.ServerPort, destinations[len(destinations)-1].Port)

		// The new lease supplies both the server and the next renewal time.
		<-notifyCh
		assert.Equal(t, 190*time.Second, time.Since(start))

		// The renewal at 190s must be addressed to the server that
		// acknowledged the rebind, not to the original server.
		received, _ = srv.stats()
		destinations = srv.packetDestinations()
		require.Len(t, destinations, len(received))
		last := destinations[len(destinations)-1]
		assert.True(t, last.IP.Equal(net.IPv4(192, 168, 50, 2).To4()), "renewal after rebind destination = %v", last)
		assert.Equal(t, nclient4.ServerPort, last.Port)
	})
}

func TestDHCP4UpdatedLeaseExpiry(t *testing.T) {
	otherServer := net.IPv4(192, 168, 50, 2).To4()

	for _, tc := range []struct {
		name                 string
		server               net.IP
		ackAt, lease, t1, t2 time.Duration
	}{
		{"renew without timers", dhcpServerID, time.Minute, 2 * time.Minute, 0, 0},
		{"rebind without timers", otherServer, 70 * time.Second, 2 * time.Minute, 0, 0},
		{"rebind with short lease", otherServer, 70 * time.Second, 4 * time.Second, time.Second, 3 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				srv := &fakeDHCPServer{reservation: dhcpFirstIP, t1: time.Minute, t2: 70 * time.Second}
				d, notifyCh := runDHCP4(t, srv, "192.168.50.101/24")

				<-notifyCh
				start := time.Now()
				srv.setLease(tc.server, tc.lease, tc.t1, tc.t2)
				<-notifyCh
				require.Equal(t, tc.ackAt, time.Since(start))
				srv.setSilent(true)

				// Only the new ACK sets the deadline, even when it omits T1 and T2.
				time.Sleep(tc.lease - time.Second)
				assertDHCP4Address(t, d, "192.168.50.101/24")

				select {
				case <-notifyCh:
					assert.Equal(t, tc.ackAt+tc.lease, time.Since(start))
					assert.Empty(t, d.AddressSpecs())
					assert.Empty(t, d.RouteSpecs())
				case <-time.After(2 * time.Second):
					t.Fatal("expired lease was not removed")
				}
			})
		})
	}
}

func TestDHCP4ShortLeaseExpiry(t *testing.T) {
	for _, tc := range []struct {
		name          string
		lease, t1, t2 time.Duration
	}{
		{"expiry before minimum interval", 4 * time.Second, time.Second, 3 * time.Second},
		{"T2 at minimum interval", 6 * time.Second, 2 * time.Second, 5 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				srv := &fakeDHCPServer{reservation: dhcpFirstIP, leaseTime: tc.lease, t1: tc.t1, t2: tc.t2}
				// Waiting for address readiness must not outlive this short lease.
				d, notifyCh := runDHCP4(t, srv)
				<-notifyCh
				start := time.Now()
				srv.setSilent(true)
				assertDHCP4Address(t, d, "192.168.50.101/24")

				select {
				case <-notifyCh:
					assert.Equal(t, tc.lease, time.Since(start))
					assert.Empty(t, d.AddressSpecs())
					assert.Empty(t, d.RouteSpecs())
				case <-time.After(tc.lease + time.Second):
					t.Fatal("address readiness delayed lease expiry")
				}
			})
		})
	}
}

func TestDHCP4RebindNAK(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := &fakeDHCPServer{reservation: dhcpFirstIP, t1: time.Minute, t2: 2 * time.Minute}
		d, notifyCh := runDHCP4(t, srv, "192.168.50.101/24", "192.168.50.150/24")

		<-notifyCh
		start := time.Now()
		srv.setSilent(true)
		time.Sleep(110 * time.Second)
		assertDHCP4Address(t, d, "192.168.50.101/24")

		srv.setReservation(dhcpSecondIP)
		srv.setSilent(false)
		<-notifyCh
		assert.Equal(t, 2*time.Minute, time.Since(start))
		assert.Empty(t, d.AddressSpecs())
		assert.Empty(t, d.RouteSpecs())

		<-notifyCh
		assert.Equal(t, 130*time.Second, time.Since(start))
		assertDHCP4Address(t, d, "192.168.50.150/24")
	})
}

func TestDHCP4RebindExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := &fakeDHCPServer{reservation: dhcpFirstIP, t1: time.Minute, t2: 590 * time.Second}
		d, notifyCh := runDHCP4(t, srv, "192.168.50.101/24")

		<-notifyCh
		srv.setSilent(true)
		time.Sleep(10*time.Minute - time.Second)
		synctest.Wait()

		received, _ := srv.stats()
		for _, req := range received[2:] {
			assert.Equal(t, dhcpv4.MessageTypeRequest, req.MessageType())
			assert.Equal(t, dhcpFirstIP, req.ClientIPAddr.To4())
		}

		// Expiry interrupts the outstanding rebind. Drop the address before
		// starting discovery again.
		assertDHCP4Address(t, d, "192.168.50.101/24")

		beforeExpiry := time.Now()
		<-notifyCh
		assert.Equal(t, time.Second, time.Since(beforeExpiry))
		assert.Empty(t, d.AddressSpecs())
		assert.Empty(t, d.RouteSpecs())
		synctest.Wait()

		received, _ = srv.stats()
		last := received[len(received)-1]
		assert.Equal(t, dhcpv4.MessageTypeDiscover, last.MessageType())
		assert.Nil(t, last.RequestedIPAddress())
	})
}

// TestDHCP4ChangedReservation verifies that the lease rejected on renewal is dropped, and a new one is acquired.
func TestDHCP4ChangedReservation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := &fakeDHCPServer{reservation: dhcpFirstIP}
		d, notifyCh := runDHCP4(t, srv, "192.168.50.101/24", "192.168.50.150/24")

		<-notifyCh
		assertDHCP4Address(t, d, "192.168.50.101/24")

		// the reservation changes, and the server forgets the previous lease
		srv.setReservation(dhcpSecondIP)

		// the renewal is rejected
		<-notifyCh
		assert.Empty(t, d.AddressSpecs(), "rejected address should be dropped")
		assert.Empty(t, d.RouteSpecs(), "routes sourced from the rejected address should be dropped")

		// the configuration process restarts
		<-notifyCh
		assertDHCP4Address(t, d, "192.168.50.150/24")

		received, naks := srv.stats()
		assert.Equal(t, 1, naks)

		require.Len(t, received, 5)

		assert.Equal(t, dhcpv4.MessageTypeDiscover, received[0].MessageType())
		assert.Equal(t, dhcpv4.MessageTypeRequest, received[1].MessageType())
		assert.Equal(t, dhcpFirstIP, received[1].RequestedIPAddress().To4())

		// renewal
		assert.Equal(t, dhcpv4.MessageTypeRequest, received[2].MessageType())
		assert.Equal(t, dhcpFirstIP, received[2].ClientIPAddr.To4())

		assert.Equal(t, dhcpv4.MessageTypeDiscover, received[3].MessageType())
		assert.False(t, received[3].Options.Has(dhcpv4.OptionRequestedIPAddress), "rejected address should not be requested again")
		assert.Equal(t, dhcpv4.MessageTypeRequest, received[4].MessageType())
		assert.Equal(t, dhcpSecondIP, received[4].RequestedIPAddress().To4())
	})
}

// TestDHCP4ServerDown verifies that the address is kept while the server is down, and the previous address
// is only a hint in the DISCOVER, while the REQUEST follows the OFFER.
func TestDHCP4ServerDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := &fakeDHCPServer{reservation: dhcpFirstIP}
		d, notifyCh := runDHCP4(t, srv, "192.168.50.101/24", "192.168.50.150/24")

		<-notifyCh
		assertDHCP4Address(t, d, "192.168.50.101/24")

		srv.setSilent(true)

		// renewal and a number of the discovery attempts fail
		time.Sleep(time.Hour)
		synctest.Wait()

		assertDHCP4Address(t, d, "192.168.50.101/24")

		received, _ := srv.stats()

		last := received[len(received)-1]
		assert.Equal(t, dhcpv4.MessageTypeDiscover, last.MessageType())
		assert.Equal(t, dhcpFirstIP, last.RequestedIPAddress().To4())

		// the server comes back, but the previous address is not available anymore
		srv.setReservation(dhcpSecondIP)
		srv.setSilent(false)

		<-notifyCh
		assertDHCP4Address(t, d, "192.168.50.150/24")

		received, naks := srv.stats()
		assert.Zero(t, naks)

		discover, request := received[len(received)-2], received[len(received)-1]

		assert.Equal(t, dhcpv4.MessageTypeDiscover, discover.MessageType())
		assert.Equal(t, dhcpFirstIP, discover.RequestedIPAddress().To4())

		assert.Equal(t, dhcpv4.MessageTypeRequest, request.MessageType())
		assert.Equal(t, dhcpSecondIP, request.RequestedIPAddress().To4())
		assert.Equal(t, dhcpServerID, request.ServerIdentifier().To4())
	})
}

func TestDHCP4HostnameChangeNearExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := &fakeDHCPServer{reservation: dhcpFirstIP, t1: time.Minute, t2: 2 * time.Minute}
		d, notifyCh, st := runDHCP4WithState(t, srv, "192.168.50.101/24")
		<-notifyCh
		start := time.Now()
		srv.setSilent(true)

		// Coalescing hostname events normally takes a second.
		time.Sleep(10*time.Minute - 500*time.Millisecond)
		status := network.NewHostnameStatus(network.NamespaceName, network.HostnameID)
		status.TypedSpec().Hostname = "renamed"
		require.NoError(t, st.Create(t.Context(), status))

		<-notifyCh
		assert.Equal(t, 10*time.Minute, time.Since(start))
		assert.Empty(t, d.AddressSpecs())
		assert.Empty(t, d.RouteSpecs())
	})
}

// TestDHCP4HostnameChangeKeepsLeaseExpiry verifies that restarting the DHCP
// sequence on a hostname change does not forget when the current lease
// expires: with the server unreachable, the address and its routes must
// still be dropped at the original expiry.
func TestDHCP4HostnameChangeKeepsLeaseExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := &fakeDHCPServer{reservation: dhcpFirstIP, t1: time.Minute, t2: 8 * time.Minute}
		d, notifyCh, st := runDHCP4WithState(t, srv, "192.168.50.101/24")

		<-notifyCh
		start := time.Now()
		assertDHCP4Address(t, d, "192.168.50.101/24")

		// The server stops answering, and the hostname changes 10s into
		// the 10m lease.
		srv.setSilent(true)
		time.Sleep(10 * time.Second)

		hostnameStatus := network.NewHostnameStatus(network.NamespaceName, network.HostnameID)
		hostnameStatus.TypedSpec().Hostname = "renamed"
		require.NoError(t, st.Create(t.Context(), hostnameStatus))

		// The address stays in place until the original expiry.
		time.Sleep(10*time.Minute - 20*time.Second)
		synctest.Wait()
		assertDHCP4Address(t, d, "192.168.50.101/24")

		packets, _ := srv.stats()
		require.GreaterOrEqual(t, len(packets), 3)
		assert.Equal(t, dhcpv4.MessageTypeDiscover, packets[2].MessageType())
		assert.Equal(t, "renamed", packets[2].HostName())

		// At expiry the address and its routes are dropped, even though
		// no new lease could be acquired in the meantime.
		<-notifyCh
		assert.Equal(t, 10*time.Minute, time.Since(start))
		assert.Empty(t, d.AddressSpecs())
		assert.Empty(t, d.RouteSpecs())
	})
}
