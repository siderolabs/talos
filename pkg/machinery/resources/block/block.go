// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package block provides resources related to blockdevices, mounts, etc.
package block

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/maps"

	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/v1alpha1"
)

//go:generate go tool github.com/siderolabs/deep-copy -type BootDiskSpec -type DeviceSpec -type DiscoveredVolumeSpec -type DiscoveredVolumesStatusSpec -type DiscoveryRefreshRequestSpec -type DiscoveryRefreshStatusSpec -type DiskSpec -type FSScrubScheduleSpec -type FSScrubStatusSpec -type MountRequestSpec -type MountStatusSpec -type ParameterSpec -type SMARTStatusSpec -type SwapStatusSpec -type SymlinkSpec -type SystemDiskSpec -type UserDiskConfigStatusSpec -type VolumeConfigSpec -type VolumeLifecycleSpec -type VolumeMountRequestSpec -type VolumeMountStatusSpec -type VolumeStatusSpec -type VolumeTrimScheduleSpec -type ZswapStatusSpec -header-file ../../../../hack/boilerplate.txt -o deep_copy.generated.go .

//go:generate go tool github.com/siderolabs/talos/tools/redactgen -header-file ../../../../hack/boilerplate.txt -o redact.generated.go .

//go:generate go tool github.com/dmarkham/enumer -type=VolumeType,VolumePhase,FilesystemType,NFSVersion,NFSLocking,NFSRecovery,NFSSecurity,NFSTransport,EncryptionKeyType,EncryptionProviderType,FSParameterType -linecomment -text

// NamespaceName contains configuration resources.
const NamespaceName resource.Namespace = v1alpha1.NamespaceName

// UserDiskLabel is the label for user disks.
const UserDiskLabel = "talos.dev/user-disk"

// UserVolumeLabel is the label for user volumes.
const UserVolumeLabel = "talos.dev/user-volume"

// SystemVolumeLabel is the label for system volumes.
const SystemVolumeLabel = "talos.dev/system-volume"

// RawVolumeLabel is the label for raw volumes.
const RawVolumeLabel = "talos.dev/raw-volume"

// ExistingVolumeLabel is the label for existing volumes.
const ExistingVolumeLabel = "talos.dev/existing-volume"

// ExternalVolumeLabel is the label for external volumes.
const ExternalVolumeLabel = "talos.dev/external-volume"

// SwapVolumeLabel is the label for swap volumes.
const SwapVolumeLabel = "talos.dev/swap-volume"

// InlineDataVolumeLabel is the label for inline data volumes.
const InlineDataVolumeLabel = "talos.dev/inline-data-volume"

// PlatformLabel is the label for platform volumes.
const PlatformLabel = "talos.dev/platform"

