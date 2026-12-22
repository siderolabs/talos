// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_api

package api

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"time"

	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/go-retry/retry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/integration/base"
	"github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/config/machine"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
	"github.com/siderolabs/talos/pkg/machinery/config/types/network"
	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
	networkres "github.com/siderolabs/talos/pkg/machinery/resources/network"
	"github.com/siderolabs/talos/pkg/provision/providers/vm"
)

// BGPSuite verifies native BGP against the embedded fabric peer started by `talosctl cluster create --with-bgp`.
type BGPSuite struct {
	base.K8sSuite

	ctx       context.Context //nolint:containedctx
	ctxCancel context.CancelFunc
}

// SuiteName ...
func (suite *BGPSuite) SuiteName() string {
	return "api.BGPSuite"
}

// SetupTest ...
func (suite *BGPSuite) SetupTest() {
	suite.ctx, suite.ctxCancel = context.WithTimeout(context.Background(), 5*time.Minute)
}

// TearDownTest ...
func (suite *BGPSuite) TearDownTest() {
	if suite.ctxCancel != nil {
		suite.ctxCancel()
	}
}

// TestNumberedBGP configures a node to peer with the embedded fabric peer, and verifies the session
// comes up, the node loopback is originated, and the fabric-advertised route is installed.
func (suite *BGPSuite) TestNumberedBGP() {
	if !suite.BGPEnabled {
		suite.T().Skip("skipping BGP test; enable with -talos.bgp (requires a cluster created with --with-bgp)")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() == base.ProvisionerDocker {
		suite.T().Skip("skipping BGP test since provisioner is not qemu")
	}

	// the --with-bgp fabric peer runs on the bridge gateway and advertises this route (see initBGP).
	const (
		nodeASN     = 65001
		fabricASN   = 65000
		nodeLoopbk  = "10.99.0.10/32"
		fabricRoute = "10.200.0.0/24"
	)

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)
	nodeCtx := client.WithNode(suite.ctx, node)

	// the fabric peer is on the bridge gateway, derived from the node's subnet (not hard-coded, so the
	// test works for any --cidr).
	fabric := suite.bridgeGateway(nodeCtx)

	suite.T().Logf("testing native BGP on node %q against fabric peer %s", node, fabric)

	// carry the advertised loopback /32 on the always-present lo (the controller advertises it and filters
	// the 127/8 + ::1 loopback addresses) — no dummy interface needed.
	lo := network.NewLinkConfigV1Alpha1("lo")
	lo.LinkUp = new(true)
	lo.LinkAddresses = []network.AddressConfig{
		{AddressAddress: netip.MustParsePrefix(nodeLoopbk)},
	}

	bgp := network.NewBGPInstanceConfigV1Alpha1("fabric")
	bgp.BGPLocalASN = nodeASN
	bgp.BGPAdvertise = []string{"lo"}
	bgp.BGPNeighborConfigs = []network.BGPNeighborConfig{
		{
			NeighborAddressConfig: meta.Addr{Addr: fabric},
			NeighborPeerASN:       fabricASN,
			// the fabric peer advertises graceful restart for both unicast families
			NeighborGracefulRestartConfig: &network.BGPGracefulRestartConfig{
				GracefulRestartEnabled: true,
			},
		},
	}

	suite.PatchMachineConfig(nodeCtx, lo, bgp)

	// session should reach Established with the fabric peer, with graceful restart negotiated.
	rtestutils.AssertResource(
		nodeCtx, suite.T(), suite.Client.State(), "fabric/"+fabric.String(),
		func(peer *networkres.BGPPeerStatus, asrt *assert.Assertions) {
			asrt.Equal("fabric", peer.TypedSpec().Instance)
			asrt.Equal(nethelpers.BGPSessionStateEstablished, peer.TypedSpec().State)
			asrt.Equal(uint32(fabricASN), peer.TypedSpec().PeerASN)
			asrt.True(peer.TypedSpec().GracefulRestart)
			asrt.False(peer.TypedSpec().PeerRestarting)
		},
	)

	// the route advertised by the fabric peer should be installed via the peering address.
	learnedRouteID := networkres.RouteStatusID(
		nethelpers.TableMain,
		nethelpers.FamilyInet4,
		netip.MustParsePrefix(fabricRoute),
		fabric,
		networkres.BGPRouteMetric,
		"",
	)

	rtestutils.AssertResource(
		nodeCtx, suite.T(), suite.Client.State(), learnedRouteID,
		func(route *networkres.RouteStatus, asrt *assert.Assertions) {
			asrt.Equal(fabric, route.TypedSpec().Gateway)
			asrt.Equal(nethelpers.ProtocolBGP, route.TypedSpec().Protocol)
		},
	)

	for _, ttl := range []uint32{2, 255, 0} {
		bgp.BGPNeighborConfigs[0].NeighborEBGPMultiHop = ttl
		suite.PatchMachineConfig(nodeCtx, bgp)

		rtestutils.AssertResource(
			nodeCtx, suite.T(), suite.Client.State(), "fabric",
			func(config *networkres.BGPInstanceConfig, asrt *assert.Assertions) {
				if asrt.Len(config.TypedSpec().Neighbors, 1) {
					asrt.Equal(ttl, config.TypedSpec().Neighbors[0].EBGPMultiHop)
				}
			},
		)

		rtestutils.AssertResource(
			nodeCtx, suite.T(), suite.Client.State(), "fabric/"+fabric.String(),
			func(peer *networkres.BGPPeerStatus, asrt *assert.Assertions) {
				asrt.Equal(nethelpers.BGPSessionStateEstablished, peer.TypedSpec().State)
			},
		)

		rtestutils.AssertResource(
			nodeCtx, suite.T(), suite.Client.State(), learnedRouteID,
			func(route *networkres.RouteStatus, asrt *assert.Assertions) {
				asrt.Equal(fabric, route.TypedSpec().Gateway)
				asrt.Equal(nethelpers.ProtocolBGP, route.TypedSpec().Protocol)
			},
		)
	}

	// cleanup: removing the config should tear down the session and the learned route.
	suite.RemoveMachineConfigDocuments(nodeCtx, network.BGPInstanceKind)
	suite.RemoveMachineConfigDocumentsByName(nodeCtx, network.LinkKind, "lo")

	rtestutils.AssertNoResource[*networkres.BGPPeerStatus](nodeCtx, suite.T(), suite.Client.State(), "fabric/"+fabric.String())
	rtestutils.AssertNoResource[*networkres.RouteStatus](nodeCtx, suite.T(), suite.Client.State(), learnedRouteID)
}

