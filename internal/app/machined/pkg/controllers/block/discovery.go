// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package block

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/maps"
	"github.com/siderolabs/gen/xerrors"
	"github.com/siderolabs/gen/xslices"
	"github.com/siderolabs/go-blockdevice/v2/blkid"
	blockdev "github.com/siderolabs/go-blockdevice/v2/block"
	"github.com/siderolabs/go-blockdevice/v2/partitioning"
	"go.uber.org/zap"
	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

// DiscoveryController provides a filesystem/partition discovery for blockdevices.
type DiscoveryController struct {
	// mismatchedPartitions holds the partition devices which were found not to match the partition
	// table on disk, so that the mismatch is logged once rather than on every rescan.
	mismatchedPartitions map[string]struct{}
}

// Name implements controller.Controller interface.
func (ctrl *DiscoveryController) Name() string {
	return "block.DiscoveryController"
}

// Inputs implements controller.Controller interface.
func (ctrl *DiscoveryController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: block.NamespaceName,
			Type:      block.DeviceType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: block.NamespaceName,
			Type:      block.DiscoveryRefreshRequestType,
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *DiscoveryController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: block.DiscoveredVolumeType,
			Kind: controller.OutputExclusive,
		},
		{
			Type: block.DiscoveryRefreshStatusType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
//
//nolint:gocyclo,cyclop
func (ctrl *DiscoveryController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	// lastObservedGenerations holds the last observed generation of each device.
	//
	// when the generation of a device changes, the device might have changed and might need to be re-probed.
	lastObservedGenerations := map[string]int{}

	// whenever new DiscoveryRefresh requests are received, the devices are re-probed.
	var lastObservedDiscoveryRefreshRequest int

	// nextRescan holds the pool of devices to be rescanned in the next batch.
	nextRescan := map[string]int{}

	ctrl.mismatchedPartitions = map[string]struct{}{}

	rescanTicker := time.NewTicker(100 * time.Millisecond)
	defer rescanTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-rescanTicker.C:
			if len(nextRescan) == 0 {
				continue
			}

			logger.Debug("rescanning devices", zap.Strings("devices", maps.Keys(nextRescan)))

			if nextRescanBatch, err := ctrl.rescan(ctx, r, logger, maps.Keys(nextRescan)); err != nil {
				return fmt.Errorf("failed to rescan devices: %w", err)
			} else {
				nextRescan = map[string]int{}

				for id := range nextRescanBatch {
					nextRescan[id] = lastObservedGenerations[id]
				}
			}

			if err := safe.WriterModify(ctx, r, block.NewDiscoveryRefreshStatus(block.NamespaceName, block.RefreshID), func(status *block.DiscoveryRefreshStatus) error {
				status.TypedSpec().Request = lastObservedDiscoveryRefreshRequest

				return nil
			}); err != nil {
				return fmt.Errorf("failed to write discovery refresh status: %w", err)
			}
		case <-r.EventCh():
			refreshRequest, err := safe.ReaderGetByID[*block.DiscoveryRefreshRequest](ctx, r, block.RefreshID)
			if err != nil && !state.IsNotFoundError(err) {
				return fmt.Errorf("failed to get refresh request: %w", err)
			}

			if refreshRequest != nil && refreshRequest.TypedSpec().Request != lastObservedDiscoveryRefreshRequest {
				lastObservedDiscoveryRefreshRequest = refreshRequest.TypedSpec().Request

				// force re-probe all devices
				clear(lastObservedGenerations)
			}

			devices, err := safe.ReaderListAll[*block.Device](ctx, r)
			if err != nil {
				return fmt.Errorf("failed to list devices: %w", err)
			}

			parents := map[string]string{}
			allDevices := map[string]struct{}{}

			for device := range devices.All() {
				if device.TypedSpec().Major == 1 {
					// ignore ram disks (/dev/ramX), major number is 1
					// ref: https://www.kernel.org/doc/Documentation/admin-guide/devices.txt
					// ref: https://github.com/util-linux/util-linux/blob/c0207d354ee47fb56acfa64b03b5b559bb301280/misc-utils/lsblk.c#L2697-L2699
					continue
				}

				allDevices[device.Metadata().ID()] = struct{}{}

				if device.TypedSpec().Parent != "" {
					parents[device.Metadata().ID()] = device.TypedSpec().Parent
				}

				if device.TypedSpec().Generation == lastObservedGenerations[device.Metadata().ID()] {
					continue
				}

				nextRescan[device.Metadata().ID()] = device.TypedSpec().Generation
				lastObservedGenerations[device.Metadata().ID()] = device.TypedSpec().Generation
			}

			// remove child devices if the parent is marked for rescan
			for id := range nextRescan {
				if parent, ok := parents[id]; ok {
					if _, ok := nextRescan[parent]; ok {
						delete(nextRescan, id)
					}
				}
			}

			// if the device is removed, add it to the nextRescan, and remove from lastObservedGenerations
			for id := range lastObservedGenerations {
				if _, ok := allDevices[id]; !ok {
					nextRescan[id] = lastObservedGenerations[id]
					delete(lastObservedGenerations, id)
				}
			}
		}
	}
}

