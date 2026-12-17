// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package network

//docgen:jsonschema

import (
	"errors"
	"fmt"
	"net/netip"

	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/internal/registry"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
	"github.com/siderolabs/talos/pkg/machinery/config/validation"
)

// AnycastVIPKind is an AnycastVIP config document kind.
const AnycastVIPKind = "AnycastVIPConfig"

func init() {
	registry.Register(AnycastVIPKind, func(version string) config.Document {
		switch version {
		case "v1alpha1": //nolint:goconst
			return &AnycastVIPConfigV1Alpha1{}
		default:
			return nil
		}
	})
}

// Check interfaces.
var (
	_ config.NetworkAnycastVIPConfig = &AnycastVIPConfigV1Alpha1{}
	_ config.NamedDocument           = &AnycastVIPConfigV1Alpha1{}
	_ config.Validator               = &AnycastVIPConfigV1Alpha1{}
)

// AnycastVIPConfigV1Alpha1 is a config document to configure an anycast virtual IP for the Kubernetes API server.
//
//	description: |
//	 Anycast virtual IP configuration should be used only on controlplane nodes to provide a virtual IP for the Kubernetes API server.
//	 It requires the network to accept route announcements from the nodes (e.g. BGP peering with the upstream routers),
//	 and works on Layer 3 (routed) networks without a shared Layer 2 segment.
//	 Any other use cases are not supported and may lead to unexpected behavior.
//	 The virtual IP is assigned on every controlplane node at the same time (no leader election),
//	 but only while the local Kubernetes API server is healthy; it is removed when the API server becomes unhealthy.
//	 The address is assigned as a host address (/32 for IPv4, /128 for IPv6) to the specified link.
//	 To announce the virtual IP to the network, the link should be advertised with a routing protocol, e.g. via `BGPInstanceConfig` `advertise` field.
//	 The virtual IP is never used as the node address (e.g. for etcd, kubelet, or discovery).
//	examples:
//	  - value: exampleAnycastVIPConfigV1Alpha1()
//	alias: AnycastVIPConfig
//	schemaRoot: true
//	schemaMeta: v1alpha1/AnycastVIPConfig
type AnycastVIPConfigV1Alpha1 struct {
	meta.Meta `yaml:",inline"`

	//   description: |
	//    IP address to be assigned as an anycast VIP.
	//
	//   examples:
	//    - value: >
	//       "10.3.4.5"
	//    - value: >
	//       "fd00::5"
	//   schemaRequired: true
	MetaName string `yaml:"name"`
	//   description: |
	//     Name of the link to assign the VIP to.
	//
	//     Usually this is a loopback (`lo`) or a dummy link which is advertised by the routing protocol.
	//   examples:
	//    - value: >
	//       "lo"
	//    - value: >
	//       "dummy0"
	//   schemaRequired: true
	LinkName string `yaml:"link"`
}

// NewAnycastVIPConfigV1Alpha1 creates a new AnycastVIPConfig config document.
func NewAnycastVIPConfigV1Alpha1(name string) *AnycastVIPConfigV1Alpha1 {
	return &AnycastVIPConfigV1Alpha1{
		MetaKind:       AnycastVIPKind,
		MetaAPIVersion: "v1alpha1",
		MetaName:       name,
	}
}

func exampleAnycastVIPConfigV1Alpha1() *AnycastVIPConfigV1Alpha1 {
	cfg := NewAnycastVIPConfigV1Alpha1("10.3.4.5")
	cfg.LinkName = "lo"

	return cfg
}

// Clone implements config.Document interface.
func (s *AnycastVIPConfigV1Alpha1) Clone() config.Document {
	return s.DeepCopy()
}

// Name implements config.NamedDocument interface.
func (s *AnycastVIPConfigV1Alpha1) Name() string {
	return s.MetaName
}

// Validate implements config.Validator interface.
func (s *AnycastVIPConfigV1Alpha1) Validate(validation.RuntimeMode, ...validation.Option) ([]string, error) {
	var (
		errs     error
		warnings []string
	)

	if s.MetaName == "" {
		errs = errors.Join(errs, errors.New("name must be specified"))
	} else if addr, err := netip.ParseAddr(s.MetaName); err != nil {
		errs = errors.Join(errs, fmt.Errorf("name must be a valid IP address: %w", err))
	} else if !addr.IsGlobalUnicast() {
		errs = errors.Join(errs, fmt.Errorf("name must be a global unicast IP address: %s", addr))
	}

	if s.LinkName == "" {
		errs = errors.Join(errs, errors.New("link must be specified"))
	}

	return warnings, errs
}

// Link implements config.NetworkAnycastVIPConfig interface.
func (s *AnycastVIPConfigV1Alpha1) Link() string {
	return s.LinkName
}

// Address implements config.NetworkAnycastVIPConfig interface.
func (s *AnycastVIPConfigV1Alpha1) Address() netip.Addr {
	addr, _ := netip.ParseAddr(s.MetaName) //nolint:errcheck // already validated

	return addr
}

// AnycastVIPConfig implements config.NetworkAnycastVIPConfig interface.
func (s *AnycastVIPConfigV1Alpha1) AnycastVIPConfig() {}
