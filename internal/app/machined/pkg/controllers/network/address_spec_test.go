// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//nolint:dupl
package network_test

import (
	"fmt"
	"math/rand/v2"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/jsimonetti/rtnetlink/v2"
	"github.com/mdlayher/ndp"
	"github.com/siderolabs/gen/xslices"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"golang.org/x/net/ipv6"
	"golang.org/x/sys/unix"

	networkadapter "github.com/siderolabs/talos/internal/app/machined/pkg/adapters/network"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	netctrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/network"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

type AddressSpecSuite struct {
	ctest.DefaultSuite
}

func assertLinkAddress(asrt *assert.Assertions, linkName, address string) {
	if findLinkAddress(asrt, linkName, address) == nil {
		asrt.Failf("address not found", "address %s not found on %q", address, linkName)
	}
}

func assertNoLinkAddress(asrt *assert.Assertions, linkName, address string) {
	if findLinkAddress(asrt, linkName, address) != nil {
		asrt.Failf("address is still there", "address %s is assigned to %q", address, linkName)
	}
}

// findLinkAddress returns the address as assigned to the link, or nil if it is not assigned.
func findLinkAddress(asrt *assert.Assertions, linkName, address string) *rtnetlink.AddressMessage {
	addr := netip.MustParsePrefix(address)

	iface, err := net.InterfaceByName(linkName)
	asrt.NoError(err)

	conn, err := rtnetlink.Dial(nil)
	asrt.NoError(err)

	defer conn.Close() //nolint:errcheck

	linkAddresses, err := conn.Address.List()
	asrt.NoError(err)

	for _, linkAddress := range linkAddresses {
		if linkAddress.Index == uint32(iface.Index) && int(linkAddress.PrefixLength) == addr.Bits() && linkAddress.Attributes.Address.Equal(addr.Addr().AsSlice()) {
			return &linkAddress
		}
	}

	return nil
}

func (suite *AddressSpecSuite) TestLoopback() {
	loopback := network.NewAddressSpec(network.NamespaceName, "lo/127.0.0.1/8")
	*loopback.TypedSpec() = network.AddressSpecSpec{
		Address:     netip.MustParsePrefix("127.11.0.1/32"),
		LinkName:    "lo",
		Family:      nethelpers.FamilyInet4,
		Scope:       nethelpers.ScopeHost,
		ConfigLayer: network.ConfigDefault,
		Flags:       nethelpers.AddressFlags(nethelpers.AddressPermanent),
	}

	for _, res := range []resource.Resource{loopback} {
		suite.Create(res)
	}

	suite.Assert().EventuallyWithT(func(collect *assert.CollectT) {
		assertLinkAddress(assert.New(collect), "lo", "127.11.0.1/32")
	}, 3*time.Second, 10*time.Millisecond)

	// teardown the address
	_, err := suite.State().Teardown(suite.Ctx(), loopback.Metadata())
	suite.Require().NoError(err)

	_, err = suite.State().WatchFor(suite.Ctx(), loopback.Metadata(), state.WithFinalizerEmpty())
	suite.Require().NoError(err)

	// torn down address should be removed immediately
	suite.Assert().EventuallyWithT(func(collect *assert.CollectT) {
		assertNoLinkAddress(assert.New(collect), "lo", "127.11.0.1/32")
	}, 3*time.Second, 10*time.Millisecond)

	suite.Destroy(loopback)
}

func (suite *AddressSpecSuite) TestIPV6ULA() {
	loopback := network.NewAddressSpec(network.NamespaceName, "lo/"+constants.HostDNSAddressV6+"/128")
	*loopback.TypedSpec() = network.AddressSpecSpec{
		Address:     netip.MustParsePrefix(constants.HostDNSAddressV6 + "/128"),
		LinkName:    "lo",
		Family:      nethelpers.FamilyInet6,
		Scope:       nethelpers.ScopeGlobal,
		ConfigLayer: network.ConfigDefault,
		Flags:       nethelpers.AddressFlags(nethelpers.AddressPermanent),
	}

	for _, res := range []resource.Resource{loopback} {
		suite.Create(res)
	}

	suite.Assert().EventuallyWithT(func(collect *assert.CollectT) {
		assertLinkAddress(assert.New(collect), "lo", constants.HostDNSAddressV6+"/128")
	}, 3*time.Second, 10*time.Millisecond)

	// teardown the address
	_, err := suite.State().Teardown(suite.Ctx(), loopback.Metadata())
	suite.Require().NoError(err)

	_, err = suite.State().WatchFor(suite.Ctx(), loopback.Metadata(), state.WithFinalizerEmpty())
	suite.Require().NoError(err)

	// torn down address should be removed immediately
	suite.Assert().EventuallyWithT(func(collect *assert.CollectT) {
		assertNoLinkAddress(assert.New(collect), "lo", constants.HostDNSAddressV6+"/128")
	}, 3*time.Second, 10*time.Millisecond)

	suite.Destroy(loopback)
}

func (suite *AddressSpecSuite) TestDummy() {
	dummyInterface := uniqueDummyInterface()

	conn, err := rtnetlink.Dial(nil)
	suite.Require().NoError(err)

	defer conn.Close() //nolint:errcheck

	dummy := network.NewAddressSpec(network.NamespaceName, "dummy/10.0.0.1/8")
	*dummy.TypedSpec() = network.AddressSpecSpec{
		Address:     netip.MustParsePrefix("10.0.0.1/8"),
		LinkName:    dummyInterface,
		Family:      nethelpers.FamilyInet4,
		Scope:       nethelpers.ScopeGlobal,
		ConfigLayer: network.ConfigDefault,
		Flags:       nethelpers.AddressFlags(nethelpers.AddressPermanent),
	}

	// it's fine to create the address before the interface is actually created
	for _, res := range []resource.Resource{dummy} {
		suite.Create(res)
	}

	// create dummy interface
	suite.Require().NoError(
		conn.Link.New(
			&rtnetlink.LinkMessage{
				Type: unix.ARPHRD_ETHER,
				Attributes: &rtnetlink.LinkAttributes{
					Name: dummyInterface,
					MTU:  1400,
					Info: &rtnetlink.LinkInfo{
						Kind: "dummy",
					},
				},
			},
		),
	)

	iface, err := net.InterfaceByName(dummyInterface)
	suite.Require().NoError(err)

	defer conn.Link.Delete(uint32(iface.Index)) //nolint:errcheck

	suite.Assert().EventuallyWithT(func(collect *assert.CollectT) {
		assertLinkAddress(assert.New(collect), dummyInterface, "10.0.0.1/8")
	}, 3*time.Second, 10*time.Millisecond)

	// delete dummy interface, address should be unassigned automatically
	suite.Require().NoError(conn.Link.Delete(uint32(iface.Index)))

	// teardown the address
	_, err = suite.State().Teardown(suite.Ctx(), dummy.Metadata())
	suite.Require().NoError(err)

	_, err = suite.State().WatchFor(suite.Ctx(), dummy.Metadata(), state.WithFinalizerEmpty())
	suite.Require().NoError(err)

	suite.Destroy(dummy)
}

// TestDummySecondary verifies that the addresses sharing the subnet are not being re-created in a loop:
// the kernel marks all but the first IPv4 address in the subnet as IFA_F_SECONDARY, and Talos should not
// try to enforce the flags it doesn't manage.
func (suite *AddressSpecSuite) TestDummySecondary() {
	dummyInterface := uniqueDummyInterface()

	conn, err := rtnetlink.Dial(nil)
	suite.Require().NoError(err)

	defer conn.Close() //nolint:errcheck

	suite.Require().NoError(
		conn.Link.New(
			&rtnetlink.LinkMessage{
				Type: unix.ARPHRD_ETHER,
				Attributes: &rtnetlink.LinkAttributes{
					Name: dummyInterface,
					MTU:  1400,
					Info: &rtnetlink.LinkInfo{
						Kind: "dummy",
					},
				},
			},
		),
	)

	iface, err := net.InterfaceByName(dummyInterface)
	suite.Require().NoError(err)

	defer conn.Link.Delete(uint32(iface.Index)) //nolint:errcheck

	addresses := []string{"10.99.0.1/24", "10.99.0.2/24"}

	specs := xslices.Map(addresses, func(address string) *network.AddressSpec {
		spec := network.NewAddressSpec(network.NamespaceName, dummyInterface+"/"+address)
		*spec.TypedSpec() = network.AddressSpecSpec{
			Address:     netip.MustParsePrefix(address),
			LinkName:    dummyInterface,
			Family:      nethelpers.FamilyInet4,
			Scope:       nethelpers.ScopeGlobal,
			ConfigLayer: network.ConfigDefault,
			Flags:       nethelpers.AddressFlags(nethelpers.AddressPermanent),
		}

		suite.Create(spec)

		return spec
	})

	suite.Assert().EventuallyWithT(func(collect *assert.CollectT) {
		for _, address := range addresses {
			assertLinkAddress(assert.New(collect), dummyInterface, address)
		}
	}, 3*time.Second, 10*time.Millisecond)

	// the kernel should have marked the second address as secondary
	secondary := findLinkAddress(suite.Assert(), dummyInterface, addresses[1])
	suite.Require().NotNil(secondary)
	suite.Assert().NotZero(secondary.Attributes.Flags & uint32(nethelpers.AddressTemporary))

	// remember the creation timestamps of the addresses, they should not change as the addresses
	// should not be re-created
	created := xslices.Map(addresses, func(address string) uint32 {
		addr := findLinkAddress(suite.Assert(), dummyInterface, address)
		suite.Require().NotNil(addr)

		return addr.Attributes.CacheInfo.Created
	})

	// force the controller to reconcile the addresses a couple of times
	for range 3 {
		for _, spec := range specs {
			res, err := suite.State().Get(suite.Ctx(), spec.Metadata())
			suite.Require().NoError(err)

			suite.Update(res)
		}

		time.Sleep(100 * time.Millisecond)
	}

	for i, address := range addresses {
		addr := findLinkAddress(suite.Assert(), dummyInterface, address)
		suite.Require().NotNil(addr)
		suite.Assert().Equalf(created[i], addr.Attributes.CacheInfo.Created, "address %s was re-created", address)
	}
}

func (suite *AddressSpecSuite) TestDummyAlias() {
	dummyInterface := uniqueDummyInterface()
	dummyAlias := uniqueDummyInterface()

	suite.T().Logf("dummyInterface: %s, dummyAlias: %s", dummyInterface, dummyAlias)

	conn, err := rtnetlink.Dial(nil)
	suite.Require().NoError(err)

	defer conn.Close() //nolint:errcheck

	dummy := network.NewAddressSpec(network.NamespaceName, "dummy/10.0.0.5/8")
	*dummy.TypedSpec() = network.AddressSpecSpec{
		Address:     netip.MustParsePrefix("10.0.0.5/8"),
		LinkName:    dummyAlias, // use alias name instead of the actual interface name
		Family:      nethelpers.FamilyInet4,
		Scope:       nethelpers.ScopeGlobal,
		ConfigLayer: network.ConfigDefault,
		Flags:       nethelpers.AddressFlags(nethelpers.AddressPermanent),
	}

	// it's fine to create the address before the interface is actually created
	for _, res := range []resource.Resource{dummy} {
		suite.Create(res)
	}

	// create dummy interface
	suite.Require().NoError(
		conn.Link.New(
			&rtnetlink.LinkMessage{
				Type: unix.ARPHRD_ETHER,
				Attributes: &rtnetlink.LinkAttributes{
					Name: dummyInterface,
					MTU:  1400,
					Info: &rtnetlink.LinkInfo{
						Kind: "dummy",
					},
				},
			},
		),
	)

	iface, err := net.InterfaceByName(dummyInterface)
	suite.Require().NoError(err)

	// set alias name
	suite.Require().NoError(
		conn.Link.Set(
			&rtnetlink.LinkMessage{
				Index: uint32(iface.Index),
				Attributes: &rtnetlink.LinkAttributes{
					Alias: &dummyAlias,
				},
			},
		),
	)

	defer conn.Link.Delete(uint32(iface.Index)) //nolint:errcheck

	suite.Assert().EventuallyWithT(func(collect *assert.CollectT) {
		assertLinkAddress(assert.New(collect), dummyInterface, "10.0.0.5/8")
	}, 3*time.Second, 10*time.Millisecond)
}

// TestAnnounceIPv6 verifies that an IPv6 address with AnnounceWithARP set is announced with an unsolicited
// Neighbor Advertisement, as it happens for the IPv6 VIP on failover.
func (suite *AddressSpecSuite) TestAnnounceIPv6() {
	vethName := uniqueDummyInterface()
	peerName := uniqueDummyInterface()

	conn, err := rtnetlink.Dial(nil)
	suite.Require().NoError(err)

	defer conn.Close() //nolint:errcheck

	data, err := networkadapter.VethSpec(&network.VethSpec{PeerName: peerName}).Encode()
	suite.Require().NoError(err)
	suite.Require().NoError(conn.Link.New(&rtnetlink.LinkMessage{
		Type: unix.ARPHRD_ETHER,
		Attributes: &rtnetlink.LinkAttributes{
			Name: vethName,
			Info: &rtnetlink.LinkInfo{
				Kind: network.LinkKindVeth,
				Data: &rtnetlink.LinkData{Name: network.LinkKindVeth, Data: data},
			},
		},
	}))

	vethIface, err := net.InterfaceByName(vethName)
	suite.Require().NoError(err)

	defer conn.Link.Delete(uint32(vethIface.Index)) //nolint:errcheck

	peerIface, err := net.InterfaceByName(peerName)
	suite.Require().NoError(err)

	for _, iface := range []*net.Interface{vethIface, peerIface} {
		suite.Require().NoError(conn.Link.Set(&rtnetlink.LinkMessage{
			Index:  uint32(iface.Index),
			Flags:  unix.IFF_UP,
			Change: unix.IFF_UP,
		}))
	}

	// listen for the advertisement on the other end of the veth pair
	listener, _, err := ndp.Listen(peerIface, ndp.Unspecified)
	suite.Require().NoError(err)

	defer listener.Close() //nolint:errcheck

	suite.Require().NoError(listener.SetControlMessage(ipv6.FlagInterface, true))
	suite.Require().NoError(listener.SetReadDeadline(time.Now().Add(5 * time.Second)))

	// unit tests from concurrent CI jobs might share the network namespace, so use a unique address
	vip := netip.MustParseAddr(fmt.Sprintf("fd00:%x:%x::1", rand.Uint32N(0x10000), rand.Uint32N(0x10000)))

	address := network.NewAddressSpec(network.NamespaceName, vethName+"/"+vip.String()+"/128")
	*address.TypedSpec() = network.AddressSpecSpec{
		Address:         netip.PrefixFrom(vip, vip.BitLen()),
		LinkName:        vethName,
		Family:          nethelpers.FamilyInet6,
		Scope:           nethelpers.ScopeGlobal,
		ConfigLayer:     network.ConfigOperator,
		Flags:           nethelpers.AddressFlags(nethelpers.AddressPermanent | nethelpers.AddressNoDAD | nethelpers.AddressDeprecated),
		AnnounceWithARP: true,
	}

	suite.Create(address)

	for {
		msg, cm, from, err := listener.ReadFrom()
		suite.Require().NoError(err, "no neighbor advertisement received")

		na, ok := msg.(*ndp.NeighborAdvertisement)
		if !ok || na.TargetAddress != vip || cm == nil || cm.IfIndex != peerIface.Index {
			continue
		}

		suite.Assert().Equal(vip, from.WithZone(""))
		suite.Assert().True(na.Override)
		suite.Assert().False(na.Solicited)
		suite.Assert().False(na.Router)

		suite.Require().Len(na.Options, 1)

		lla, ok := na.Options[0].(*ndp.LinkLayerAddress)
		suite.Require().True(ok)
		suite.Assert().Equal(ndp.Target, lla.Direction)
		suite.Assert().Equal(vethIface.HardwareAddr, lla.Addr)

		break
	}

	suite.Assert().EventuallyWithT(func(collect *assert.CollectT) {
		asrt := assert.New(collect)

		existing := findLinkAddress(asrt, vethName, netip.PrefixFrom(vip, vip.BitLen()).String())
		if asrt.NotNil(existing) {
			asrt.NotZero(existing.Attributes.Flags&unix.IFA_F_NODAD, "expected nodad flag")
			asrt.NotZero(existing.Attributes.Flags&unix.IFA_F_DEPRECATED, "expected deprecated flag")
		}
	}, 3*time.Second, 10*time.Millisecond)

	_, err = suite.State().Teardown(suite.Ctx(), address.Metadata())
	suite.Require().NoError(err)

	_, err = suite.State().WatchFor(suite.Ctx(), address.Metadata(), state.WithFinalizerEmpty())
	suite.Require().NoError(err)

	suite.Destroy(address)
}

// TestDeprecated verifies that the deprecated address is not picked as the source address for the outgoing connections.
func (suite *AddressSpecSuite) TestDeprecated() {
	dummyInterface := uniqueDummyInterface()

	conn, err := rtnetlink.Dial(nil)
	suite.Require().NoError(err)

	defer conn.Close() //nolint:errcheck

	suite.Require().NoError(
		conn.Link.New(
			&rtnetlink.LinkMessage{
				Type: unix.ARPHRD_ETHER,
				Attributes: &rtnetlink.LinkAttributes{
					Name: dummyInterface,
					MTU:  1400,
					Info: &rtnetlink.LinkInfo{
						Kind: "dummy",
					},
				},
			},
		),
	)

	iface, err := net.InterfaceByName(dummyInterface)
	suite.Require().NoError(err)

	defer conn.Link.Delete(uint32(iface.Index)) //nolint:errcheck

	suite.Require().NoError(conn.Link.Set(&rtnetlink.LinkMessage{
		Index:  uint32(iface.Index),
		Flags:  unix.IFF_UP,
		Change: unix.IFF_UP,
	}))

	// unit tests from concurrent CI jobs might share the network namespace, so use a unique prefix
	prefix := fmt.Sprintf("fd00:%x:%x::", rand.Uint32N(0x10000), rand.Uint32N(0x10000))

	primary := netip.MustParsePrefix(prefix + "1/64")
	vip := netip.MustParsePrefix(prefix + "98/128")

	// the VIP shares a longer prefix with the destination, so it wins the source address selection (RFC 6724, rule 8),
	// unless it is deprecated (rule 3)
	destination := netip.MustParseAddr(prefix + "99")

	primarySpec := network.NewAddressSpec(network.NamespaceName, network.AddressID(dummyInterface, primary))
	*primarySpec.TypedSpec() = network.AddressSpecSpec{
		Address:     primary,
		LinkName:    dummyInterface,
		Family:      nethelpers.FamilyInet6,
		Scope:       nethelpers.ScopeGlobal,
		ConfigLayer: network.ConfigDefault,
		Flags:       nethelpers.AddressFlags(nethelpers.AddressPermanent | nethelpers.AddressNoDAD),
	}

	vipSpec := network.NewAddressSpec(network.NamespaceName, network.AddressID(dummyInterface, vip))
	*vipSpec.TypedSpec() = network.AddressSpecSpec{
		Address:     vip,
		LinkName:    dummyInterface,
		Family:      nethelpers.FamilyInet6,
		Scope:       nethelpers.ScopeGlobal,
		ConfigLayer: network.ConfigOperator,
		Flags:       nethelpers.AddressFlags(nethelpers.AddressPermanent | nethelpers.AddressNoDAD),
	}

	suite.Create(primarySpec)
	suite.Create(vipSpec)

	sourceAddress := func(asrt *assert.Assertions) netip.Addr {
		// connecting UDP socket doesn't send anything, but it picks the source address
		udpConn, err := net.DialUDP("udp6", nil, net.UDPAddrFromAddrPort(netip.AddrPortFrom(destination, 9)))
		if !asrt.NoError(err) {
			return netip.Addr{}
		}

		defer udpConn.Close() //nolint:errcheck

		return udpConn.LocalAddr().(*net.UDPAddr).AddrPort().Addr() //nolint:forcetypeassert
	}

	suite.Assert().EventuallyWithT(func(collect *assert.CollectT) {
		asrt := assert.New(collect)

		assertLinkAddress(asrt, dummyInterface, primary.String())
		assertLinkAddress(asrt, dummyInterface, vip.String())

		asrt.Equal(vip.Addr(), sourceAddress(asrt))
	}, 3*time.Second, 10*time.Millisecond)

	// mark the VIP as deprecated
	ctest.UpdateWithConflicts(suite, vipSpec, func(r *network.AddressSpec) error {
		r.TypedSpec().Flags |= nethelpers.AddressFlags(nethelpers.AddressDeprecated)

		return nil
	})

	suite.Assert().EventuallyWithT(func(collect *assert.CollectT) {
		asrt := assert.New(collect)

		existing := findLinkAddress(asrt, dummyInterface, vip.String())
		if !asrt.NotNil(existing) {
			return
		}

		asrt.NotZero(existing.Attributes.Flags&unix.IFA_F_DEPRECATED, "expected deprecated flag")
		asrt.NotZero(existing.Attributes.Flags&unix.IFA_F_PERMANENT, "expected permanent flag")
		asrt.Zero(existing.Attributes.CacheInfo.Preferred)
		asrt.EqualValues(uint32(0xffffffff), existing.Attributes.CacheInfo.Valid)

		asrt.Equal(primary.Addr(), sourceAddress(asrt))
	}, 3*time.Second, 10*time.Millisecond)

	// the deprecated address should not be re-created on reconcile
	existing := findLinkAddress(suite.Assert(), dummyInterface, vip.String())
	suite.Require().NotNil(existing)

	created := existing.Attributes.CacheInfo.Created

	for range 3 {
		res, err := suite.State().Get(suite.Ctx(), vipSpec.Metadata())
		suite.Require().NoError(err)

		suite.Update(res)

		time.Sleep(100 * time.Millisecond)
	}

	existing = findLinkAddress(suite.Assert(), dummyInterface, vip.String())
	suite.Require().NotNil(existing)
	suite.Assert().Equal(created, existing.Attributes.CacheInfo.Created, "address was re-created")
}

func (suite *AddressSpecSuite) TestIPv6LinkLocalScope() {
	dummyInterface := uniqueDummyInterface()

	conn, err := rtnetlink.Dial(nil)
	suite.Require().NoError(err)

	defer conn.Close() //nolint:errcheck

	suite.Require().NoError(
		conn.Link.New(
			&rtnetlink.LinkMessage{
				Type: unix.ARPHRD_ETHER,
				Attributes: &rtnetlink.LinkAttributes{
					Name: dummyInterface,
					MTU:  1400,
					Info: &rtnetlink.LinkInfo{
						Kind: "dummy",
					},
				},
			},
		),
	)

	iface, err := net.InterfaceByName(dummyInterface)
	suite.Require().NoError(err)

	defer conn.Link.Delete(uint32(iface.Index)) //nolint:errcheck

	suite.Require().NoError(conn.Link.Set(&rtnetlink.LinkMessage{
		Index:  uint32(iface.Index),
		Flags:  unix.IFF_UP,
		Change: unix.IFF_UP,
	}))

	linkLocal := netip.MustParsePrefix("fe80::b1/64")

	// the spec asks for the global scope, but the kernel assigns the link scope to the link-local address
	spec := network.NewAddressSpec(network.NamespaceName, network.AddressID(dummyInterface, linkLocal))
	*spec.TypedSpec() = network.AddressSpecSpec{
		Address:     linkLocal,
		LinkName:    dummyInterface,
		Family:      nethelpers.FamilyInet6,
		Scope:       nethelpers.ScopeGlobal,
		ConfigLayer: network.ConfigMachineConfiguration,
		Flags:       nethelpers.AddressFlags(nethelpers.AddressPermanent | nethelpers.AddressNoDAD),
	}

	suite.Create(spec)

	suite.Assert().EventuallyWithT(func(collect *assert.CollectT) {
		asrt := assert.New(collect)

		existing := findLinkAddress(asrt, dummyInterface, linkLocal.String())
		if !asrt.NotNil(existing) {
			return
		}

		asrt.Equal(uint8(nethelpers.ScopeLink), existing.Scope)
	}, 3*time.Second, 10*time.Millisecond)

	// the address should not be re-created on reconcile because of the scope mismatch
	existing := findLinkAddress(suite.Assert(), dummyInterface, linkLocal.String())
	suite.Require().NotNil(existing)

	created := existing.Attributes.CacheInfo.Created

	for range 3 {
		res, err := suite.State().Get(suite.Ctx(), spec.Metadata())
		suite.Require().NoError(err)

		suite.Update(res)

		time.Sleep(100 * time.Millisecond)
	}

	existing = findLinkAddress(suite.Assert(), dummyInterface, linkLocal.String())
	suite.Require().NotNil(existing)
	suite.Assert().Equal(created, existing.Attributes.CacheInfo.Created, "address was re-created")
}

func TestAddressSpecSuite(t *testing.T) {
	t.Parallel()

	if os.Geteuid() != 0 {
		t.Skip("requires root")
	}

	suite.Run(t, &AddressSpecSuite{
		Timeout: 10 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			suite.Require().NoError(suite.Runtime().RegisterController(&netctrl.AddressSpecController{}))
		},
	})
}
