// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package block

import (
	"context"
	"fmt"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/block/internal/bootpartition"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

// BootDiskController detects the disk Talos was booted from.
//
// The boot disk is the disk holding the boot partition (see runtime.BootPartitionStatus) and a META partition.
// It is detected once, after the devices are ready, and it doesn't change afterwards: it pins the system volumes
// (META, and through it the system disk) to the disk the machine was actually booted from, so that another disk
// with a Talos layout (e.g. the disk of a Talos guest of this machine) never takes over.
//
// The disk the machine was booted from certainly exists, it might just be slow to enumerate, so the detection
// waits (bounded) for the boot partition to be discovered. The partitions of a disk are not published atomically,
// so a result which might still change (no META partition on the disk of the boot partition, several matching
// disks) is accepted only after a short settle timeout. Until the BootDisk resource is created, the volume
// manager doesn't declare any volume missing.
type BootDiskController struct {
	// BootPartitionWaitTimeout bounds the wait for the boot partition to be discovered,
	// defaults to bootpartition.DefaultWaitTimeout.
	BootPartitionWaitTimeout time.Duration
	// SettleTimeout bounds the wait for the discovery of the disk holding the boot partition to complete,
	// defaults to bootpartition.DefaultSettleTimeout.
	SettleTimeout time.Duration
}

// Name implements controller.Controller interface.
func (ctrl *BootDiskController) Name() string {
	return "block.BootDiskController"
}

// Inputs implements controller.Controller interface.
func (ctrl *BootDiskController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: block.NamespaceName,
			Type:      block.DiscoveredVolumesStatusType,
			ID:        optional.Some(block.DiscoveredVolumesStatusID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: block.NamespaceName,
			Type:      block.DiscoveredVolumeType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: block.NamespaceName,
			Type:      block.DiskType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: runtime.NamespaceName,
			Type:      runtime.BootPartitionStatusType,
			ID:        optional.Some(runtime.BootPartitionStatusID),
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *BootDiskController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: block.BootDiskType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
func (ctrl *BootDiskController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	waiter := bootpartition.NewWaiter(ctrl.BootPartitionWaitTimeout, ctrl.SettleTimeout)
	defer waiter.Stop()

	for {
		select {
		case <-r.EventCh():
		case <-waiter.TimerC():
		case <-ctx.Done():
			return nil
		}

		done, err := ctrl.reconcile(ctx, r, logger, waiter)
		if err != nil {
			return err
		}

		if done {
			// the boot disk doesn't change while the machine is running
			return nil
		}
	}
}

// reconcile detects the boot disk, it returns true once the BootDisk resource is written.
//
//nolint:gocyclo
func (ctrl *BootDiskController) reconcile(ctx context.Context, r controller.Runtime, logger *zap.Logger, waiter *bootpartition.Waiter) (bool, error) {
	// the boot disk was already detected (e.g. the controller was restarted)
	existing, err := safe.ReaderGetByID[*block.BootDisk](ctx, r, block.BootDiskID)
	if err != nil && !state.IsNotFoundError(err) {
		return false, fmt.Errorf("error fetching boot disk: %w", err)
	}

	if existing != nil {
		return true, nil
	}

	discoveredVolumesStatus, err := safe.ReaderGetByID[*block.DiscoveredVolumesStatus](ctx, r, block.DiscoveredVolumesStatusID)
	if err != nil && !state.IsNotFoundError(err) {
		return false, fmt.Errorf("error fetching discovered volumes status: %w", err)
	}

	// the boot partition is matched against the complete set of the devices (e.g. MD arrays should be assembled)
	if discoveredVolumesStatus == nil || !discoveredVolumesStatus.TypedSpec().Ready {
		return false, nil
	}

	partitionUUID, detected, err := ctrl.bootPartitionUUID(ctx, r)
	if err != nil {
		return false, err
	}

	// the boot partition detection is not done yet
	if !detected {
		return false, nil
	}

	volumes, err := ctrl.listVolumes(ctx, r)
	if err != nil {
		return false, err
	}

	// a Talos disk image on a loop device doesn't end the wait, but the installation media in a CD-ROM does:
	// the boot partition is found, even though it can't be resolved to a boot disk
	if !waiter.Discovered(logger, partitionUUID, bootpartition.BootPartitionUUIDs(volumes)) {
		return false, nil
	}

	resolution, err := ctrl.resolve(ctx, r, partitionUUID, volumes)
	if err != nil {
		return false, err
	}

	// the disk of the boot partition might be discovered partially yet: give it a chance to show up completely
	if resolution.Tentative && !waiter.Settled(logger, resolution.Reason) {
		return false, nil
	}

	switch {
	case resolution.DiskID != "":
		logger.Info("boot disk detected", zap.String("disk", resolution.DiskID), zap.String("partition_uuid", partitionUUID))
	case resolution.Ambiguous:
		logger.Warn("boot disk can't be determined, system volumes are located on any disk", zap.String("reason", resolution.Reason), zap.String("partition_uuid", partitionUUID))
	default:
		logger.Info("boot disk can't be determined, system volumes are located on any disk", zap.String("reason", resolution.Reason))
	}

	if err = safe.WriterModify(ctx, r, block.NewBootDisk(block.NamespaceName, block.BootDiskID), func(d *block.BootDisk) error {
		d.TypedSpec().DiskID = resolution.DiskID
		d.TypedSpec().DevPath = resolution.DevPath

		return nil
	}); err != nil {
		return false, fmt.Errorf("error writing boot disk: %w", err)
	}

	return true, nil
}

// bootPartitionUUID returns the boot partition UUID (an empty string if it's not known), and whether the boot
// partition detection is done.
func (ctrl *BootDiskController) bootPartitionUUID(ctx context.Context, r controller.Reader) (string, bool, error) {
	bootPartition, err := safe.ReaderGetByID[*runtime.BootPartitionStatus](ctx, r, runtime.BootPartitionStatusID)
	if err != nil {
		if state.IsNotFoundError(err) {
			return "", false, nil
		}

		return "", false, fmt.Errorf("error fetching boot partition status: %w", err)
	}

	return bootPartition.TypedSpec().PartitionUUID, true, nil
}

func (ctrl *BootDiskController) listVolumes(ctx context.Context, r controller.Reader) ([]bootpartition.Volume, error) {
	discoveredVolumes, err := safe.ReaderListAll[*block.DiscoveredVolume](ctx, r)
	if err != nil {
		return nil, fmt.Errorf("error fetching discovered volumes: %w", err)
	}

	return safe.ToSlice(discoveredVolumes, func(dv *block.DiscoveredVolume) bootpartition.Volume {
		return bootpartition.Volume{
			DevPath:        dv.TypedSpec().DevPath,
			Parent:         dv.TypedSpec().Parent,
			ParentDevPath:  dv.TypedSpec().ParentDevPath,
			PartitionUUID:  dv.TypedSpec().PartitionUUID,
			PartitionLabel: dv.TypedSpec().PartitionLabel,
		}
	}), nil
}

func (ctrl *BootDiskController) resolve(
	ctx context.Context, r controller.Reader, partitionUUID string, volumes []bootpartition.Volume,
) (bootpartition.Resolution, error) {
	disks, err := safe.ReaderListAll[*block.Disk](ctx, r)
	if err != nil {
		return bootpartition.Resolution{}, fmt.Errorf("error fetching disks: %w", err)
	}

	return bootpartition.ResolveDisk(
		partitionUUID,
		volumes,
		safe.ToSlice(disks, func(d *block.Disk) bootpartition.Disk {
			return bootpartition.Disk{
				ID:             d.Metadata().ID(),
				SecondaryDisks: d.TypedSpec().SecondaryDisks,
			}
		}),
	), nil
}