// TestNumberedAnycastVIP verifies that a control plane node carries and advertises the anycast VIP,
// that the kube-apiserver answers on it, that the VIP is withdrawn while the kube-apiserver fails its
// readiness probe and restored once it recovers, and that the VIP goes away when the config is removed.
//
// A worker can't learn the VIP over BGP (all nodes share an ASN, so the route is rejected as an AS_PATH loop),
// and the fabric peer doesn't install routes on the host, so the worker reaches the VIP via a static route
// through the control plane node.
func (suite *BGPSuite) TestNumberedAnycastVIP() {
	if !suite.BGPEnabled {
		suite.T().Skip("skipping BGP test; enable with -talos.bgp (requires a cluster created with --with-bgp)")
	}

	if suite.BGPCLOSEnabled {
		suite.T().Skip("skipping numbered anycast VIP test on a full-CLOS cluster")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() == base.ProvisionerDocker {
		suite.T().Skip("skipping BGP test since provisioner is not qemu")
	}

	const (
		nodeASN   = 65001
		fabricASN = 65000
	)

	// outside of the node subnet: otherwise the worker would reach it over L2 (ARP), bypassing the route
	vip := netip.MustParseAddr("10.250.0.1")
	vipPrefix := netip.PrefixFrom(vip, vip.BitLen())
	vipAddressID := networkres.AddressID("lo", vipPrefix)

	controlPlane := suite.RandomDiscoveredNodeInternalIP(machine.TypeControlPlane)
	controlPlaneCtx := client.WithNode(suite.ctx, controlPlane)
	controlPlaneAddr := netip.MustParseAddr(controlPlane)

	controlPlaneCfg, err := suite.ReadConfigFromNode(controlPlaneCtx)
	suite.Require().NoError(err)

	// the anycast VIP follows the kube-apiserver readiness, which is only checked with the probes enabled
	if !controlPlaneCfg.K8sAPIServerConfig().StartupProbesEnabled() {
		suite.T().Skip("skipping anycast VIP test since kube-apiserver probes are disabled")
	}

	apiPort := controlPlaneCfg.K8sAPIServerConfig().APIPort()

	worker := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	fabric := suite.bridgeGateway(controlPlaneCtx)
	peerID := "fabric/" + fabric.String()

	suite.T().Logf("testing anycast VIP %s on control plane %q, probing from worker %q", vip, controlPlane, worker)

	// the router ID must be set explicitly: with only lo advertised, it would be derived from the VIP itself
	bgp := network.NewBGPInstanceConfigV1Alpha1("fabric")
	bgp.BGPLocalASN = nodeASN
	bgp.BGPRouterID = meta.Addr{Addr: controlPlaneAddr}
	bgp.BGPAdvertise = []string{"lo"}
	bgp.BGPNeighborConfigs = []network.BGPNeighborConfig{
		{
			NeighborAddressConfig: meta.Addr{Addr: fabric},
			NeighborPeerASN:       fabricASN,
		},
	}

	anycastVIP := network.NewAnycastVIPConfigV1Alpha1(vip.String())
	anycastVIP.LinkName = "lo"

	suite.T().Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()

		suite.RemoveMachineConfigDocuments(client.WithNode(cleanupCtx, controlPlane), network.BGPInstanceKind, network.AnycastVIPKind)
	})

	suite.PatchMachineConfig(controlPlaneCtx, bgp, anycastVIP)

	// the kube-apiserver is ready, so the VIP is assigned to lo and advertised to the fabric
	rtestutils.AssertResource(
		controlPlaneCtx, suite.T(), suite.Client.State(), vipAddressID,
		func(address *networkres.AddressStatus, asrt *assert.Assertions) {
			asrt.Equal(vipPrefix, address.TypedSpec().Address)
		},
	)

	rtestutils.AssertResource(
		controlPlaneCtx, suite.T(), suite.Client.State(), peerID,
		func(peer *networkres.BGPPeerStatus, asrt *assert.Assertions) {
			asrt.Equal(nethelpers.BGPSessionStateEstablished, peer.TypedSpec().State)
			asrt.EqualValues(1, peer.TypedSpec().Advertised)
		},
	)

	workerNode, err := suite.GetK8sNodeByInternalIP(suite.ctx, worker)
	suite.Require().NoError(err)

	probePod, err := suite.NewPrivilegedPod("anycast-vip-probe")
	suite.Require().NoError(err)

	probePod = probePod.WithNodeName(workerNode.Name).WithQuiet(true)

	suite.Require().NoError(probePod.Create(suite.ctx, time.Minute))

	suite.T().Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()

		probePod.Delete(cleanupCtx) //nolint:errcheck
	})

	workerLinkCfg := network.NewLinkConfigV1Alpha1(managementLinkAlias)
	workerLinkCfg.LinkRoutes = []network.RouteConfig{
		{
			RouteDestination: meta.Prefix{Prefix: vipPrefix},
			RouteGateway:     meta.Addr{Addr: controlPlaneAddr},
		},
	}

	suite.T().Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()

		// only drop the route the test added
		suite.PatchMachineConfig(client.WithNode(cleanupCtx, worker), map[string]any{
			"apiVersion": "v1alpha1",
			"kind":       network.LinkKind,
			"name":       managementLinkAlias,
			"routes": []any{
				map[string]any{
					"destination": vipPrefix.String(),
					"$patch":      "delete",
				},
			},
		})
	})

	suite.PatchMachineConfig(client.WithNode(suite.ctx, worker), workerLinkCfg)

	assertVIPReachable := func(expectReachable bool) {
		suite.Require().NoError(retry.Constant(time.Minute, retry.WithUnits(time.Second)).RetryWithContext(
			suite.ctx,
			func(ctx context.Context) error {
				// /readyz is served to anonymous clients, and the VIP isn't in the certificate SANs
				_, _, err := probePod.Exec(ctx, fmt.Sprintf(
					"wget -q -T 2 -O- --no-check-certificate https://%s:%d/readyz", vip, apiPort,
				))

				switch {
				case expectReachable && err != nil:
					return retry.ExpectedErrorf("anycast VIP is not reachable yet: %s", err)
				case !expectReachable && err == nil:
					return retry.ExpectedErrorf("anycast VIP is still reachable")
				}

				return nil
			},
		))
	}

	assertAdvertised := func(count uint32) {
		rtestutils.AssertResource(
			controlPlaneCtx, suite.T(), suite.Client.State(), peerID,
			func(peer *networkres.BGPPeerStatus, asrt *assert.Assertions) {
				asrt.Equal(count, peer.TypedSpec().Advertised)
			},
		)
	}

	assertVIPReachable(true)

	// the kube-apiserver fails its readiness probe, so the VIP is withdrawn,
	// while the kube-apiserver keeps serving everyone else (the worker probe still goes through it)
	unblockProbes := suite.blockAPIServerProbes(controlPlaneCtx, controlPlane, apiPort)

	rtestutils.AssertNoResource[*networkres.AddressStatus](controlPlaneCtx, suite.T(), suite.Client.State(), vipAddressID)
	assertAdvertised(0)
	assertVIPReachable(false)

	// the liveness probe fails as well, so lift the block before the kubelet restarts the kube-apiserver
	unblockProbes()

	rtestutils.AssertResource(
		controlPlaneCtx, suite.T(), suite.Client.State(), vipAddressID,
		func(address *networkres.AddressStatus, asrt *assert.Assertions) {
			asrt.Equal(vipPrefix, address.TypedSpec().Address)
		},
	)
	assertAdvertised(1)
	assertVIPReachable(true)

	// removing the config withdraws the VIP: it leaves lo, and the worker's route leads nowhere
	suite.RemoveMachineConfigDocuments(controlPlaneCtx, network.AnycastVIPKind)

	rtestutils.AssertNoResource[*networkres.AddressStatus](controlPlaneCtx, suite.T(), suite.Client.State(), vipAddressID)
	assertAdvertised(0)
	assertVIPReachable(false)
}

