// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers

import (
	"fmt"
	"hash/fnv"
	"slices"

	configcfg "github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/constants"
)

const (
	selinuxCategoryStart = constants.SELinuxCRICategoryRange
	selinuxCategoryCount = constants.SELinuxReservedCategoryStart - constants.SELinuxCRICategoryRange
	selinuxPairCount     = selinuxCategoryCount * (selinuxCategoryCount - 1) / 2
)

// allocateSELinuxLevels gives each container a pair of MCS categories from the share of the Talos containers.
//
// Files written by a container carry its selinux categories, so the pair must be stable across restarts and reboots: it is
// derived from the container name, probing for the next free pair on collisions in name order.
//
// Privileged containers get no categories, like privileged pods.
func allocateSELinuxLevels(containerConfigs []configcfg.ContainerConfig) map[string]string {
	names := make([]string, 0, len(containerConfigs))

	for _, containerConfig := range containerConfigs {
		if containerConfig.Security().Profile() == configcfg.ContainerSecurityProfilePrivileged ||
			containerConfig.Runtime() == configcfg.ContainerRuntimeRunsc {
			continue
		}

		names = append(names, containerConfig.Name())
	}

	slices.Sort(names)

	levels := make(map[string]string, len(names))
	taken := make(map[uint64]struct{}, len(names))

	for _, name := range names {
		hash := fnv.New64a()
		hash.Write([]byte(name)) //nolint:errcheck

		pair := hash.Sum64() % selinuxPairCount

		for {
			if _, collides := taken[pair]; !collides {
				break
			}

			pair = (pair + 1) % selinuxPairCount
		}

		taken[pair] = struct{}{}

		low, high := selinuxPair(pair)
		levels[name] = fmt.Sprintf("s0:c%d,c%d", selinuxCategoryStart+low, selinuxCategoryStart+high)
	}

	return levels
}

// selinuxPair maps an index in [0, selinuxPairCount) to the pair of distinct categories it stands for, in the
// order (0, 1), (0, 2), ..., (1, 2), ...
func selinuxPair(index uint64) (low, high uint64) {
	for low = 0; index >= selinuxCategoryCount-1-low; low++ {
		index -= selinuxCategoryCount - 1 - low
	}

	return low, low + 1 + index
}
