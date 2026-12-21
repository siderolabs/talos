// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package network

import (
	"net/netip"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/meta"
	"github.com/cosi-project/runtime/pkg/resource/protobuf"
	"github.com/cosi-project/runtime/pkg/resource/typed"

	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
	"github.com/siderolabs/talos/pkg/machinery/proto"
	"github.com/siderolabs/talos/pkg/machinery/redactable"
)

// OperatorSpecType is type of OperatorSpec resource.
const OperatorSpecType = resource.Type("OperatorSpecs.net.talos.dev")

// OperatorSpec resource holds operator specification.
type OperatorSpec = typed.Resource[OperatorSpecSpec, OperatorSpecExtension]

// OperatorSpecSpec describes operator specification.
//
//gotagsrewrite:gen
//redactgen:gen
type OperatorSpecSpec struct {
	Operator  Operator `yaml:"operator" protobuf:"1"`
	LinkName  string   `yaml:"linkName" protobuf:"2"`
	RequireUp bool     `yaml:"requireUp" protobuf:"3"`

	DHCP4      DHCP4OperatorSpec      `yaml:"dhcp4,omitempty" protobuf:"4"`
	DHCP6      DHCP6OperatorSpec      `yaml:"dhcp6,omitempty" protobuf:"5"`
	VIP        VIPOperatorSpec        `yaml:"vip,omitempty" protobuf:"6"`
	AnycastVIP AnycastVIPOperatorSpec `yaml:"anycastVIP,omitempty" protobuf:"9"`
	LLDP       LLDPOperatorSpec       `yaml:"lldp,omitempty" protobuf:"8"`

	ConfigLayer ConfigLayer `yaml:"layer" protobuf:"7"`
}

// Equal implements equality check for OperatorSpecSpec.
func (spec OperatorSpecSpec) Equal(other OperatorSpecSpec) bool {
	// config layer is not important for equality check
	spec.ConfigLayer = other.ConfigLayer

	return spec == other
}

// LLDPOperatorSpec describes LLDP operator options.
//
//gotagsrewrite:gen
type LLDPOperatorSpec struct {
	// LinkIndex is the kernel index of the link the operator listens on.
	//
	// The packet socket is bound to the interface when it is opened, so a device replaced under the
	// same name has to be picked up as a different operator instance.
	LinkIndex uint32 `yaml:"linkIndex" protobuf:"1"`
}

// ClientIdentifierSpec is a shared DHCP4/DHCP6 client identifier spec.
//
//gotagsrewrite:gen
type ClientIdentifierSpec struct {
	ClientIdentifier nethelpers.ClientIdentifier `yaml:"clientIdentifier" protobuf:"1"`
	DUIDRawHex       string                      `yaml:"duidRawHex,omitempty" protobuf:"2"`
}

// DHCP4OperatorSpec describes DHCP4 operator options.
//
//gotagsrewrite:gen
type DHCP4OperatorSpec struct {
	RouteMetric         uint32               `yaml:"routeMetric" protobuf:"1"`
	SkipHostnameRequest bool                 `yaml:"skipHostnameRequest,omitempty" protobuf:"2"`
	ClientIdentifier    ClientIdentifierSpec `yaml:"clientIdentifier,omitempty" protobuf:"3"`
	SkipRoutes          bool                 `yaml:"skipRoutes,omitempty" protobuf:"4"`
}

// DHCP6OperatorSpec describes DHCP6 operator options.
//
//gotagsrewrite:gen
type DHCP6OperatorSpec struct {
	RouteMetric         uint32               `yaml:"routeMetric" protobuf:"2"`
	SkipHostnameRequest bool                 `yaml:"skipHostnameRequest,omitempty" protobuf:"3"`
	ClientIdentifier    ClientIdentifierSpec `yaml:"clientIdentifier,omitempty" protobuf:"4"`
}

// VIPOperatorSpec describes virtual IP operator options.
//
//gotagsrewrite:gen
type VIPOperatorSpec struct {
	IP            netip.Addr `yaml:"ip" protobuf:"1"`
	GratuitousARP bool       `yaml:"gratuitousARP" protobuf:"2"`

	EquinixMetal VIPEquinixMetalSpec `yaml:"equinixMetal,omitempty" protobuf:"3"`
	HCloud       VIPHCloudSpec       `yaml:"hcloud,omitempty" protobuf:"4"`
}

// AnycastVIPOperatorSpec describes anycast virtual IP operator options.
//
//gotagsrewrite:gen
type AnycastVIPOperatorSpec struct {
	IP netip.Addr `yaml:"ip" protobuf:"1"`
}

// VIPEquinixMetalSpec describes virtual (elastic) IP settings for Equinix Metal.
//
//gotagsrewrite:gen
type VIPEquinixMetalSpec struct {
	ProjectID string `yaml:"projectID" protobuf:"1"`
	DeviceID  string `yaml:"deviceID" protobuf:"2"`
	APIToken  string `yaml:"apiToken" protobuf:"3" redact:"replace"`
}

// VIPHCloudSpec describes virtual (elastic) IP settings for Hetzner Cloud.
//
//gotagsrewrite:gen
type VIPHCloudSpec struct {
	DeviceID  int64  `yaml:"deviceID" protobuf:"1"`
	NetworkID int64  `yaml:"networkID" protobuf:"2"`
	APIToken  string `yaml:"apiToken" protobuf:"3" redact:"replace"`
}

// NewOperatorSpec initializes a OperatorSpec resource.
func NewOperatorSpec(namespace resource.Namespace, id resource.ID) *OperatorSpec {
	return typed.NewResource[OperatorSpecSpec, OperatorSpecExtension](
		resource.NewMetadata(namespace, OperatorSpecType, id, resource.VersionUndefined),
		OperatorSpecSpec{},
	)
}

// OperatorSpecExtension provides auxiliary methods for OperatorSpec.
type OperatorSpecExtension struct{}

// ResourceDefinition implements [typed.Extension] interface.
func (OperatorSpecExtension) ResourceDefinition() meta.ResourceDefinitionSpec {
	return meta.ResourceDefinitionSpec{
		Type:             OperatorSpecType,
		Aliases:          []resource.Type{},
		DefaultNamespace: NamespaceName,
		PrintColumns:     []meta.PrintColumn{},
		Sensitivity:      meta.Sensitive,
	}
}

func init() {
	proto.RegisterDefaultTypes()

	err := protobuf.RegisterDynamic[OperatorSpecSpec](OperatorSpecType, &OperatorSpec{})
	if err != nil {
		panic(err)
	}

	// the spec is sensitive, but it is safe to be read in the redacted form
	redactable.Register[OperatorSpecSpec, OperatorSpecExtension]()
}
