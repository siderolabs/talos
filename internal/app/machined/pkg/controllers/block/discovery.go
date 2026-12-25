// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package block

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	genmaps "github.com/siderolabs/gen/maps"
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
	// CheckAvailability overrides the live pre-open check when provided.
	CheckAvailability func(string) error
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
	lastObservedMajors := map[string]int{}

	// whenever new DiscoveryRefresh requests are received, the devices are re-probed.
	var lastObservedDiscoveryRefreshRequest int

	refreshPending := false

	// nextRescan holds the pool of devices to be rescanned in the next batch.
	nextRescan := map[string]int{}
	deferred := map[string]struct{}{}

	rescanTicker := time.NewTicker(100 * time.Millisecond)
	defer rescanTicker.Stop()

	availabilityTicker := time.NewTicker(2 * time.Second)
	defer availabilityTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-availabilityTicker.C:
			if len(deferred) == 0 {
				continue
			}

			retryBatch, nextDeferred, err := ctrl.rescan(ctx, r, logger, genmaps.Keys(deferred), deferred)
			if err != nil {
				return fmt.Errorf("failed to retry unavailable devices: %w", err)
			}

			deferred = nextDeferred

			for id := range retryBatch {
				nextRescan[id] = lastObservedGenerations[id]
			}
		case <-rescanTicker.C:
			if len(nextRescan) == 0 {
				continue
			}

			logger.Debug("rescanning devices", zap.Strings("devices", genmaps.Keys(nextRescan)))

			if nextRescanBatch, nextDeferred, err := ctrl.rescan(ctx, r, logger, genmaps.Keys(nextRescan), deferred); err != nil {
				return fmt.Errorf("failed to rescan devices: %w", err)
			} else {
				deferred = nextDeferred
				nextRescan = map[string]int{}

				for id := range nextRescanBatch {
					nextRescan[id] = lastObservedGenerations[id]
				}
			}

			// Availability deferrals must not hold up the boot refresh acknowledgment.
			if len(nextRescan) != 0 {
				continue
			}

			if err := writeDiscoveryRefreshStatus(ctx, r, lastObservedDiscoveryRefreshRequest); err != nil {
				return err
			}

			refreshPending = false
		case <-r.EventCh():
			refreshRequest, err := safe.ReaderGetByID[*block.DiscoveryRefreshRequest](ctx, r, block.RefreshID)
			if err != nil && !state.IsNotFoundError(err) {
				return fmt.Errorf("failed to get refresh request: %w", err)
			}

			if refreshRequest != nil && refreshRequest.TypedSpec().Request != lastObservedDiscoveryRefreshRequest {
				lastObservedDiscoveryRefreshRequest = refreshRequest.TypedSpec().Request
				refreshPending = true

				// Force a fresh probe of eligible devices; unavailable devices retain their
				// observations and remain on the slower retry cadence.
				for id := range lastObservedGenerations {
					if _, unavailable := deferred[id]; unavailable {
						continue
					}

					delete(lastObservedGenerations, id)
					delete(lastObservedMajors, id)
				}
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
					if _, observed := lastObservedGenerations[device.Metadata().ID()]; observed {
						nextRescan[device.Metadata().ID()] = device.TypedSpec().Generation
					}

					delete(lastObservedGenerations, device.Metadata().ID())
					delete(lastObservedMajors, device.Metadata().ID())
					delete(deferred, device.Metadata().ID())

					continue
				}

				allDevices[device.Metadata().ID()] = struct{}{}
				if device.TypedSpec().Major == blockdev.DRBDMajor {
					generation, observed := lastObservedGenerations[device.Metadata().ID()]
					if !observed || generation != device.TypedSpec().Generation || lastObservedMajors[device.Metadata().ID()] != blockdev.DRBDMajor {
						nextRescan[device.Metadata().ID()] = device.TypedSpec().Generation
					}

					lastObservedGenerations[device.Metadata().ID()] = device.TypedSpec().Generation
					lastObservedMajors[device.Metadata().ID()] = blockdev.DRBDMajor
					delete(deferred, device.Metadata().ID())

					continue
				}

				if device.TypedSpec().Parent != "" {
					parents[device.Metadata().ID()] = device.TypedSpec().Parent
				}

				generation, observed := lastObservedGenerations[device.Metadata().ID()]
				if observed && device.TypedSpec().Generation == generation && device.TypedSpec().Major == lastObservedMajors[device.Metadata().ID()] {
					continue
				}

				delete(deferred, device.Metadata().ID())

				nextRescan[device.Metadata().ID()] = device.TypedSpec().Generation
				lastObservedGenerations[device.Metadata().ID()] = device.TypedSpec().Generation
				lastObservedMajors[device.Metadata().ID()] = device.TypedSpec().Major
			}

			// remove child devices if the parent is marked for rescan
			for id := range nextRescan {
				if parent, ok := parents[id]; ok {
					if _, ok := nextRescan[parent]; ok {
						delete(nextRescan, id)
					}
				}
			}

			// Removed devices need cleanup even if their last probe was deferred.
			for id := range lastObservedGenerations {
				if _, ok := allDevices[id]; !ok {
					nextRescan[id] = lastObservedGenerations[id]
					delete(lastObservedGenerations, id)
					delete(lastObservedMajors, id)
					delete(deferred, id)
				}
			}

			for id := range deferred {
				if _, present := allDevices[id]; !present {
					delete(deferred, id)
					nextRescan[id] = 0
				}
			}

			// With only deferred devices there is no fast batch to acknowledge the refresh.
			if refreshPending && len(nextRescan) == 0 {
				if err := writeDiscoveryRefreshStatus(ctx, r, lastObservedDiscoveryRefreshRequest); err != nil {
					return err
				}

				refreshPending = false
			}
		}
	}
}

