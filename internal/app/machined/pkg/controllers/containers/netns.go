// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	goruntime "runtime"
	"slices"

	"github.com/jsimonetti/rtnetlink/v2"
	"github.com/mdlayher/netlink"
	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/pkg/machinery/constants"
	containersres "github.com/siderolabs/talos/pkg/machinery/resources/containers"
)

// vethInfoPeer is VETH_INFO_PEER.
const vethInfoPeer = 1

// pinnedNetNSPath is where the network namespace of a container instance is pinned.
func pinnedNetNSPath(id string) string {
	return filepath.Join(constants.TalosContainersNetNSPath, id)
}

// hostVethName is the host end name of a container interface, unique per instance and at most 15 bytes.
func hostVethName(id, ifaceName string) string {
	sum := sha256.Sum256([]byte(id + "/" + ifaceName))

	return "tc" + hex.EncodeToString(sum[:])[:13]
}

// hostVethAddr is the host end MAC address of a veth.
//
// The 0xfe prefix keeps it above most ports' addresses: a bridge without an explicit MAC takes the
// lowest of its ports', so container ports joining and leaving don't change it.
func hostVethAddr(hostName string) net.HardwareAddr {
	sum := sha256.Sum256([]byte(hostName))

	return net.HardwareAddr{0xfe, sum[0], sum[1], sum[2], sum[3], sum[4]}
}

// setupNetNS creates the pinned network namespace of a container instance, with its interfaces.
func setupNetNS(id string, interfaces []containersres.ContainerNetworkInterfaceSpec) (err error) {
	path := pinnedNetNSPath(id)

	// clears what a crashed previous run left behind
	if err = teardownNetNS(id, interfaces); err != nil {
		return err
	}

	if err = createNetNS(path); err != nil {
		return fmt.Errorf("failed to create network namespace: %w", err)
	}

	defer func() {
		if err != nil {
			teardownNetNS(id, interfaces) //nolint:errcheck
		}
	}()

	nsFile, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("failed to open network namespace: %w", err)
	}

	defer nsFile.Close() //nolint:errcheck

	hostConn, err := rtnetlink.Dial(nil)
	if err != nil {
		return fmt.Errorf("failed to dial rtnetlink: %w", err)
	}

	defer hostConn.Close() //nolint:errcheck

	nsConn, err := rtnetlink.Dial(&netlink.Config{NetNS: int(nsFile.Fd())})
	if err != nil {
		return fmt.Errorf("failed to dial rtnetlink in the network namespace: %w", err)
	}

	defer nsConn.Close() //nolint:errcheck

	if err = setLinkUp(nsConn, "lo"); err != nil {
		return err
	}

	for _, iface := range interfaces {
		if err = addInterface(hostConn, nsConn, uint32(nsFile.Fd()), hostVethName(id, iface.Name), iface); err != nil {
			return fmt.Errorf("interface %q: %w", iface.Name, err)
		}
	}

	return nil
}

// teardownNetNS removes the host ends of the interfaces and the pinned network namespace.
//
// Interfaces still in the pinned namespace are torn down as well, so a caller which no longer knows
// the instance's interfaces can pass none.
func teardownNetNS(id string, interfaces []containersres.ContainerNetworkInterfaceSpec) error {
	path := pinnedNetNSPath(id)

	if _, err := os.Lstat(path); err == nil {
		interfaces = append(slices.Clone(interfaces), pinnedInterfaces(path)...)
	}

	if err := deleteHostVeths(id, interfaces); err != nil {
		return err
	}

	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err := unix.Unmount(path, unix.MNT_DETACH); err != nil && !errors.Is(err, unix.EINVAL) && !errors.Is(err, unix.ENOENT) {
		return fmt.Errorf("failed to unmount network namespace: %w", err)
	}

	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to remove network namespace: %w", err)
	}

	return nil
}

// pinnedInterfaces lists the veths in the pinned network namespace at path.
//
// Best effort: a pin left behind before its namespace was mounted on it is a plain file, and must
// not keep it from being removed.
func pinnedInterfaces(path string) []containersres.ContainerNetworkInterfaceSpec {
	nsFile, err := os.Open(path)
	if err != nil {
		return nil
	}

	defer nsFile.Close() //nolint:errcheck

	conn, err := rtnetlink.Dial(&netlink.Config{NetNS: int(nsFile.Fd())})
	if err != nil {
		return nil
	}

	defer conn.Close() //nolint:errcheck

	links, err := conn.Link.List()
	if err != nil {
		return nil
	}

	var interfaces []containersres.ContainerNetworkInterfaceSpec

	for _, link := range links {
		if link.Attributes != nil && link.Attributes.Info != nil && link.Attributes.Info.Kind == "veth" {
			interfaces = append(interfaces, containersres.ContainerNetworkInterfaceSpec{Name: link.Attributes.Name})
		}
	}

	return interfaces
}

