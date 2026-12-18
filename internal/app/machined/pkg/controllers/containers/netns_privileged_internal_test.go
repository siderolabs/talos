// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"
	"time"

	"github.com/jsimonetti/rtnetlink/v2"
	"github.com/mdlayher/netlink"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	containersres "github.com/siderolabs/talos/pkg/machinery/resources/containers"
)

// inTestNetNS runs fn on a thread of its own in a new network namespace, which stands in for the
// host's: everything the code under test does to "host" links stays in there.
//
// fn runs off the test goroutine, so it must report failures with assert rather than require.
func inTestNetNS(t *testing.T, fn func(conn *rtnetlink.Conn)) {
	t.Helper()

	if os.Getuid() != 0 {
		t.Skip("can't run the test as non-root")
	}

	done := make(chan struct{})

	go func() {
		defer close(done)

		// never unlocked: the thread is thrown away with the namespace rather than reused
		goruntime.LockOSThread()

		if !assert.NoError(t, unix.Unshare(unix.CLONE_NEWNET)) {
			return
		}

		conn, err := rtnetlink.Dial(nil)
		if !assert.NoError(t, err) {
			return
		}

		defer conn.Close() //nolint:errcheck

		fn(conn)
	}()

	<-done
}

func testID() string {
	return fmt.Sprintf("netns-test-%d", time.Now().UnixNano())
}

// testBridge is the bridge the test interfaces connect to.
const testBridge = "br-test"

func createBridge(conn *rtnetlink.Conn) error {
	return createLink(conn, testBridge, containersres.BridgeLinkKind, 0)
}

// createLink creates an up link of kind, with mtu unless zero.
func createLink(conn *rtnetlink.Conn, name, kind string, mtu uint32) error {
	if err := conn.Link.New(&rtnetlink.LinkMessage{
		Attributes: &rtnetlink.LinkAttributes{
			Name: name,
			MTU:  mtu,
			Info: &rtnetlink.LinkInfo{Kind: kind},
		},
	}); err != nil {
		return err
	}

	return setLinkUp(conn, name)
}

// assertAttached asserts the host end hostName is a port of the test bridge.
func assertAttached(t *testing.T, conn *rtnetlink.Conn, hostName string) {
	bridge, err := findLink(conn, testBridge)
	if !assert.NoError(t, err) || !assert.NotNil(t, bridge) {
		return
	}

	host, err := findLink(conn, hostName)
	if !assert.NoError(t, err) || !assert.NotNil(t, host) || !assert.NotNil(t, host.Attributes.Master) {
		return
	}

	assert.Equal(t, bridge.Index, *host.Attributes.Master)
}

// linkInPinnedNS returns the named link of the pinned namespace of id, or nil.
func linkInPinnedNS(t *testing.T, id, name string) *rtnetlink.LinkMessage {
	var link *rtnetlink.LinkMessage

	inPinnedNS(t, id, func(conn *rtnetlink.Conn) {
		var err error

		link, err = findLink(conn, name)
		assert.NoError(t, err)
	})

	return link
}

// inPinnedNS runs fn with a connection to the pinned namespace of id.
func inPinnedNS(t *testing.T, id string, fn func(conn *rtnetlink.Conn)) {
	nsFile, err := os.Open(pinnedNetNSPath(id))
	if !assert.NoError(t, err) {
		return
	}

	defer nsFile.Close() //nolint:errcheck

	conn, err := rtnetlink.Dial(&netlink.Config{NetNS: int(nsFile.Fd())})
	if !assert.NoError(t, err) {
		return
	}

	defer conn.Close() //nolint:errcheck

	fn(conn)
}