func writeDiscoveryRefreshStatus(ctx context.Context, r controller.Runtime, request int) error {
	if err := safe.WriterModify(ctx, r, block.NewDiscoveryRefreshStatus(block.NamespaceName, block.RefreshID), func(status *block.DiscoveryRefreshStatus) error {
		status.TypedSpec().Request = request

		return nil
	}); err != nil {
		return fmt.Errorf("failed to write discovery refresh status: %w", err)
	}

	return nil
}

//nolint:gocyclo,cyclop
func (ctrl *DiscoveryController) rescan(
	ctx context.Context, r controller.Runtime, logger *zap.Logger, ids []string, previousDeferred map[string]struct{},
) (map[string]struct{}, map[string]struct{}, error) {
	failedIDs := map[string]struct{}{}
	touchedIDs := map[string]struct{}{}
	nextRescan := map[string]struct{}{}
	deferred := maps.Clone(previousDeferred)

	for _, id := range ids {
		_, wasDeferred := previousDeferred[id]
		delete(deferred, id)

		device, err := safe.ReaderGetByID[*block.Device](ctx, r, id)
		if err != nil {
			if state.IsNotFoundError(err) {
				failedIDs[id] = struct{}{}

				continue
			}

			return nil, nil, fmt.Errorf("failed to get device: %w", err)
		}

		if device.TypedSpec().Major == blockdev.DRBDMajor || device.TypedSpec().Major == 1 {
			failedIDs[id] = struct{}{}

			continue
		}

		err = ctrl.probeDevice(ctx, r, logger, id, device, touchedIDs)
		if err != nil {
			switch {
			case xerrors.TagIs[errDeviceUnavailable](err):
				if !wasDeferred {
					logger.Debug("device unavailable, deferring discovery", zap.String("device", id), zap.Error(err))
				}

				deferred[id] = struct{}{}
			case xerrors.TagIs[errFailedLock](err), xerrors.TagIs[errPartitionPending](err):
				// a transient condition which is expected to clear on its own, so scan the
				// device again shortly
				nextRescan[id] = struct{}{}
			case xerrors.TagIs[errProbeFailure](err), xerrors.TagIs[errDeviceGone](err):
				failedIDs[id] = struct{}{}
			default:
				return nil, nil, fmt.Errorf("failed to process device %s: %w", id, err)
			}
		}
	}

	// clean up discovered volumes
	discoveredVolumes, err := safe.ReaderListAll[*block.DiscoveredVolume](ctx, r)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to list discovered volumes: %w", err)
	}

	for dv := range discoveredVolumes.All() {
		if _, ok := touchedIDs[dv.Metadata().ID()]; ok {
			continue
		}
		// Keep the last observation and its children while pre-open admission is transiently unavailable.
		if _, blocked := deferred[dv.Metadata().ID()]; blocked {
			continue
		}

		if _, blocked := deferred[dv.TypedSpec().Parent]; blocked {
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
				return nil, nil, fmt.Errorf("failed to destroy discovered volume: %w", err)
			}
		}
	}

	return nextRescan, deferred, nil
}