// TestVRFBGP verifies that the embedded fabric peer can initiate a session into a passive BGP
// neighbor whose listener is bound to a Linux VRF, while a default-domain listener uses the same port.
func (suite *BGPSuite) TestVRFBGP() {
	if !suite.BGPEnabled {
		suite.T().Skip("skipping BGP test; enable with -talos.bgp (requires a cluster created with --with-bgp)")
	}

	if suite.BGPCLOSEnabled {
		suite.T().Skip("skipping numbered VRF BGP test on a full-CLOS cluster")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() == base.ProvisionerDocker {
		suite.T().Skip("skipping BGP test since provisioner is not qemu")
	}

	const (
		nodeASN        = 65001
		fabricASN      = 65000
		nodeLoopback   = "10.99.0.11/32"
		fabricRoute    = "10.200.0.0/24"
		vrfName        = "vrf-bgp"
		defaultBGPName = "fabric"
		vrfBGPName     = "vrf-fabric"
	)

	const vrfTable = nethelpers.RoutingTable(100)

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)
	nodeCtx := client.WithNode(suite.ctx, node)

	managementLink, managementPrefix := suite.managementNetwork(nodeCtx)
	fabric := managementPrefix.Masked().Addr().Next()
	vrfAddress := vm.VRFPeerAddress()

	vrfLink := suite.vrfBGPLink(nodeCtx)

	suite.T().Logf(
		"testing inbound VRF BGP listener on node %q: management %s, VRF link %s, fabric %s -> %s",
		node,
		managementLink,
		vrfLink,
		fabric,
		vrfAddress,
	)

	lo := network.NewLinkConfigV1Alpha1("lo")
	lo.LinkUp = new(true)
	lo.LinkAddresses = []network.AddressConfig{{AddressAddress: netip.MustParsePrefix(nodeLoopback)}}

	vrfLinkConfig := network.NewLinkConfigV1Alpha1(vrfLink)
	vrfLinkConfig.LinkUp = new(true)
	vrfLinkConfig.LinkAddresses = []network.AddressConfig{{AddressAddress: vm.VRFPeerPrefix()}}
	vrfLinkConfig.LinkRoutes = []network.RouteConfig{{
		RouteDestination: meta.Prefix{Prefix: netip.PrefixFrom(fabric, fabric.BitLen())},
		RouteTable:       vrfTable,
	}}

	loopbackAddressID := "lo/" + nodeLoopback
	vrfAddressID := vrfLink + "/" + vm.VRFPeerPrefix().String()
	vrfFabricRouteID := networkres.RouteStatusID(
		vrfTable,
		nethelpers.FamilyInet4,
		netip.PrefixFrom(fabric, fabric.BitLen()),
		netip.Addr{},
		networkres.DefaultRouteMetric,
		vrfLink,
	)

	vrf := network.NewVRFConfigV1Alpha1(vrfName)
	vrf.VRFLinks = []string{vrfLink}
	vrf.VRFTable = vrfTable
	vrf.LinkUp = new(true)

	defaultBGP := network.NewBGPInstanceConfigV1Alpha1(defaultBGPName)
	defaultBGP.BGPLocalASN = nodeASN
	defaultBGP.BGPAdvertise = []string{"lo"}
	defaultBGP.BGPNeighborConfigs = []network.BGPNeighborConfig{{
		NeighborAddressConfig: meta.Addr{Addr: fabric},
		NeighborPeerASN:       fabricASN,
	}}

	vrfBGP := network.NewBGPInstanceConfigV1Alpha1(vrfBGPName)
	vrfBGP.BGPVRF = vrfName
	vrfBGP.BGPLocalASN = nodeASN
	vrfBGP.BGPRouterID = meta.Addr{Addr: vrfAddress}
	vrfBGP.BGPNeighborConfigs = []network.BGPNeighborConfig{{
		NeighborAddressConfig: meta.Addr{Addr: fabric},
		NeighborPeerASN:       fabricASN,
		NeighborPassive:       true,
	}}

	suite.PatchMachineConfig(nodeCtx, lo, vrfLinkConfig, vrf, defaultBGP, vrfBGP)
	suite.waitForBGPPeer(nodeCtx, defaultBGPName+"/"+fabric.String(), defaultBGPName, fabricASN)

	vrfPeerID := vrfBGPName + "/" + fabric.String()
	suite.waitForBGPPeer(nodeCtx, vrfPeerID, vrfBGPName, fabricASN)

	learnedRouteID := networkres.RouteStatusID(
		vrfTable,
		nethelpers.FamilyInet4,
		netip.MustParsePrefix(fabricRoute),
		fabric,
		networkres.BGPRouteMetric,
		"",
	)

	suite.waitForBGPRoute(nodeCtx, learnedRouteID, vrfTable, fabric)
	suite.waitForManagementNetwork(nodeCtx, managementLink, managementPrefix)

	finalManagementLink, finalManagementPrefix := suite.managementNetwork(nodeCtx)
	suite.Require().Equal(managementLink, finalManagementLink)
	suite.Require().Equal(managementPrefix, finalManagementPrefix)

	suite.RemoveMachineConfigDocumentsByName(nodeCtx, network.BGPInstanceKind, defaultBGPName, vrfBGPName)

	rtestutils.AssertNoResource[*networkres.BGPPeerStatus](nodeCtx, suite.T(), suite.Client.State(), defaultBGPName+"/"+fabric.String())
	rtestutils.AssertNoResource[*networkres.BGPPeerStatus](nodeCtx, suite.T(), suite.Client.State(), vrfPeerID)
	rtestutils.AssertNoResource[*networkres.RouteStatus](nodeCtx, suite.T(), suite.Client.State(), learnedRouteID)

	suite.RemoveMachineConfigDocumentsByName(nodeCtx, network.VRFKind, vrfName)
	suite.RemoveMachineConfigDocumentsByName(nodeCtx, network.LinkKind, "lo", vrfLink)

	rtestutils.AssertNoResource[*networkres.AddressStatus](nodeCtx, suite.T(), suite.Client.State(), loopbackAddressID)
	rtestutils.AssertNoResource[*networkres.AddressStatus](nodeCtx, suite.T(), suite.Client.State(), vrfAddressID)
	rtestutils.AssertNoResource[*networkres.RouteStatus](nodeCtx, suite.T(), suite.Client.State(), vrfFabricRouteID)
	rtestutils.AssertNoResource[*networkres.LinkStatus](nodeCtx, suite.T(), suite.Client.State(), vrfName)

	finalManagementLink, finalManagementPrefix = suite.managementNetwork(nodeCtx)
	suite.Require().Equal(managementLink, finalManagementLink)
	suite.Require().Equal(managementPrefix, finalManagementPrefix)
}