func deleteHostVeths(id string, interfaces []containersres.ContainerNetworkInterfaceSpec) error {
	if len(interfaces) == 0 {
		return nil
	}

	conn, err := rtnetlink.Dial(nil)
	if err != nil {
		return fmt.Errorf("failed to dial rtnetlink: %w", err)
	}

	defer conn.Close() //nolint:errcheck

	for _, iface := range interfaces {
		if err = deleteLink(conn, hostVethName(id, iface.Name)); err != nil {
			return err
		}
	}

	return nil
}

// attachHostVeths makes the host end of each interface a port of its bridge again.
//
// Deleting a bridge releases its ports, so a recreated bridge comes back without them.
func attachHostVeths(id string, interfaces []containersres.ContainerNetworkInterfaceSpec) error {
	conn, err := rtnetlink.Dial(nil)
	if err != nil {
		return fmt.Errorf("failed to dial rtnetlink: %w", err)
	}

	defer conn.Close() //nolint:errcheck

	links, err := conn.Link.List()
	if err != nil {
		return fmt.Errorf("failed to list links: %w", err)
	}

	byName := make(map[string]*rtnetlink.LinkMessage, len(links))

	for i := range links {
		if links[i].Attributes != nil {
			byName[links[i].Attributes.Name] = &links[i]
		}
	}

	for _, iface := range interfaces {
		hostName := hostVethName(id, iface.Name)

		host, bridge := byName[hostName], byName[iface.Link]

		if !needsAttach(host, bridge) {
			continue
		}

		if err = conn.Link.Set(&rtnetlink.LinkMessage{
			Family:     host.Family,
			Type:       host.Type,
			Index:      host.Index,
			Attributes: &rtnetlink.LinkAttributes{Master: &bridge.Index},
		}); err != nil {
			// gone since the listing: the run tearing it down, or the bridge deleted again
			if isLinkGone(err) {
				continue
			}

			return fmt.Errorf("failed to attach %q to bridge %q: %w", hostName, iface.Link, err)
		}
	}

	return nil
}

// isLinkGone reports whether a netlink error is a link (or its master) not existing.
func isLinkGone(err error) bool {
	return errors.Is(err, unix.ENODEV) || errors.Is(err, os.ErrNotExist)
}

// needsAttach reports whether host and bridge both exist, and host isn't a port of bridge.
func needsAttach(host, bridge *rtnetlink.LinkMessage) bool {
	if host == nil || bridge == nil || bridge.Attributes.Info == nil || bridge.Attributes.Info.Kind != containersres.BridgeLinkKind {
		return false
	}

	return host.Attributes.Master == nil || *host.Attributes.Master != bridge.Index
}

// createNetNS creates a new network namespace, bind-mounted at path.
func createNetNS(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	f, err := os.OpenFile(path, os.O_RDONLY|os.O_CREATE|os.O_EXCL, 0o444)
	if err != nil {
		return err
	}

	if err = f.Close(); err != nil {
		return err
	}

	errCh := make(chan error, 1)

	go func() {
		goruntime.LockOSThread()

		hostNS, err := os.Open("/proc/thread-self/ns/net")
		if err != nil {
			goruntime.UnlockOSThread()

			errCh <- err

			return
		}

		defer hostNS.Close() //nolint:errcheck

		if err = unix.Unshare(unix.CLONE_NEWNET); err != nil {
			goruntime.UnlockOSThread()

			errCh <- fmt.Errorf("unshare: %w", err)

			return
		}

		mountErr := unix.Mount("/proc/thread-self/ns/net", path, "", unix.MS_BIND, "")

		// The thread must not be reused outside the host namespace, and exiting doesn't save the main
		// thread: Go wedges it instead, leaving the process's /proc/self/net in the container's namespace.
		// Left locked if it can't go back, so it exits with the goroutine.
		if err = unix.Setns(int(hostNS.Fd()), unix.CLONE_NEWNET); err == nil {
			goruntime.UnlockOSThread()
		}

		errCh <- mountErr
	}()

	if err = <-errCh; err != nil {
		os.Remove(path) //nolint:errcheck
	}

	return err
}

func addInterface(hostConn, nsConn *rtnetlink.Conn, nsFD uint32, hostName string, iface containersres.ContainerNetworkInterfaceSpec) error {
	if err := createVeth(hostConn, nsFD, hostName, iface); err != nil {
		return err
	}

	link, err := findLink(nsConn, iface.Name)
	if err != nil {
		return err
	}

	if link == nil {
		return errors.New("veth peer not found in the network namespace")
	}

	if err = setLinkUp(nsConn, iface.Name); err != nil {
		return err
	}

	for _, address := range iface.Addresses {
		if err = addAddress(nsConn, link.Index, address); err != nil {
			return err
		}
	}

	for _, route := range iface.Routes {
		if err = addRoute(nsConn, link.Index, route); err != nil {
			return err
		}
	}

	return nil
}

