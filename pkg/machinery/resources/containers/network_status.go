// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers

import (
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/meta"
	"github.com/cosi-project/runtime/pkg/resource/protobuf"
	"github.com/cosi-project/runtime/pkg/resource/typed"

	"github.com/siderolabs/talos/pkg/machinery/proto"
)

// ContainerNetworkStatusType is type of ContainerNetworkStatus resource.
const ContainerNetworkStatusType = resource.Type("ContainerNetworkStatuses.containers.talos.dev")

// ContainerNetworkStatus resource reports whether the host side of a container's network is ready.
//
// The ID is the container name.
type ContainerNetworkStatus = typed.Resource[ContainerNetworkStatusSpec, ContainerNetworkStatusExtension]

// ContainerNetworkStatusSpec is the spec for ContainerNetworkStatus.
//
//gotagsrewrite:gen
type ContainerNetworkStatusSpec struct {
	// Ready is true once every host link the container's interfaces connect to is ready.
	Ready bool `yaml:"ready" protobuf:"1"`
	// Links are the host links that were checked, in interface order.
	//
	// Readers compare them against the spec's interfaces to tell whether the status is stale.
	Links []string `yaml:"links,omitempty" protobuf:"2"`
	// WaitingFor lists the links that are not ready yet, e.g. "link: br0".
	WaitingFor []string `yaml:"waitingFor,omitempty" protobuf:"3"`
}

// NewContainerNetworkStatus initializes a ContainerNetworkStatus resource.
func NewContainerNetworkStatus(namespace resource.Namespace, id resource.ID) *ContainerNetworkStatus {
	return typed.NewResource[ContainerNetworkStatusSpec, ContainerNetworkStatusExtension](
		resource.NewMetadata(namespace, ContainerNetworkStatusType, id, resource.VersionUndefined),
		ContainerNetworkStatusSpec{},
	)
}

// ContainerNetworkStatusExtension is auxiliary resource data for ContainerNetworkStatus.
type ContainerNetworkStatusExtension struct{}

// ResourceDefinition implements meta.ResourceDefinitionProvider interface.
func (ContainerNetworkStatusExtension) ResourceDefinition() meta.ResourceDefinitionSpec {
	return meta.ResourceDefinitionSpec{
		Type:             ContainerNetworkStatusType,
		Aliases:          []resource.Type{"containernetworkstatus", "containernetworkstatuses"},
		DefaultNamespace: NamespaceName,
		PrintColumns: []meta.PrintColumn{
			{
				Name:     "Ready",
				JSONPath: `{.ready}`,
			},
			{
				Name:     "Waiting For",
				JSONPath: `{.waitingFor}`,
			},
		},
	}
}

func init() {
	proto.RegisterDefaultTypes()

	err := protobuf.RegisterDynamic(ContainerNetworkStatusType, &ContainerNetworkStatus{})
	if err != nil {
		panic(err)
	}
}
