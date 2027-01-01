// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package storage

import (
	"cmp"
	"context"
	"fmt"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/hashicorp/go-multierror"
	"github.com/siderolabs/gen/optional"
	"go.uber.org/zap"

	machineruntime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/pkg/lvm"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/v1alpha1"
)

// LVMActivator is the activation controller's LVM subset.
type LVMActivator interface {
	PVScanAutoActivation(ctx context.Context, devicePath string) (map[string]string, error)
	ForgetOnlinePV(devicePath string) error
	VGChangeActivate(ctx context.Context, vgName string) error
}

// LVMActivationController activates discovered LVM volume groups.
type LVMActivationController struct {
	V1Alpha1Mode machineruntime.Mode
	LVM          LVMActivator

	seenVolumes  map[string]struct{}
	activatedVGs map[string]struct{}
}

// Name implements controller.Controller interface.
func (ctrl *LVMActivationController) Name() string {
	return "storage.LVMActivationController"
}

// Inputs implements controller.Controller interface.
func (ctrl *LVMActivationController) Inputs() []controller.Input {
	return []controller.Input{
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
			Namespace: block.NamespaceName,
			Type:      block.VolumeStatusType,
			ID:        optional.Some(constants.MetaPartitionLabel),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: v1alpha1.NamespaceName,
			Type:      v1alpha1.ServiceType,
			ID:        optional.Some("udevd"),
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *LVMActivationController) Outputs() []controller.Output {
	return nil
}

// preconditions wait for udevd and META.
func (ctrl *LVMActivationController) preconditions(ctx context.Context, r controller.Reader, logger *zap.Logger) (bool, error) {
	udevdService, err := safe.ReaderGetByID[*v1alpha1.Service](ctx, r, "udevd")
	if err != nil && !state.IsNotFoundError(err) {
		return false, fmt.Errorf("failed to get udevd service: %w", err)
	}

	if udevdService == nil {
		logger.Debug("udevd service not registered yet")

		return false, nil
	}

	if !udevdService.TypedSpec().Running || !udevdService.TypedSpec().Healthy {
		logger.Debug("waiting for udevd service to be running and healthy")

		return false, nil
	}

	meta, err := safe.ReaderGetByID[*block.VolumeStatus](ctx, r, constants.MetaPartitionLabel)
	if err != nil && !state.IsNotFoundError(err) {
		return false, fmt.Errorf("failed to get meta partition info: %w", err)
	}

	if meta == nil {
		logger.Debug("meta partition not registered yet")

		return false, nil
	}

	if meta.TypedSpec().Phase != block.VolumePhaseReady {
		logger.Debug("meta partition not ready yet")

		return false, nil
	}

	return true, nil
}

// Run implements controller.Controller interface.
//
//nolint:gocyclo,cyclop
func (ctrl *LVMActivationController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	if ctrl.seenVolumes == nil {
		ctrl.seenVolumes = map[string]struct{}{}
	}

	if ctrl.activatedVGs == nil {
		ctrl.activatedVGs = map[string]struct{}{}
	}

	if ctrl.V1Alpha1Mode.IsAgent() {
		// in agent mode, we don't want to activate LVMs
		return nil
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		ok, err := ctrl.preconditions(ctx, r, logger)
		if err != nil {
			return err
		}

		if !ok {
			continue
		}

		discoveredVolumes, err := safe.ReaderListAll[*block.DiscoveredVolume](ctx, r)
		if err != nil {
			return fmt.Errorf("failed to list discovered volumes: %w", err)
		}

		disks, err := safe.ReaderListAll[*block.Disk](ctx, r)
		if err != nil {
			return fmt.Errorf("failed to list disks: %w", err)
		}

		mpathOf, pendingPaths := multipathPaths(disks)

		// pathPVs lists, per multipath map disk, the PVs seen through its path devices.
		pathPVs := map[string][]string{}

		for dv := range discoveredVolumes.All() {
			if skipLVMDevice(dv.TypedSpec()) || dv.TypedSpec().Name != "lvm2-pv" {
				continue
			}

			if mapID, ok := mpathOf[diskOf(dv)]; ok {
				pathPVs[mapID] = append(pathPVs[mapID], dv.TypedSpec().DevPath)
			}
		}

		var multiErr error

		for dv := range discoveredVolumes.All() {
			if skipLVMDevice(dv.TypedSpec()) {
				continue
			}

			if dv.TypedSpec().Name != "lvm2-pv" {
				// Only activate pre-existing LVM volumes, not ones just formatted.
				ctrl.seenVolumes[dv.Metadata().ID()] = struct{}{}

				continue
			}

			if _, ok := ctrl.seenVolumes[dv.Metadata().ID()]; ok {
				continue
			}

			// LVM must see the PV only through the multipath map, never through a path device.
			if _, ok := mpathOf[diskOf(dv)]; ok {
				continue
			}

			// Activating now would build the LVs on one path and keep multipathd from assembling the map.
			if _, ok := pendingPaths[diskOf(dv)]; ok {
				logger.Debug("waiting for multipath map before LVM volume activation", zap.String("device", dv.TypedSpec().DevPath))

				continue
			}

			logger.Debug("checking device for LVM volume activation", zap.String("device", dv.TypedSpec().DevPath))

			vgName, err := ctrl.checkVGNeedsActivation(ctx, dv.TypedSpec().DevPath)
			if paths := pathPVs[diskOf(dv)]; err != nil && len(paths) > 0 {
				// A path device scanned before multipathd assembled the map left its
				// online record behind, so LVM refuses the map as a duplicate PV.
				// pvscan never drops the record of a device that still exists, so drop it here.
				for _, path := range paths {
					if forgetErr := ctrl.LVM.ForgetOnlinePV(path); forgetErr != nil {
						logger.Warn("failed to drop LVM online record of multipath path device", zap.String("device", path), zap.Error(forgetErr))
					}
				}

				vgName, err = ctrl.checkVGNeedsActivation(ctx, dv.TypedSpec().DevPath)
			}

			if err != nil {
				multiErr = multierror.Append(multiErr, err)

				continue
			}

			if vgName == "" {
				continue
			}

			if _, ok := ctrl.activatedVGs[vgName]; ok {
				continue
			}

			logger.Info("activating LVM volume", zap.String("name", vgName))

			if err = ctrl.LVM.VGChangeActivate(ctx, vgName); err != nil {
				multiErr = multierror.Append(multiErr, fmt.Errorf("failed to activate LVM volume %s: %w", vgName, err))
			} else {
				ctrl.activatedVGs[vgName] = struct{}{}
			}
		}

		if multiErr != nil {
			return multiErr
		}
	}
}

// multipathPaths returns the path disks of assembled multipath maps (path disk -> map disk), and
// the disks that look like paths of a map multipathd has not assembled yet: SAN disks sharing a WWID.
//
//nolint:gocyclo
func multipathPaths(disks safe.List[*block.Disk]) (mpathOf map[string]string, pending map[string]struct{}) {
	mpathOf = map[string]string{}
	byWWID := map[string][]string{}

	for disk := range disks.All() {
		spec := disk.TypedSpec()

		if spec.DeviceMapperKind == "mpath" {
			for _, path := range spec.SecondaryDisks {
				mpathOf[path] = disk.Metadata().ID()
			}
		}

		// Only SAN transports: disks without a VPD identifier (e.g. QEMU SCSI disks
		// without a serial) get the same synthesized WWID without being multipath.
		switch spec.Transport {
		case "fc", "iscsi", "sas":
			if spec.WWID != "" && spec.DeviceMapperName == "" {
				byWWID[spec.WWID] = append(byWWID[spec.WWID], disk.Metadata().ID())
			}
		}
	}

	pending = map[string]struct{}{}

	for _, ids := range byWWID {
		if len(ids) < 2 {
			continue
		}

		for _, id := range ids {
			if _, assembled := mpathOf[id]; !assembled {
				pending[id] = struct{}{}
			}
		}
	}

	return mpathOf, pending
}

// diskOf returns the disk a discovered volume belongs to: its parent for a partition, itself otherwise.
func diskOf(dv *block.DiscoveredVolume) string {
	return cmp.Or(dv.TypedSpec().Parent, dv.Metadata().ID())
}

// checkVGNeedsActivation returns VG name if auto-activation is needed.
func (ctrl *LVMActivationController) checkVGNeedsActivation(ctx context.Context, devicePath string) (string, error) {
	udev, err := ctrl.LVM.PVScanAutoActivation(ctx, devicePath)
	if err != nil {
		return "", fmt.Errorf("failed to check if LVM volume backed by device %s needs activation: %w", devicePath, err)
	}

	return udev[lvm.UdevKeyVGNameComplete], nil
}
