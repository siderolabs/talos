// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cluster

//docgen:jsonschema

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"

	"github.com/siderolabs/gen/optional"
	"go.yaml.in/yaml/v4"

	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/internal/registry"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
	"github.com/siderolabs/talos/pkg/machinery/config/validation"
	"github.com/siderolabs/talos/pkg/machinery/labels"
)

// TopologyKind is a topology config document kind.
const TopologyKind = "TopologyConfig"

func init() {
	registry.Register(TopologyKind, func(version string) config.Document {
		switch version {
		case "v1alpha1": //nolint:goconst
			return &TopologyConfigV1Alpha1{}
		default:
			return nil
		}
	})
}

// Check interfaces.
var (
	_ config.TopologyConfig = &TopologyConfigV1Alpha1{}
	_ config.Validator      = &TopologyConfigV1Alpha1{}

	_ config.TopologySourceConfig = TopologySourceConfig{}
	_ config.TopologyStaticConfig = StaticTopologySourceConfig{}
)

// TopologyConfigV1Alpha1 is a config document to configure node topology.
//
//	description: |
//	  TopologyConfig is a config document to configure node topology.
//	examples:
//	  - value: exampleTopologyConfigV1Alpha1()
//	alias: TopologyConfig
//	schemaRoot: true
//	schemaMeta: v1alpha1/TopologyConfig
type TopologyConfigV1Alpha1 struct {
	meta.Meta `yaml:",inline"`

	//   description: |
	//     Label the Kubernetes node with the resolved region and zone
	//     (`topology.kubernetes.io/region` and `topology.kubernetes.io/zone`).
	//
	//     Disabled by default. Empty values are not applied, and labels set in the machine
	//     configuration take precedence.
	//
	//     Do not enable it if a cloud controller manager also manages these labels:
	//     both would update the same labels and may keep overwriting each other.
	TopologyLabelKubernetesNode *bool `yaml:"labelKubernetesNode,omitempty"`

	//   description: |
	//    Sources are used to configure the topology of the node.
	//
	//    Sources are evaluated in order, and the first source that resolves a topology is used.
	//    A config patch replaces the whole list, as appending would change the precedence.
	TopologySources []TopologySourceConfig `yaml:"source" merge:"replace"`
}

// TopologySourceConfig defines a source of topology configuration for a node.
type TopologySourceConfig struct {
	//   description: |
	//     Network topology source is used to configure the topology of the node based on network configuration.
	//   schema:
	//     type: object
	//     patternProperties:
	//       ".*":
	//         $ref: "#/$defs/cluster.StaticTopologySourceConfig"
	NetworkConfig TopologyNetworkConfig `yaml:"network,omitempty"`
	//   description: |
	//     Platform topology source is used to configure the topology of the node using platform configuration.
	PlatformConfig *PlatformTopologySourceConfig `yaml:"platform,omitempty"`
	//   description: |
	//     Static topology source is used to configure the topology of the node using static configuration.
	StaticConfig *StaticTopologySourceConfig `yaml:"static,omitempty"`
}

// TopologyNetworkConfig maps network prefixes to the topology of nodes with an address in them.
type TopologyNetworkConfig map[netip.Prefix]StaticTopologySourceConfig

// MarshalYAML implements yaml.Marshaler, emitting prefixes in a stable (lexical) order.
//
// YAML encoders can't order netip.Prefix keys, so map iteration order would leak into the output.
func (c TopologyNetworkConfig) MarshalYAML() (any, error) {
	node := &yaml.Node{Kind: yaml.MappingNode}

	for _, prefix := range slices.SortedFunc(maps.Keys(c), func(a, b netip.Prefix) int {
		return cmp.Compare(a.String(), b.String())
	}) {
		var key, value yaml.Node

		if err := key.Encode(prefix.String()); err != nil {
			return nil, err
		}

		if err := value.Encode(c[prefix]); err != nil {
			return nil, err
		}

		node.Content = append(node.Content, &key, &value)
	}

	return node, nil
}

// PlatformTopologySourceConfig defines a source of topology configuration using platform configuration.
// Must remain empty - it's a marker, the actual configuration is provided by the platform.
type PlatformTopologySourceConfig struct{}

// StaticTopologySourceConfig defines a source of topology configuration using static configuration.
type StaticTopologySourceConfig struct {
	//   description: |
	//     Provider defines the cloud provider for the cluster.
	TopologyProvider string `yaml:"provider"`
	//   description: |
	//     Region defines the cloud region for the cluster.
	TopologyRegion string `yaml:"region"`
	//   description: |
	//     Zone defines the cloud zone for the cluster.
	TopologyZone string `yaml:"zone"`
}

// NewTopologyConfigV1Alpha1 creates a new topology config document.
func NewTopologyConfigV1Alpha1() *TopologyConfigV1Alpha1 {
	return &TopologyConfigV1Alpha1{
		MetaKind:       TopologyKind,
		MetaAPIVersion: "v1alpha1",
	}
}

