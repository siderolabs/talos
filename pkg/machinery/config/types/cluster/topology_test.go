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
	cfg.TopologyLabelKubernetesNode = new(true)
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
	left.TopologyLabelKubernetesNode = new(false)

	right := cluster.NewTopologyConfigV1Alpha1()
	right.TopologyLabelKubernetesNode = new(true)
	right.TopologySources = []cluster.TopologySourceConfig{
		{StaticConfig: &cluster.StaticTopologySourceConfig{TopologyProvider: "patched", TopologyRegion: "r", TopologyZone: "z"}},
	}

	require.NoError(t, merge.Merge(left, right))

	// sources are an ordered precedence list: the patch replaces it instead of appending
	assert.Equal(t, right.TopologySources, left.TopologySources)
	assert.True(t, *left.TopologyLabelKubernetesNode)
}

//nolint:gocyclo
func FuzzTopologyNetworkPrefixes(f *testing.F) {
	seed := func(prefixes ...string) {
		var data []byte

		for _, raw := range prefixes {
			prefix := netip.MustParsePrefix(raw)
			data = append(data, byte(prefix.Addr().BitLen()), byte(prefix.Bits()))
			data = append(data, prefix.Addr().AsSlice()...)
		}

		f.Add(data)
	}

	seed("10.0.0.0/25", "10.0.0.128/25", "2001:db8::/64")
	seed("10.1.0.0/16", "10.2.0.0/16", "10.0.0.0/8")
	seed("10.0.0.1/24", "10.0.0.254/24")
	seed("2001:db8::1/64", "2001:db8::/64")
	seed("::/0", "0.0.0.0/0", "::1/128")

	f.Fuzz(func(t *testing.T, data []byte) {
		network := cluster.TopologyNetworkConfig{}
		overlaps := false

		for count := 0; count < 32 && len(data) >= 6; count++ {
			size := 4
			if data[0] >= 128 {
				size = 16
			}

			if len(data) < size+2 {
				break
			}

			addr, _ := netip.AddrFromSlice(data[2 : size+2])
			prefix := netip.PrefixFrom(addr, int(data[1])%(addr.BitLen()+1))
			data = data[size+2:]

			for other := range network {
				if prefix != other && (prefix.Contains(other.Addr()) || other.Contains(prefix.Addr())) {
					overlaps = true
				}
			}

			network[prefix] = cluster.StaticTopologySourceConfig{}
		}

		cfg := cluster.NewTopologyConfigV1Alpha1()
		cfg.TopologySources = []cluster.TopologySourceConfig{{NetworkConfig: network}}

		_, err := cfg.Validate(validationMode{})
		if (err != nil) != (len(network) == 0 || overlaps) {
			t.Fatalf("network %v: overlaps=%t, validation error=%v", network, overlaps, err)
		}
	})
}

