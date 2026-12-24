// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package config

import (
	"net/netip"

	"github.com/siderolabs/gen/optional"
)

// TopologyConfig is an interface that defines methods for retrieving topology configuration details.
type TopologyConfig interface {
	TopologyConfigSignal()
	LabelKubernetesNode() optional.Optional[bool]
	SourceConfig() []TopologySourceConfig
}

// TopologySourceConfig defines a source of topology configuration.
//
// Exactly one of the three sources is present.
type TopologySourceConfig interface {
	Network() map[netip.Prefix]TopologyStaticConfig
	Platform() bool
	Static() optional.Optional[TopologyStaticConfig]
}

// TopologyStaticConfig defines static topology values.
type TopologyStaticConfig interface {
	Provider() string
	Region() string
	Zone() string
}