func exampleTopologyConfigV1Alpha1() *TopologyConfigV1Alpha1 {
	example := NewTopologyConfigV1Alpha1()
	example.TopologyLabelKubernetesNode = new(true)
	example.TopologySources = []TopologySourceConfig{
		{
			PlatformConfig: &PlatformTopologySourceConfig{},
		},
		{
			NetworkConfig: map[netip.Prefix]StaticTopologySourceConfig{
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
			StaticConfig: &StaticTopologySourceConfig{
				TopologyProvider: "baremetal",
				TopologyRegion:   "rack-2",
				TopologyZone:     "dell-sled-4",
			},
		},
	}

	return example
}

// TopologyConfigSignal implements config.TopologyConfig interface.
func (t *TopologyConfigV1Alpha1) TopologyConfigSignal() {}

// LabelKubernetesNode implements config.TopologyConfig interface.
func (t *TopologyConfigV1Alpha1) LabelKubernetesNode() optional.Optional[bool] {
	if t.TopologyLabelKubernetesNode == nil {
		return optional.None[bool]()
	}

	return optional.Some(*t.TopologyLabelKubernetesNode)
}

// SourceConfig implements config.TopologyConfig interface.
func (t *TopologyConfigV1Alpha1) SourceConfig() []config.TopologySourceConfig {
	sources := make([]config.TopologySourceConfig, 0, len(t.TopologySources))

	for _, source := range t.TopologySources {
		sources = append(sources, source)
	}

	return sources
}

// Clone implements config.Document interface.
func (t *TopologyConfigV1Alpha1) Clone() config.Document {
	return t.DeepCopy()
}

// Validate implements config.Validator interface.
func (t *TopologyConfigV1Alpha1) Validate(validation.RuntimeMode, ...validation.Option) ([]string, error) {
	var errs error

	for i, source := range t.TopologySources {
		errs = errors.Join(errs, source.validate(i))
	}

	return nil, errs
}

//nolint:gocyclo
func (s TopologySourceConfig) validate(i int) error {
	var (
		errs       error
		configured int
	)

	if len(s.NetworkConfig) > 0 {
		var previous netip.Prefix

		for _, prefix := range slices.SortedFunc(maps.Keys(s.NetworkConfig), netip.Prefix.Compare) {
			switch {
			case !prefix.IsValid():
				errs = errors.Join(errs, fmt.Errorf("source[%d]: invalid network prefix %q", i, prefix))
			case previous.Masked() == prefix.Masked():
				errs = errors.Join(errs, fmt.Errorf("source[%d]: duplicate network prefixes %q and %q", i, previous, prefix))
			case previous.Overlaps(prefix):
				errs = errors.Join(errs, fmt.Errorf("source[%d]: overlapping network prefixes %q and %q", i, previous, prefix))
			default:
				previous = prefix
			}

			if err := s.NetworkConfig[prefix].validate(); err != nil {
				errs = errors.Join(errs, fmt.Errorf("source[%d]: invalid static config for network prefix %q: %w", i, prefix, err))
			}
		}

		configured++
	}

	if s.PlatformConfig != nil {
		configured++
	}

	if s.StaticConfig != nil {
		if err := s.StaticConfig.validate(); err != nil {
			errs = errors.Join(errs, fmt.Errorf("source[%d]: invalid static config: %w", i, err))
		}

		configured++
	}

	if configured != 1 {
		errs = errors.Join(errs, fmt.Errorf("source[%d]: exactly one of network, platform, static must be configured", i))
	}

	return errs
}

// Network implements config.TopologySourceConfig interface.
func (s TopologySourceConfig) Network() map[netip.Prefix]config.TopologyStaticConfig {
	if len(s.NetworkConfig) == 0 {
		return nil
	}

	network := make(map[netip.Prefix]config.TopologyStaticConfig, len(s.NetworkConfig))

	for prefix, static := range s.NetworkConfig {
		network[prefix] = static
	}

	return network
}

// Platform implements config.TopologySourceConfig interface.
func (s TopologySourceConfig) Platform() bool {
	return s.PlatformConfig != nil
}

// Static implements config.TopologySourceConfig interface.
func (s TopologySourceConfig) Static() optional.Optional[config.TopologyStaticConfig] {
	if s.StaticConfig == nil {
		return optional.None[config.TopologyStaticConfig]()
	}

	return optional.Some[config.TopologyStaticConfig](*s.StaticConfig)
}

func (s StaticTopologySourceConfig) validate() error {
	var errs error

	if err := labels.ValidateLabelValue(s.TopologyProvider); err != nil {
		errs = errors.Join(errs, fmt.Errorf("invalid provider: %w", err))
	}

	if err := labels.ValidateLabelValue(s.TopologyRegion); err != nil {
		errs = errors.Join(errs, fmt.Errorf("invalid region: %w", err))
	}

	if err := labels.ValidateLabelValue(s.TopologyZone); err != nil {
		errs = errors.Join(errs, fmt.Errorf("invalid zone: %w", err))
	}

	return errs
}

// Provider implements config.TopologyStaticConfig interface.
func (s StaticTopologySourceConfig) Provider() string {
	return s.TopologyProvider
}

// Region implements config.TopologyStaticConfig interface.
func (s StaticTopologySourceConfig) Region() string {
	return s.TopologyRegion
}

// Zone implements config.TopologyStaticConfig interface.
func (s StaticTopologySourceConfig) Zone() string {
	return s.TopologyZone
}