// TestVRFBGPRecreate verifies that a VRF deleted and recreated under the same name gets its
// VRF-bound BGP session back.
//
// gobgp binds its listening socket to the VRF device by name, and the kernel resolves that name to
// an ifindex once, at bind time. A VRF recreated under the same name gets a fresh ifindex, so a
// server carried across the rebuild keeps listening on a device that no longer exists and the
// session never recovers. The controller deliberately preserves a running instance while its VRF is
// missing, so this is exactly the sequence that strands a stale listener.
func (suite *BGPSuite) TestVRFBGPRecreate() {
	if !suite.BGPEnabled {
		suite.T().Skip("skipping BGP test; enable with -talos.bgp (requires a cluster created with --with-bgp)")
	}

	if suite.BGPCLOSEnabled {
		suite.T().Skip("skipping numbered VRF BGP test on a full-CLOS cluster")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() == base.ProvisionerDocker {
		suite.T().Skip("skipping BGP test since provisioner is not qemu")
	}

	const (
		nodeASN     = 65001
		fabricASN   = 65000
		fabricRoute = "10.200.0.0/24"
		vrfName     = "vrf-bgp"
		vrfBGPName  = "vrf-fabric"
	)

	const vrfTable = nethelpers.RoutingTable(100)

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)
	nodeCtx := client.WithNode(suite.ctx, node)

	managementLink, managementPrefix := suite.managementNetwork(nodeCtx)
	fabric := managementPrefix.Masked().Addr().Next()
	vrfAddress := vm.VRFPeerAddress()
	vrfLink := suite.vrfBGPLink(nodeCtx)

	suite.T().Logf(
		"testing VRF recreation on node %q: management %s, VRF link %s, fabric %s -> %s",
		node,
		managementLink,
		vrfLink,
		fabric,
		vrfAddress,
	)

	vrfLinkConfig := network.NewLinkConfigV1Alpha1(vrfLink)
	vrfLinkConfig.LinkUp = new(true)
	vrfLinkConfig.LinkAddresses = []network.AddressConfig{{AddressAddress: vm.VRFPeerPrefix()}}
	vrfLinkConfig.LinkRoutes = []network.RouteConfig{{
		RouteDestination: meta.Prefix{Prefix: netip.PrefixFrom(fabric, fabric.BitLen())},
		RouteTable:       vrfTable,
	}}

	vrf := network.NewVRFConfigV1Alpha1(vrfName)
	vrf.VRFLinks = []string{vrfLink}
	vrf.VRFTable = vrfTable
	vrf.LinkUp = new(true)

	vrfBGP := network.NewBGPInstanceConfigV1Alpha1(vrfBGPName)
	vrfBGP.BGPVRF = vrfName
	vrfBGP.BGPLocalASN = nodeASN
	vrfBGP.BGPRouterID = meta.Addr{Addr: vrfAddress}
	vrfBGP.BGPNeighborConfigs = []network.BGPNeighborConfig{{
		NeighborAddressConfig: meta.Addr{Addr: fabric},
		NeighborPeerASN:       fabricASN,
		NeighborPassive:       true,
	}}

	suite.PatchMachineConfig(nodeCtx, vrfLinkConfig, vrf, vrfBGP)

	vrfPeerID := vrfBGPName + "/" + fabric.String()
	learnedRouteID := networkres.RouteStatusID(
		vrfTable,
		nethelpers.FamilyInet4,
		netip.MustParsePrefix(fabricRoute),
		fabric,
		networkres.BGPRouteMetric,
		"",
	)

	suite.waitForBGPPeer(nodeCtx, vrfPeerID, vrfBGPName, fabricASN)
	suite.waitForBGPRoute(nodeCtx, learnedRouteID, vrfTable, fabric)

	originalIndex := suite.bgpLinkIndex(nodeCtx, vrfName)

	originalPeer, err := safe.StateGetByID[*networkres.BGPPeerStatus](nodeCtx, suite.Client.State(), vrfPeerID)
	suite.Require().NoError(err)

	originalSince := originalPeer.TypedSpec().Since

	suite.T().Logf("VRF %q established: ifindex %d, session up since %s", vrfName, originalIndex, originalSince)

	// Drop the VRF: the instance keeps running (its VRF is merely "not ready"), so the gobgp server,
	// and its listening socket bound to this now-dead ifindex, survive the gap.
	suite.RemoveMachineConfigDocumentsByName(nodeCtx, network.VRFKind, vrfName)
	rtestutils.AssertNoResource[*networkres.LinkStatus](nodeCtx, suite.T(), suite.Client.State(), vrfName)

	// Bring it back under the same name; the kernel hands out a fresh ifindex.
	suite.PatchMachineConfig(nodeCtx, vrf)

	var recreatedIndex uint32

	suite.Eventually(func() bool {
		link, linkErr := safe.StateGetByID[*networkres.LinkStatus](nodeCtx, suite.Client.State(), vrfName)
		if linkErr != nil {
			return false
		}

		recreatedIndex = link.TypedSpec().Index

		return recreatedIndex != 0 && recreatedIndex != originalIndex
	}, time.Minute, time.Second, "VRF %q was not recreated with a fresh ifindex", vrfName)

	suite.T().Logf("VRF %q recreated: ifindex %d (was %d)", vrfName, recreatedIndex, originalIndex)

	// The session has to be rebuilt through the new device: a server kept from before the rebuild
	// still listens on the old ifindex and never sees the fabric peer's inbound connection.
	reestablishedSince := suite.waitForReestablishedBGPPeer(nodeCtx, vrfPeerID, vrfBGPName, fabricASN, originalSince)
	suite.waitForBGPRoute(nodeCtx, learnedRouteID, vrfTable, fabric)

	suite.T().Logf("VRF BGP session re-established at %s after the VRF was recreated", reestablishedSince)

	suite.RemoveMachineConfigDocumentsByName(nodeCtx, network.BGPInstanceKind, vrfBGPName)
	rtestutils.AssertNoResource[*networkres.BGPPeerStatus](nodeCtx, suite.T(), suite.Client.State(), vrfPeerID)

	suite.RemoveMachineConfigDocumentsByName(nodeCtx, network.VRFKind, vrfName)
	suite.RemoveMachineConfigDocumentsByName(nodeCtx, network.LinkKind, vrfLink)

	rtestutils.AssertNoResource[*networkres.LinkStatus](nodeCtx, suite.T(), suite.Client.State(), vrfName)

	suite.waitForManagementNetwork(nodeCtx, managementLink, managementPrefix)
}

