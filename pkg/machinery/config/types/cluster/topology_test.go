// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cluster_test

import (
	_ "embed"
	"net/netip"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/machinery/config/configloader"
	"github.com/siderolabs/talos/pkg/machinery/config/encoder"
	"github.com/siderolabs/talos/pkg/machinery/config/merge"
	"github.com/siderolabs/talos/pkg/machinery/config/types/cluster"
)

//go:embed testdata/topologyconfig.yaml
var expectedTopologyConfigDocument []byte

func exampleTopologyConfig() *cluster.TopologyConfigV1Alpha1 {
	cfg := cluster.NewTopologyConfigV1Alpha1()
	cfg.TopologyLabelKubernetesNode = true
	cfg.TopologySources = []cluster.TopologySourceConfig{
		{
			PlatformConfig: &cluster.PlatformTopologySourceConfig{},
		},
		{
			NetworkConfig: map[netip.Prefix]cluster.StaticTopologySourceConfig{
				netip.MustParsePrefix("172.20.0.0/16"): {
					TopologyProvider: "talos-director",
					TopologyRegion:   "us-lax-1",
					TopologyZone:     "us-lax-1a",
				},
				netip.MustParsePrefix("172.21.0.0/16"): {
					TopologyProvider: "talos-director",
					TopologyRegion:   "us-lax-1",
					TopologyZone:     "us-lax-1b",
				},
			},
		},
		{
			StaticConfig: &cluster.StaticTopologySourceConfig{
				TopologyProvider: "baremetal",
				TopologyRegion:   "rack-2",
				TopologyZone:     "dell-sled-4",
			},
		},
	}

	return cfg
}

func TestTopologyConfigMarshalStability(t *testing.T) {
	t.Parallel()

	marshaled, err := encoder.NewEncoder(exampleTopologyConfig(), encoder.WithComments(encoder.CommentsDisabled)).Encode()
	require.NoError(t, err)

	t.Log(string(marshaled))

	assert.Equal(t, expectedTopologyConfigDocument, marshaled)
}

func TestTopologyConfigUnmarshal(t *testing.T) {
	t.Parallel()

	provider, err := configloader.NewFromBytes(expectedTopologyConfigDocument)
	require.NoError(t, err)

	docs := provider.Documents()
	require.Len(t, docs, 1)

	assert.Equal(t, exampleTopologyConfig(), docs[0])

	topology := provider.TopologyConfig()
	require.NotNil(t, topology)

	sources := topology.SourceConfig()
	require.Len(t, sources, 3)

	assert.True(t, sources[0].Platform())
	assert.Empty(t, sources[0].Network())
	assert.False(t, sources[0].Static().IsPresent())

	assert.False(t, sources[1].Platform())
	assert.False(t, sources[1].Static().IsPresent())
	require.Len(t, sources[1].Network(), 2)

	network1 := sources[1].Network()[netip.MustParsePrefix("172.20.0.0/16")]
	require.NotNil(t, network1)
	assert.Equal(t, "talos-director", network1.Provider())
	assert.Equal(t, "us-lax-1", network1.Region())
	assert.Equal(t, "us-lax-1a", network1.Zone())

	network2 := sources[1].Network()[netip.MustParsePrefix("172.21.0.0/16")]
	require.NotNil(t, network2)
	assert.Equal(t, "talos-director", network2.Provider())
	assert.Equal(t, "us-lax-1", network2.Region())
	assert.Equal(t, "us-lax-1b", network2.Zone())

	assert.False(t, sources[2].Platform())
	assert.Empty(t, sources[2].Network())

	static, ok := sources[2].Static().Get()
	require.True(t, ok)
	assert.Equal(t, "baremetal", static.Provider())
	assert.Equal(t, "rack-2", static.Region())
	assert.Equal(t, "dell-sled-4", static.Zone())
}