// assertNothingLeft asserts neither the host ends of the interfaces nor the pin of id are left.
func assertNothingLeft(t *testing.T, conn *rtnetlink.Conn, id string, interfaces []containersres.ContainerNetworkInterfaceSpec) {
	for _, iface := range interfaces {
		host, err := findLink(conn, hostVethName(id, iface.Name))
		assert.NoError(t, err)
		assert.Nil(t, host, "the host end of %q should be gone", iface.Name)
	}

	_, err := os.Lstat(pinnedNetNSPath(id))
	assert.ErrorIs(t, err, os.ErrNotExist, "the pin should be gone")
}

// routeString renders a route of the main table as "destination via gateway", or "destination
// scope link" without a gateway.
func routeString(route rtnetlink.RouteMessage) string {
	destination := "default"

	if route.DstLength > 0 || route.Attributes.Dst != nil {
		addr, _ := netip.AddrFromSlice(route.Attributes.Dst)
		destination = netip.PrefixFrom(addr.Unmap(), int(route.DstLength)).String()
	}

	if route.Attributes.Gateway == nil {
		return destination + " scope link"
	}

	gateway, _ := netip.AddrFromSlice(route.Attributes.Gateway)

	return destination + " via " + gateway.Unmap().String()
}

func bridgedInterface() []containersres.ContainerNetworkInterfaceSpec {
	return []containersres.ContainerNetworkInterfaceSpec{{
		Name:      "eth0",
		Link:      testBridge,
		Addresses: []netip.Prefix{netip.MustParsePrefix("10.5.0.10/24")},
		Routes:    []containersres.ContainerRouteSpec{{Gateway: netip.MustParseAddr("10.5.0.1")}},
	}}
}

// TestCreateNetNSKeepsThreadsInHostNS covers the thread createNetNS switches namespaces on: it must
// come back to the original one, as the main thread can't exit and would keep the container's.
//
// Not parallel, so no thread of another test is in a namespace of its own.
func TestCreateNetNSKeepsThreadsInHostNS(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("can't run the test as non-root")
	}

	hostNS, err := os.Readlink("/proc/self/ns/net")
	require.NoError(t, err)

	for i := range 32 {
		path := filepath.Join(t.TempDir(), fmt.Sprintf("netns-%d", i))

		require.NoError(t, createNetNS(path))
		require.NoError(t, unix.Unmount(path, unix.MNT_DETACH))
	}

	tasks, err := filepath.Glob("/proc/self/task/*/ns/net")
	require.NoError(t, err)

	for _, task := range tasks {
		ns, err := os.Readlink(task)
		if os.IsNotExist(err) {
			continue // the thread has exited since
		}

		require.NoError(t, err)
		assert.Equal(t, hostNS, ns, "thread %s was left in another network namespace", task)
	}
}

func TestSetupAndTeardownNetNS(t *testing.T) {
	t.Parallel()

	id := testID()
	interfaces := bridgedInterface()
	hostName := hostVethName(id, "eth0")

	inTestNetNS(t, func(conn *rtnetlink.Conn) {
		if !assert.NoError(t, createBridge(conn)) {
			return
		}

		if !assert.NoError(t, setupNetNS(id, interfaces)) {
			return
		}

		assertAttached(t, conn, hostName)

		host, err := findLink(conn, hostName)
		if assert.NoError(t, err) && assert.NotNil(t, host) {
			assert.Equal(t, hostVethAddr(hostName), host.Attributes.Address)
		}

		assert.NotNil(t, linkInPinnedNS(t, id, "eth0"))

		assert.NoError(t, teardownNetNS(id, interfaces))

		host, err = findLink(conn, hostName)
		assert.NoError(t, err)
		assert.Nil(t, host, "the host end should be gone")

		_, err = os.Lstat(pinnedNetNSPath(id))
		assert.ErrorIs(t, err, os.ErrNotExist)
	})
}

