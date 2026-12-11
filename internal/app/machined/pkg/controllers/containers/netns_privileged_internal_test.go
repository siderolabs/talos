// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers

import (
	"fmt"
	"net/netip"
	"os"
	goruntime "runtime"
	"testing"
	"time"

	"github.com/jsimonetti/rtnetlink/v2"
	"github.com/mdlayher/netlink"
	"github.com/stretchr/testify/assert"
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
	if err := conn.Link.New(&rtnetlink.LinkMessage{
		Attributes: &rtnetlink.LinkAttributes{
			Name: testBridge,
			Info: &rtnetlink.LinkInfo{Kind: containersres.BridgeLinkKind},
		},
	}); err != nil {
		return err
	}

	return setLinkUp(conn, testBridge)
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
	nsFile, err := os.Open(pinnedNetNSPath(id))
	if !assert.NoError(t, err) {
		return nil
	}

	defer nsFile.Close() //nolint:errcheck

	conn, err := rtnetlink.Dial(&netlink.Config{NetNS: int(nsFile.Fd())})
	if !assert.NoError(t, err) {
		return nil
	}

	defer conn.Close() //nolint:errcheck

	link, err := findLink(conn, name)
	assert.NoError(t, err)

	return link
}

func bridgedInterface() []containersres.ContainerNetworkInterfaceSpec {
	return []containersres.ContainerNetworkInterfaceSpec{{
		Name:      "eth0",
		Link:      testBridge,
		Addresses: []netip.Prefix{netip.MustParsePrefix("10.5.0.10/24")},
		Routes:    []containersres.ContainerRouteSpec{{Gateway: netip.MustParseAddr("10.5.0.1")}},
	}}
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
