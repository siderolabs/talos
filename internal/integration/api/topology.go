// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_api

package api

import (
	"context"
	"net/netip"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/internal/integration/base"
	"github.com/siderolabs/talos/pkg/machinery/client"
	clustertypes "github.com/siderolabs/talos/pkg/machinery/config/types/cluster"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/cluster"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
)

// TopologySuite verifies TopologyConfig: topology resolution, propagation via discovery and node labels.
type TopologySuite struct {
	base.K8sSuite

	ctx       context.Context //nolint:containedctx
	ctxCancel context.CancelFunc
}

// SuiteName ...
func (suite *TopologySuite) SuiteName() string {
	return "api.TopologySuite"
}

// SetupTest ...
func (suite *TopologySuite) SetupTest() {
	// make sure API calls have timeout
	suite.ctx, suite.ctxCancel = context.WithTimeout(context.Background(), 5*time.Minute)
}

// TearDownTest ...
func (suite *TopologySuite) TearDownTest() {
	if suite.ctxCancel != nil {
		suite.ctxCancel()
	}
}

// TestStatic verifies the static source, and that the topology reaches other members via discovery.
func (suite *TopologySuite) TestStatic() {
	node, nodeCtx := suite.pickNode()

	suite.applyTopology(node, nodeCtx, clustertypes.TopologySourceConfig{
		StaticConfig: &clustertypes.StaticTopologySourceConfig{
			TopologyProvider: "integration",
			TopologyRegion:   "region-static",
			TopologyZone:     "zone-static",
		},
	})

	expected := cluster.NodeTopologySpec{Provider: "integration", Region: "region-static", Zone: "zone-static"}

	suite.assertNodeTopology(nodeCtx, expected)
	suite.assertMemberTopology(node, nodeCtx, &cluster.TopologySpec{Provider: "integration", Region: "region-static", Zone: "zone-static"})

	suite.removeTopology(nodeCtx)

	rtestutils.AssertNoResource[*cluster.NodeTopology](nodeCtx, suite.T(), suite.Client.State(), cluster.LocalNodeTopology)
	suite.assertMemberTopology(node, nodeCtx, nil)
}

// TestNetwork verifies the network source against the real node addresses: the most specific prefix wins,
// non-matching prefixes are ignored.
func (suite *TopologySuite) TestNetwork() {
	node, nodeCtx := suite.pickNode()

	addr, err := netip.ParseAddr(node)
	suite.Require().NoError(err)

	// both prefixes contain the node address, the longer one must win
	wideBits, narrowBits := 8, 24
	nonMatching := netip.MustParsePrefix("192.0.2.0/24") // TEST-NET-1

	if addr.Is6() {
		wideBits, narrowBits = 32, 64
		nonMatching = netip.MustParsePrefix("2001:db8::/32") // documentation prefix
	}

	wide := netip.PrefixFrom(addr, wideBits).Masked()
	narrow := netip.PrefixFrom(addr, narrowBits).Masked()

	suite.Require().False(nonMatching.Contains(addr), "node address %s is in the non-matching prefix", addr)

	suite.applyTopology(node, nodeCtx,
		clustertypes.TopologySourceConfig{
			NetworkConfig: clustertypes.TopologyNetworkConfig{
				wide:        {TopologyProvider: "integration", TopologyRegion: "region-net", TopologyZone: "zone-wide"},
				narrow:      {TopologyProvider: "integration", TopologyRegion: "region-net", TopologyZone: "zone-narrow"},
				nonMatching: {TopologyProvider: "integration", TopologyRegion: "region-net", TopologyZone: "zone-other"},
			},
		},
		// never reached: the network source matches first
		clustertypes.TopologySourceConfig{
			StaticConfig: &clustertypes.StaticTopologySourceConfig{TopologyProvider: "fallback", TopologyRegion: "fallback", TopologyZone: "fallback"},
		},
	)

	// the config must survive the round trip with netip.Prefix keys intact
	provider, err := suite.ReadConfigFromNode(nodeCtx)
	suite.Require().NoError(err)
	suite.Require().NotNil(provider.TopologyConfig())
	suite.Require().Len(provider.TopologyConfig().SourceConfig(), 2)
	suite.Assert().Len(provider.TopologyConfig().SourceConfig()[0].Network(), 3)

	suite.assertNodeTopology(nodeCtx, cluster.NodeTopologySpec{Provider: "integration", Region: "region-net", Zone: "zone-narrow"})

	suite.removeTopology(nodeCtx)

	rtestutils.AssertNoResource[*cluster.NodeTopology](nodeCtx, suite.T(), suite.Client.State(), cluster.LocalNodeTopology)
}

// TestNetworkFallthrough verifies that a network source with no matching prefix falls through to the next source.
func (suite *TopologySuite) TestNetworkFallthrough() {
	node, nodeCtx := suite.pickNode()

	suite.applyTopology(node, nodeCtx,
		clustertypes.TopologySourceConfig{
			NetworkConfig: clustertypes.TopologyNetworkConfig{
				netip.MustParsePrefix("192.0.2.0/24"):  {TopologyZone: "never"},
				netip.MustParsePrefix("2001:db8::/32"): {TopologyZone: "never"},
			},
		},
		clustertypes.TopologySourceConfig{
			StaticConfig: &clustertypes.StaticTopologySourceConfig{TopologyProvider: "integration", TopologyRegion: "region-fb", TopologyZone: "zone-fb"},
		},
	)

	suite.assertNodeTopology(nodeCtx, cluster.NodeTopologySpec{Provider: "integration", Region: "region-fb", Zone: "zone-fb"})

	suite.removeTopology(nodeCtx)
}