var netshootImages = map[string]string{
	"amd64": "ghcr.io/nicolaka/netshoot:541bdad5cc37eed8131c3986ba2ea5742ffb23ca@sha256:9f20578fdf359e5f1dd203807ad067f30e35b0af4a6584df8f98dfe9bc252e16",
	"arm64": "ghcr.io/nicolaka/netshoot:541bdad5cc37eed8131c3986ba2ea5742ffb23ca@sha256:79389aa22a791d7cd3b7060dc57e92221be81935a182a4827d5dc21d270325d5",
}

// blockAPIServerProbes makes the kubelet's kube-apiserver probes fail on the node, and returns a function
// which lifts the block.
//
// The probes are blocked by installing a nft rule that rejects only the kubelet's requests.
func (suite *BGPSuite) blockAPIServerProbes(nodeCtx context.Context, node string, apiPort int) (unblock func()) {
	const table = "anycast-vip-test"

	image, ok := netshootImages[suite.ReadMachineArch(nodeCtx)]
	suite.Require().True(ok, "no netshoot image for the node architecture")

	k8sNode, err := suite.GetK8sNodeByInternalIP(suite.ctx, node)
	suite.Require().NoError(err)

	blockPod, err := suite.NewPrivilegedPod("apiserver-probe-block")
	suite.Require().NoError(err)

	blockPod = blockPod.WithNodeName(k8sNode.Name).WithImage(image).WithQuiet(true)

	suite.Require().NoError(blockPod.Create(suite.ctx, 5*time.Minute))

	// the rules live in the host network namespace, so they are removed before the pod is deleted
	suite.T().Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()

		blockPod.Delete(cleanupCtx) //nolint:errcheck
	})

	suite.T().Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()

		blockPod.Exec(cleanupCtx, "nft delete table inet "+table) //nolint:errcheck // fails if the test already lifted the block
	})

	exec := func(command string) {
		_, stderr, err := blockPod.Exec(suite.ctx, command)
		suite.Require().NoError(err, stderr)
	}

	exec(fmt.Sprintf(
		"nft add table inet %[1]s && "+
			"nft add chain inet %[1]s output '{ type filter hook output priority 0 ; }' && "+
			"nft add rule inet %[1]s output meta skuid 0 ip daddr 127.0.0.1 tcp dport %[2]d reject with tcp reset && "+
			"nft add rule inet %[1]s output meta skuid 0 ip6 daddr ::1 tcp dport %[2]d reject with tcp reset",
		table, apiPort,
	))

	return func() {
		exec("nft delete table inet " + table)
	}
}

// assertBFDUp waits until BFD is up on every BGP peer.
func (suite *BGPSuite) assertBFDUp(nodeCtx context.Context) {
	rtestutils.AssertAll(
		nodeCtx, suite.T(), suite.Client.State(),
		func(peer *networkres.BGPPeerStatus, asrt *assert.Assertions) {
			asrt.Equal("up", peer.TypedSpec().BFDState)
		},
	)
}

// assertSessionsEstablished waits until exactly count BGP peers are present and all Established.
func (suite *BGPSuite) assertSessionsEstablished(nodeCtx context.Context, count int) {
	rtestutils.AssertLength[*networkres.BGPPeerStatus](nodeCtx, suite.T(), suite.Client.State(), count)
	rtestutils.AssertAll(
		nodeCtx, suite.T(), suite.Client.State(),
		func(peer *networkres.BGPPeerStatus, asrt *assert.Assertions) {
			asrt.Equal(nethelpers.BGPSessionStateEstablished, peer.TypedSpec().State)
		},
	)
}

// assertLearnedRoute waits until the destination is installed via the expected number of
// IPv6-link-local next-hops (RFC 8950), one per fabric link.
func (suite *BGPSuite) assertLearnedRoute(nodeCtx context.Context, dest netip.Prefix, hops int) {
	suite.Eventually(func() bool {
		routes, err := safe.StateListAll[*networkres.RouteStatus](nodeCtx, suite.Client.State())
		require.NoError(suite.T(), err)

		for route := range routes.All() {
			spec := route.TypedSpec()

			if spec.Destination != dest || spec.Protocol != nethelpers.ProtocolBGP {
				continue
			}

			if spec.Priority != networkres.BGPRouteMetric {
				return false
			}

			if hops == 1 {
				return spec.Gateway.IsLinkLocalUnicast() && spec.OutLinkName != ""
			}

			if len(spec.NextHops) != hops {
				return false
			}

			return slices.IndexFunc(spec.NextHops, func(nh networkres.RouteNextHop) bool {
				return !nh.Gateway.IsLinkLocalUnicast() || nh.OutLinkName == ""
			}) == -1
		}

		return false
	}, time.Minute, time.Second, "route to %s via %d link-local next-hop(s) not installed", dest, hops)
}

func (suite *BGPSuite) learnedRouteExists(nodeCtx context.Context, dest netip.Prefix) bool {
	routes, err := safe.StateListAll[*networkres.RouteStatus](nodeCtx, suite.Client.State())
	require.NoError(suite.T(), err)

	for route := range routes.All() {
		spec := route.TypedSpec()

		if spec.Destination == dest && spec.Protocol == nethelpers.ProtocolBGP {
			return true
		}
	}

	return false
}

