// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package storage

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/hashicorp/go-multierror"
	blockdevice "github.com/siderolabs/go-blockdevice/v2/block"
	"go.uber.org/zap"
	"golang.org/x/sys/unix"

	machineruntime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/pkg/lvm"
	blockres "github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/storage"
)

// LVMProvisioner is the reconciler's LVM subset.
type LVMProvisioner interface {
	PVCreate(ctx context.Context, device string) error
	VGCreate(ctx context.Context, vg string, pvs ...string) error
	VGExtend(ctx context.Context, vg string, devices []string, pvs ...string) error
}

// LVMVolumeGroupReconcileController applies PV/VG state.
//
// Additive only. Destructive ops go through LVMService wipe RPCs.
type LVMVolumeGroupReconcileController struct {
	V1Alpha1Mode machineruntime.Mode
	LVM          LVMProvisioner
	// CheckAvailability overrides the live block check for synthetic controller fixtures.
	CheckAvailability func(string) error
}

// Name implements controller.Controller interface.
func (ctrl *LVMVolumeGroupReconcileController) Name() string {
	return "storage.LVMVolumeGroupReconcileController"
}

// Inputs implements controller.Controller interface.
func (ctrl *LVMVolumeGroupReconcileController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: storage.NamespaceName,
			Type:      storage.LVMVolumeGroupSpecType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: storage.NamespaceName,
			Type:      storage.LVMVolumeGroupStatusType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: storage.NamespaceName,
			Type:      storage.LVMPhysicalVolumeStatusType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: blockres.NamespaceName,
			Type:      blockres.DiscoveredVolumeType,
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *LVMVolumeGroupReconcileController) Outputs() []controller.Output {
	return nil
}

// Run implements controller.Controller interface.
//
//nolint:gocyclo,cyclop
func (ctrl *LVMVolumeGroupReconcileController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	// in container mode, no devices, nothing to provision
	if ctrl.V1Alpha1Mode == machineruntime.ModeContainer {
		return nil
	}

	if ctrl.LVM == nil {
		return errors.New("LVM provisioner not configured")
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		vgSpecs, err := safe.ReaderListAll[*storage.LVMVolumeGroupSpec](ctx, r)
		if err != nil {
			return fmt.Errorf("list LVMVolumeGroupSpec: %w", err)
		}

		if vgSpecs.Len() == 0 {
			continue
		}

		pvStatuses, err := safe.ReaderListAll[*storage.LVMPhysicalVolumeStatus](ctx, r)
		if err != nil {
			return fmt.Errorf("list LVMPhysicalVolumeStatus: %w", err)
		}

		vgStatuses, err := safe.ReaderListAll[*storage.LVMVolumeGroupStatus](ctx, r)
		if err != nil {
			return fmt.Errorf("list LVMVolumeGroupStatus: %w", err)
		}

		volumes, err := safe.ReaderListAll[*blockres.DiscoveredVolume](ctx, r)
		if err != nil {
			return fmt.Errorf("list DiscoveredVolume: %w", err)
		}

		discovered := map[string]*blockres.DiscoveredVolume{}

		for volume := range volumes.All() {
			if volume.TypedSpec().DevPath != "" {
				discovered[devKey(volume.TypedSpec().DevPath)] = volume
			}
		}

		// Index observed PVs/VGs once per tick.
		observedPVByDevice := map[string]*storage.LVMPhysicalVolumeStatus{}

		for pv := range pvStatuses.All() {
			if pv.TypedSpec().Device == "" {
				continue
			}

			observedPVByDevice[devKey(pv.TypedSpec().Device)] = pv
		}

		observedVGByName := map[string]*storage.LVMVolumeGroupStatus{}

		for vg := range vgStatuses.All() {
			observedVGByName[vg.TypedSpec().Name] = vg
		}

		var reconcileErrs *multierror.Error

		for spec := range vgSpecs.All() {
			if err := ctrl.reconcileVG(ctx, logger, spec.TypedSpec(), discovered, observedPVByDevice, observedVGByName); err != nil {
				reconcileErrs = multierror.Append(reconcileErrs, fmt.Errorf("reconcile VG %q: %w", spec.TypedSpec().Name, err))
			}
		}

		if err := reconcileErrs.ErrorOrNil(); err != nil {
			return fmt.Errorf("LVM reconcile encountered errors: %w", err)
		}

		r.ResetRestartBackoff()
	}
}

