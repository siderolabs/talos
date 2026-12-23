// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cluster_test

import (
	"net/netip"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/siderolabs/gen/xslices"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	clusterctrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/cluster"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	"github.com/siderolabs/talos/pkg/machinery/config/container"
	clustercfg "github.com/siderolabs/talos/pkg/machinery/config/types/cluster"
	"github.com/siderolabs/talos/pkg/machinery/resources/cluster"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	runtimeres "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

type NodeTopologySuite struct {
	ctest.DefaultSuite
}

func platformSource() clustercfg.TopologySourceConfig {
	return clustercfg.TopologySourceConfig{PlatformConfig: &clustercfg.PlatformTopologySourceConfig{}}
}

func staticSource(provider, region, zone string) clustercfg.TopologySourceConfig {
	return clustercfg.TopologySourceConfig{StaticConfig: &clustercfg.StaticTopologySourceConfig{
		TopologyProvider: provider,
		TopologyRegion:   region,
		TopologyZone:     zone,
	}}
}

// networkSource uses the prefix as the zone.
func networkSource(prefixes ...string) clustercfg.TopologySourceConfig {
	src := clustercfg.TopologySourceConfig{NetworkConfig: map[netip.Prefix]clustercfg.StaticTopologySourceConfig{}}

	for _, p := range prefixes {
		src.NetworkConfig[netip.MustParsePrefix(p)] = clustercfg.StaticTopologySourceConfig{
			TopologyProvider: "net",
			TopologyRegion:   "region",
			TopologyZone:     p,
		}
	}

	return src
}

func (suite *NodeTopologySuite) createConfig(sources ...clustercfg.TopologySourceConfig) *config.MachineConfig {
	doc := clustercfg.NewTopologyConfigV1Alpha1()
	doc.TopologySources = sources

	ctr, err := container.New(doc)
	suite.Require().NoError(err)

	cfg := config.NewMachineConfig(ctr)
	suite.Create(cfg)

	return cfg
}

func (suite *NodeTopologySuite) createAddresses(addrs ...string) {
	suite.Create(newNodeAddress(addrs...))
}

func newNodeAddress(addrs ...string) *network.NodeAddress {
	res := network.NewNodeAddress(network.NamespaceName, network.FilteredNodeAddressID(network.NodeAddressRoutedID, k8s.NodeAddressFilterNoK8s))
	res.TypedSpec().Addresses = xslices.Map(addrs, netip.MustParsePrefix)

	return res
}

func (suite *NodeTopologySuite) createPlatformMetadata(platform, region, zone string) {
	md := runtimeres.NewPlatformMetadataSpec(runtimeres.NamespaceName, runtimeres.PlatformMetadataID)
	md.TypedSpec().Platform = platform
	md.TypedSpec().Region = region
	md.TypedSpec().Zone = zone
	suite.Create(md)
}

func (suite *NodeTopologySuite) assertTopology(provider, region, zone string) {
	rtestutils.AssertResources(suite.Ctx(), suite.T(), suite.State(), []resource.ID{cluster.LocalNodeTopology},
		func(t *cluster.NodeTopology, asrt *assert.Assertions) {
			asrt.Equal(cluster.NodeTopologySpec{Provider: provider, Region: region, Zone: zone}, *t.TypedSpec())
		})
}

func (suite *NodeTopologySuite) assertNoTopology() {
	// give the controller a chance to run
	time.Sleep(100 * time.Millisecond)

	rtestutils.AssertNoResource[*cluster.NodeTopology](suite.Ctx(), suite.T(), suite.State(), cluster.LocalNodeTopology)
}

func (suite *NodeTopologySuite) TestNoTopologyConfig() {
	suite.Create(config.NewMachineConfig(container.NewV1Alpha1(nil)))

	suite.assertNoTopology()
}

func (suite *NodeTopologySuite) TestStatic() {
	suite.createConfig(staticSource("baremetal", "rack-2", "sled-4"))

	suite.assertTopology("baremetal", "rack-2", "sled-4")
}

func (suite *NodeTopologySuite) TestPlatform() {
	suite.createPlatformMetadata("aws", "us-east-1", "us-east-1a")
	suite.createConfig(platformSource())

	suite.assertTopology("aws", "us-east-1", "us-east-1a")
}

func (suite *NodeTopologySuite) TestPlatformMetadataArrivesLate() {
	suite.createConfig(platformSource(), staticSource("fallback", "r", "z"))

	suite.assertNoTopology()

	suite.createPlatformMetadata("gcp", "europe-west1", "europe-west1-b")

	suite.assertTopology("gcp", "europe-west1", "europe-west1-b")
}

func (suite *NodeTopologySuite) TestPlatformWithoutRegionZoneFallsThrough() {
	suite.createPlatformMetadata("metal", "", "")
	suite.createConfig(platformSource(), staticSource("fallback", "r", "z"))

	suite.assertTopology("fallback", "r", "z")
}

func (suite *NodeTopologySuite) TestPlatformOnlyNoMetadata() {
	suite.createConfig(platformSource())

	suite.assertNoTopology()
}

func (suite *NodeTopologySuite) TestNetworkMatch() {
	suite.createAddresses("10.5.0.2/24", "fd00::2/64")
	suite.createConfig(networkSource("172.20.0.0/16", "10.5.0.0/24"))

	suite.assertTopology("net", "region", "10.5.0.0/24")
}

func (suite *NodeTopologySuite) TestNetworkMatchIPv6() {
	suite.createAddresses("fd00:1::2/64")
	suite.createConfig(networkSource("10.0.0.0/8", "fd00:1::/48"))

	suite.assertTopology("net", "region", "fd00:1::/48")
}

func (suite *NodeTopologySuite) TestNetworkNoMatch() {
	suite.createAddresses("192.168.1.2/24")
	suite.createConfig(networkSource("10.0.0.0/8", "172.16.0.0/12"))

	suite.assertNoTopology()
}

func (suite *NodeTopologySuite) TestNetworkNoMatchFallsThrough() {
	suite.createAddresses("192.168.1.2/24")
	suite.createConfig(networkSource("10.0.0.0/8"), staticSource("fallback", "r", "z"))

	suite.assertTopology("fallback", "r", "z")
}

func (suite *NodeTopologySuite) TestNetworkMultipleAddressesSamePrefix() {
	suite.createAddresses("10.5.0.2/24", "10.5.0.3/24", "10.5.0.4/24")
	suite.createConfig(networkSource("10.5.0.0/16", "172.20.0.0/16"))

	suite.assertTopology("net", "region", "10.5.0.0/16")
}

func (suite *NodeTopologySuite) TestNetworkDisjointPrefixesLowestAddressWins() {
	suite.createAddresses("10.5.0.2/24", "172.20.0.2/16")
	suite.createConfig(networkSource("10.0.0.0/8", "172.20.0.0/16"))

	suite.assertTopology("net", "region", "10.0.0.0/8")
}

func (suite *NodeTopologySuite) TestNetworkEqualLengthLowestAddressWins() {
	// enough prefixes to expose map iteration order
	suite.createAddresses("10.5.0.2/24", "10.6.0.2/24", "10.7.0.2/24", "10.8.0.2/24", "10.9.0.2/24")
	suite.createConfig(networkSource("10.9.0.0/24", "10.7.0.0/24", "10.5.0.0/24", "10.8.0.0/24", "10.6.0.0/24"))

	suite.assertTopology("net", "region", "10.5.0.0/24")
}

func (suite *NodeTopologySuite) TestNetworkAddressAppearsLater() {
	suite.createConfig(networkSource("10.5.0.0/24"), staticSource("fallback", "r", "z"))

	suite.assertNoTopology()

	empty := newNodeAddress()
	suite.Create(empty)

	suite.assertNoTopology()

	addrs := newNodeAddress("10.5.0.2/24")
	addrs.Metadata().SetVersion(empty.Metadata().Version())
	suite.Update(addrs)

	suite.assertTopology("net", "region", "10.5.0.0/24")
}

func (suite *NodeTopologySuite) TestNetworkAddressesLostKeepsTopology() {
	addrs := newNodeAddress("10.5.0.2/24")
	suite.Create(addrs)
	suite.createConfig(networkSource("10.5.0.0/24"), staticSource("fallback", "r", "z"))

	suite.assertTopology("net", "region", "10.5.0.0/24")

	empty := newNodeAddress()
	empty.Metadata().SetVersion(addrs.Metadata().Version())
	suite.Update(empty)

	// give the controller a chance to run
	time.Sleep(100 * time.Millisecond)

	suite.assertTopology("net", "region", "10.5.0.0/24")
}

func (suite *NodeTopologySuite) TestEarlierSourceDoesNotWait() {
	suite.createConfig(staticSource("baremetal", "r", "z"), platformSource(), networkSource("10.5.0.0/24"))

	suite.assertTopology("baremetal", "r", "z")
}

func (suite *NodeTopologySuite) TestFirstMatchWins() {
	suite.createPlatformMetadata("aws", "us-east-1", "us-east-1a")
	suite.createAddresses("10.5.0.2/24")
	suite.createConfig(networkSource("10.5.0.0/24"), platformSource(), staticSource("fallback", "r", "z"))

	suite.assertTopology("net", "region", "10.5.0.0/24")
}

func (suite *NodeTopologySuite) TestLabelKubernetesNode() {
	doc := clustercfg.NewTopologyConfigV1Alpha1()
	doc.TopologyLabelKubernetesNode = new(true)
	doc.TopologySources = []clustercfg.TopologySourceConfig{staticSource("baremetal", "rack-2", "sled-4")}

	ctr, err := container.New(doc)
	suite.Require().NoError(err)

	cfg := config.NewMachineConfig(ctr)
	suite.Create(cfg)

	rtestutils.AssertResources(suite.Ctx(), suite.T(), suite.State(), []resource.ID{cluster.LocalNodeTopology},
		func(t *cluster.NodeTopology, asrt *assert.Assertions) {
			asrt.True(t.TypedSpec().LabelKubernetesNode)
			asrt.Equal("sled-4", t.TypedSpec().Zone)
		})

	doc = doc.DeepCopy()
	doc.TopologyLabelKubernetesNode = new(false)

	ctr, err = container.New(doc)
	suite.Require().NoError(err)

	newCfg := config.NewMachineConfig(ctr)
	newCfg.Metadata().SetVersion(cfg.Metadata().Version())
	suite.Update(newCfg)

	rtestutils.AssertResources(suite.Ctx(), suite.T(), suite.State(), []resource.ID{cluster.LocalNodeTopology},
		func(t *cluster.NodeTopology, asrt *assert.Assertions) {
			asrt.False(t.TypedSpec().LabelKubernetesNode)
		})
}

func (suite *NodeTopologySuite) TestConfigRemoved() {
	cfg := suite.createConfig(staticSource("baremetal", "rack-2", "sled-4"))

	suite.assertTopology("baremetal", "rack-2", "sled-4")

	suite.Destroy(cfg)

	rtestutils.AssertNoResource[*cluster.NodeTopology](suite.Ctx(), suite.T(), suite.State(), cluster.LocalNodeTopology)
}

func TestNodeTopologySuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &NodeTopologySuite{
		Timeout: 5 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			suite.Require().NoError(suite.Runtime().RegisterController(&clusterctrl.NodeTopologyController{}))
		},
	})
}