// TestNodeLabels verifies that opt-in labeling sets the well-known topology labels, and removes them with the config.
func (suite *TopologySuite) TestNodeLabels() {
	node, nodeCtx := suite.pickNode()

	doc := clustertypes.NewTopologyConfigV1Alpha1()
	doc.TopologyLabelKubernetesNode = true
	doc.TopologySources = []clustertypes.TopologySourceConfig{
		{StaticConfig: &clustertypes.StaticTopologySourceConfig{TopologyProvider: "integration", TopologyRegion: "region-label", TopologyZone: "zone-label"}},
	}

	suite.T().Cleanup(func() { suite.removeTopology(client.WithNode(context.Background(), node)) })

	suite.PatchMachineConfig(nodeCtx, doc)

	suite.assertNodeLabels(node, map[string]string{
		constants.LabelTopologyRegion: "region-label",
		constants.LabelTopologyZone:   "zone-label",
	})

	suite.removeTopology(nodeCtx)

	suite.assertNodeLabels(node, map[string]string{
		constants.LabelTopologyRegion: "",
		constants.LabelTopologyZone:   "",
	})
}

// pickNode picks a random node.
func (suite *TopologySuite) pickNode() (string, context.Context) {
	node := suite.RandomDiscoveredNodeInternalIP()
	suite.ClearConnectionRefused(suite.ctx, node)

	return node, client.WithNode(suite.ctx, node)
}

// applyTopology adds a TopologyConfig with the given sources, removing it when the test ends.
func (suite *TopologySuite) applyTopology(node string, nodeCtx context.Context, sources ...clustertypes.TopologySourceConfig) {
	doc := clustertypes.NewTopologyConfigV1Alpha1()
	doc.TopologySources = sources

	// suite.ctx might be expired by the time cleanup runs
	suite.T().Cleanup(func() { suite.removeTopology(client.WithNode(context.Background(), node)) })

	suite.PatchMachineConfig(nodeCtx, doc)
}

func (suite *TopologySuite) removeTopology(nodeCtx context.Context) {
	suite.RemoveMachineConfigDocuments(nodeCtx, clustertypes.TopologyKind)
}

func (suite *TopologySuite) assertNodeTopology(nodeCtx context.Context, expected cluster.NodeTopologySpec) {
	rtestutils.AssertResources(nodeCtx, suite.T(), suite.Client.State(), []resource.ID{cluster.LocalNodeTopology},
		func(t *cluster.NodeTopology, asrt *assert.Assertions) {
			asrt.Equal(expected, *t.TypedSpec())
		})
}

// assertMemberTopology checks the node's Member on the node itself and, if there is one, on another node
// (which learns it via the discovery service).
//
// Members exist only with discovery enabled. The Kubernetes registry doesn't carry the topology,
// so other nodes are checked only with the discovery service enabled.
func (suite *TopologySuite) assertMemberTopology(node string, nodeCtx context.Context, expected *cluster.TopologySpec) {
	provider, err := suite.ReadConfigFromNode(nodeCtx)
	suite.Require().NoError(err)

	serviceEnabled := discoveryServiceEnabled(provider)

	if !serviceEnabled && !kubernetesRegistryEnabled(provider) {
		suite.T().Log("cluster discovery is disabled, skipping member checks")

		return
	}

	nodename, err := safe.StateGetByID[*k8s.Nodename](nodeCtx, suite.Client.State(), k8s.NodenameID)
	suite.Require().NoError(err)

	memberID := nodename.TypedSpec().Nodename

	ctxs := []context.Context{nodeCtx}

	for _, other := range suite.DiscoverNodeInternalIPs(suite.ctx) {
		if serviceEnabled && other != node {
			ctxs = append(ctxs, client.WithNode(suite.ctx, other))

			break
		}
	}

	for _, ctx := range ctxs {
		rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), []resource.ID{memberID},
			func(m *cluster.Member, asrt *assert.Assertions) {
				asrt.Equal(expected, m.TypedSpec().Topology)
			})
	}
}

// assertNodeLabels waits for the Kubernetes node labels to match; an empty value means the label is absent.
func (suite *TopologySuite) assertNodeLabels(node string, expected map[string]string) {
	suite.EventuallyWithT(func(collect *assert.CollectT) {
		k8sNode, err := suite.GetK8sNodeByInternalIP(suite.ctx, node)
		if !assert.NoError(collect, err) {
			return
		}

		for key, value := range expected {
			actual, ok := k8sNode.Labels[key]

			if value == "" {
				assert.False(collect, ok, "label %q is still present", key)
			} else {
				assert.Equal(collect, value, actual, "label %q", key)
			}
		}
	}, 2*time.Minute, time.Second)
}

func init() {
	allSuites = append(allSuites, new(TopologySuite))
}
