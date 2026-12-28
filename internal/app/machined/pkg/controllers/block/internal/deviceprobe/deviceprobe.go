// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package deviceprobe probes a block device for the filesystems and partitions on it.
package deviceprobe

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/siderolabs/gen/xerrors"
	"github.com/siderolabs/gen/xslices"
	"github.com/siderolabs/go-blockdevice/v2/blkid"
	blockdev "github.com/siderolabs/go-blockdevice/v2/block"
	"github.com/siderolabs/go-blockdevice/v2/partitioning"
	"go.uber.org/zap"
	"golang.org/x/sys/unix"
)

// Tags used to classify errors.
type (
	// LockedTag is a device which is locked by someone else right now.
	LockedTag struct{}
	// FailureTag is a device which could not be probed.
	FailureTag struct{}
	// PartitionPendingTag is a device whose partition table names a partition the kernel has not
	// published a device for yet.
	PartitionPendingTag struct{}
	// GoneTag is a device which disappeared before it could be probed.
	GoneTag struct{}
)

// Result is the result of probing a device.
type Result struct {
	// Info describes the device itself.
	Info *blkid.Info

	// Partitions are the partitions of the device which can be published.
	Partitions []Partition
}

// Partition is a partition of the probed device.
type Partition struct {
	// ID is the name of the partition device.
	ID string

	// DevPath and DevicePath are the /dev and the sysfs paths of the partition device.
	//
	// They are empty for a partition which never gets a device of its own.
	DevPath    string
	DevicePath string

	blkid.NestedProbeResult
}

// Probe the device with the given ID (name under /dev).
//
// The call might block forever if the device doesn't respond, and there is no way to interrupt it: the
// thread might be in the uninterruptible sleep.
//
// If the device itself was probed, but its partitions were not (all) resolved, both the result and the error
// are returned.
//
//nolint:gocyclo,cyclop
func Probe(logger *zap.Logger, id string) (*Result, error) {
	devPath := filepath.Join("/dev", id)

	bd, err := blockdev.NewFromPath(devPath)
	if err != nil {
		// the device might be gone between the event and the probe, e.g. a partition which is removed and
		// re-created by a partition table update: the probe is skipped, as there is nothing to probe, and the
		// device comes back with an event of its own (or as a partition of its disk, which is probed again)
		if isDeviceGone(err) {
			logger.Debug("device is gone, skipping probe", zap.Error(err))

			return nil, xerrors.NewTaggedf[GoneTag]("blockdevice %s is gone: %w", devPath, err)
		}

		// A secondary DRBD device may refuse a read-only open while its peer is primary.
		if errors.Is(err, unix.EMEDIUMTYPE) {
			logger.Debug("device cannot be probed", zap.Error(err))

			return nil, xerrors.NewTaggedf[FailureTag]("failed to open blockdevice %s: %w", devPath, err)
		}

		return nil, fmt.Errorf("failed to open blockdevice %s: %w", devPath, err)
	}

	defer bd.Close() //nolint:errcheck

	// don't wait for the lock, the caller tries again later
	if err = bd.TryLock(false); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) {
			logger.Debug("failed to lock device, retrying later")

			return nil, xerrors.NewTaggedf[LockedTag]("failed to lock blockdevice %s: %w", devPath, err)
		}

		return nil, fmt.Errorf("failed to lock blockdevice %s: %w", devPath, err)
	}

	defer bd.Unlock() //nolint:errcheck

	info, err := blkid.Probe(
		bd.File(),
		blkid.WithProbeLogger(logger),
		blkid.WithSkipLocking(true),
	)
	if err != nil {
		logger.Debug("failed to probe device", zap.Error(err))

		return nil, xerrors.NewTaggedf[FailureTag]("failed to probe blockdevice %s: %w", devPath, err)
	}

	logger.Debug("probed device", zap.Any("info", info))

	result := &Result{Info: info}

	// only a whole disk has partitions, a partition is always a single volume
	if !info.WholeDisk {
		return result, nil
	}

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

			return result, xerrors.NewTaggedf[FailureTag]("failed to sync the partition maps of blockdevice %s: %w", devPath, err)
		}

		// some devices never get partition devices: the kernel never partitions a CD-ROM, so the
		// partitions of a hybrid ISO image (e.g. the EFI System Partition sd-boot was loaded from)
		// exist only in its partition table, and they are published without a device
		hasPartitionDevices, err = bd.HasPartitionDevices()
		if err != nil {
			return result, fmt.Errorf("failed to check for partition devices: %w", err)
		}

		// the devices of the partitions are resolved from the kernel rather than composed from the
		// name of the disk: a device-mapper disk has no kernel partitions at all, and its
		// partitions are device-mapper devices of their own, with unrelated names
		if hasPartitionDevices {
			devicePartitions, err = bd.GetPartitionDevices()
			if err != nil {
				return result, fmt.Errorf("failed to get partition devices: %w", err)
			}
		}
	}

	for _, nested := range info.Parts {
		if !hasPartitionDevices {
			// the ID only has to be unique, as there is no device to resolve it to
			partID := partitioning.DevName(id, nested.PartitionIndex) //nolint:staticcheck // we are synthesizing the name here, it doesn't exist in the kernel

			result.Partitions = append(result.Partitions, Partition{ID: partID, NestedProbeResult: nested})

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

		result.Partitions = append(result.Partitions, Partition{
			ID:                partID,
			DevPath:           filepath.Join("/dev", partID),
			DevicePath:        partDevicePath,
			NestedProbeResult: nested,
		})
	}

	if len(pendingPartitions) > 0 {
		logger.Debug("partition devices have not appeared yet", zap.Uints("partitions", pendingPartitions))

		return result, xerrors.NewTaggedf[PartitionPendingTag]("partitions %v of blockdevice %s have no device yet", pendingPartitions, devPath)
	}

	return result, nil
}

// isDeviceGone checks whether the error from opening a device means that the device is not there anymore.
func isDeviceGone(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, unix.ENXIO) || errors.Is(err, unix.ENODEV)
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
