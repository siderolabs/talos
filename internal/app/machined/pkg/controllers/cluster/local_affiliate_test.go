// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cluster_test

import (
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/siderolabs/gen/xslices"
	"github.com/siderolabs/go-pointer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"go.uber.org/zap"

	clusteradapter "github.com/siderolabs/talos/internal/app/machined/pkg/adapters/cluster"
	kubespanadapter "github.com/siderolabs/talos/internal/app/machined/pkg/adapters/kubespan"
	clusterctrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/cluster"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	"github.com/siderolabs/talos/pkg/machinery/config/machine"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/cluster"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/kubespan"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	"github.com/siderolabs/talos/pkg/machinery/version"
)

type LocalAffiliateSuite struct {
	ctest.DefaultSuite
}

func (suite *LocalAffiliateSuite) TestGeneration() {
	suite.Require().NoError(suite.Runtime().RegisterController(&clusterctrl.LocalAffiliateController{}))

	nodeIdentity, nonK8sRoutedAddresses, nodeName, discoveryConfig := suite.createResources()

	machineType := config.NewMachineType()
	machineType.SetMachineType(machine.TypeWorker)
	suite.Create(machineType)

	ctest.AssertResource(suite, nodeIdentity.TypedSpec().NodeID, func(r *cluster.Affiliate, asrt *assert.Assertions) {
		spec := r.TypedSpec()

		asrt.Equal([]string{
			"172.20.0.2",
			"10.5.0.1",
			"192.168.192.168",
			"2001:123:4567::1",
		}, xslices.Map(spec.Addresses, netip.Addr.String))
		asrt.Equal("example1", spec.Hostname)
		asrt.Equal("example1.com", spec.Nodename)
		asrt.Equal(machine.TypeWorker, spec.MachineType)
		asrt.Equal(version.Name+" ("+version.Tag+")", spec.OperatingSystem)
		asrt.Equal(cluster.KubeSpanAffiliateSpec{}, spec.KubeSpan)
	})

	// enable kubespan
	mac, err := net.ParseMAC("ea:71:1b:b2:cc:ee")
	suite.Require().NoError(err)

	ksIdentity := kubespan.NewIdentity(kubespan.NamespaceName, kubespan.LocalIdentity)
	suite.Require().NoError(kubespanadapter.IdentitySpec(ksIdentity.TypedSpec()).GenerateKey(zap.NewNop()))
	suite.Require().NoError(kubespanadapter.IdentitySpec(ksIdentity.TypedSpec()).UpdateAddress("8XuV9TZHW08DOk3bVxQjH9ih_TBKjnh-j44tsCLSBzo=", mac))
	suite.Create(ksIdentity)

	ksConfig := kubespan.NewConfig(config.NamespaceName, kubespan.ConfigID)
	ksConfig.TypedSpec().EndpointFilters = []string{"0.0.0.0/0", "!192.168.0.0/16", "2001::/16", "fd00::/8"}
	ksConfig.TypedSpec().AdvertiseKubernetesNetworks = true
	ksConfig.TypedSpec().ExtraEndpoints = []netip.AddrPort{netip.MustParseAddrPort("10.5.0.1:51820"), netip.MustParseAddrPort("1.2.3.4:5678")}
	ksConfig.TypedSpec().ExcludeAdvertisedNetworks = []netip.Prefix{netip.MustParsePrefix("2001:123:4567::/64")}
	suite.Create(ksConfig)

	// add KS address to the list of node addresses, it should be ignored in the endpoints
	ctest.UpdateWithConflicts(suite, nonK8sRoutedAddresses, func(r *network.NodeAddress) error {
		r.TypedSpec().Addresses = append(r.TypedSpec().Addresses, ksIdentity.TypedSpec().Address)

		return nil
	})

	nodeStatus := k8s.NewNodeStatus(k8s.NamespaceName, nodeName.TypedSpec().Nodename)
	nodeStatus.TypedSpec().PodCIDRs = []netip.Prefix{netip.MustParsePrefix("10.244.1.0/24")}
	suite.Create(nodeStatus)

	// add discovered public IPs
	for _, addr := range []netip.Addr{
		netip.MustParseAddr("1.1.1.1"),
		netip.MustParseAddr("2001:123:4567::1"), // duplicate, will be ignored
	} {
		discoveredAddr := network.NewAddressStatus(cluster.NamespaceName, addr.String())
		discoveredAddr.TypedSpec().Address = netip.PrefixFrom(addr, addr.BitLen())
		suite.Create(discoveredAddr)
	}

	ctest.AssertResource(suite, nodeIdentity.TypedSpec().NodeID, func(r *cluster.Affiliate, asrt *assert.Assertions) {
		spec := r.TypedSpec()

		asrt.False(len(spec.Addresses) < 5)

		asrt.Equal([]netip.Addr{
			netip.MustParseAddr("172.20.0.2"),
			netip.MustParseAddr("10.5.0.1"),
			netip.MustParseAddr("192.168.192.168"),
			netip.MustParseAddr("2001:123:4567::1"),
			ksIdentity.TypedSpec().Address.Addr(),
		}, spec.Addresses)

		asrt.Equal("example1", spec.Hostname)
		asrt.Equal("example1.com", spec.Nodename)
		asrt.Equal(machine.TypeWorker, spec.MachineType)

		asrt.NotZero(spec.KubeSpan.PublicKey)
		asrt.NotZero(spec.KubeSpan.AdditionalAddresses)
		asrt.Len(spec.KubeSpan.ExcludeAdvertisedNetworks, 1)

		asrt.Equal(ksIdentity.TypedSpec().Address.Addr(), spec.KubeSpan.Address)
		asrt.Equal(ksIdentity.TypedSpec().PublicKey, spec.KubeSpan.PublicKey)
		asrt.Equal([]netip.Prefix{netip.MustParsePrefix("10.244.1.0/24")}, spec.KubeSpan.AdditionalAddresses)
		asrt.Equal(
			[]string{
				"172.20.0.2:51820",
				"10.5.0.1:51820",
				"1.1.1.1:51820",
				"[2001:123:4567::1]:51820",
				"[fd00:4853:4:103::1]:51820",
				"1.2.3.4:5678",
			},
			xslices.Map(spec.KubeSpan.Endpoints, netip.AddrPort.String),
		)
	})

	// disable advertising K8s addresses
	ctest.UpdateWithConflicts(suite, ksConfig, func(r *kubespan.Config) error {
		r.TypedSpec().AdvertiseKubernetesNetworks = false

		return nil
	})

	ctest.AssertResource(suite, nodeIdentity.TypedSpec().NodeID, func(r *cluster.Affiliate, asrt *assert.Assertions) {
		asrt.Empty(r.TypedSpec().KubeSpan.AdditionalAddresses)
	})

	// disable discovery, local affiliate should be removed
	ctest.UpdateWithConflicts(suite, discoveryConfig, func(r *cluster.Config) error {
		r.TypedSpec().RegistryKubernetesEnabled = false

		return nil
	})

	ctest.AssertNoResource[*cluster.Affiliate](suite, nodeIdentity.TypedSpec().NodeID)
}