// WaitForVolumePhase waits for the volume to reach the expected phase(s).
func WaitForVolumePhase(ctx context.Context, st state.State, volumeID string, expectedPhases ...VolumePhase) (*VolumeStatus, error) {
	volumeStatus, err := st.WatchFor(
		ctx,
		NewVolumeStatus(NamespaceName, volumeID).Metadata(),
		state.WithCondition(func(r resource.Resource) (bool, error) {
			volumeStatus, ok := r.(*VolumeStatus)
			if !ok {
				return false, nil
			}

			return slices.Index(expectedPhases, volumeStatus.TypedSpec().Phase) != -1, nil
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("error waiting for volume %q to be ready: %w", volumeID, err)
	}

	return volumeStatus.(*VolumeStatus), nil
}

// GetSystemDisk returns the system disk from the state.
//
// If the system disk is not found, it returns nil.
func GetSystemDisk(ctx context.Context, st state.State) (*SystemDiskSpec, error) {
	systemDisk, err := safe.StateGetByID[*SystemDisk](ctx, st, SystemDiskID)
	if err != nil {
		if state.IsNotFoundError(err) {
			return nil, nil
		}

		return nil, fmt.Errorf("error getting system disk: %w", err)
	}

	return systemDisk.TypedSpec(), nil
}

// WaitForSystemDisk waits (up to the timeout) for the system disk to be published.
//
// The system disk follows the META volume, so it shows up shortly after the META volume is ready.
//
// If the system disk doesn't show up, it returns nil.
func WaitForSystemDisk(ctx context.Context, st state.State, timeout time.Duration) (*SystemDiskSpec, error) {
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	systemDisk, err := safe.StateWatchFor[*SystemDisk](
		waitCtx,
		st,
		NewSystemDisk(NamespaceName, SystemDiskID).Metadata(),
		state.WithEventTypes(state.Created, state.Updated),
	)
	if err != nil {
		if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
			return nil, nil
		}

		return nil, fmt.Errorf("error waiting for system disk: %w", err)
	}

	return systemDisk.TypedSpec(), nil
}

// GetSystemDiskDevicePaths returns the system disk path and all block devices
// which recursively back it.
func GetSystemDiskDevicePaths(ctx context.Context, st state.State) ([]string, error) {
	systemDisk, err := GetSystemDisk(ctx, st)
	if err != nil || systemDisk == nil {
		return nil, err
	}

	devices, err := safe.StateListAll[*Device](ctx, st)
	if err != nil {
		return nil, fmt.Errorf("error listing block devices: %w", err)
	}

	devicesByID := map[string]*Device{}
	for device := range devices.All() {
		devicesByID[device.Metadata().ID()] = device
	}

	paths := map[string]struct{}{systemDisk.DevPath: {}}
	pending := []string{systemDisk.DiskID}
	visited := map[string]struct{}{}

	for len(pending) > 0 {
		deviceID := pending[len(pending)-1]
		pending = pending[:len(pending)-1]

		if _, ok := visited[deviceID]; ok {
			continue
		}

		visited[deviceID] = struct{}{}
		paths[filepath.Join("/dev", deviceID)] = struct{}{}

		device, ok := devicesByID[deviceID]
		if !ok {
			return nil, fmt.Errorf("block device %q backing the system disk is missing", deviceID)
		}

		if device.TypedSpec().Parent != "" {
			pending = append(pending, device.TypedSpec().Parent)
		}

		pending = append(pending, device.TypedSpec().Secondaries...)
	}

	return maps.Keys(paths), nil
}

// GetSystemDiskPaths returns the path(s) of system disk and STATE, EPHEMERAL,
// CRI, KUBELET, and ETCD partitions (if not backed by EPHEMERAL).
//
// This is a legacy method to map old concept of system disk wipe into new volume subsystem.
func GetSystemDiskPaths(ctx context.Context, st state.State) ([]string, error) {
	systemDisks := map[string]struct{}{}

	// fetch system disk (where Talos is installed)
	systemDisk, err := GetSystemDisk(ctx, st)
	if err != nil {
		return nil, err
	}

	if systemDisk != nil {
		systemDisks[systemDisk.DevPath] = struct{}{}
	}

	// fetch additional system volumes (which might be on the same or other disks)
	for _, volumeID := range []string{
		constants.StatePartitionLabel,
		constants.EphemeralPartitionLabel,
		constants.EtcdDataVolumeID,
		constants.KubeletDataVolumeID,
		constants.CRIContainerdVolumeID,
		constants.LogVolumeID,
	} {
		volumeStatus, err := safe.ReaderGetByID[*VolumeStatus](ctx, st, volumeID)
		if err != nil {
			if state.IsNotFoundError(err) {
				continue
			}

			return nil, err
		}

		if volumeStatus.TypedSpec().ParentLocation != "" {
			systemDisks[volumeStatus.TypedSpec().ParentLocation] = struct{}{}
		} else if volumeStatus.TypedSpec().Location != "" {
			systemDisks[volumeStatus.TypedSpec().Location] = struct{}{}
		}
	}

	return maps.Keys(systemDisks), nil
}
