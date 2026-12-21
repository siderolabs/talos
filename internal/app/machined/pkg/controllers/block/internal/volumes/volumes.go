// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package volumes provides utilities and extra functions for the volume manager.
package volumes

import (
	"cmp"
	"math"
	"time"

	"cel.dev/cel-go/common/types"
	"github.com/siderolabs/gen/value"

	"github.com/siderolabs/talos/internal/pkg/encryption"
	blockpb "github.com/siderolabs/talos/pkg/machinery/api/resource/definitions/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

// CompareVolumeConfigs compares two volume configs in the proposed order of provisioning.
//
// VolumeConfigs which are otherwise equivalent are ordered by their ID, so that
// the provisioning order doesn't depend on the order the configs are fed in.
// VolumeConfigController relies on this to publish volume configs in exactly this order.
func CompareVolumeConfigs(a, b *block.VolumeConfig) int {
	// first, sort volumes without provisioning instructions first, as they don't block provisioning of other volumes
	if c := cmpBool(!value.IsZero(a.TypedSpec().Provisioning), !value.IsZero(b.TypedSpec().Provisioning)); c != 0 {
		return c
	}

	// second, sort by wave, smaller wave first
	if c := cmp.Compare(a.TypedSpec().Provisioning.Wave, b.TypedSpec().Provisioning.Wave); c != 0 {
		return c
	}

	// prefer partitions which do not grow, as growing partitions may consume space needed by other partitions
	if c := cmpBool(a.TypedSpec().Provisioning.PartitionSpec.Grow, b.TypedSpec().Provisioning.PartitionSpec.Grow); c != 0 {
		return c
	}

	// prefer partitions with smaller sizes first
	// e.g.: for a disk of size 1GiB, and following config with min-max requested sizes:
	// 1. 100MiB - 200MiB
	// 2. 300MiB - 2GiB
	//
	// if the order is 2-1, the second partition will grow to full disk size and will leave no space for the first partition,
	// but if the order is 1-2, partition sizes will 200MiB and 800MiB respectively.
	//
	// we compare only max size, as it affects the resulting size of the partition
	desiredSizeA := cmp.Or(a.TypedSpec().Provisioning.PartitionSpec.MaxSize, math.MaxUint64)
	desiredSizeB := cmp.Or(b.TypedSpec().Provisioning.PartitionSpec.MaxSize, math.MaxUint64)

	if c := cmp.Compare(desiredSizeA, desiredSizeB); c != 0 {
		return c
	}

	// Break the tie on the volume ID to make the order independent of incoming order.
	return cmp.Compare(a.Metadata().ID(), b.Metadata().ID())
}

func cmpBool(a, b bool) int {
	if a == b {
		return 0
	}

	if a {
		return 1
	}

	return -1
}

// Retryable is an error tag.
type Retryable struct{}

// DiskContext captures the context of a disk.
type DiskContext struct {
	Disk *blockpb.DiskSpec
}

// DiskState is what is known about a special disk (the boot disk, the system disk).
type DiskState struct {
	// DevPath is the device path of the disk, empty if there is no such disk (or it can't be determined).
	DevPath string

	// Known is false while the disk is still being determined.
	Known bool
}

// KnownDisk returns the state of a disk which is known.
func KnownDisk(devPath string) DiskState {
	return DiskState{Known: true, DevPath: devPath}
}

// NoDisk returns the state of a disk which doesn't exist (or can't be determined).
func NoDisk() DiskState {
	return DiskState{Known: true}
}

// PendingDisk returns the state of a disk which is still being determined.
func PendingDisk() DiskState {
	return DiskState{}
}

const (
	celVarSystemDisk = "system_disk"
	celVarBootDisk   = "boot_disk"
)

// is reports whether the disk is known to be the one with the given device path.
func (state DiskState) is(diskDevPath string) bool {
	return state.DevPath != "" && state.DevPath == diskDevPath
}

// bindBool binds `system_disk`-like boolean variable: whether the disk is the special one.
//
// If the special disk is still being determined, the variable is unknown.
func (state DiskState) bindBool(values map[string]any, unknowns []string, name, diskDevPath string) []string {
	if !state.Known {
		return append(unknowns, name)
	}

	values[name] = state.is(diskDevPath)

	return unknowns
}

// bindOptionalBool binds `boot_disk`-like optional boolean variable: whether the disk is the special one,
// and none if the special disk can't be determined.
//
// If the special disk is still being determined, the variable is unknown.
func (state DiskState) bindOptionalBool(values map[string]any, unknowns []string, name, diskDevPath string) []string {
	switch {
	case !state.Known:
		return append(unknowns, name)
	case state.DevPath == "":
		values[name] = types.OptionalNone
	default:
		values[name] = types.OptionalOf(types.Bool(state.DevPath == diskDevPath))
	}

	return unknowns
}

// ManagerContext captures the context of the volume manager.
type ManagerContext struct {
	Cfg               *block.VolumeConfig
	Status            *block.VolumeStatusSpec
	ParentStatus      *block.VolumeStatus
	ParentFinalizer   string
	DiscoveredVolumes []*blockpb.DiscoveredVolumeSpec
	Disks             []DiskContext

	// BootDisk is the disk Talos was booted from (see block.BootDisk).
	BootDisk DiskState
	// SystemDisk is the disk of the META volume.
	SystemDisk DiskState

	DevicesReady            bool
	PreviousWaveProvisioned bool
	EncryptionHelpers       encryption.Helpers
	ShouldCloseVolume       bool

	// ObservedDiskSizes is the size of the disk (by volume ID) the partition volume was last grown for.
	//
	// It is used to detect disk size changes to grow the partition live.
	ObservedDiskSizes map[string]uint64

	// KeySyncFailedSince is the time (by volume ID) the sync of the encryption key slots of a ready volume started to fail.
	//
	// It is used to retry the failing sync for a limited time, if it is nil, the sync is never retried.
	KeySyncFailedSince map[string]time.Time
}

// recordObservedDiskSize records the current size of the parent disk of the volume.
func (ctx ManagerContext) recordObservedDiskSize() {
	if ctx.ObservedDiskSizes == nil {
		return
	}

	if disk := ctx.FindDisk(ctx.Status.ParentLocation); disk != nil {
		ctx.ObservedDiskSizes[ctx.Cfg.Metadata().ID()] = disk.Size
	}
}

// diskCELContext returns the CEL context (and the unknown variables) to evaluate a disk locator for the disk.
func (ctx ManagerContext) diskCELContext(disk *blockpb.DiskSpec) (map[string]any, []string) {
	values := map[string]any{
		"disk": disk,
	}

	unknowns := ctx.SystemDisk.bindBool(values, nil, celVarSystemDisk, disk.DevPath)

	return values, unknowns
}

// volumeCELContext returns the CEL context (and the unknown variables) to evaluate a volume locator for the discovered volume.
func (ctx ManagerContext) volumeCELContext(volume *blockpb.DiscoveredVolumeSpec) (map[string]any, []string) {
	values := map[string]any{
		"volume": volume,
	}

	diskDevPath := volumeDiskDevPath(volume)

	if disk := ctx.FindDisk(diskDevPath); disk != nil {
		values["disk"] = disk
	}

	unknowns := ctx.SystemDisk.bindBool(values, nil, celVarSystemDisk, diskDevPath)
	unknowns = ctx.BootDisk.bindOptionalBool(values, unknowns, celVarBootDisk, diskDevPath)

	return values, unknowns
}

// volumeDiskDevPath returns the device path of the disk of the discovered volume.
func volumeDiskDevPath(volume *blockpb.DiscoveredVolumeSpec) string {
	return cmp.Or(volume.ParentDevPath, volume.DevPath)
}

// FindDisk returns the disk with the given device path, or nil if it is not known.
func (ctx ManagerContext) FindDisk(devPath string) *blockpb.DiskSpec {
	if devPath == "" {
		return nil
	}

	for _, diskCtx := range ctx.Disks {
		if diskCtx.Disk.DevPath == devPath {
			return diskCtx.Disk
		}
	}

	return nil
}