// TestTeardownNetNSFindsInterfacesInPin covers Remove, which tears down without knowing the
// interfaces: the host ends are found through the pinned namespace.
func TestTeardownNetNSFindsInterfacesInPin(t *testing.T) {
	t.Parallel()

	id := testID()
	hostName := hostVethName(id, "eth0")

	inTestNetNS(t, func(conn *rtnetlink.Conn) {
		if !assert.NoError(t, createBridge(conn)) || !assert.NoError(t, setupNetNS(id, bridgedInterface())) {
			return
		}

		// Held open, the namespace outlives its pin, and the veths with it unless torn down
		// explicitly: what a task still in the namespace would do.
		nsFile, err := os.Open(pinnedNetNSPath(id))
		if !assert.NoError(t, err) {
			return
		}

		defer nsFile.Close() //nolint:errcheck

		assert.NoError(t, teardownNetNS(id, nil))

		host, err := findLink(conn, hostName)
		assert.NoError(t, err)
		assert.Nil(t, host, "the host end should be found through the pin and deleted")
	})
}

// TestAttachHostVethsToRecreatedBridge covers a bridge deleted and recreated under a running
// container: its port is released, and attaching puts it on the new bridge.
func TestAttachHostVethsToRecreatedBridge(t *testing.T) {
	t.Parallel()

	id := testID()
	interfaces := bridgedInterface()
	hostName := hostVethName(id, "eth0")

	inTestNetNS(t, func(conn *rtnetlink.Conn) {
		if !assert.NoError(t, createBridge(conn)) || !assert.NoError(t, setupNetNS(id, interfaces)) {
			return
		}

		defer teardownNetNS(id, interfaces) //nolint:errcheck

		if !assert.NoError(t, deleteLink(conn, testBridge)) || !assert.NoError(t, createBridge(conn)) {
			return
		}

		host, err := findLink(conn, hostName)
		if assert.NoError(t, err) && assert.NotNil(t, host) {
			assert.Nil(t, host.Attributes.Master, "deleting the bridge should have released the port")
		}

		assert.NoError(t, attachHostVeths(id, interfaces))

		assertAttached(t, conn, hostName)

		// already attached: nothing to do
		assert.NoError(t, attachHostVeths(id, interfaces))
	})
}

// TestAttachHostVethsSkipsMissing covers a pass before the run has created the host end, or while
// the bridge is gone: neither is an error.
func TestAttachHostVethsSkipsMissing(t *testing.T) {
	t.Parallel()

	inTestNetNS(t, func(*rtnetlink.Conn) {
		assert.NoError(t, attachHostVeths(testID(), bridgedInterface()))
	})
}

// TestSetupNetNSConfiguresInterfaces covers what the container sees: its interfaces up with the
// bridge MTU, their addresses and routes, on two bridges and both address families.
func TestSetupNetNSConfiguresInterfaces(t *testing.T) {
	t.Parallel()

	const (
		secondBridge = "br-test2"
		bridgeMTU    = 1400
	)

	id := testID()
	interfaces := []containersres.ContainerNetworkInterfaceSpec{
		{
			Name:      "eth0",
			Link:      testBridge,
			Addresses: []netip.Prefix{netip.MustParsePrefix("10.5.0.10/24")},
			Routes: []containersres.ContainerRouteSpec{
				{Gateway: netip.MustParseAddr("10.5.0.1")},
				{Destination: netip.MustParsePrefix("10.6.0.0/24"), Gateway: netip.MustParseAddr("10.5.0.2")},
				{Destination: netip.MustParsePrefix("10.7.0.0/24")},
			},
		},
		{
			Name:      "eth1",
			Link:      secondBridge,
			Addresses: []netip.Prefix{netip.MustParsePrefix("fd00:5::10/64")},
			Routes:    []containersres.ContainerRouteSpec{{Gateway: netip.MustParseAddr("fd00:5::1")}},
		},
	}

	inTestNetNS(t, func(conn *rtnetlink.Conn) {
		if !assert.NoError(t, createLink(conn, testBridge, containersres.BridgeLinkKind, bridgeMTU)) ||
			!assert.NoError(t, createLink(conn, secondBridge, containersres.BridgeLinkKind, 0)) ||
			!assert.NoError(t, setupNetNS(id, interfaces)) {
			return
		}

		defer teardownNetNS(id, interfaces) //nolint:errcheck

		inPinnedNS(t, id, func(nsConn *rtnetlink.Conn) {
			links, ok := assertNSLinksUp(t, nsConn, interfaces)
			if !ok {
				return
			}

			assert.Equal(t, uint32(bridgeMTU), links["eth0"].Attributes.MTU, "eth0 should match its bridge's MTU")

			found, ok := listNSAddresses(t, nsConn, links)
			if !ok {
				return
			}

			assert.Contains(t, found, "eth0 10.5.0.10/24")

			if assert.Contains(t, found, "eth1 fd00:5::10/64") {
				assert.NotZero(t, found["eth1 fd00:5::10/64"]&unix.IFA_F_NODAD, "the IPv6 address should skip DAD")
			}

			routes, ok := listNSStaticRoutes(t, nsConn, links)
			if !ok {
				return
			}

			assert.ElementsMatch(t, []string{"default via 10.5.0.1", "10.6.0.0/24 via 10.5.0.2", "10.7.0.0/24 scope link"}, routes["eth0"])
			assert.ElementsMatch(t, []string{"default via fd00:5::1"}, routes["eth1"])
		})

		assertHostVethsAttached(t, conn, id, interfaces)
	})
}