func TestTopologyConfigValidate(t *testing.T) {
	t.Parallel()

	withPrefixes := func(prefixes ...string) func() *cluster.TopologyConfigV1Alpha1 {
		return func() *cluster.TopologyConfigV1Alpha1 {
			network := cluster.TopologyNetworkConfig{}
			for _, prefix := range prefixes {
				network[netip.MustParsePrefix(prefix)] = cluster.StaticTopologySourceConfig{}
			}

			cfg := cluster.NewTopologyConfigV1Alpha1()
			cfg.TopologySources = []cluster.TopologySourceConfig{{NetworkConfig: network}}

			return cfg
		}
	}

	tests := []struct {
		name          string
		cfg           func() *cluster.TopologyConfigV1Alpha1
		expectedError string
	}{
		{
			name:          "empty network source",
			cfg:           withPrefixes(),
			expectedError: "source[0]: exactly one of network, platform, static must be configured",
		},
		{
			name: "invalid prefix alongside a valid network",
			cfg: func() *cluster.TopologyConfigV1Alpha1 {
				cfg := exampleTopologyConfig()
				cfg.TopologySources[1].NetworkConfig[netip.Prefix{}] = cluster.StaticTopologySourceConfig{}

				return cfg
			},
			expectedError: `source[1]: invalid network prefix "invalid Prefix"`,
		},
		{
			name: "disjoint networks with host bits",
			cfg:  withPrefixes("10.0.0.127/25", "10.0.0.129/25"),
		},
		{
			name: "host immediately outside each subnet boundary",
			cfg:  withPrefixes("10.0.0.63/32", "10.0.0.64/26", "10.0.0.128/32"),
		},
		{
			name:          "unmasked parent sorts before its first host",
			cfg:           withPrefixes("10.0.0.255/24", "10.0.0.0/32"),
			expectedError: `source[0]: overlapping network prefixes "10.0.0.255/24" and "10.0.0.0/32"`,
		},
		{
			name: "independent conflicts in both address families",
			cfg:  withPrefixes("2001:db8::1/64", "10.1.0.0/16", "2001:db8::/64", "10.0.0.0/8"),
			expectedError: `source[0]: overlapping network prefixes "10.0.0.0/8" and "10.1.0.0/16"` + "\n" +
				`source[0]: duplicate network prefixes "2001:db8::/64" and "2001:db8::1/64"`,
		},
		{
			name: "overlap and invalid label in the second source",
			cfg: func() *cluster.TopologyConfigV1Alpha1 {
				cfg := exampleTopologyConfig()
				cfg.TopologySources[1].NetworkConfig[netip.MustParsePrefix("172.21.1.0/24")] = cluster.StaticTopologySourceConfig{TopologyZone: "bad zone"}

				return cfg
			},
			expectedError: `source[1]: overlapping network prefixes "172.21.0.0/16" and "172.21.1.0/24"` + "\n" +
				`source[1]: invalid static config for network prefix "172.21.1.0/24": invalid zone: label value "bad zone" is invalid`,
		},
		{
			name: "adjacent IPv4 subnets",
			cfg:  withPrefixes("10.0.0.0/25", "10.0.0.128/25"),
		},
		{
			name: "disjoint IPv6 networks",
			cfg:  withPrefixes("2001:db8:1::/48", "2001:db8:2::/64"),
		},
		{
			name: "IPv4 and IPv6 default routes",
			cfg:  withPrefixes("0.0.0.0/0", "::/0"),
		},
		{
			name:          "duplicate IPv4 network with different host bits",
			cfg:           withPrefixes("10.0.0.254/24", "10.0.0.1/24"),
			expectedError: `source[0]: duplicate network prefixes "10.0.0.1/24" and "10.0.0.254/24"`,
		},
		{
			name:          "duplicate IPv6 network with host bits",
			cfg:           withPrefixes("2001:db8::/64", "2001:db8::1/64"),
			expectedError: `source[0]: duplicate network prefixes "2001:db8::/64" and "2001:db8::1/64"`,
		},
		{
			name:          "nested networks with the same base address",
			cfg:           withPrefixes("10.0.0.0/24", "10.0.0.0/8"),
			expectedError: `source[0]: overlapping network prefixes "10.0.0.0/8" and "10.0.0.0/24"`,
		},
		{
			name:          "IPv6 host inside a subnet",
			cfg:           withPrefixes("2001:db8::/64", "2001:db8::abcd/128"),
			expectedError: `source[0]: overlapping network prefixes "2001:db8::/64" and "2001:db8::abcd/128"`,
		},
		{
			name: "two disjoint subnets inside one parent",
			cfg:  withPrefixes("10.2.0.0/16", "10.0.0.0/8", "10.1.0.0/16"),
			expectedError: `source[0]: overlapping network prefixes "10.0.0.0/8" and "10.1.0.0/16"` + "\n" +
				`source[0]: overlapping network prefixes "10.0.0.0/8" and "10.2.0.0/16"`,
		},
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
	}

	for _, test := range tests {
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