func (suite *LocalAffiliateSuite) TestCPGeneration() {
	suite.Require().NoError(suite.Runtime().RegisterController(&clusterctrl.LocalAffiliateController{}))

	nodeIdentity, _, _, discoveryConfig := suite.createResources()

	machineType := config.NewMachineType()
	machineType.SetMachineType(machine.TypeControlPlane)
	suite.Create(machineType)

	apiServerConfig := k8s.NewAPIServerConfig(k8s.FinalAPIServerConfigID)
	apiServerConfig.TypedSpec().LocalPort = 6445
	suite.Create(apiServerConfig)

	ctest.AssertResource(suite, nodeIdentity.TypedSpec().NodeID, func(r *cluster.Affiliate, asrt *assert.Assertions) {
		spec := r.TypedSpec()

		asrt.Equal([]string{
			"172.20.0.2",
			"10.5.0.1",
			"192.168.192.168",
			"2001:123:4567::1",
		}, xslices.Map(spec.Addresses, netip.Addr.String))
		asrt.Equal("example1", spec.Hostname)
		asrt.Equal("example1.com", spec.Nodename)
		asrt.Equal(machine.TypeControlPlane, spec.MachineType)
		asrt.Equal(version.Name+" ("+version.Tag+")", spec.OperatingSystem)
		asrt.Equal(cluster.KubeSpanAffiliateSpec{}, spec.KubeSpan)
		asrt.NotNil(spec.ControlPlane)
		asrt.Equal(6445, pointer.SafeDeref(spec.ControlPlane).APIServerPort)
	})

	ctest.UpdateWithConflicts(suite, discoveryConfig, func(r *cluster.Config) error {
		r.TypedSpec().RegistryKubernetesEnabled = false

		return nil
	})

	ctest.AssertNoResource[*cluster.Affiliate](suite, nodeIdentity.TypedSpec().NodeID)
}