// assertNSLinksUp checks lo and every interface are up in the container netns, returning the
// interfaces' links by name.
func assertNSLinksUp(t *testing.T, nsConn *rtnetlink.Conn, interfaces []containersres.ContainerNetworkInterfaceSpec) (map[string]*rtnetlink.LinkMessage, bool) {
	t.Helper()

	lo, err := findLink(nsConn, "lo")
	if assert.NoError(t, err) && assert.NotNil(t, lo) {
		assert.NotZero(t, lo.Flags&unix.IFF_UP, "lo should be up")
	}

	links := map[string]*rtnetlink.LinkMessage{}

	for _, iface := range interfaces {
		link, err := findLink(nsConn, iface.Name)
		if !assert.NoError(t, err) || !assert.NotNil(t, link, iface.Name) {
			return nil, false
		}

		assert.NotZero(t, link.Flags&unix.IFF_UP, "%s should be up", iface.Name)

		links[iface.Name] = link
	}

	return links, true
}

// listNSAddresses returns the non link-local addresses on links, keyed "<name> <prefix>", with their flags.
func listNSAddresses(t *testing.T, nsConn *rtnetlink.Conn, links map[string]*rtnetlink.LinkMessage) (map[string]uint32, bool) {
	t.Helper()

	addresses, err := nsConn.Address.List()
	if !assert.NoError(t, err) {
		return nil, false
	}

	found := map[string]uint32{}

	for _, address := range addresses {
		addr, _ := netip.AddrFromSlice(address.Attributes.Address)
		if addr.IsLinkLocalUnicast() {
			continue
		}

		for name, link := range links {
			if address.Index == link.Index {
				found[name+" "+netip.PrefixFrom(addr.Unmap(), int(address.PrefixLength)).String()] = address.Attributes.Flags
			}
		}
	}

	return found, true
}

// listNSStaticRoutes returns the static main-table routes via links, keyed by link name.
func listNSStaticRoutes(t *testing.T, nsConn *rtnetlink.Conn, links map[string]*rtnetlink.LinkMessage) (map[string][]string, bool) {
	t.Helper()

	routes, err := nsConn.Route.List()
	if !assert.NoError(t, err) {
		return nil, false
	}

	byLink := map[string][]string{}

	for _, route := range routes {
		if route.Table != unix.RT_TABLE_MAIN || route.Protocol != unix.RTPROT_STATIC {
			continue
		}

		for name, link := range links {
			if route.Attributes.OutIface == link.Index {
				byLink[name] = append(byLink[name], routeString(route))
			}
		}
	}

	return byLink, true
}