// reconcileVG converges one VG.
func (ctrl *LVMVolumeGroupReconcileController) reconcileVG(
	ctx context.Context,
	logger *zap.Logger,
	spec *storage.LVMVolumeGroupSpecSpec,
	discovered map[string]*blockres.DiscoveredVolume,
	observedPVByDevice map[string]*storage.LVMPhysicalVolumeStatus,
	observedVGByName map[string]*storage.LVMVolumeGroupStatus,
) error {
	if len(spec.PhysicalVolumes) == 0 {
		return nil
	}

	observedVG := observedVGByName[spec.Name]
	if !vgObservationComplete(spec.Name, observedVG, observedPVByDevice) {
		return nil
	}

	check := ctrl.CheckAvailability
	if check == nil {
		check = blockdevice.CheckAvailability
	}

	admission := lvmVGAdmission{discovered: discovered, observed: observedPVByDevice, check: check}

	devices, ready, err := admission.prepare(spec.Name, spec.PhysicalVolumes)
	if err != nil || !ready {
		return err
	}

	if observedVG == nil && hasObservedVGMember(spec.Name, observedPVByDevice) {
		return nil // An existing VG has not been reported yet.
	}

	if observedVG == nil {
		return ctrl.createNewVG(ctx, logger, spec, observedPVByDevice, check)
	}

	return ctrl.extendExistingVG(ctx, logger, spec, devices, observedPVByDevice, check)
}

func (ctrl *LVMVolumeGroupReconcileController) createNewVG(
	ctx context.Context,
	logger *zap.Logger,
	spec *storage.LVMVolumeGroupSpecSpec,
	observed map[string]*storage.LVMPhysicalVolumeStatus,
	check func(string) error,
) error {
	created, err := ctrl.createPVs(ctx, logger, spec, observed, check)
	if err != nil || !created {
		return err
	}

	return ctrl.createVG(ctx, logger, spec, check)
}

func (ctrl *LVMVolumeGroupReconcileController) extendExistingVG(
	ctx context.Context,
	logger *zap.Logger,
	spec *storage.LVMVolumeGroupSpecSpec,
	devices []string,
	observed map[string]*storage.LVMPhysicalVolumeStatus,
	check func(string) error,
) error {
	missing := devicesMissingFromVG(spec.PhysicalVolumes, observed, spec.Name)
	if len(missing) == 0 {
		return nil
	}

	created, err := ctrl.createPVs(ctx, logger, spec, observed, check)
	if err != nil || !created {
		return err
	}

	return ctrl.extendVG(ctx, logger, spec, devices, missing, check)
}

type lvmVGAdmission struct {
	discovered map[string]*blockres.DiscoveredVolume
	observed   map[string]*storage.LVMPhysicalVolumeStatus
	check      func(string) error
}

func hasObservedVGMember(name string, pvs map[string]*storage.LVMPhysicalVolumeStatus) bool {
	for _, pv := range pvs {
		if pv.TypedSpec().VGName == name {
			return true
		}
	}

	return false
}

func vgObservationComplete(name string, vg *storage.LVMVolumeGroupStatus, pvs map[string]*storage.LVMPhysicalVolumeStatus) bool {
	if vg == nil {
		return true
	}

	status := vg.TypedSpec()
	if status.Partial != "" || status.MissingPVCount != "" && status.MissingPVCount != "0" {
		return false
	}

	if status.PVCount == "" {
		return true
	}

	count := 0

	for _, pv := range pvs {
		if pv.TypedSpec().VGName == name {
			count++
		}
	}

	return status.PVCount == fmt.Sprint(count)
}

// memberAvailable validates the current discovery and checks the live path.
func (a lvmVGAdmission) memberAvailable(device string) (bool, error) {
	volume := a.discovered[devKey(device)]
	if device == "" || volume == nil || volume.TypedSpec().DevPath == "" {
		return false, nil
	}

	if name := volume.TypedSpec().Name; name != "" && name != lvmPVSignature {
		return false, nil
	}

	if err := a.check(device); err != nil {
		return false, fmt.Errorf("check VG member %q: %w", device, err)
	}

	return true, nil
}

func (a lvmVGAdmission) prepare(name string, desired []string) ([]string, bool, error) {
	devices := append([]string(nil), desired...)

	for _, device := range desired {
		ready, err := a.desiredMemberReady(name, device)
		if err != nil || !ready {
			return nil, false, err
		}
	}

	for _, pv := range a.observed {
		if pv.TypedSpec().VGName != name {
			continue
		}

		if pv.TypedSpec().Missing != "" {
			return nil, false, nil
		}

		device := pv.TypedSpec().Device

		ready, err := a.memberAvailable(device)
		if err != nil || !ready {
			return nil, false, err
		}

		if !containsDevice(devices, device) {
			devices = append(devices, device)
		}
	}

	return devices, true, nil
}