func (suite *LocalAffiliateSuite) TestTopology() {
	suite.Require().NoError(suite.Runtime().RegisterController(&clusterctrl.LocalAffiliateController{}))

	nodeIdentity, _, nodename, _ := suite.createResources()

	machineType := config.NewMachineType()
	machineType.SetMachineType(machine.TypeWorker)
	suite.Create(machineType)

	ctest.AssertResource(suite, nodeIdentity.TypedSpec().NodeID, func(r *cluster.Affiliate, asrt *assert.Assertions) {
		asrt.Equal(nodename.TypedSpec().Nodename, r.TypedSpec().Nodename)
		asrt.Nil(r.TypedSpec().Topology)
	})

	topology := cluster.NewNodeTopology()
	*topology.TypedSpec() = cluster.NodeTopologySpec{Provider: "aws", Region: "us-east-1", Zone: "us-east-1a"}
	suite.Create(topology)

	ctest.AssertResource(suite, nodeIdentity.TypedSpec().NodeID, func(r *cluster.Affiliate, asrt *assert.Assertions) {
		asrt.Equal(&cluster.TopologySpec{Provider: "aws", Region: "us-east-1", Zone: "us-east-1a"}, r.TypedSpec().Topology)
	})

	ctest.UpdateWithConflicts(suite, topology, func(r *cluster.NodeTopology) error {
		r.TypedSpec().Zone = "us-east-1b"

		return nil
	})

	ctest.AssertResource(suite, nodeIdentity.TypedSpec().NodeID, func(r *cluster.Affiliate, asrt *assert.Assertions) {
		asrt.Equal(&cluster.TopologySpec{Provider: "aws", Region: "us-east-1", Zone: "us-east-1b"}, r.TypedSpec().Topology)
	})

	suite.Destroy(topology)

	ctest.AssertResource(suite, nodeIdentity.TypedSpec().NodeID, func(r *cluster.Affiliate, asrt *assert.Assertions) {
		asrt.Nil(r.TypedSpec().Topology)
	})
}

func (suite *LocalAffiliateSuite) createResources() (*cluster.Identity, *network.NodeAddress, *k8s.Nodename, *cluster.Config) {
	// regular discovery affiliate
	discoveryConfig := cluster.NewConfig(config.NamespaceName, cluster.ConfigID)
	discoveryConfig.TypedSpec().RegistryKubernetesEnabled = true
	suite.Create(discoveryConfig)

	nodeIdentity := cluster.NewIdentity(cluster.NamespaceName, cluster.LocalIdentity)
	suite.Require().NoError(clusteradapter.IdentitySpec(nodeIdentity.TypedSpec()).Generate())
	suite.Create(nodeIdentity)

	hostnameStatus := network.NewHostnameStatus(network.NamespaceName, network.HostnameID)
	hostnameStatus.TypedSpec().Hostname = "example1"
	suite.Create(hostnameStatus)

	nodename := k8s.NewNodename(k8s.NamespaceName, k8s.NodenameID)
	nodename.TypedSpec().Nodename = "example1.com"
	suite.Create(nodename)

	nonK8sCurrentAddresses := network.NewNodeAddress(network.NamespaceName, network.FilteredNodeAddressID(network.NodeAddressCurrentID, k8s.NodeAddressFilterNoK8s))
	nonK8sCurrentAddresses.TypedSpec().Addresses = []netip.Prefix{
		netip.MustParsePrefix("172.20.0.2/24"),
		netip.MustParsePrefix("10.5.0.1/32"),
		netip.MustParsePrefix("192.168.192.168/24"),
		netip.MustParsePrefix("2001:123:4567::1/64"),
		netip.MustParsePrefix("2001:123:4567::1/128"),
		netip.MustParsePrefix("fdae:41e4:649b:9303:60be:7e36:c270:3238/128"), // SideroLink, should be ignored
		netip.MustParsePrefix("fd00:4853:4:103::1/64"),                       // regular ULA, should be kept
	}
	suite.Create(nonK8sCurrentAddresses)

	for _, address := range []struct {
		prefix   string
		linkName string
	}{
		{prefix: "fdae:41e4:649b:9303:60be:7e36:c270:3238/128", linkName: constants.SideroLinkName},
		{prefix: "fd00:4853:4:103::1/64", linkName: "eth0"},
	} {
		addressStatus := network.NewAddressStatus(network.NamespaceName, address.prefix)
		addressStatus.TypedSpec().Address = netip.MustParsePrefix(address.prefix)
		addressStatus.TypedSpec().LinkName = address.linkName
		suite.Create(addressStatus)
	}

	nonK8sRoutedAddresses := network.NewNodeAddress(network.NamespaceName, network.FilteredNodeAddressID(network.NodeAddressRoutedID, k8s.NodeAddressFilterNoK8s))
	nonK8sRoutedAddresses.TypedSpec().Addresses = []netip.Prefix{ // routed node addresses don't contain SideroLink addresses
		netip.MustParsePrefix("172.20.0.2/24"),
		netip.MustParsePrefix("10.5.0.1/32"),
		netip.MustParsePrefix("192.168.192.168/24"),
		netip.MustParsePrefix("2001:123:4567::1/64"),
		netip.MustParsePrefix("2001:123:4567::1/128"),
	}
	suite.Create(nonK8sRoutedAddresses)

	return nodeIdentity, nonK8sRoutedAddresses, nodename, discoveryConfig
}

func TestLocalAffiliateSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &LocalAffiliateSuite{
		Timeout: 5 * time.Second,
	})
}