// assertHostVethsAttached checks each interface's host veth end is a port of its bridge.
func assertHostVethsAttached(t *testing.T, conn *rtnetlink.Conn, id string, interfaces []containersres.ContainerNetworkInterfaceSpec) {
	t.Helper()

	for _, iface := range interfaces {
		host, err := findLink(conn, hostVethName(id, iface.Name))
		if !assert.NoError(t, err) || !assert.NotNil(t, host) {
			continue
		}

		bridge, err := findLink(conn, iface.Link)
		if assert.NoError(t, err) && assert.NotNil(t, bridge) && assert.NotNil(t, host.Attributes.Master) {
			assert.Equal(t, bridge.Index, *host.Attributes.Master, "%s should be a port of %s", iface.Name, iface.Link)
		}
	}
}

// TestSetupNetNSCleansUpOnFailure covers a setup which fails part way: nothing is left behind,
// not even for the interfaces set up before the failing one.
func TestSetupNetNSCleansUpOnFailure(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name       string
		links      map[string]string
		interfaces []containersres.ContainerNetworkInterfaceSpec
		wantErr    string
	}{
		{
			name:       "missing bridge",
			interfaces: bridgedInterface(),
			wantErr:    `link "` + testBridge + `" not found`,
		},
		{
			name:       "not a bridge",
			links:      map[string]string{testBridge: "dummy"},
			interfaces: bridgedInterface(),
			wantErr:    `link "` + testBridge + `" is not a bridge`,
		},
		{
			name:  "second interface",
			links: map[string]string{testBridge: containersres.BridgeLinkKind},
			interfaces: append(bridgedInterface(), containersres.ContainerNetworkInterfaceSpec{
				Name: "eth1",
				Link: "br-missing",
			}),
			wantErr: `link "br-missing" not found`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			id := testID()

			inTestNetNS(t, func(conn *rtnetlink.Conn) {
				for name, kind := range test.links {
					if !assert.NoError(t, createLink(conn, name, kind, 0)) {
						return
					}
				}

				err := setupNetNS(id, test.interfaces)
				if assert.Error(t, err) {
					assert.Contains(t, err.Error(), test.wantErr)
				}

				assertNothingLeft(t, conn, id, test.interfaces)
			})
		})
	}
}

// TestSetupNetNSReplacesLeftover covers a run which crashed before tearing down: setting up the
// same instance again clears what it left.
func TestSetupNetNSReplacesLeftover(t *testing.T) {
	t.Parallel()

	id := testID()
	interfaces := bridgedInterface()

	inTestNetNS(t, func(conn *rtnetlink.Conn) {
		if !assert.NoError(t, createBridge(conn)) ||
			!assert.NoError(t, setupNetNS(id, interfaces)) ||
			!assert.NoError(t, setupNetNS(id, interfaces)) {
			return
		}

		assertAttached(t, conn, hostVethName(id, "eth0"))
		assert.NotNil(t, linkInPinnedNS(t, id, "eth0"))

		assert.NoError(t, teardownNetNS(id, interfaces))
		assertNothingLeft(t, conn, id, interfaces)
	})
}

// TestTeardownNetNSIsIdempotent covers Remove, which tears down every instance, bridged or not,
// and again on retries.
func TestTeardownNetNSIsIdempotent(t *testing.T) {
	t.Parallel()

	id := testID()
	interfaces := bridgedInterface()

	inTestNetNS(t, func(conn *rtnetlink.Conn) {
		assert.NoError(t, teardownNetNS(id, nil), "nothing was set up")
		assert.NoError(t, teardownNetNS(id, interfaces), "nothing was set up")

		if !assert.NoError(t, createBridge(conn)) || !assert.NoError(t, setupNetNS(id, interfaces)) {
			return
		}

		assert.NoError(t, teardownNetNS(id, interfaces))
		assert.NoError(t, teardownNetNS(id, nil), "already torn down")
		assertNothingLeft(t, conn, id, interfaces)
	})
}