// Tags used internally to classify errors.
type (
	// errFailedLock is a device which is locked by someone else right now.
	errFailedLock struct{}
	// errProbeFailure is a device which could not be probed.
	errProbeFailure struct{}
	// errPartitionPending is a device whose partition table names a partition the kernel has not
	// published a device for yet.
	errPartitionPending struct{}
	// errDeviceUnavailable is a transient pre-open admission failure.
	errDeviceUnavailable struct{}
	// errDeviceGone is a device which disappeared before it could be probed.
	errDeviceGone struct{}
)

//nolint:gocyclo,cyclop
func (ctrl *DiscoveryController) probeDevice(ctx context.Context, r controller.Runtime, logger *zap.Logger, id string, device *block.Device, touchedIDs map[string]struct{}) error {
	logger = logger.With(zap.String("device", id))
	devPath := filepath.Join("/dev", id)

	checkAvailability := ctrl.CheckAvailability
	if checkAvailability == nil {
		checkAvailability = blockdev.CheckReadAvailability
	}

	if err := checkAvailability(devPath); err != nil {
		if deviceMissing(devPath, err) {
			return xerrors.NewTaggedf[errDeviceGone]("blockdevice %s is gone: %w", devPath, err)
		}

		return xerrors.NewTaggedf[errDeviceUnavailable]("blockdevice %s is unavailable: %w", devPath, err)
	}

	bd, err := blockdev.NewFromPath(devPath)
	if err != nil {
		// the device might be gone between the event and the probe, e.g. a partition which is removed and
		// re-created by a partition table update: the probe is skipped, as there is nothing to probe, and the
		// device comes back with an event of its own (or as a partition of its disk, which is probed again)
		if isDeviceGone(err) {
			logger.Debug("device is gone, skipping probe", zap.Error(err))

			return xerrors.NewTaggedf[errDeviceGone]("blockdevice %s is gone: %w", devPath, err)
		}

		// A secondary DRBD device may refuse a read-only open while its peer is primary.
		if errors.Is(err, unix.EMEDIUMTYPE) {
			logger.Debug("device cannot be probed", zap.Error(err))

			return xerrors.NewTaggedf[errProbeFailure]("failed to open blockdevice %s: %w", devPath, err)
		}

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

		if err = ctrl.writeNestedVolume(ctx, r, partID, filepath.Join("/dev", partID), partDevicePath, id, devPath, info, nested); err != nil {
			return err
		}

		touchedIDs[partID] = struct{}{}
	}

	if len(pendingPartitions) > 0 {
		logger.Debug("partition devices have not appeared yet", zap.Uints("partitions", pendingPartitions))

		return xerrors.NewTaggedf[errPartitionPending]("partitions %v of blockdevice %s have no device yet", pendingPartitions, devPath)
	}

	return nil
}

// isDeviceGone checks whether the error from opening a device means that the device is not there anymore.
func isDeviceGone(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, unix.ENXIO) || errors.Is(err, unix.ENODEV)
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