// createVeth creates a veth pair with the host end a port of the bridge, and the peer in the namespace.
func createVeth(hostConn *rtnetlink.Conn, nsFD uint32, hostName string, iface containersres.ContainerNetworkInterfaceSpec) error {
	bridge, err := findLink(hostConn, iface.Link)
	if err != nil {
		return err
	}

	if bridge == nil {
		return fmt.Errorf("link %q not found", iface.Link)
	}

	if bridge.Attributes.Info == nil || bridge.Attributes.Info.Kind != containersres.BridgeLinkKind {
		return fmt.Errorf("link %q is not a bridge", iface.Link)
	}

	// matching the bridge MTU keeps the port from lowering it
	peer, err := (&rtnetlink.LinkMessage{
		Attributes: &rtnetlink.LinkAttributes{
			Name:  iface.Name,
			MTU:   bridge.Attributes.MTU,
			NetNS: rtnetlink.NetNSForFD(nsFD),
		},
	}).MarshalBinary()
	if err != nil {
		return fmt.Errorf("failed to encode veth peer: %w", err)
	}

	encoder := netlink.NewAttributeEncoder()
	encoder.Bytes(vethInfoPeer, peer)

	data, err := encoder.Encode()
	if err != nil {
		return fmt.Errorf("failed to encode veth data: %w", err)
	}

	if err = hostConn.Link.New(&rtnetlink.LinkMessage{
		Attributes: &rtnetlink.LinkAttributes{
			Name:    hostName,
			Address: hostVethAddr(hostName),
			MTU:     bridge.Attributes.MTU,
			Master:  &bridge.Index,
			Info: &rtnetlink.LinkInfo{
				Kind: "veth",
				Data: &rtnetlink.LinkData{Name: "veth", Data: data},
			},
		},
	}); err != nil {
		return fmt.Errorf("failed to create veth %q: %w", hostName, err)
	}

	return setLinkUp(hostConn, hostName)
}

func addAddress(conn *rtnetlink.Conn, index uint32, address netip.Prefix) error {
	family, flags := uint8(unix.AF_INET), uint32(0)

	if address.Addr().Is6() {
		// the address is ours alone, so the container needn't wait for DAD
		family, flags = unix.AF_INET6, unix.IFA_F_NODAD
	}

	if err := conn.Address.New(&rtnetlink.AddressMessage{
		Family:       family,
		PrefixLength: uint8(address.Bits()),
		Flags:        uint8(flags),
		Scope:        unix.RT_SCOPE_UNIVERSE,
		Index:        index,
		Attributes: &rtnetlink.AddressAttributes{
			Address: address.Addr().AsSlice(),
			Local:   address.Addr().AsSlice(),
			Flags:   flags,
		},
	}); err != nil {
		return fmt.Errorf("failed to add address %s: %w", address, err)
	}

	return nil
}

func addRoute(conn *rtnetlink.Conn, index uint32, route containersres.ContainerRouteSpec) error {
	msg := &rtnetlink.RouteMessage{
		Family:   unix.AF_INET,
		Table:    unix.RT_TABLE_MAIN,
		Protocol: unix.RTPROT_STATIC,
		Scope:    unix.RT_SCOPE_UNIVERSE,
		Type:     unix.RTN_UNICAST,
		Attributes: rtnetlink.RouteAttributes{
			OutIface: index,
		},
	}

	if route.Destination.IsValid() {
		msg.DstLength = uint8(route.Destination.Bits())
		msg.Attributes.Dst = route.Destination.Masked().Addr().AsSlice()

		if route.Destination.Addr().Is6() {
			msg.Family = unix.AF_INET6
		}
	} else if route.Gateway.Is6() {
		msg.Family = unix.AF_INET6
	}

	if route.Gateway.IsValid() {
		msg.Attributes.Gateway = route.Gateway.AsSlice()
	} else {
		msg.Scope = unix.RT_SCOPE_LINK
	}

	if err := conn.Route.Add(msg); err != nil {
		return fmt.Errorf("failed to add route to %s via %s: %w", route.Destination, route.Gateway, err)
	}

	return nil
}

func findLink(conn *rtnetlink.Conn, name string) (*rtnetlink.LinkMessage, error) {
	links, err := conn.Link.List()
	if err != nil {
		return nil, fmt.Errorf("failed to list links: %w", err)
	}

	for i := range links {
		if links[i].Attributes != nil && links[i].Attributes.Name == name {
			return &links[i], nil
		}
	}

	return nil, nil //nolint:nilnil
}

func setLinkUp(conn *rtnetlink.Conn, name string) error {
	link, err := findLink(conn, name)
	if err != nil {
		return err
	}

	if link == nil {
		return fmt.Errorf("link %q not found", name)
	}

	if err = conn.Link.Set(&rtnetlink.LinkMessage{
		Family: link.Family,
		Type:   link.Type,
		Index:  link.Index,
		Flags:  unix.IFF_UP,
		Change: unix.IFF_UP,
	}); err != nil {
		return fmt.Errorf("failed to bring link %q up: %w", name, err)
	}

	return nil
}

func deleteLink(conn *rtnetlink.Conn, name string) error {
	link, err := findLink(conn, name)
	if err != nil || link == nil {
		return err
	}

	if err = conn.Link.Delete(link.Index); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to delete link %q: %w", name, err)
	}

	return nil
}
