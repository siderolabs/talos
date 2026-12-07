// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package runtime

import (
	"net/netip"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/meta"
	"github.com/cosi-project/runtime/pkg/resource/protobuf"
	"github.com/cosi-project/runtime/pkg/resource/typed"

	"github.com/siderolabs/talos/pkg/machinery/proto"
)

// TrustdServiceConfigType is type of TrustdServiceConfig resource.
const TrustdServiceConfigType = resource.Type("TrustdServiceConfigs.runtime.talos.dev")

// TrustdServiceConfig resource holds configuration for Talos trustd service.
type TrustdServiceConfig = typed.Resource[TrustdServiceConfigSpec, TrustdServiceConfigExtension]

// TrustdServiceConfigID is a resource ID for TrustdServiceConfig.
const TrustdServiceConfigID resource.ID = "trustd"

// TrustdServiceConfigSpec describes configuration for Talos trustd service.
//
//gotagsrewrite:gen
type TrustdServiceConfigSpec struct {
	// ListenAddresses is the list of IP addresses (without a port) trustd listens on.
	//
	// trustd listens on the fixed trustd port on each of the addresses.
	// The list is derived from the routed node addresses, so it never contains SideroLink addresses,
	// which allows other services (e.g. Omni) to use the trustd port on the SideroLink addresses.
	ListenAddresses []netip.Addr `yaml:"listenAddresses" protobuf:"1"`
}

// NewTrustdServiceConfig initializes a TrustdServiceConfig resource.
func NewTrustdServiceConfig() *TrustdServiceConfig {
	return typed.NewResource[TrustdServiceConfigSpec, TrustdServiceConfigExtension](
		resource.NewMetadata(NamespaceName, TrustdServiceConfigType, TrustdServiceConfigID, resource.VersionUndefined),
		TrustdServiceConfigSpec{},
	)
}

// TrustdServiceConfigExtension is auxiliary resource data for TrustdServiceConfig.
type TrustdServiceConfigExtension struct{}

// ResourceDefinition implements meta.ResourceDefinitionProvider interface.
func (TrustdServiceConfigExtension) ResourceDefinition() meta.ResourceDefinitionSpec {
	return meta.ResourceDefinitionSpec{
		Type:             TrustdServiceConfigType,
		Aliases:          []resource.Type{},
		DefaultNamespace: NamespaceName,
	}
}

func init() {
	proto.RegisterDefaultTypes()

	err := protobuf.RegisterDynamic[TrustdServiceConfigSpec](TrustdServiceConfigType, &TrustdServiceConfig{})
	if err != nil {
		panic(err)
	}
}
