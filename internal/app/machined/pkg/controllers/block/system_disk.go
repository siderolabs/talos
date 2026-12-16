// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package block

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

// SystemDiskController determines the system disk: the disk of the META volume.
type SystemDiskController struct{}

// Name implements controller.Controller interface.
func (ctrl *SystemDiskController) Name() string {
	return "block.SystemDiskController"
}

// Inputs implements controller.Controller interface.
func (ctrl *SystemDiskController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: block.NamespaceName,
			Type:      block.VolumeStatusType,
			ID:        optional.Some(constants.MetaPartitionLabel),
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *SystemDiskController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: block.SystemDiskType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
func (ctrl *SystemDiskController) Run(ctx context.Context, r controller.Runtime, _ *zap.Logger) error {
	for {
		select {
		case <-r.EventCh():
		case <-ctx.Done():
			return nil
		}

		metaStatus, err := safe.ReaderGetByID[*block.VolumeStatus](ctx, r, constants.MetaPartitionLabel)
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("failed to get META volume status: %w", err)
		}

		if systemDiskPath := systemDiskPath(metaStatus); systemDiskPath != "" {
			if err = safe.WriterModify(ctx, r, block.NewSystemDisk(block.NamespaceName, block.SystemDiskID), func(d *block.SystemDisk) error {
				d.TypedSpec().DiskID = filepath.Base(systemDiskPath)
				d.TypedSpec().DevPath = systemDiskPath

				return nil
			}); err != nil {
				return fmt.Errorf("failed to write system disk: %w", err)
			}
		} else {
			if err = r.Destroy(ctx, block.NewSystemDisk(block.NamespaceName, block.SystemDiskID).Metadata()); err != nil && !state.IsNotFoundError(err) {
				return fmt.Errorf("failed to destroy system disk: %w", err)
			}
		}
	}
}

// systemDiskPath returns the device path of the system disk, or an empty string if it's not known.
//
// The system disk is the disk of the META partition Talos is using: a META partition label is not enough,
// as other disks might carry it as well, e.g. a disk of a Talos guest which shows up on the host.
//
// The META volume is located once (on the boot disk, if it's known), and it's kept until the machine goes
// down, so the system disk doesn't change when another disk shows up, and it's still known late in the
// upgrade and reboot sequences.
func systemDiskPath(metaStatus *block.VolumeStatus) string {
	if metaStatus == nil {
		return ""
	}

	devPath := metaStatus.TypedSpec().ParentLocation

	// ignore loop devices, a disk image of Talos might be attached there, and it's never the system disk
	if strings.HasPrefix(filepath.Base(devPath), "loop") {
		return ""
	}

	return devPath
}
