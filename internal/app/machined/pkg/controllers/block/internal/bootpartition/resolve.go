// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package bootpartition

import (
	"fmt"
	"iter"
	"slices"
	"strings"

	"github.com/siderolabs/talos/pkg/machinery/constants"
)

// Volume is a discovered volume, as seen by ResolveDisk.
type Volume struct {
	DevPath        string
	Parent         string
	ParentDevPath  string
	PartitionUUID  string
	PartitionLabel string
}

// Disk is a disk, as seen by ResolveDisk.
type Disk struct {
	ID string

	// SecondaryDisks are the IDs of the disks this one is built on (MD array members, multipath paths).
	SecondaryDisks []string
}

// Resolution is the result of ResolveDisk.
type Resolution struct {
	// DiskID and DevPath are set if the boot disk was resolved.
	DiskID  string
	DevPath string

	// Ambiguous is set if several disks match.
	Ambiguous bool

	// Reason explains why the boot disk wasn't resolved.
	Reason string

	// Tentative is set if the boot disk wasn't resolved, but it might be once the discovery of the disks holding
	// the boot partition completes: the partitions of a disk and the layout of the stacked devices are not
	// published atomically.
	Tentative bool
}

// ResolveDisk finds the disk holding the boot partition with the given partition UUID.
//
// The boot partition UUID might not be unique: the members of an MD array (with metadata at the end) and the paths
// of a multipath device show the same partitions as the device built on them, and the partitions of Talos disk
// images have fixed UUIDs, so several Talos disks created from images share them.
//
// So the disk is resolved if, after dropping the disks another candidate is built on, exactly one disk holds
// the boot partition and a META partition. A boot disk without a META partition is not a Talos boot disk:
// the machine was booted from the installation media (ISO, USB stick).
func ResolveDisk(partitionUUID string, volumes []Volume, disks []Disk) Resolution {
	if partitionUUID == "" {
		return Resolution{Reason: "boot partition is not known"}
	}

	candidates, devPaths := disksWithPartition(partitionUUID, volumes)

	if len(candidates) == 0 {
		return Resolution{Reason: "boot partition is not discovered"}
	}

	// drop the disks another candidate is built on
	allCandidates := slices.Clone(candidates)

	candidates = slices.DeleteFunc(candidates, func(candidate string) bool {
		return slices.ContainsFunc(disks, func(disk Disk) bool {
			return disk.ID != candidate && slices.Contains(allCandidates, disk.ID) && slices.Contains(disk.SecondaryDisks, candidate)
		})
	})

	// keep the disks which have a META partition
	candidates = slices.DeleteFunc(candidates, func(candidate string) bool {
		return !slices.ContainsFunc(volumes, func(volume Volume) bool {
			return volume.Parent == candidate && volume.DevPath != "" && volume.PartitionLabel == constants.MetaPartitionLabel
		})
	})

	return resolution(candidates, devPaths)
}

// Usable reports whether the volume might be the boot partition on the boot disk.
func (volume Volume) Usable() bool {
	// a partition without a device (e.g. of an ISO image on a CD-ROM) can't be used
	if volume.DevPath == "" || volume.Parent == "" {
		return false
	}

	return !volume.onLoopDevice()
}

// onLoopDevice reports whether the volume is a partition of a loop device.
//
// A disk image of Talos might be attached to a loop device, it's never the boot disk.
func (volume Volume) onLoopDevice() bool {
	return strings.HasPrefix(volume.Parent, "loop")
}

// BootPartitionUUIDs returns the partition UUIDs of the volumes the machine might have been booted from.
//
// This includes the partitions without a device (e.g. of an ISO image on a CD-ROM): such a partition never makes
// a boot disk (see Usable), but if the machine was booted from it, there is nothing else to wait for.
func BootPartitionUUIDs(volumes []Volume) iter.Seq[string] {
	return func(yield func(string) bool) {
		for _, volume := range volumes {
			if !volume.onLoopDevice() && !yield(volume.PartitionUUID) {
				return
			}
		}
	}
}

// disksWithPartition returns the disks (and their device paths) which hold the partition with the given UUID.
func disksWithPartition(partitionUUID string, volumes []Volume) ([]string, map[string]string) {
	var candidates []string

	devPaths := map[string]string{}

	for _, volume := range volumes {
		if !volume.Usable() {
			continue
		}

		if !strings.EqualFold(volume.PartitionUUID, partitionUUID) {
			continue
		}

		if !slices.Contains(candidates, volume.Parent) {
			candidates = append(candidates, volume.Parent)
			devPaths[volume.Parent] = volume.ParentDevPath
		}
	}

	return candidates, devPaths
}

func resolution(candidates []string, devPaths map[string]string) Resolution {
	switch len(candidates) {
	case 0:
		return Resolution{Tentative: true, Reason: "boot partition is not on a disk with a META partition"}
	case 1:
		return Resolution{DiskID: candidates[0], DevPath: devPaths[candidates[0]]}
	default:
		slices.Sort(candidates)

		return Resolution{Ambiguous: true, Tentative: true, Reason: fmt.Sprintf("boot partition is found on several disks with a META partition: %s", strings.Join(candidates, ", "))}
	}
}
