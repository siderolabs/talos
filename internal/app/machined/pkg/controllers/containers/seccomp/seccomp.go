// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package seccomp decodes the seccomp profiles of containers.
package seccomp

import (
	"encoding/json"
	"fmt"

	specs "github.com/opencontainers/runtime-spec/specs-go"

	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
)

// Decode decodes the container's localhost seccomp profile; nil means the default profile.
func Decode(security containers.ContainerSecuritySpec) (*specs.LinuxSeccomp, error) {
	if security.SeccompLocalhostProfileContent == "" {
		return nil, nil //nolint:nilnil
	}

	var profile specs.LinuxSeccomp

	if err := json.Unmarshal([]byte(security.SeccompLocalhostProfileContent), &profile); err != nil {
		return nil, fmt.Errorf("failed to decode seccomp profile %q: %w", security.SeccompLocalhostProfile, err)
	}

	return &profile, nil
}
