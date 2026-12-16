// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cluster

import (
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/meta"
	"github.com/cosi-project/runtime/pkg/resource/protobuf"
	"github.com/cosi-project/runtime/pkg/resource/typed"

	"github.com/siderolabs/talos/pkg/machinery/proto"
)

// NodeTopologyType is type of NodeTopology resource.
const NodeTopologyType = resource.Type("NodeTopologies.cluster.talos.dev")

// LocalNodeTopology is the resource ID for the local node NodeTopology.
const LocalNodeTopology = resource.ID("local")

// NodeTopology resource holds the resolved topology (provider, region, zone) of the local node.
type NodeTopology = typed.Resource[NodeTopologySpec, NodeTopologyExtension]

// NodeTopologySpec describes the node topology.
//
//gotagsrewrite:gen
type NodeTopologySpec struct {
	Provider            string `yaml:"provider" protobuf:"1"`
	Region              string `yaml:"region" protobuf:"2"`
	Zone                string `yaml:"zone" protobuf:"3"`
	LabelKubernetesNode bool   `yaml:"labelKubernetesNode" protobuf:"4"`
}

// NewNodeTopology initializes a NodeTopology resource.
func NewNodeTopology() *NodeTopology {
	return typed.NewResource[NodeTopologySpec, NodeTopologyExtension](
		resource.NewMetadata(NamespaceName, NodeTopologyType, LocalNodeTopology, resource.VersionUndefined),
		NodeTopologySpec{},
	)
}

// NodeTopologyExtension provides auxiliary methods for NodeTopology.
type NodeTopologyExtension struct{}

// ResourceDefinition implements [typed.Extension] interface.
func (NodeTopologyExtension) ResourceDefinition() meta.ResourceDefinitionSpec {
	return meta.ResourceDefinitionSpec{
		Type:             NodeTopologyType,
		Aliases:          []resource.Type{},
		DefaultNamespace: NamespaceName,
		PrintColumns: []meta.PrintColumn{
			{
				Name:     "Provider",
				JSONPath: `{.provider}`,
			},
			{
				Name:     "Region",
				JSONPath: `{.region}`,
			},
			{
				Name:     "Zone",
				JSONPath: `{.zone}`,
			},
		},
	}
}

func init() {
	proto.RegisterDefaultTypes()

	err := protobuf.RegisterDynamic[NodeTopologySpec](NodeTopologyType, &NodeTopology{})
	if err != nil {
		panic(err)
	}
}
