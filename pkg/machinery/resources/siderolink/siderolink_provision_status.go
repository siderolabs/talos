// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package siderolink

import (
	"net/netip"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/meta"
	"github.com/cosi-project/runtime/pkg/resource/protobuf"
	"github.com/cosi-project/runtime/pkg/resource/typed"

	"github.com/siderolabs/talos/pkg/machinery/proto"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
)

// ProvisionStatusType is type of ProvisionStatus resource.
const ProvisionStatusType = resource.Type("SiderolinkProvisionStatuses.siderolink.talos.dev")

// ProvisionStatusID the singleton provision status resource ID.
const ProvisionStatusID = resource.ID("siderolink-provision-status")

// ProvisionStatus resource holds the result of the SideroLink provisioning.
type ProvisionStatus = typed.Resource[ProvisionStatusSpec, ProvisionStatusExtension]

// ProvisionStatusSpec describes the result of the SideroLink provisioning.
//
//gotagsrewrite:gen
type ProvisionStatusSpec struct {
	// LinkName is the name of the SideroLink interface.
	LinkName string `yaml:"linkName" protobuf:"1"`
	// NodeAddress is the address of the node on the SideroLink interface.
	NodeAddress netip.Prefix `yaml:"nodeAddress" protobuf:"2"`
	// GRPCTunnel is true if the Wireguard-over-GRPC tunnel is being used.
	GRPCTunnel bool `yaml:"grpcTunnel" protobuf:"3"`
}

// NewProvisionStatus initializes a ProvisionStatus resource.
func NewProvisionStatus() *ProvisionStatus {
	return typed.NewResource[ProvisionStatusSpec, ProvisionStatusExtension](
		resource.NewMetadata(config.NamespaceName, ProvisionStatusType, ProvisionStatusID, resource.VersionUndefined),
		ProvisionStatusSpec{},
	)
}

// ProvisionStatusExtension provides auxiliary methods for ProvisionStatus.
type ProvisionStatusExtension struct{}

// ResourceDefinition implements [typed.Extension] interface.
func (ProvisionStatusExtension) ResourceDefinition() meta.ResourceDefinitionSpec {
	return meta.ResourceDefinitionSpec{
		Type:             ProvisionStatusType,
		Aliases:          []resource.Type{},
		DefaultNamespace: config.NamespaceName,
		PrintColumns: []meta.PrintColumn{
			{
				Name:     "Link name",
				JSONPath: `{.linkName}`,
			},
			{
				Name:     "Node address",
				JSONPath: `{.nodeAddress}`,
			},
			{
				Name:     "GRPC Tunnel",
				JSONPath: `{.grpcTunnel}`,
			},
		},
	}
}

func init() {
	proto.RegisterDefaultTypes()

	err := protobuf.RegisterDynamic[ProvisionStatusSpec](ProvisionStatusType, &ProvisionStatus{})
	if err != nil {
		panic(err)
	}
}