//nolint:gocyclo,cyclop
func (ctrl *DiscoveryController) rescan(ctx context.Context, r controller.Runtime, logger *zap.Logger, ids []string) (map[string]struct{}, error) {
	failedIDs := map[string]struct{}{}
	touchedIDs := map[string]struct{}{}
	nextRescan := map[string]struct{}{}

	for _, id := range ids {
		device, err := safe.ReaderGetByID[*block.Device](ctx, r, id)
		if err != nil {
			if state.IsNotFoundError(err) {
				failedIDs[id] = struct{}{}

				continue
			}

			return nil, fmt.Errorf("failed to get device: %w", err)
		}

		err = ctrl.probeDevice(ctx, r, logger, id, device, touchedIDs)
		if err != nil {
			switch {
			case xerrors.TagIs[errFailedLock](err), xerrors.TagIs[errPartitionPending](err):
				// a transient condition which is expected to clear on its own, so scan the
				// device again shortly
				nextRescan[id] = struct{}{}
			case xerrors.TagIs[errProbeFailure](err):
				failedIDs[id] = struct{}{}
			default:
				return nil, fmt.Errorf("failed to process device %s: %w", id, err)
			}
		}
	}

	// clean up discovered volumes
	discoveredVolumes, err := safe.ReaderListAll[*block.DiscoveredVolume](ctx, r)
	if err != nil {
		return nil, fmt.Errorf("failed to list discovered volumes: %w", err)
	}

	for dv := range discoveredVolumes.All() {
		if _, ok := touchedIDs[dv.Metadata().ID()]; ok {
			continue
		}

		_, isFailed := failedIDs[dv.Metadata().ID()]

		parentTouched := false
		parentFailed := false

		if dv.TypedSpec().Parent != "" {
			_, parentTouched = touchedIDs[dv.TypedSpec().Parent]
			_, parentFailed = failedIDs[dv.TypedSpec().Parent]
		}

		if isFailed || parentTouched || parentFailed {
			// if the probe failed, or if the parent was touched/failed, while this device was not, remove it
			if err = r.Destroy(ctx, dv.Metadata()); err != nil {
				return nil, fmt.Errorf("failed to destroy discovered volume: %w", err)
			}
		}
	}

	return nextRescan, nil
}

// Tags used internally to classify errors.
type (
	// errFailedLock is a device which is locked by someone else right now.
	errFailedLock struct{}
	// errProbeFailure is a device which could not be probed.
	errProbeFailure struct{}
	// errPartitionPending is a device whose partition table names a partition the kernel has not
	// published a matching device for yet.
	errPartitionPending struct{}
)