func (suite *BGPSuite) assertLearnedRouteAbsent(nodeCtx context.Context, dest netip.Prefix) {
	suite.Never(
		func() bool { return suite.learnedRouteExists(nodeCtx, dest) },
		5*time.Second,
		500*time.Millisecond,
		"unexpected BGP route to %s installed",
		dest,
	)
}

func (suite *BGPSuite) waitForLearnedRouteRemoved(nodeCtx context.Context, dest netip.Prefix) {
	suite.Eventually(
		func() bool { return !suite.learnedRouteExists(nodeCtx, dest) },
		time.Minute,
		time.Second,
		"BGP route to %s was not withdrawn",
		dest,
	)
}

func (suite *BGPSuite) assertConnectedPrefixOrigination(nodes []string) {
	// Add non-host IPv4 and IPv6 addresses to a dedicated link on one node, advertise that link through
	// the existing unnumbered fabric instance, and verify a different node learns the masked networks.
	suite.Require().GreaterOrEqual(len(nodes), 2, "connected-prefix origination requires two CLOS nodes")

	const advertisedLink = "bgp-prefixes"

	originCtx := client.WithNode(suite.ctx, nodes[0])
	witnessCtx := client.WithNode(suite.ctx, nodes[1])
	witnessHops := len(suite.closFabricLinks(witnessCtx))
	ipv4Address := netip.MustParsePrefix("198.18.128.1/17")
	ipv6Address := netip.MustParsePrefix("2001:db8:1399::1/48")
	advertisedNetworks := []netip.Prefix{ipv4Address.Masked(), ipv6Address.Masked()}
	hostRoutes := []netip.Prefix{
		netip.PrefixFrom(ipv4Address.Addr(), ipv4Address.Addr().BitLen()),
		netip.PrefixFrom(ipv6Address.Addr(), ipv6Address.Addr().BitLen()),
	}

	link := network.NewDummyLinkConfigV1Alpha1(advertisedLink)
	link.LinkUp = new(true)
	link.LinkAddresses = []network.AddressConfig{
		{AddressAddress: ipv4Address},
		{AddressAddress: ipv6Address},
	}

	fabricPatch := network.NewBGPInstanceConfigV1Alpha1("fabric")
	fabricPatch.BGPAdvertise = []string{"lo", advertisedLink}

	fabricResetPatch := network.NewBGPInstanceConfigV1Alpha1("fabric")
	fabricResetPatch.BGPAdvertise = []string{"lo"}

	defer suite.RemoveMachineConfigDocumentsByName(originCtx, network.DummyLinkKind, advertisedLink)
	defer suite.PatchMachineConfig(originCtx, fabricResetPatch)

	suite.PatchMachineConfig(originCtx, link, fabricPatch)

	for _, prefix := range advertisedNetworks {
		suite.assertLearnedRoute(witnessCtx, prefix, witnessHops)
	}

	for _, prefix := range hostRoutes {
		suite.assertLearnedRouteAbsent(witnessCtx, prefix)
	}

	suite.PatchMachineConfig(originCtx, fabricResetPatch)

	for _, prefix := range advertisedNetworks {
		suite.waitForLearnedRouteRemoved(witnessCtx, prefix)
	}

	suite.RemoveMachineConfigDocumentsByName(originCtx, network.DummyLinkKind, advertisedLink)

	suite.assertSessionsEstablished(originCtx, len(suite.closFabricLinks(originCtx)))
	suite.assertSessionsEstablished(witnessCtx, witnessHops)
	suite.assertLearnedRoute(witnessCtx, netip.MustParsePrefix(nodes[0]+"/32"), witnessHops)
}

