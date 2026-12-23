// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"go.uber.org/zap"

	machineruntime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/pkg/md"
	"github.com/siderolabs/talos/pkg/machinery/cel"
	"github.com/siderolabs/talos/pkg/machinery/cel/celenv"
	configconfig "github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/types/block/blockhelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/storage"
)

const minMembers = 2

// MDProvisioner is the reconciler's mdadm subset.
type MDProvisioner interface {
	Create(ctx context.Context, name string, opts md.CreateOptions) (string, error)
	Add(ctx context.Context, device string, members ...string) error
	Grow(ctx context.Context, device string, raidDevices int) error
	DetailDevice(ctx context.Context, device string) (md.Detail, error)
	FindDeviceByMember(member string) (string, error)
	ListArrays() ([]string, error)
	IsSyncing(device string) (bool, error)
	ArrayStateForDevice(device string) (string, error)
	SyncActionForDevice(device string) (md.SyncAction, error)
	InSyncMembers(device string) ([]string, error)
}

// MDArrayReconcileController converges MDArraySpec resources into running MD arrays.
type MDArrayReconcileController struct {
	V1Alpha1Mode machineruntime.Mode
	State        state.State
	MD           MDProvisioner
	retryNeeded  bool
}

// Name implements controller.Controller.
func (ctrl *MDArrayReconcileController) Name() string {
	return "storage.MDArrayReconcileController"
}