func (a lvmVGAdmission) desiredMemberReady(name, device string) (bool, error) {
	volume := a.discovered[devKey(device)]
	if device == "" || volume == nil || volume.TypedSpec().DevPath == "" {
		return false, nil
	}

	if err := a.check(device); err != nil {
		return false, fmt.Errorf("check PV %q: %w", device, err)
	}

	pv := a.observed[devKey(device)]
	if pv != nil {
		return existingPVReady(device, name, volume.TypedSpec().Name, pv)
	}

	if volume.TypedSpec().Name == lvmPVSignature {
		return false, nil // Never initialize an existing PV from missing scan status.
	}

	if volume.TypedSpec().Name != "" {
		return false, fmt.Errorf("PV %q contains %q", device, volume.TypedSpec().Name)
	}

	return true, nil
}

func existingPVReady(device, name, signature string, pv *storage.LVMPhysicalVolumeStatus) (bool, error) {
	if pv.TypedSpec().VGName != "" && pv.TypedSpec().VGName != name {
		return false, fmt.Errorf("PV %q already belongs to VG %q", device, pv.TypedSpec().VGName)
	}

	return pv.TypedSpec().Missing == "" && (signature == "" || signature == lvmPVSignature), nil
}

func (ctrl *LVMVolumeGroupReconcileController) createPVs(
	ctx context.Context,
	logger *zap.Logger,
	spec *storage.LVMVolumeGroupSpecSpec,
	observed map[string]*storage.LVMPhysicalVolumeStatus,
	check func(string) error,
) (bool, error) {
	for _, device := range spec.PhysicalVolumes {
		if observed[devKey(device)] != nil {
			continue
		}

		if err := check(device); err != nil {
			return false, fmt.Errorf("recheck PV %q: %w", device, err)
		}

		logger.Info("creating LVM physical volume", zap.String("device", device), zap.String("vg", spec.Name))

		if err := ctrl.LVM.PVCreate(ctx, device); err != nil {
			if errors.Is(err, exec.ErrNotFound) {
				logger.Warn("lvm binary not found; skipping LVM provisioning")

				return false, nil
			}

			if errors.Is(err, lvm.ErrExists) {
				continue
			}

			return false, fmt.Errorf("pvcreate %q: %w", device, err)
		}
	}

	return true, nil
}

func (ctrl *LVMVolumeGroupReconcileController) createVG(ctx context.Context, logger *zap.Logger, spec *storage.LVMVolumeGroupSpecSpec, check func(string) error) error {
	for _, device := range spec.PhysicalVolumes {
		if err := check(device); err != nil {
			return fmt.Errorf("recheck VG member %q: %w", device, err)
		}
	}

	logger.Info("creating LVM volume group", zap.String("vg", spec.Name), zap.Strings("devices", spec.PhysicalVolumes))

	if err := ctrl.LVM.VGCreate(ctx, spec.Name, spec.PhysicalVolumes...); err != nil && !errors.Is(err, lvm.ErrExists) {
		return fmt.Errorf("vgcreate %q: %w", spec.Name, err)
	}

	return nil
}

func (ctrl *LVMVolumeGroupReconcileController) extendVG(
	ctx context.Context,
	logger *zap.Logger,
	spec *storage.LVMVolumeGroupSpecSpec,
	devices []string,
	missing []string,
	check func(string) error,
) error {
	if len(missing) == 0 {
		return nil
	}

	for _, device := range devices {
		if err := check(device); err != nil {
			return fmt.Errorf("recheck VG member %q: %w", device, err)
		}
	}

	logger.Info("extending LVM volume group", zap.String("vg", spec.Name), zap.Strings("devices", missing))

	if err := ctrl.LVM.VGExtend(ctx, spec.Name, devices, missing...); err != nil && !errors.Is(err, lvm.ErrExists) {
		return fmt.Errorf("vgextend %q: %w", spec.Name, err)
	}

	return nil
}

func containsDevice(devices []string, target string) bool {
	for _, device := range devices {
		if devKey(device) == devKey(target) {
			return true
		}
	}

	return false
}

// devicesMissingFromVG returns desired devices not yet in target VG.
func devicesMissingFromVG(
	desired []string,
	observedPVByDevice map[string]*storage.LVMPhysicalVolumeStatus,
	vgName string,
) []string {
	var missing []string

	for _, device := range desired {
		pv, ok := observedPVByDevice[devKey(device)]
		if !ok {
			missing = append(missing, device)

			continue
		}

		if pv.TypedSpec().VGName != vgName {
			missing = append(missing, device)
		}
	}

	return missing
}

// devKey returns a stable identity for a block device path.
//
// The desired PV may be named /dev/dm-N while LVM reports it as
// /dev/mapper/<name>, so paths alone do not match.
func devKey(path string) string {
	var st unix.Stat_t

	if unix.Stat(path, &st) == nil && st.Mode&unix.S_IFMT == unix.S_IFBLK {
		return fmt.Sprintf("%d:%d", unix.Major(st.Rdev), unix.Minor(st.Rdev))
	}

	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}

	return path
}