//nolint:gocyclo
func (ctrl *DiscoveryController) probeDevice(ctx context.Context, r controller.Runtime, logger *zap.Logger, id string, device *block.Device, touchedIDs map[string]struct{}) error {
	logger = logger.With(zap.String("device", id))
	devPath := filepath.Join("/dev", id)

	bd, err := blockdev.NewFromPath(devPath)
	if err != nil {
		return fmt.Errorf("failed to open blockdevice %s: %w", devPath, err)
	}

	defer bd.Close() //nolint:errcheck

	if err = bd.Lock(false); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) {
			logger.Debug("failed to lock device, retrying later")

			return xerrors.NewTaggedf[errFailedLock]("failed to lock blockdevice %s: %w", devPath, err)
		}

		return err
	}

	defer bd.Unlock() //nolint:errcheck

	info, err := blkid.Probe(
		bd.File(),
		blkid.WithProbeLogger(logger),
		blkid.WithSkipLocking(true),
	)
	if err != nil {
		logger.Debug("failed to probe device", zap.Error(err))

		return xerrors.NewTaggedf[errProbeFailure]("failed to probe blockdevice %s: %w", devPath, err)
	}

	logger.Debug("probed device", zap.Any("info", info))

	if err = safe.WriterModify(ctx, r, block.NewDiscoveredVolume(block.NamespaceName, id), func(dv *block.DiscoveredVolume) error {
		dv.TypedSpec().DevPath = devPath
		dv.TypedSpec().Type = device.TypedSpec().Type
		dv.TypedSpec().DevicePath = device.TypedSpec().DevicePath
		dv.TypedSpec().Parent = device.TypedSpec().Parent

		if device.TypedSpec().Parent != "" {
			dv.TypedSpec().ParentDevPath = filepath.Join("/dev", device.TypedSpec().Parent)
		} else {
			// the offset of a partition is only known from the partition table of its parent, so it is
			// written when the parent is probed (see writeNestedVolume), and a partition probed on its own
			// (e.g. after a change event for the partition only) keeps the offset it already has
			dv.TypedSpec().Offset = 0
		}

		dv.TypedSpec().SetSize(info.Size)
		dv.TypedSpec().SectorSize = info.SectorSize
		dv.TypedSpec().IOSize = info.IOSize

		ctrl.fillDiscoveredVolumeFromInfo(dv, info.ProbeResult)

		return nil
	}); err != nil {
		return fmt.Errorf("failed to write discovered volume: %w", err)
	}

	touchedIDs[id] = struct{}{}

	var (
		devicePartitions    map[uint]string
		pendingPartitions   []uint
		hasPartitionDevices bool
	)

	if len(info.Parts) > 0 {
		// the kernel never scans a device-mapper disk for a partition table and never creates
		// partition devices for one, so the partitions of such a disk exist only as device-mapper
		// maps which userspace lays over it: the work kpartx does for a multipath disk, and which
		// nothing else does here, so the partitions of a device-mapper disk would otherwise be
		// unreachable after every reboot
		//
		// this does nothing at all for every other device, whose partitions the kernel owns
		if err = bd.SyncPartitionMaps(partitionMaps(info.Parts)); err != nil {
			logger.Error("failed to sync partition maps", zap.Error(err))

			return xerrors.NewTaggedf[errProbeFailure]("failed to sync the partition maps of blockdevice %s: %w", devPath, err)
		}

		// some devices never get partition devices: the kernel never partitions a CD-ROM, so the
		// partitions of a hybrid ISO image (e.g. the EFI System Partition sd-boot was loaded from)
		// exist only in its partition table, and they are published without a device
		hasPartitionDevices, err = bd.HasPartitionDevices()
		if err != nil {
			return fmt.Errorf("failed to check for partition devices: %w", err)
		}

		// the devices of the partitions are resolved from the kernel rather than composed from the
		// name of the disk: a device-mapper disk has no kernel partitions at all, and its
		// partitions are device-mapper devices of their own, with unrelated names
		if hasPartitionDevices {
			devicePartitions, err = bd.GetPartitionDevices()
			if err != nil {
				return fmt.Errorf("failed to get partition devices: %w", err)
			}
		}
	}

	for _, nested := range info.Parts {
		if !hasPartitionDevices {
			// the ID only has to be unique, as there is no device to resolve it to
			partID := partitioning.DevName(id, nested.PartitionIndex) //nolint:staticcheck // we are synthesizing the name here, it doesn't exist in the kernel

			if err = ctrl.writeNestedVolume(ctx, r, partID, "", "", id, devPath, info, nested); err != nil {
				return err
			}

			touchedIDs[partID] = struct{}{}

			continue
		}

		partID, ok := devicePartitions[nested.PartitionIndex]
		if !ok {
			// the partition is in the table on disk, but the kernel has not published a device for
			// it (yet), so publish the partitions which do exist and come back for this one, rather
			// than publish an entry which resolves to nothing
			pendingPartitions = append(pendingPartitions, nested.PartitionIndex)

			continue
		}

		// the sysfs path is resolved rather than composed for the same reason the device is: a
		// device-mapper partition map is not a directory inside the disk it belongs to, but a
		// device of its own under /sys/devices/virtual/block
		partDevicePath, err := filepath.EvalSymlinks(filepath.Join("/sys/class/block", partID))
		if err != nil {
			pendingPartitions = append(pendingPartitions, nested.PartitionIndex)

			continue
		}

		// publishing the partition with the device of another one would let it be formatted over
		// the data of the other one, so it waits for the kernel to agree with the table on disk
		if !ctrl.checkPartitionDevice(logger, partID, partDevicePath, nested) {
			pendingPartitions = append(pendingPartitions, nested.PartitionIndex)

			continue
		}

		if err = ctrl.writeNestedVolume(ctx, r, partID, filepath.Join("/dev", partID), partDevicePath, id, devPath, info, nested); err != nil {
			return err
		}

		touchedIDs[partID] = struct{}{}
	}

	if len(pendingPartitions) > 0 {
		logger.Debug("partition devices have not appeared yet or do not match the partition table", zap.Uints("partitions", pendingPartitions))

		return xerrors.NewTaggedf[errPartitionPending]("partitions %v of blockdevice %s have no matching device yet", pendingPartitions, devPath)
	}

	return nil
}