// TestBGPCLOS verifies a full-CLOS cluster (--with-bgp-clos): every node has NO management net0, only
// dedicated unnumbered fabric uplink(s) to the host BGP fabric peer and a loopback identity, reachable
// only via BGP. The per-node config (loopback on lo + unnumbered BGPInstanceConfig over the fabric uplinks) is
// baked at cluster-create time (a no-net0 node is unreachable until BGP is up), so this test only asserts
// the converged state. The fact talosctl can reach each node at its loopback is itself proof the host
// installed the BGP routes.
func (suite *BGPSuite) TestBGPCLOS() {
	if !suite.BGPCLOSEnabled {
		suite.T().Skip("skipping BGP CLOS test; enable with -talos.bgp.clos (requires a cluster created with --with-bgp-clos)")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() == base.ProvisionerDocker {
		suite.T().Skip("skipping BGP CLOS test since provisioner is docker")
	}

	nodes := suite.DiscoverNodeInternalIPs(suite.ctx)
	suite.Require().NotEmpty(nodes, "no nodes discovered")

	suite.T().Logf("testing full-CLOS BGP across nodes %v (reachable only via their BGP loopbacks)", nodes)

	for _, node := range nodes {
		nodeCtx := client.WithNode(suite.ctx, node)

		uplinks := suite.closFabricLinks(nodeCtx)
		suite.Require().NotEmpty(uplinks, "no fabric uplinks found on node %q", node)

		// one unnumbered session per uplink with the host fabric peer, all Established with BFD up.
		suite.assertSessionsEstablished(nodeCtx, len(uplinks))
		suite.assertBFDUp(nodeCtx)

		// the fabric peer advertises a default route over every uplink (ECMP when >1) — a no-net0 node
		// relies on it for everything off its loopback.
		suite.assertDefaultRoute(nodeCtx)

		// the fabric peer re-advertises every other node's loopback (eBGP next-hop-self), so each node
		// reaches the others over the fabric (ECMP across the uplinks when >1).
		for _, other := range nodes {
			if other == node {
				continue
			}

			suite.assertLearnedRoute(nodeCtx, netip.MustParsePrefix(other+"/32"), len(uplinks))
		}

		// authentic CLOS edge: no net0/DHCP — the only routable address is the loopback on lo, every
		// physical interface is IPv6-link-local only.
		suite.assertNoManagementAddress(nodeCtx)
	}

	suite.assertConnectedPrefixOrigination(nodes)

	// anycast control-plane HA: every control-plane node advertises a shared k8s-API VIP /32, so the
	// fabric ECMPs across the CPs and a non-control-plane node reaches the API purely over BGP. (The
	// cluster having formed with its k8s endpoint = the VIP already proves the host reaches it.)
	cps := suite.DiscoverNodeInternalIPsByType(suite.ctx, machine.TypeControlPlane)
	suite.Require().NotEmpty(cps, "no control-plane nodes discovered")

	vip := suite.discoverCLOSVIP(client.WithNode(suite.ctx, cps[0]), cps[0])
	suite.Require().True(vip.IsValid(), "no anycast k8s-API VIP found on control-plane %q", cps[0])

	suite.T().Logf("anycast k8s-API VIP is %s (advertised by %d control plane(s))", vip, len(cps))

	// every control-plane node carries the same VIP on lo.
	for _, cp := range cps[1:] {
		other := suite.discoverCLOSVIP(client.WithNode(suite.ctx, cp), cp)
		suite.Assert().Equal(vip, other, "control-plane %q advertises a different VIP", cp)
	}

	// a worker (non-CP) learns the VIP via BGP from the fabric (ECMP across its uplinks).
	workers := suite.DiscoverNodeInternalIPsByType(suite.ctx, machine.TypeWorker)
	if len(workers) == 0 {
		suite.T().Log("no worker nodes; skipping cross-node VIP reachability assertion")

		return
	}

	workerCtx := client.WithNode(suite.ctx, workers[0])
	suite.assertLearnedRoute(workerCtx, netip.PrefixFrom(vip, vip.BitLen()), len(suite.closFabricLinks(workerCtx)))
}

// discoverCLOSVIP returns the shared anycast k8s-API VIP carried on a control-plane node's lo: the global
// IPv4 address on lo that is not the node's own loopback identity (ownIP).
func (suite *BGPSuite) discoverCLOSVIP(nodeCtx context.Context, ownIP string) netip.Addr {
	own, err := netip.ParseAddr(ownIP)
	suite.Require().NoError(err)

	addresses, err := safe.StateListAll[*networkres.AddressStatus](nodeCtx, suite.Client.State())
	suite.Require().NoError(err)

	for address := range addresses.All() {
		spec := address.TypedSpec()
		if spec.LinkName != "lo" {
			continue
		}

		ip := spec.Address.Addr()
		if ip.Is4() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && ip != own {
			return ip
		}
	}

	return netip.Addr{}
}

// closFabricLinks returns the sorted names of a full-CLOS node's fabric uplinks: the virtio-net physical
// NICs (a no-net0 node has only these — there is no management bridge interface).
func (suite *BGPSuite) closFabricLinks(nodeCtx context.Context) []string {
	links, err := safe.StateListAll[*networkres.LinkStatus](nodeCtx, suite.Client.State())
	suite.Require().NoError(err)

	var names []string

	for link := range links.All() {
		spec := link.TypedSpec()

		if spec.Physical() && spec.OperationalState == nethelpers.OperStateUp && spec.Driver == "virtio_net" {
			names = append(names, link.Metadata().ID())
		}
	}

	slices.Sort(names)

	return names
}

// managementNetwork returns the node's physical virtio-net management link and IPv4 subnet.
func (suite *BGPSuite) managementNetwork(nodeCtx context.Context) (string, netip.Prefix) {
	link, prefix, err := lookupBGPManagementNetwork(nodeCtx, suite.Client.State())
	suite.Require().NoError(err)

	return link, prefix
}

func lookupBGPManagementNetwork(nodeCtx context.Context, cosi state.State) (string, netip.Prefix, error) {
	links, err := safe.StateListAll[*networkres.LinkStatus](nodeCtx, cosi)
	if err != nil {
		return "", netip.Prefix{}, err
	}

	var net0 string

	for link := range links.All() {
		if link.TypedSpec().Physical() && link.TypedSpec().Driver == "virtio_net" {
			net0 = link.Metadata().ID()

			break
		}
	}

	if net0 == "" {
		return "", netip.Prefix{}, fmt.Errorf("no virtio-net management interface found")
	}

	addresses, err := safe.StateListAll[*networkres.AddressStatus](nodeCtx, cosi)
	if err != nil {
		return "", netip.Prefix{}, err
	}

	for address := range addresses.All() {
		spec := address.TypedSpec()

		if spec.LinkName == net0 && spec.Address.Addr().Is4() {
			return net0, spec.Address.Masked(), nil
		}
	}

	return "", netip.Prefix{}, fmt.Errorf("no IPv4 management address on %q", net0)
}

func (suite *BGPSuite) waitForManagementNetwork(nodeCtx context.Context, expectedLink string, expectedPrefix netip.Prefix) {
	suite.Eventually(func() bool {
		link, prefix, err := lookupBGPManagementNetwork(nodeCtx, suite.Client.State())

		return err == nil && link == expectedLink && prefix == expectedPrefix
	}, 2*time.Minute, time.Second, "management network %s %s did not recover after VRF configuration", expectedLink, expectedPrefix)
}

func (suite *BGPSuite) waitForBGPPeer(nodeCtx context.Context, id, instance string, peerASN uint32) {
	suite.Eventually(func() bool {
		peer, err := safe.StateGetByID[*networkres.BGPPeerStatus](nodeCtx, suite.Client.State(), id)
		if err != nil {
			return false
		}

		spec := peer.TypedSpec()

		return spec.Instance == instance && spec.State == nethelpers.BGPSessionStateEstablished && spec.PeerASN == peerASN
	}, 2*time.Minute, time.Second, "BGP peer %q did not reach Established", id)
}

func (suite *BGPSuite) waitForBGPRoute(
	nodeCtx context.Context,
	id string,
	table nethelpers.RoutingTable,
	gateway netip.Addr,
) {
	suite.Eventually(func() bool {
		route, err := safe.StateGetByID[*networkres.RouteStatus](nodeCtx, suite.Client.State(), id)
		if err != nil {
			return false
		}

		spec := route.TypedSpec()

		return spec.Table == table && spec.Gateway == gateway && spec.Protocol == nethelpers.ProtocolBGP
	}, 2*time.Minute, time.Second, "BGP route %q was not installed", id)
}

// waitForReestablishedBGPPeer waits until the peer is Established in a session which started after
// the given instant, so a status left over from the previous session cannot satisfy it.
func (suite *BGPSuite) waitForReestablishedBGPPeer(
	nodeCtx context.Context,
	id, instance string,
	peerASN uint32,
	after time.Time,
) time.Time {
	var since time.Time

	suite.Eventually(func() bool {
		peer, err := safe.StateGetByID[*networkres.BGPPeerStatus](nodeCtx, suite.Client.State(), id)
		if err != nil {
			return false
		}

		spec := peer.TypedSpec()

		if spec.Instance != instance || spec.State != nethelpers.BGPSessionStateEstablished || spec.PeerASN != peerASN {
			return false
		}

		if !spec.Since.After(after) {
			return false
		}

		since = spec.Since

		return true
	}, 2*time.Minute, time.Second, "BGP peer %q did not re-establish a session newer than %s", id, after)

	return since
}

// bgpLinkIndex returns the current kernel ifindex of a link.
func (suite *BGPSuite) bgpLinkIndex(nodeCtx context.Context, name string) uint32 {
	link, err := safe.StateGetByID[*networkres.LinkStatus](nodeCtx, suite.Client.State(), name)
	suite.Require().NoError(err)

	return link.TypedSpec().Index
}

// bridgeGateway returns the bridge gateway address (where the --with-bgp fabric peer listens): the first
// host IP of the node's net0 subnet, matching the provisioner's gateway allocation.
func (suite *BGPSuite) bridgeGateway(nodeCtx context.Context) netip.Addr {
	_, prefix := suite.managementNetwork(nodeCtx)

	return prefix.Masked().Addr().Next()
}

// vrfBGPLink returns the extra e1000 NIC attached to the management bridge for the inbound VRF test.
func (suite *BGPSuite) vrfBGPLink(nodeCtx context.Context) string {
	links, err := safe.StateListAll[*networkres.LinkStatus](nodeCtx, suite.Client.State())
	suite.Require().NoError(err)

	var result []string

	for link := range links.All() {
		spec := link.TypedSpec()

		if spec.Physical() && spec.Driver == "e1000" {
			result = append(result, link.Metadata().ID())
		}
	}

	suite.Require().Len(result, 1, "expected exactly one e1000 VRF test NIC")

	return result[0]
}

// assertDefaultRoute waits until a BGP-learned default route is installed (the fabric peer's default).
func (suite *BGPSuite) assertDefaultRoute(nodeCtx context.Context) {
	suite.Eventually(func() bool {
		routes, err := safe.StateListAll[*networkres.RouteStatus](nodeCtx, suite.Client.State())
		require.NoError(suite.T(), err)

		for route := range routes.All() {
			spec := route.TypedSpec()

			// the default route is observed in RouteStatus with an empty destination (the zero
			// netip.Prefix, whose Bits() is -1), not as "0.0.0.0/0" — match either form.
			isDefault := !spec.Destination.IsValid() || spec.Destination.Bits() == 0

			if isDefault && spec.Protocol == nethelpers.ProtocolBGP && spec.Priority == networkres.BGPRouteMetric {
				return true
			}
		}

		return false
	}, time.Minute, time.Second, "no BGP-learned default route installed")
}

// assertNoManagementAddress asserts a full-CLOS node has no net0/DHCP: its physical interfaces (the
// fabric uplinks) carry only IPv6 link-local addresses. The routable identity lives on lo, and the k8s
// CNI virtual interfaces (flannel.1, cni0, veth*) legitimately carry pod-CIDR addresses — both are
// non-physical and intentionally ignored.
func (suite *BGPSuite) assertNoManagementAddress(nodeCtx context.Context) {
	links, err := safe.StateListAll[*networkres.LinkStatus](nodeCtx, suite.Client.State())
	suite.Require().NoError(err)

	physical := map[string]struct{}{}

	for link := range links.All() {
		if link.TypedSpec().Physical() {
			physical[link.Metadata().ID()] = struct{}{}
		}
	}

	addresses, err := safe.StateListAll[*networkres.AddressStatus](nodeCtx, suite.Client.State())
	suite.Require().NoError(err)

	for address := range addresses.All() {
		spec := address.TypedSpec()

		if _, ok := physical[spec.LinkName]; !ok {
			continue
		}

		addr := spec.Address.Addr()

		suite.Assert().True(addr.IsLinkLocalUnicast(),
			"physical interface %q has a non-link-local address %s (expected no net0/DHCP on a full-CLOS node)", spec.LinkName, addr)
	}
}

// TestBGPCLOSFailover verifies BFD-driven failover and ECMP on a full-CLOS node: bringing one fabric
// uplink admin-down tears that session down (BFD detects the peer loss fast) and drops the corresponding
// ECMP next-hop, while the node stays reachable over the surviving uplink(s); restoring the uplink brings
// the session and the next-hop back. Requires >=2 uplinks per node.
func (suite *BGPSuite) TestBGPCLOSFailover() {
	if !suite.BGPCLOSEnabled {
		suite.T().Skip("skipping BGP CLOS failover test; enable with -talos.bgp.clos (requires a cluster created with --with-bgp-clos)")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() == base.ProvisionerDocker {
		suite.T().Skip("skipping BGP CLOS failover test since provisioner is docker")
	}

	// use a worker so control-plane/etcd is undisturbed; it stays reachable via the surviving uplink.
	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)
	nodeCtx := client.WithNode(suite.ctx, node)

	uplinks := suite.closFabricLinks(nodeCtx)
	if len(uplinks) < 2 {
		suite.T().Skip("BGP CLOS failover test needs >=2 fabric uplinks per node")
	}

	// another node's loopback, learned via every uplink (ECMP) — watch it fail over.
	var target netip.Prefix

	for _, other := range suite.DiscoverNodeInternalIPs(suite.ctx) {
		if other != node {
			target = netip.MustParsePrefix(other + "/32")

			break
		}
	}

	suite.Require().True(target.IsValid(), "no peer node to use as a failover target")

	suite.T().Logf("BGP CLOS failover on worker %q (uplinks %v), watching %s", node, uplinks, target)

	// baseline: one session per uplink (BFD up), target learned via every uplink (ECMP).
	suite.assertSessionsEstablished(nodeCtx, len(uplinks))
	suite.assertBFDUp(nodeCtx)
	suite.assertLearnedRoute(nodeCtx, target, len(uplinks))

	// bring one uplink down: BFD detects the peer loss and tears that session down; the route fails over
	// to the surviving uplink(s).
	suite.setLinkUp(nodeCtx, uplinks[0], false)

	suite.assertSessionsEstablished(nodeCtx, len(uplinks)-1)
	suite.assertLearnedRoute(nodeCtx, target, len(uplinks)-1)

	// restore the uplink: the session re-establishes (BFD up) and the ECMP next-hop returns.
	suite.setLinkUp(nodeCtx, uplinks[0], true)

	suite.assertSessionsEstablished(nodeCtx, len(uplinks))
	suite.assertBFDUp(nodeCtx)
	suite.assertLearnedRoute(nodeCtx, target, len(uplinks))
}

// setLinkUp toggles the admin state of a fabric uplink via a merged LinkConfig patch.
func (suite *BGPSuite) setLinkUp(nodeCtx context.Context, iface string, up bool) {
	link := network.NewLinkConfigV1Alpha1(iface)
	link.LinkUp = new(up)

	suite.PatchMachineConfig(nodeCtx, link)
}

func init() {
	allSuites = append(allSuites, new(BGPSuite))
}