func TestTopologyConfigMerge(t *testing.T) {
	t.Parallel()

	left := exampleTopologyConfig()
	left.TopologyLabelKubernetesNode = false

	right := cluster.NewTopologyConfigV1Alpha1()
	right.TopologyLabelKubernetesNode = true
	right.TopologySources = []cluster.TopologySourceConfig{
		{StaticConfig: &cluster.StaticTopologySourceConfig{TopologyProvider: "patched", TopologyRegion: "r", TopologyZone: "z"}},
	}

	require.NoError(t, merge.Merge(left, right))

	// sources are an ordered precedence list: the patch replaces it instead of appending
	assert.Equal(t, right.TopologySources, left.TopologySources)
	assert.True(t, left.TopologyLabelKubernetesNode)
}

func TestTopologyConfigValidate(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string
		cfg  func() *cluster.TopologyConfigV1Alpha1

		expectedError string
	}{
		{
			name: "empty",
			cfg:  cluster.NewTopologyConfigV1Alpha1,
		},
		{
			name: "valid",
			cfg:  exampleTopologyConfig,
		},
		{
			name: "no source",
			cfg: func() *cluster.TopologyConfigV1Alpha1 {
				cfg := cluster.NewTopologyConfigV1Alpha1()
				cfg.TopologySources = []cluster.TopologySourceConfig{{}}

				return cfg
			},
			expectedError: "source[0]: exactly one of network, platform, static must be configured",
		},
		{
			name: "multiple sources",
			cfg: func() *cluster.TopologyConfigV1Alpha1 {
				cfg := cluster.NewTopologyConfigV1Alpha1()
				cfg.TopologySources = []cluster.TopologySourceConfig{
					{PlatformConfig: &cluster.PlatformTopologySourceConfig{}},
					{
						PlatformConfig: &cluster.PlatformTopologySourceConfig{},
						NetworkConfig: map[netip.Prefix]cluster.StaticTopologySourceConfig{
							netip.MustParsePrefix("10.0.0.0/8"): {TopologyZone: "a"},
						},
					},
				}

				return cfg
			},
			expectedError: "source[1]: exactly one of network, platform, static must be configured",
		},
		{
			name: "empty static values",
			cfg: func() *cluster.TopologyConfigV1Alpha1 {
				cfg := cluster.NewTopologyConfigV1Alpha1()
				cfg.TopologySources = []cluster.TopologySourceConfig{
					{StaticConfig: &cluster.StaticTopologySourceConfig{}},
				}

				return cfg
			},
		},
		{
			name: "invalid static value",
			cfg: func() *cluster.TopologyConfigV1Alpha1 {
				cfg := cluster.NewTopologyConfigV1Alpha1()
				cfg.TopologySources = []cluster.TopologySourceConfig{
					{StaticConfig: &cluster.StaticTopologySourceConfig{TopologyZone: "rack 1"}},
				}

				return cfg
			},
			expectedError: `source[0]: invalid static config: invalid zone: label value "rack 1" is invalid`,
		},
		{
			name: "static value too long",
			cfg: func() *cluster.TopologyConfigV1Alpha1 {
				cfg := cluster.NewTopologyConfigV1Alpha1()
				cfg.TopologySources = []cluster.TopologySourceConfig{
					{StaticConfig: &cluster.StaticTopologySourceConfig{TopologyRegion: strings.Repeat("a", 64)}},
				}

				return cfg
			},
			expectedError: `source[0]: invalid static config: invalid region: label value length exceeds limit of 63: "` + strings.Repeat("a", 64) + `"`,
		},
		{
			name: "invalid network value",
			cfg: func() *cluster.TopologyConfigV1Alpha1 {
				cfg := cluster.NewTopologyConfigV1Alpha1()
				cfg.TopologySources = []cluster.TopologySourceConfig{
					{PlatformConfig: &cluster.PlatformTopologySourceConfig{}},
					{NetworkConfig: map[netip.Prefix]cluster.StaticTopologySourceConfig{
						netip.MustParsePrefix("10.0.0.0/8"): {TopologyProvider: "-bad"},
					}},
				}

				return cfg
			},
			expectedError: `source[1]: invalid static config for network prefix "10.0.0.0/8": invalid provider: label value "-bad" is invalid`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			warnings, err := test.cfg().Validate(validationMode{})
			assert.Nil(t, warnings)

			if test.expectedError != "" {
				assert.EqualError(t, err, test.expectedError)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