// writeNestedVolume publishes a partition of the disk as a discovered volume.
//
// The partition device path is empty for a partition which never gets a device of its own (see HasPartitionDevices).
func (ctrl *DiscoveryController) writeNestedVolume(
	ctx context.Context, r controller.ReaderWriter,
	partID, partDevPath, partDevicePath, parentID, parentDevPath string,
	info *blkid.Info, nested blkid.NestedProbeResult,
) error {
	if err := safe.WriterModify(ctx, r, block.NewDiscoveredVolume(block.NamespaceName, partID), func(dv *block.DiscoveredVolume) error {
		dv.TypedSpec().Type = "partition"
		dv.TypedSpec().DevPath = partDevPath
		dv.TypedSpec().DevicePath = partDevicePath
		dv.TypedSpec().Parent = parentID
		dv.TypedSpec().ParentDevPath = parentDevPath

		dv.TypedSpec().Offset = nested.PartitionOffset
		dv.TypedSpec().SetSize(nested.PartitionSize)

		dv.TypedSpec().SectorSize = info.SectorSize
		dv.TypedSpec().IOSize = info.IOSize

		ctrl.fillDiscoveredVolumeFromInfo(dv, nested.ProbeResult)

		if nested.PartitionUUID != nil {
			dv.TypedSpec().PartitionUUID = nested.PartitionUUID.String()
		} else {
			dv.TypedSpec().PartitionUUID = ""
		}

		if nested.PartitionType != nil {
			dv.TypedSpec().PartitionType = nested.PartitionType.String()
		} else {
			dv.TypedSpec().PartitionType = ""
		}

		if nested.PartitionLabel != nil {
			dv.TypedSpec().PartitionLabel = *nested.PartitionLabel
		} else {
			dv.TypedSpec().PartitionLabel = ""
		}

		dv.TypedSpec().PartitionIndex = nested.PartitionIndex

		return nil
	}); err != nil {
		return fmt.Errorf("failed to write discovered volume: %w", err)
	}

	return nil
}