// Inputs implements controller.Controller.
func (ctrl *MDArrayReconcileController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: storage.NamespaceName,
			Type:      storage.MDArraySpecType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: block.NamespaceName,
			Type:      block.DiskType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: block.NamespaceName,
			Type:      block.DiscoveredVolumeType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: storage.NamespaceName,
			Type:      storage.MDRefreshRequestType,
			ID:        optional.Some(storage.RefreshID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: block.NamespaceName,
			Type:      block.SystemDiskType,
			ID:        optional.Some(block.SystemDiskID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: block.NamespaceName,
			Type:      block.VolumeStatusType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: config.NamespaceName,
			Type:      config.MachineConfigType,
			ID:        optional.Some(config.ActiveID),
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller.
func (ctrl *MDArrayReconcileController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: storage.MDArrayStatusType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller.
func (ctrl *MDArrayReconcileController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	if ctrl.V1Alpha1Mode == machineruntime.ModeContainer {
		return nil
	}

	var retry <-chan time.Time

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		case <-retry:
			retry = nil
		}

		if err := ctrl.reconcile(ctx, r, logger); err != nil {
			return err
		}

		if ctrl.retryNeeded && retry == nil {
			retry = time.After(5 * time.Second)
		} else if !ctrl.retryNeeded {
			retry = nil
		}
	}
}

func (ctrl *MDArrayReconcileController) reconcile(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	specs, err := safe.ReaderListAll[*storage.MDArraySpec](ctx, r)
	if err != nil {
		return fmt.Errorf("list MDArraySpec: %w", err)
	}

	ctrl.retryNeeded = false

	r.StartTrackingOutputs()

	var reconcileErrs error

	claimed := map[string]struct{}{}
	specNames := map[string]struct{}{}

	for spec := range specs.All() {
		id := spec.Metadata().ID()
		specNames[md.ArrayName(id)] = struct{}{}

		status, device, err := ctrl.reconcileArray(ctx, logger, id, spec.TypedSpec())
		if err != nil {
			if errors.Is(err, md.ErrResync) {
				logger.Debug("MD array is syncing; waiting for monitor refresh", zap.String("array", id), zap.Error(err))
			} else {
				reconcileErrs = errors.Join(reconcileErrs, fmt.Errorf("reconcile array %q: %w", id, err))
			}
		}

		if device != "" {
			claimed[device] = struct{}{}
		}

		if err := safe.WriterModify(ctx, r, storage.NewMDArrayStatus(storage.NamespaceName, id), func(s *storage.MDArrayStatus) error {
			*s.TypedSpec() = *status

			return nil
		}); err != nil {
			return fmt.Errorf("modify MDArrayStatus %q: %w", id, err)
		}
	}

	if err := ctrl.reportUnmanagedArrays(ctx, r, logger, claimed, specNames); err != nil {
		return err
	}

	if err := safe.CleanupOutputs[*storage.MDArrayStatus](ctx, r); err != nil {
		return fmt.Errorf("cleanup MDArrayStatus outputs: %w", err)
	}

	if reconcileErrs != nil {
		logger.Warn("MD reconcile encountered errors", zap.Error(reconcileErrs))
	}

	return nil
}

// reportUnmanagedArrays reports MDArrayStatus for MD arrays present on the box which have
// no matching MDArraySpec (and therefore no RAIDArrayConfig), e.g. a boot mirror assembled
// before Talos ever wrote a machine config for it. These are observed only: no Create/Add/
// Grow is ever issued for them, and only raid1 arrays are reported, since that is the only
// level MDArrayStatusSpec.Level can represent today.
func (ctrl *MDArrayReconcileController) reportUnmanagedArrays(ctx context.Context, r controller.Runtime, logger *zap.Logger, claimed, specNames map[string]struct{}) error {
	arrays, err := ctrl.MD.ListArrays()
	if err != nil {
		return fmt.Errorf("list MD arrays: %w", err)
	}

	var unreadable []string

	for _, device := range arrays {
		if _, ok := claimed[device]; ok {
			continue
		}

		if err := ctrl.reportUnmanagedArray(ctx, r, logger, device, specNames, &unreadable); err != nil {
			return err
		}
	}

	if len(unreadable) > 0 {
		ctrl.retryNeeded = true

		logger.Debug("retrying unreadable MD arrays", zap.Int("count", len(unreadable)))

		return ctrl.retainUnreadableArrayStatuses(ctx, r, unreadable)
	}

	return nil
}

func (ctrl *MDArrayReconcileController) reportUnmanagedArray(
	ctx context.Context, r controller.Runtime, logger *zap.Logger, device string, specNames map[string]struct{}, unreadable *[]string,
) error {
	detail, err := ctrl.MD.DetailDevice(ctx, device)
	if err != nil {
		*unreadable = append(*unreadable, device)
		logger.Debug("MD detail unavailable", zap.String("device", device), zap.Error(err))

		return nil
	}

	// A stamped spec name owns this array even when the spec could not resolve it yet.
	if _, ok := specNames[detail.Name]; ok {
		return nil
	}

	if detail.Level != "raid1" {
		logger.Debug("skipping unmanaged array with unsupported level", zap.String("device", device), zap.String("level", detail.Level))

		return nil
	}

	byID := md.ByIDPath(detail)
	if byID == "" {
		logger.Debug("skipping unmanaged array without name or UUID", zap.String("device", device))

		return nil
	}

	id := filepath.Base(byID)
	status := &storage.MDArrayStatusSpec{Level: storage.MDLevelRAID1, Device: byID, Unmanaged: true}

	ctrl.observeHealth(ctx, device, status)

	if err := safe.WriterModify(ctx, r, storage.NewMDArrayStatus(storage.NamespaceName, id), func(s *storage.MDArrayStatus) error {
		*s.TypedSpec() = *status

		return nil
	}); err != nil {
		return fmt.Errorf("modify MDArrayStatus %q: %w", id, err)
	}

	return nil
}

func (ctrl *MDArrayReconcileController) retainUnreadableArrayStatuses(ctx context.Context, r controller.Runtime, unreadable []string) error {
	previous, err := safe.ReaderListAll[*storage.MDArrayStatus](ctx, r)
	if err != nil {
		return fmt.Errorf("list previous MD statuses: %w", err)
	}

	for status := range previous.All() {
		if !status.TypedSpec().Unmanaged {
			continue
		}

		for _, member := range status.TypedSpec().Members {
			device, err := ctrl.MD.FindDeviceByMember(member)
			if err != nil {
				if !errors.Is(err, md.ErrNotFound) {
					return fmt.Errorf("find array for member %s: %w", member, err)
				}

				continue
			}

			if slices.Contains(unreadable, device) {
				if err := safe.WriterModify(ctx, r, status, func(*storage.MDArrayStatus) error { return nil }); err != nil {
					return fmt.Errorf("retain MDArrayStatus %q: %w", status.Metadata().ID(), err)
				}

				break
			}
		}
	}

	return nil
}

func (ctrl *MDArrayReconcileController) reconcileArray(ctx context.Context, logger *zap.Logger, name string, spec *storage.MDArraySpecSpec) (*storage.MDArrayStatusSpec, string, error) {
	status := mdArrayStatusForSpec(name, spec)

	diskPaths, err := ctrl.matchMembers(ctx, &spec.VolumeSelector)
	if err != nil {
		errStatus, wrapErr := statusWithError(status, fmt.Errorf("match disks: %w", err))

		return errStatus, "", wrapErr
	}

	status.Members = diskPaths

	if len(diskPaths) < minMembers {
		logger.Debug("waiting for enough member disks",
			zap.String("array", name),
			zap.Int("matched", len(diskPaths)),
			zap.Int("required", minMembers))

		status.Status = storage.MDArrayPhaseWaiting
		status.Error = waitingForMembersError(diskPaths)

		// a degraded array may already be assembled from the members present: claim it so it is
		// not reported as unmanaged. This is best effort, the status stays Waiting either way.
		device, _ := ctrl.findExistingDevice(diskPaths) //nolint:errcheck

		return status, device, nil
	}

	device, err := ctrl.findExistingDevice(diskPaths)
	if err != nil {
		errStatus, wrapErr := statusWithError(status, fmt.Errorf("find existing MD device: %w", err))

		return errStatus, "", wrapErr
	}

	if device == "" {
		return ctrl.createArray(ctx, logger, name, spec, diskPaths, status)
	}

	if err := ctrl.reconcileExistingArray(ctx, logger, name, device, diskPaths); err != nil {
		ctrl.observeHealth(ctx, device, status)

		if errors.Is(err, md.ErrResync) {
			status.Status = storage.MDArrayPhaseRebuilding
		} else {
			status.Status = storage.MDArrayPhaseError
		}

		status.Error = provisioningError(err)

		return status, device, err
	}

	ctrl.observeHealth(ctx, device, status)

	return status, device, nil
}

func mdArrayStatusForSpec(name string, spec *storage.MDArraySpecSpec) *storage.MDArrayStatusSpec {
	return &storage.MDArrayStatusSpec{Level: spec.Level, Device: md.DevicePath(name)}
}

func waitingForMembersError(members []string) string {
	return fmt.Sprintf("waiting for enough member disks: matched %d, required %d", len(members), minMembers)
}

func statusWithError(status *storage.MDArrayStatusSpec, err error) (*storage.MDArrayStatusSpec, error) {
	status.Status = storage.MDArrayPhaseError
	status.Error = provisioningError(err)

	return status, err
}

func (ctrl *MDArrayReconcileController) createArray(
	ctx context.Context,
	logger *zap.Logger,
	name string,
	spec *storage.MDArraySpecSpec,
	members []string,
	status *storage.MDArrayStatusSpec,
) (*storage.MDArrayStatusSpec, string, error) {
	logger.Info("creating MD array", zap.String("array", name), zap.Strings("members", members))

	device, err := ctrl.MD.Create(ctx, name, md.CreateOptions{Level: spec.Level.Mdadm(), Metadata: spec.Metadata.Mdadm(), RaidDevices: len(members), Devices: members})
	if err != nil && !errors.Is(err, md.ErrExists) {
		errStatus, wrapErr := statusWithError(status, fmt.Errorf("create: %w", err))

		return errStatus, "", wrapErr
	}

	if device == "" {
		var findErr error

		device, findErr = ctrl.findExistingDevice(members)
		if findErr != nil {
			errStatus, wrapErr := statusWithError(status, fmt.Errorf("find existing MD device: %w", findErr))

			return errStatus, "", wrapErr
		}
	}

	if device == "" {
		status.Status = storage.MDArrayPhaseError
		status.Error = "array reported as existing but device could not be resolved (may be inactive)"

		return status, "", nil
	}

	ctrl.observeHealth(ctx, device, status)

	return status, device, nil
}

func (ctrl *MDArrayReconcileController) reconcileExistingArray(ctx context.Context, logger *zap.Logger, name, device string, desiredMembers []string) error {
	detail, err := ctrl.MD.DetailDevice(ctx, device)
	if err != nil {
		return fmt.Errorf("detail: %w", err)
	}

	toAdd := membersToAdd(desiredMembers, detail.Members)

	raidDevices := targetRaidDevices(detail, toAdd)
	if !needsArrayReconcile(detail, toAdd, raidDevices) {
		return nil
	}

	if err := ctrl.ensureArrayIdle(device); err != nil {
		return err
	}

	logger.Info("extending MD array", zap.String("array", name), zap.Strings("members", toAdd), zap.Int("raid_devices", raidDevices))

	if err := ctrl.addMissingMembers(ctx, device, toAdd); err != nil {
		return err
	}

	if err := ctrl.growArray(ctx, device, detail, raidDevices); err != nil {
		return err
	}

	if err := triggerBlockDeviceChange(device); err != nil {
		logger.Debug("failed to trigger block device change", zap.String("device", device), zap.Error(err))
	}

	return nil
}

func needsArrayReconcile(detail md.Detail, toAdd []string, raidDevices int) bool {
	return len(toAdd) > 0 || detail.RaidDevices < raidDevices
}

func (ctrl *MDArrayReconcileController) addMissingMembers(ctx context.Context, device string, toAdd []string) error {
	if len(toAdd) == 0 {
		return nil
	}

	if err := ctrl.MD.Add(ctx, device, toAdd...); err != nil && !errors.Is(err, md.ErrExists) {
		return fmt.Errorf("add: %w", err)
	}

	return nil
}

func (ctrl *MDArrayReconcileController) growArray(ctx context.Context, device string, detail md.Detail, raidDevices int) error {
	if detail.RaidDevices >= raidDevices {
		return nil
	}

	if err := ctrl.MD.Grow(ctx, device, raidDevices); err != nil {
		return fmt.Errorf("grow: %w", err)
	}

	return nil
}

func targetRaidDevices(detail md.Detail, toAdd []string) int {
	return len(detail.Members) + len(toAdd)
}

func (ctrl *MDArrayReconcileController) ensureArrayIdle(device string) error {
	busy, err := ctrl.MD.IsSyncing(device)
	if err != nil {
		return fmt.Errorf("check sync status: %w", err)
	}

	if busy {
		return fmt.Errorf("waiting for MD array sync to finish: %w", md.ErrResync)
	}

	return nil
}

// observeHealth fills status with the array's observed state and derives its phase.
//
// A failed read makes the phase Unknown: missing data must never read as a healthy array.
func (ctrl *MDArrayReconcileController) observeHealth(ctx context.Context, device string, status *storage.MDArrayStatusSpec) {
	if err := ctrl.readHealth(ctx, device, status); err != nil {
		status.Status = storage.MDArrayPhaseUnknown
		status.Error = "observe array health: " + provisioningError(err)

		return
	}

	status.Status = healthPhase(status)
}

func (ctrl *MDArrayReconcileController) readHealth(ctx context.Context, device string, status *storage.MDArrayStatusSpec) error {
	var errs error

	if detail, err := ctrl.MD.DetailDevice(ctx, device); err != nil {
		errs = errors.Join(errs, fmt.Errorf("detail: %w", err))
	} else {
		applyDetail(status, detail)
	}

	if arrayState, err := ctrl.MD.ArrayStateForDevice(device); err != nil {
		errs = errors.Join(errs, fmt.Errorf("read array_state: %w", err))
	} else {
		status.ArrayState = arrayState
	}

	if syncAction, err := ctrl.MD.SyncActionForDevice(device); err != nil {
		errs = errors.Join(errs, fmt.Errorf("read sync_action: %w", err))
	} else {
		status.SyncAction = string(syncAction)
	}

	if inSync, err := ctrl.MD.InSyncMembers(device); err != nil {
		errs = errors.Join(errs, fmt.Errorf("read member states: %w", err))
	} else {
		status.InSyncMembers = inSync
	}

	return errs
}

func healthPhase(status *storage.MDArrayStatusSpec) storage.MDArrayPhase {
	switch {
	case status.SyncAction != "" && status.SyncAction != string(md.SyncActionIdle):
		return storage.MDArrayPhaseRebuilding
	case len(status.InSyncMembers) < status.RaidDevices:
		return storage.MDArrayPhaseDegraded
	default:
		return storage.MDArrayPhaseReady
	}
}

func applyDetail(status *storage.MDArrayStatusSpec, detail md.Detail) {
	status.Members = detail.Members
	status.RaidDevices = detail.RaidDevices
	status.UUID = detail.UUID
	status.Name = detail.Name
	status.Metadata = detail.Metadata
}

func (ctrl *MDArrayReconcileController) systemDisk(ctx context.Context) (*block.SystemDisk, error) {
	systemDisk, err := safe.StateGetByID[*block.SystemDisk](ctx, ctrl.State, block.SystemDiskID)
	if err != nil && !state.IsNotFoundError(err) {
		return nil, fmt.Errorf("get system disk: %w", err)
	}

	return systemDisk, nil
}

func (ctrl *MDArrayReconcileController) activeConfig(ctx context.Context) (configconfig.Config, error) {
	machineCfg, err := safe.StateGetByID[*config.MachineConfig](ctx, ctrl.State, config.ActiveID)
	if err != nil && !state.IsNotFoundError(err) {
		return nil, fmt.Errorf("get machine config: %w", err)
	}

	if machineCfg == nil {
		return nil, nil
	}

	return machineCfg.Config(), nil
}

func (ctrl *MDArrayReconcileController) matchMembers(ctx context.Context, selector *cel.Expression) ([]string, error) {
	disks, err := safe.StateListAll[*block.Disk](ctx, ctrl.State)
	if err != nil {
		return nil, fmt.Errorf("list disks: %w", err)
	}

	volumes, err := safe.StateListAll[*block.DiscoveredVolume](ctx, ctrl.State)
	if err != nil {
		return nil, fmt.Errorf("list discovered volumes: %w", err)
	}

	// A member backing a machine config volume is used through the volume's
	// MountLocation, and withheld while the volume manager has not prepared it:
	// mdadm must never write a superblock onto a volume's ciphertext.
	statuses, err := safe.StateListAll[*block.VolumeStatus](ctx, ctrl.State)
	if err != nil {
		return nil, fmt.Errorf("list volume statuses: %w", err)
	}

	systemDisk, err := ctrl.systemDisk(ctx)
	if err != nil {
		return nil, err
	}

	cfg, err := ctrl.activeConfig(ctx)
	if err != nil {
		return nil, err
	}

	statusList := slices.Collect(statuses.All())

	contexts, err := blockhelpers.BuildMatchContexts(
		slices.Collect(disks.All()),
		slices.Collect(volumes.All()),
		statusList,
		cfg,
		blockhelpers.SystemDiskDevPath(systemDisk, statusList),
	)
	if err != nil {
		return nil, err
	}

	return matchingMemberDevices(contexts, selector)
}

func matchingMemberDevices(contexts []blockhelpers.MatchContext, selector *cel.Expression) ([]string, error) {
	var diskPaths []string

	for _, c := range contexts {
		if c.Partitioned || c.SystemDisk {
			continue
		}

		// a member which depends on the system disk being known is not a member until it is known
		matches, _, err := c.Match(celenv.MemberVolumeLocator(), selector)
		if err != nil {
			return nil, fmt.Errorf("evaluate selector: %w", err)
		}

		if matches {
			diskPaths = append(diskPaths, c.DevPath)
		}
	}

	sort.Strings(diskPaths)

	return diskPaths, nil
}

func triggerBlockDeviceChange(device string) error {
	return os.WriteFile(filepath.Join("/sys/class/block", filepath.Base(device), "uevent"), []byte("change\n"), 0o644)
}

func provisioningError(err error) string {
	message := err.Error()

	if execErr, ok := errors.AsType[*md.ExecError](err); ok {
		if stderr := strings.TrimSpace(string(execErr.Stderr)); stderr != "" {
			message += ": " + stderr
		}
	}

	return message
}

func (ctrl *MDArrayReconcileController) findExistingDevice(diskPaths []string) (string, error) {
	for _, member := range diskPaths {
		node, err := ctrl.MD.FindDeviceByMember(member)
		if err == nil {
			return node, nil
		}

		if !errors.Is(err, md.ErrNotFound) {
			return "", err
		}
	}

	return "", nil
}

func membersToAdd(diskPaths, existingMembers []string) []string {
	existing := make(map[string]struct{}, len(existingMembers))
	for _, m := range existingMembers {
		existing[m] = struct{}{}
	}

	var toAdd []string

	for _, disk := range diskPaths {
		if _, ok := existing[disk]; !ok {
			toAdd = append(toAdd, disk)
		}
	}

	return toAdd
}
