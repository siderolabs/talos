// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package storage

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/hashicorp/go-multierror"
	"github.com/siderolabs/gen/optional"
	blockdevice "github.com/siderolabs/go-blockdevice/v2/block"
	"go.uber.org/zap"

	machineruntime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/pkg/lvm"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/v1alpha1"
)

// LVMActivator is the activation controller's LVM subset.
type LVMActivator interface {
	PVScanAutoActivation(ctx context.Context, devicePath string, devices []string) (map[string]string, error)
	ForgetOnlinePV(devicePath string) error
	VGChangeActivate(ctx context.Context, vgName string, devices []string) error
	VGS(ctx context.Context, opts lvm.VGSOptions) ([]lvm.VG, error)
	PVS(ctx context.Context, opts lvm.PVSOptions) ([]lvm.PV, error)
}

// LVMActivationController activates discovered LVM volume groups.
type LVMActivationController struct {
	V1Alpha1Mode      machineruntime.Mode
	LVM               LVMActivator
	CheckAvailability func(string) error
	RetryInterval     time.Duration

	seenVolumes   map[string]struct{}
	activatedVGs  map[string]struct{}
	pendingVGs    map[string]struct{}
	retryDeferred bool
}

func (ctrl *LVMActivationController) availability(path string) error {
	if ctrl.CheckAvailability != nil {
		return ctrl.CheckAvailability(path)
	}

	return blockdevice.CheckAvailability(path)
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

	if ctrl.pendingVGs == nil {
		ctrl.pendingVGs = map[string]struct{}{}
	}

	if ctrl.V1Alpha1Mode.IsAgent() {
		// in agent mode, we don't want to activate LVMs
		return nil
	}

	retryInterval := ctrl.RetryInterval
	if retryInterval <= 0 {
		retryInterval = 5 * time.Second
	}

	for {
		var retry <-chan time.Time
		if len(ctrl.pendingVGs) != 0 || ctrl.retryDeferred {
			retry = time.After(retryInterval)
		}

		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		case <-retry:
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

		selection := selectLVMPhysicalVolumes(discoveredVolumes, disks, ctrl.availability)
		ctrl.retryDeferred = selection.deferred
		mpathOf, pendingPaths, pathPVs := selection.mpathOf, selection.pending, selection.pathPVs

		devices := selection.devices
		// Remember pre-existing non-PVs even when no eligible PV can be scanned.
		// A later format transition must not be mistaken for an old PV.
		for dv := range discoveredVolumes.All() {
			if !skipLVMDevice(dv.TypedSpec()) && dv.TypedSpec().Name != lvmPVSignature {
				ctrl.seenVolumes[dv.Metadata().ID()] = struct{}{}
			}
		}

		if len(devices) == 0 {
			continue
		}

		var multiErr error

		for vgName := range ctrl.pendingVGs {
			if _, done := ctrl.activatedVGs[vgName]; done || !ctrl.membersAvailable(ctx, vgName, devices) {
				continue
			}

			if err := ctrl.LVM.VGChangeActivate(ctx, vgName, devices); err != nil {
				multiErr = multierror.Append(multiErr, fmt.Errorf("retry activation of %s: %w", vgName, err))
			} else {
				ctrl.activatedVGs[vgName] = struct{}{}
				delete(ctrl.pendingVGs, vgName)
			}
		}

		for dv := range discoveredVolumes.All() {
			if skipLVMDevice(dv.TypedSpec()) {
				continue
			}

			if dv.TypedSpec().Name != lvmPVSignature {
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

			if !containsDevice(devices, dv.TypedSpec().DevPath) {
				continue
			}

			logger.Debug("checking device for LVM volume activation", zap.String("device", dv.TypedSpec().DevPath))

			vgName, err := ctrl.checkVGNeedsActivation(ctx, dv.TypedSpec().DevPath, devices)
			if paths := pathPVs[diskOf(dv)]; err != nil && ctx.Err() == nil && len(paths) > 0 && ctrl.availability(dv.TypedSpec().DevPath) == nil {
				// A path device scanned before multipathd assembled the map left its
				// online record behind, so LVM refuses the map as a duplicate PV.
				// pvscan never drops the record of a device that still exists, so drop it here.
				for _, path := range paths {
					if ctrl.availability(path) != nil {
						continue
					}

					if forgetErr := ctrl.LVM.ForgetOnlinePV(path); forgetErr != nil {
						logger.Warn("failed to drop LVM online record of multipath path device", zap.String("device", path), zap.Error(forgetErr))
					}
				}

				vgName, err = ctrl.checkVGNeedsActivation(ctx, dv.TypedSpec().DevPath, devices)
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

			ctrl.pendingVGs[vgName] = struct{}{}

			logger.Info("activating LVM volume", zap.String("name", vgName))

			if !ctrl.membersAvailable(ctx, vgName, devices) {
				continue
			}

			if err = ctrl.LVM.VGChangeActivate(ctx, vgName, devices); err != nil {
				multiErr = multierror.Append(multiErr, fmt.Errorf("failed to activate LVM volume %s: %w", vgName, err))
			} else {
				ctrl.activatedVGs[vgName] = struct{}{}
				delete(ctrl.pendingVGs, vgName)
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
func (ctrl *LVMActivationController) checkVGNeedsActivation(ctx context.Context, devicePath string, devices []string) (string, error) {
	if err := ctrl.availability(devicePath); err != nil {
		return "", fmt.Errorf("LVM PV %s unavailable: %w", devicePath, err)
	}

	udev, err := ctrl.LVM.PVScanAutoActivation(ctx, devicePath, devices)
	if err != nil {
		return "", fmt.Errorf("failed to check if LVM volume backed by device %s needs activation: %w", devicePath, err)
	}

	return udev[lvm.UdevKeyVGNameComplete], nil
}

// membersAvailable validates the complete VG against a fresh restricted report;
// a pvscan online claim by itself does not prove that the entire VG is usable.
func (ctrl *LVMActivationController) membersAvailable(ctx context.Context, name string, devices []string) bool {
	if len(devices) == 0 || !ctrl.devicesAvailable(devices) {
		return false
	}

	vgs, err := ctrl.LVM.VGS(ctx, lvm.VGSOptions{Devices: devices})
	if err != nil {
		return false
	}

	if !ctrl.devicesAvailable(devices) {
		return false
	}

	pvs, err := ctrl.LVM.PVS(ctx, lvm.PVSOptions{Devices: devices})
	if err != nil {
		return false
	}

	for _, vg := range vgs {
		if vg.Name == name {
			return ctrl.completeVG(vg, pvs, devices)
		}
	}

	return false
}

func (ctrl *LVMActivationController) completeVG(vg lvm.VG, pvs []lvm.PV, devices []string) bool {
	if vg.Partial != "" || vg.MissingPVCount != "0" && vg.MissingPVCount != "" {
		return false
	}

	count, err := strconv.Atoi(vg.PVCount)
	if err != nil || count <= 0 {
		return false
	}

	seen := vgMemberDevices(vg.Name, pvs, devices)

	return len(seen) == count && ctrl.devicesAvailable(devices)
}

func vgMemberDevices(name string, pvs []lvm.PV, devices []string) map[string]bool {
	seen := map[string]bool{}

	for _, pv := range pvs {
		if pv.VGName == name && pv.UUID != "" && pv.Missing == "" && containsDevice(devices, pv.Device) {
			seen[devKey(pv.Device)] = true
		}
	}

	return seen
}

func (ctrl *LVMActivationController) devicesAvailable(devices []string) bool {
	for _, device := range devices {
		if ctrl.availability(device) != nil {
			return false
		}
	}

	return true
}