// partitionMaps describes the partitions of a probed partition table as the partition maps a
// device-mapper disk should carry for them.
func partitionMaps(parts []blkid.NestedProbeResult) []blockdev.PartitionMap {
	return xslices.Map(parts, func(part blkid.NestedProbeResult) blockdev.PartitionMap {
		return blockdev.PartitionMap{
			Number: part.PartitionIndex,
			Offset: part.PartitionOffset,
			Size:   part.PartitionSize,
		}
	})
}

func (ctrl *DiscoveryController) fillDiscoveredVolumeFromInfo(dv *block.DiscoveredVolume, info blkid.ProbeResult) {
	dv.TypedSpec().Name = info.Name

	if info.UUID != nil {
		dv.TypedSpec().UUID = info.UUID.String()
	} else {
		dv.TypedSpec().UUID = ""
	}

	if info.Label != nil {
		dv.TypedSpec().Label = *info.Label
	} else {
		dv.TypedSpec().Label = ""
	}

	dv.TypedSpec().BlockSize = info.BlockSize
	dv.TypedSpec().FilesystemBlockSize = info.FilesystemBlockSize
	dv.TypedSpec().ProbedSize = info.ProbedSize
}

// checkPartitionDevice reports whether the partition device matches the partition in the table on disk,
// and logs a mismatch once.
func (ctrl *DiscoveryController) checkPartitionDevice(logger *zap.Logger, partID, partDevicePath string, nested blkid.NestedProbeResult) bool {
	if kernelPartitionMatches(partDevicePath, nested) {
		delete(ctrl.mismatchedPartitions, partID)

		return true
	}

	if _, logged := ctrl.mismatchedPartitions[partID]; !logged {
		ctrl.mismatchedPartitions[partID] = struct{}{}

		logger.Warn("partition device does not match the partition table on disk, waiting for the kernel to re-read the partition table (or a reboot)",
			zap.Uint("partition", nested.PartitionIndex),
			zap.String("partition_device", partID),
		)
	}

	return false
}

// kernelPartitionMatches reports whether the kernel partition at the sysfs path covers the same
// bytes as the partition in the table on disk.
//
// The two disagree when the table on disk was rewritten, but the kernel failed to pick up the new
// layout (e.g. a partition in use could not be moved), and they stay apart until the kernel reads
// the table again: the partition device with the same number is then another partition.
func kernelPartitionMatches(sysfsPath string, nested blkid.NestedProbeResult) bool {
	start, err := os.ReadFile(filepath.Join(sysfsPath, "start"))
	if errors.Is(err, os.ErrNotExist) {
		// a device-mapper partition map has no start, and it is laid from the table on disk
		return true
	}

	if err != nil {
		return false
	}

	size, err := os.ReadFile(filepath.Join(sysfsPath, "size"))
	if err != nil {
		return false
	}

	// sysfs reports both in 512-byte sectors, whatever the sector size of the device
	startSectors, err := strconv.ParseUint(strings.TrimSpace(string(start)), 10, 64)
	if err != nil {
		return false
	}

	sizeSectors, err := strconv.ParseUint(strings.TrimSpace(string(size)), 10, 64)
	if err != nil {
		return false
	}

	return startSectors*512 == nested.PartitionOffset && sizeSectors*512 == nested.PartitionSize
}
