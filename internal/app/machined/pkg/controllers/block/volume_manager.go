// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package block

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/kvutils"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"github.com/siderolabs/gen/value"
	"github.com/siderolabs/gen/xerrors"
	"github.com/siderolabs/gen/xslices"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/block/internal/volumes"
	"github.com/siderolabs/talos/internal/pkg/encryption"
	"github.com/siderolabs/talos/internal/pkg/encryption/helpers"
	blockpb "github.com/siderolabs/talos/pkg/machinery/api/resource/definitions/block"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/proto"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/hardware"
	"github.com/siderolabs/talos/pkg/machinery/resources/secrets"
)

// VolumeManagerController manages volumes in the system, converting VolumeConfig resources to VolumeStatuses.
type VolumeManagerController struct {
	// observedDiskSizes tracks the size of the parent disk (by volume ID) the partition volume was last grown for.
	observedDiskSizes map[string]uint64
	// keySyncFailedSince tracks the time (by volume ID) the sync of the encryption key slots started to fail.
	keySyncFailedSince map[string]time.Time
}

// Name implements controller.Controller interface.
func (ctrl *VolumeManagerController) Name() string {
	return "block.VolumeManagerController"
}

// Inputs implements controller.Controller interface.
func (ctrl *VolumeManagerController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: block.NamespaceName,
			Type:      block.VolumeConfigType,
			Kind:      controller.InputStrong,
		},
		{
			Namespace: block.NamespaceName,
			Type:      block.VolumeStatusType,
			Kind:      controller.InputStrong,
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
			Namespace: block.NamespaceName,
			Type:      block.BootDiskType,
			ID:        optional.Some(block.BootDiskID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: block.NamespaceName,
			Type:      block.DiscoveredVolumesStatusType,
			ID:        optional.Some(block.DiscoveredVolumesStatusID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: hardware.NamespaceName,
			Type:      hardware.SystemInformationType,
			ID:        optional.Some(hardware.SystemInformationID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: block.NamespaceName,
			Type:      block.VolumeLifecycleType,
			ID:        optional.Some(block.VolumeLifecycleID),
			Kind:      controller.InputStrong,
		},
		{
			Namespace: hardware.NamespaceName,
			Type:      hardware.PCRStatusType,
			Kind:      controller.InputStrong,
		},
		{
			Namespace: secrets.NamespaceName,
			Type:      secrets.EncryptionSaltType,
			ID:        optional.Some(secrets.EncryptionSaltID),
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *VolumeManagerController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: block.VolumeStatusType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
//
//nolint:gocyclo,cyclop
func (ctrl *VolumeManagerController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	if ctrl.observedDiskSizes == nil {
		ctrl.observedDiskSizes = map[string]uint64{}
	}

	if ctrl.keySyncFailedSince == nil {
		ctrl.keySyncFailedSince = map[string]time.Time{}
	}

	retryTicker := time.NewTicker(30 * time.Second)
	defer retryTicker.Stop()

	shouldRetry := false

	for {
		select {
		case <-r.EventCh():
		case <-ctx.Done():
			return nil
		case <-retryTicker.C:
			if !shouldRetry {
				continue
			}

			shouldRetry = false
		}

		discoveredVolumesStatus, err := safe.ReaderGetByID[*block.DiscoveredVolumesStatus](ctx, r, block.DiscoveredVolumesStatusID)
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("error fetching discovered volumes status: %w", err)
		}

		devicesReady := discoveredVolumesStatus != nil && discoveredVolumesStatus.TypedSpec().Ready

		discoveredVolumes, err := safe.ReaderListAll[*block.DiscoveredVolume](ctx, r)
		if err != nil {
			return fmt.Errorf("error fetching discovered volumes: %w", err)
		}

		bootDisk, err := safe.ReaderGetByID[*block.BootDisk](ctx, r, block.BootDiskID)
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("error fetching boot disk: %w", err)
		}

		bootDiskState := volumes.PendingDisk()

		if bootDisk != nil {
			bootDiskState = volumes.KnownDisk(bootDisk.TypedSpec().DevPath)
		}

		// the devices are ready, but the disk the machine was booted from might still be enumerating:
		// don't declare the volumes missing before the boot disk is detected
		devicesReady = devicesReady && bootDisk != nil

		discoveredVolumesSpecs, err := safe.Map(discoveredVolumes, func(dv *block.DiscoveredVolume) (*blockpb.DiscoveredVolumeSpec, error) {
			spec := &blockpb.DiscoveredVolumeSpec{}

			return spec, proto.ResourceSpecToProto(dv, spec)
		})
		if err != nil {
			return fmt.Errorf("error mapping discovered volumes: %w", err)
		}

		disks, err := safe.ReaderListAll[*block.Disk](ctx, r)
		if err != nil {
			return fmt.Errorf("error fetching disks: %w", err)
		}

		volumeLifecycle, err := safe.ReaderGetByID[*block.VolumeLifecycle](ctx, r, block.VolumeLifecycleID)
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("error fetching volume lifecycle: %w", err)
		}

		if volumeLifecycle == nil {
			// no volume lifecycle, cease all operations
			continue
		}

		if volumeLifecycle.Metadata().Phase() == resource.PhaseRunning {
			if err = r.AddFinalizer(ctx, volumeLifecycle.Metadata(), ctrl.Name()); err != nil {
				return fmt.Errorf("error adding finalizer to volume lifecycle: %w", err)
			}
		}

		diskSpecs, err := safe.Map(disks, func(d *block.Disk) (volumes.DiskContext, error) {
			spec := &blockpb.DiskSpec{}

			if err := proto.ResourceSpecToProto(d, spec); err != nil {
				return volumes.DiskContext{}, err
			}

			return volumes.DiskContext{
				Disk: spec,
			}, nil
		})
		if err != nil {
			return fmt.Errorf("error mapping disks: %w", err)
		}

		volumeConfigList, err := safe.ReaderListAll[*block.VolumeConfig](ctx, r)
		if err != nil {
			return fmt.Errorf("error fetching volume configurations: %w", err)
		}

		volumeStatusList, err := safe.ReaderListAll[*block.VolumeStatus](ctx, r)
		if err != nil {
			return fmt.Errorf("error fetching volume statuses: %w", err)
		}

		volumeStatuses := xslices.ToMap(
			safe.ToSlice(volumeStatusList, func(vs *block.VolumeStatus) *block.VolumeStatus { return vs }),
			func(vs *block.VolumeStatus) (resource.ID, *block.VolumeStatus) {
				return vs.Metadata().ID(), vs
			},
		)

		if volumeStatuses == nil {
			volumeStatuses = map[resource.ID]*block.VolumeStatus{}
		}

		// ensure all volume configs have our finalizers
		for vc := range volumeConfigList.All() {
			if vc.Metadata().Phase() != resource.PhaseRunning {
				continue
			}

			if !vc.Metadata().Finalizers().Has(ctrl.Name()) {
				if err = r.AddFinalizer(ctx, vc.Metadata(), ctrl.Name()); err != nil {
					return fmt.Errorf("error adding finalizer to volume configuration: %w", err)
				}
			}
		}

		volumeLifecycleTearingDown := volumeLifecycle.Metadata().Phase() == resource.PhaseTearingDown

		if volumeLifecycleTearingDown {
			for _, fin := range *volumeLifecycle.Metadata().Finalizers() {
				if fin == ctrl.Name() {
					continue
				}

				// if there are finalizers other than us, we don't start global teardown
				volumeLifecycleTearingDown = false

				break
			}
		}

		volumeConfigs := safe.ToSlice(volumeConfigList, identity)

		// re-sort volume configs by provisioning wave
		slices.SortStableFunc(volumeConfigs, volumes.CompareVolumeConfigs)

		fullyProvisionedWave := math.MaxInt
		allClosed := true

		for _, vc := range volumeConfigs {
			// abort on context cancel, as each volume processing might take a while
			select {
			case <-ctx.Done():
				return nil
			default:
			}

			volumeStatus := volumeStatuses[vc.Metadata().ID()]
			volumeLogger := logger.With(zap.String("volume", vc.Metadata().ID()))

			var volumeParentStatus *block.VolumeStatus

			if vc.TypedSpec().ParentID != "" {
				volumeParentStatus = volumeStatuses[vc.TypedSpec().ParentID]
			}

			parentFinalizer := ctrl.Name() + "-" + vc.Metadata().ID()

			// figure out if we are tearing down this volume or building it
			tearingDown := (volumeStatus != nil && volumeStatus.Metadata().Phase() == resource.PhaseTearingDown) || // we started tearing down the volume, so finish doing so
				vc.Metadata().Phase() == resource.PhaseTearingDown || // volume config is being torn down
				volumeParentStatus != nil && volumeParentStatus.Metadata().Phase() == resource.PhaseTearingDown || // parent volume is being torn down
				volumeLifecycleTearingDown // global volume lifecycle requires all volumes to be torn down

			// volume status doesn't exist yet, figure out what to do
			if volumeStatus == nil {
				if tearingDown {
					if volumeParentStatus != nil {
						if volumeParentStatus.Metadata().Finalizers().Has(parentFinalizer) {
							if err = r.RemoveFinalizer(ctx, volumeParentStatus.Metadata(), parentFinalizer); err != nil {
								return fmt.Errorf("error removing finalizer from parent volume configuration: %w", err)
							}
						}
					}

					// happy case, we don't need to progress this volume
					if vc.Metadata().Finalizers().Has(ctrl.Name()) {
						if err = r.RemoveFinalizer(ctx, vc.Metadata(), ctrl.Name()); err != nil {
							return fmt.Errorf("error removing finalizer from volume configuration: %w", err)
						}
					}

					continue
				}

				// create a stub volume status
				volumeStatus = block.NewVolumeStatus(block.NamespaceName, vc.Metadata().ID())

				for k, v := range vc.Metadata().Labels().Raw() {
					volumeStatus.Metadata().Labels().Set(k, v)
				}

				volumeStatus.TypedSpec().Phase = block.VolumePhaseWaiting
				volumeStatus.TypedSpec().Type = vc.TypedSpec().Type
				volumeStatus.TypedSpec().ParentID = vc.TypedSpec().ParentID

				volumeStatuses[vc.Metadata().ID()] = volumeStatus
			}

			// External mount settings remain mutable after provisioning, so consumers always reconcile
			// against the latest desired state even when the volume is already ready.
			if vc.TypedSpec().Type == block.VolumeTypeExternal {
				volumeStatus.TypedSpec().MountSpec = vc.TypedSpec().Mount
			} else if volumeStatus.TypedSpec().Phase == block.VolumePhaseReady && ownershipAppliedInPlace(vc.TypedSpec().Type) {
				// Only the mode and owner may change on a ready volume. This is the desired value: the mount
				// controller applies it only while the mount is writable and attached.
				volumeStatus.TypedSpec().MountSpec.FileMode = vc.TypedSpec().Mount.FileMode
				volumeStatus.TypedSpec().MountSpec.UID = vc.TypedSpec().Mount.UID
				volumeStatus.TypedSpec().MountSpec.GID = vc.TypedSpec().Mount.GID
			}

			// Propagate resolved trim/scrub configuration and the encryption discard setting to the status,
			// so consumers (e.g. the trim/scrub schedule controllers) don't need to read the volume config.
			volumeStatus.TypedSpec().TrimEnabled = vc.TypedSpec().TrimEnabled
			volumeStatus.TypedSpec().TrimInterval = vc.TypedSpec().TrimInterval
			volumeStatus.TypedSpec().TrimOptions = vc.TypedSpec().TrimOptions
			volumeStatus.TypedSpec().ScrubEnabled = vc.TypedSpec().ScrubEnabled
			volumeStatus.TypedSpec().ScrubInterval = vc.TypedSpec().ScrubInterval
			volumeStatus.TypedSpec().EncryptionAllowDiscards = vc.TypedSpec().Encryption.AllowDiscards
			volumeStatus.TypedSpec().Grow = vc.TypedSpec().Provisioning.PartitionSpec.Grow

			if tearingDown && volumeStatus.Metadata().Phase() != resource.PhaseTearingDown {
				// volume status is not yet in the tearing down phase, so move it there
				_, err = r.Teardown(ctx, volumeStatus.Metadata())
				if err != nil {
					return fmt.Errorf("error tearing down volume status: %w", err)
				}
			}

			shouldCloseVolume := tearingDown && volumeStatus.Metadata().Finalizers().Empty() // we can start closing volume as soon as all finalizers are gone, so the volume is not e.g. mounted

			prevPhase := volumeStatus.TypedSpec().Phase

			if err = ctrl.progressVolumeConfig(
				ctx,
				volumeLogger,
				r,
				volumes.ManagerContext{
					Cfg:                     vc,
					Status:                  volumeStatus.TypedSpec(),
					ParentStatus:            volumeParentStatus,
					ParentFinalizer:         parentFinalizer,
					DiscoveredVolumes:       discoveredVolumesSpecs,
					Disks:                   diskSpecs,
					BootDisk:                bootDiskState,
					SystemDisk:              systemDiskState(volumeStatuses[constants.MetaPartitionLabel]),
					DevicesReady:            devicesReady,
					PreviousWaveProvisioned: vc.TypedSpec().Provisioning.Wave <= fullyProvisionedWave,
					EncryptionHelpers: encryption.Helpers{
						GetSystemInformation: ctrl.getSystemInformation(r),
						TPMLocker:            hardware.LockPCRStatus(r, constants.UKIPCR, vc.Metadata().ID()),
						SaltGetter:           ctrl.getSaltGetter(r),
					},
					ShouldCloseVolume:  shouldCloseVolume,
					ObservedDiskSizes:  ctrl.observedDiskSizes,
					KeySyncFailedSince: ctrl.keySyncFailedSince,
				},
			); err != nil {
				volumeStatus.TypedSpec().PreFailPhase = volumeStatus.TypedSpec().Phase
				volumeStatus.TypedSpec().Phase = block.VolumePhaseFailed

				volumeStatus.TypedSpec().ErrorMessage = err.Error()
				if xerrors.TagIs[volumes.Retryable](err) {
					shouldRetry = true
				}
			} else {
				volumeStatus.TypedSpec().ErrorMessage = ""
				volumeStatus.TypedSpec().PreFailPhase = block.VolumePhase(0)
			}

			// the sync of the key slots is allowed, but it is still pending: it has failed, and it should be retried
			if volumeStatus.TypedSpec().Phase == block.VolumePhaseReady && volumeStatus.TypedSpec().EncryptionKeySyncPending && !vc.TypedSpec().Encryption.KeySyncDeferred {
				shouldRetry = true
			}

			// if the volume is not ready yet, we can consider the wave not fully provisioned, so the next wave can't start provisioning either
			// but if the volume doesn't have provisioning instructions, we don't block on it being ready
			if volumeStatus.TypedSpec().Phase != block.VolumePhaseReady && !value.IsZero(vc.TypedSpec().Provisioning) {
				fullyProvisionedWave = vc.TypedSpec().Provisioning.Wave - 1
			}

			if prevPhase != volumeStatus.TypedSpec().Phase || err != nil {
				suppressVolumeLogs := slices.Contains(
					[]block.VolumeType{
						block.VolumeTypeDirectory,
						block.VolumeTypeOverlay,
						block.VolumeTypeSymlink,
						block.VolumeTypeTmpfs,
					},
					volumeStatus.TypedSpec().Type,
				)

				// errors are logged for every volume type, only the routine phase changes are suppressed
				if !suppressVolumeLogs || err != nil {
					fields := []zap.Field{
						zap.String("phase", fmt.Sprintf("%s -> %s", prevPhase, volumeStatus.TypedSpec().Phase)),
						zap.Error(err),
					}

					if volumeStatus.TypedSpec().Location != "" {
						fields = append(fields, zap.String("location", volumeStatus.TypedSpec().Location))
					}

					if volumeStatus.TypedSpec().MountLocation != "" && volumeStatus.TypedSpec().MountLocation != volumeStatus.TypedSpec().Location {
						fields = append(fields, zap.String("mountLocation", volumeStatus.TypedSpec().MountLocation))
					}

					if volumeStatus.TypedSpec().ParentLocation != "" {
						fields = append(fields, zap.String("parentLocation", volumeStatus.TypedSpec().ParentLocation))
					}

					if len(volumeStatus.TypedSpec().EncryptionFailedSyncs) > 0 {
						fields = append(fields, zap.Strings("encryptionFailedSyncs", volumeStatus.TypedSpec().EncryptionFailedSyncs))
					}

					volumeLogger.Info("volume status", fields...)
				}
			}

			// when closing, ignore META volume, we want it to stay longer, so no problem if is not closed yet
			allClosed = allClosed && (volumeStatus.TypedSpec().Phase == block.VolumePhaseClosed ||
				vc.Metadata().ID() == constants.MetaPartitionLabel ||
				isFailedUserVolumeProvisioning(volumeLifecycleTearingDown, vc, volumeStatus))

			if shouldCloseVolume && volumeStatus.TypedSpec().Phase == block.VolumePhaseClosed {
				if volumeParentStatus != nil {
					if volumeParentStatus.Metadata().Finalizers().Has(parentFinalizer) {
						if err = r.RemoveFinalizer(ctx, volumeParentStatus.Metadata(), parentFinalizer); err != nil {
							return fmt.Errorf("error removing finalizer from parent volume configuration: %w", err)
						}
					}
				}

				// we can destroy the volume status now
				if err = r.Destroy(ctx, volumeStatus.Metadata()); err != nil {
					return fmt.Errorf("error destroying volume status: %w", err)
				}

				delete(volumeStatuses, volumeStatus.Metadata().ID())
				delete(ctrl.observedDiskSizes, volumeStatus.Metadata().ID())
				delete(ctrl.keySyncFailedSince, volumeStatus.Metadata().ID())

				continue
			}

			// publish the status right away instead of at the end of the pass: provisioning the volumes
			// which follow might take long (e.g. formatting a large volume), and the consumers of this
			// volume shouldn't wait for that (e.g. the install waiting for META)
			if err = ctrl.updateVolumeStatus(ctx, r, volumeStatus); err != nil {
				return err
			}
		}

		// remove our finalizer if all volumes are closed
		if volumeLifecycle.Metadata().Phase() == resource.PhaseTearingDown && allClosed {
			if err = r.RemoveFinalizer(ctx, volumeLifecycle.Metadata(), ctrl.Name()); err != nil {
				return fmt.Errorf("error removing finalizer from volume lifecycle: %w", err)
			}
		}
	}
}

// updateVolumeStatus writes the in-memory volume status to the resource state.
func (ctrl *VolumeManagerController) updateVolumeStatus(ctx context.Context, r controller.Runtime, newVs *block.VolumeStatus) error {
	if err := safe.WriterModify(ctx, r, block.NewVolumeStatus(block.NamespaceName, newVs.Metadata().ID()), func(vs *block.VolumeStatus) error {
		vs.Metadata().Labels().Do(func(temp kvutils.TempKV) {
			for k, v := range newVs.Metadata().Labels().Raw() {
				temp.Set(k, v)
			}
		})

		*vs.TypedSpec() = *newVs.TypedSpec()

		return nil
	}, controller.WithExpectedPhaseAny()); err != nil {
		return fmt.Errorf("error updating volume status: %w", err)
	}

	return nil
}

// userConfiguredVolumeLabels are the labels for volumes provisioned from user machine
// configuration (as opposed to system volumes). A failing allocation of any of these
// must not block a global volume lifecycle teardown (e.g. reset/reboot/upgrade).
var userConfiguredVolumeLabels = []string{
	block.UserVolumeLabel,
	block.RawVolumeLabel,
	block.ExistingVolumeLabel,
	block.SwapVolumeLabel,
	block.InlineDataVolumeLabel,
}

// isFailedUserVolumeProvisioning reports whether a volume is a user-configured volume
// whose provisioning failed before it was ever provisioned/mounted, during a global
// volume lifecycle teardown. Such volumes have nothing to close (no mount, no open
// crypto device), so they should not hold up the teardown - otherwise a user volume
// referencing a non-existent disk blocks reset until the teardown times out.
func isFailedUserVolumeProvisioning(volumeLifecycleTearingDown bool, volumeConfig *block.VolumeConfig, volumeStatus *block.VolumeStatus) bool {
	if !volumeLifecycleTearingDown || volumeStatus.TypedSpec().Phase != block.VolumePhaseFailed {
		return false
	}

	isUserConfigured := false

	for _, label := range userConfiguredVolumeLabels {
		if _, ok := volumeConfig.Metadata().Labels().Raw()[label]; ok {
			isUserConfigured = true

			break
		}
	}

	if !isUserConfigured {
		return false
	}

	switch volumeStatus.TypedSpec().PreFailPhase {
	case block.VolumePhaseWaiting, block.VolumePhaseMissing, block.VolumePhaseLocated,
		block.VolumePhaseProvisioned, block.VolumePhaseFailed, block.VolumePhaseClosed:
		// never opened a device or a mount, so there is nothing to close: safe to skip
		return true
	case block.VolumePhaseReady, block.VolumePhasePrepared:
		// volume was decrypted and/or mounted, it needs a real close - must not skip
		return false
	default:
		// unknown/new phase: stay strict and keep blocking the teardown
		return false
	}
}

func (ctrl *VolumeManagerController) progressVolumeConfig(ctx context.Context, logger *zap.Logger, r controller.Runtime, volumeContext volumes.ManagerContext) error {
	if !volumeContext.ShouldCloseVolume {
		if volumeContext.Cfg.TypedSpec().ParentID != "" {
			if volumeContext.ParentStatus == nil {
				// not ready yet
				return nil
			}

			if !volumeContext.ParentStatus.Metadata().Finalizers().Has(volumeContext.ParentFinalizer) {
				if err := r.AddFinalizer(ctx, volumeContext.ParentStatus.Metadata(), volumeContext.ParentFinalizer); err != nil {
					return fmt.Errorf("error adding finalizer to parent volume configuration: %w", err)
				}
			}
		}
	}

	return ctrl.processVolumeConfig(ctx, logger, volumeContext)
}

// processVolumeConfig implements the volume configuration automata.
//
//	Initial -> { Waiting }  ----> { Missing } // volume is not found (by locator)
//			    |                  |
//			    v                  v
//			{ Located }  ---->  { Provisioned } // partition is ready, grown as needed
//	                              |
//							      v
//	                            { Prepared } // decrypted (if needed)
//	                              |
//	                              v
//	                            { Ready } // can be mounted, grown live if the disk grows
//
//nolint:gocyclo,cyclop
func (ctrl *VolumeManagerController) processVolumeConfig(ctx context.Context, logger *zap.Logger, volumeContext volumes.ManagerContext) error {
	prevPhase := volumeContext.Status.Phase

	for {
		if !volumeContext.ShouldCloseVolume {
			// normal state machine
			switch volumeContext.Status.Phase {
			case block.VolumePhaseReady:
				// the key slots might have been left as they are when the volume was opened
				volumes.SyncEncryptionKeys(ctx, logger, volumeContext)

				// the volume is ready, but the underlying disk might have grown
				//
				// the volume is in use, so the failure to grow it live shouldn't affect the volume phase
				if err := volumes.GrowLive(ctx, logger, volumeContext); err != nil {
					logger.Warn("failed to grow volume", zap.Error(err))
				}

				return nil
			case block.VolumePhaseWaiting, block.VolumePhaseMissing:
				if err := volumes.LocateAndProvision(ctx, logger, volumeContext); err != nil {
					return err
				}
			case block.VolumePhaseLocated:
				// grow the partition if needed
				if err := volumes.Grow(ctx, logger, volumeContext); err != nil {
					return err
				}
			case block.VolumePhaseProvisioned:
				// decrypt/encrypt the volume
				if err := volumes.HandleEncryption(ctx, logger, volumeContext); err != nil {
					return err
				}
			case block.VolumePhasePrepared:
				// format the volume
				if err := volumes.Format(ctx, logger, volumeContext); err != nil {
					return err
				}
			case block.VolumePhaseFailed:
				// recover from the failure by restoring the pre-failure phase
				volumeContext.Status.Phase = volumeContext.Status.PreFailPhase
			case block.VolumePhaseClosed:
				// no progress, stop the loop
				return nil
			}
		} else {
			// closing state machine
			switch volumeContext.Status.Phase {
			case block.VolumePhaseReady, block.VolumePhasePrepared:
				if err := volumes.Close(ctx, logger, volumeContext); err != nil {
					return err
				}
			case block.VolumePhaseWaiting, block.VolumePhaseMissing, block.VolumePhaseLocated, block.VolumePhaseProvisioned:
				volumeContext.Status.Phase = block.VolumePhaseClosed
			case block.VolumePhaseClosed:
				// done
				return nil
			case block.VolumePhaseFailed:
				// recover from the failure by restoring the pre-failure phase
				volumeContext.Status.Phase = volumeContext.Status.PreFailPhase
			}
		}

		if volumeContext.Status.Phase == prevPhase {
			// doesn't progress, stop the loop
			return nil
		}

		select {
		// abort
		case <-ctx.Done():
			return nil
		default:
		}

		prevPhase = volumeContext.Status.Phase
	}
}

func (ctrl *VolumeManagerController) getSystemInformation(r controller.Reader) helpers.SystemInformationGetter {
	return func(ctx context.Context) (*hardware.SystemInformation, error) {
		systemInfo, err := safe.ReaderGetByID[*hardware.SystemInformation](ctx, r, hardware.SystemInformationID)
		if err != nil && !state.IsNotFoundError(err) {
			return nil, fmt.Errorf("error fetching system information: %w", err)
		}

		if systemInfo == nil {
			return nil, errors.New("system information not available")
		}

		return systemInfo, nil
	}
}

func (ctrl *VolumeManagerController) getSaltGetter(r controller.Reader) helpers.SaltGetter {
	return func(ctx context.Context) ([]byte, error) {
		salt, err := safe.ReaderGetByID[*secrets.EncryptionSalt](ctx, r, secrets.EncryptionSaltID)
		if err != nil && !state.IsNotFoundError(err) {
			return nil, fmt.Errorf("error fetching encryption salt: %w", err)
		}

		if salt == nil {
			return nil, errors.New("encryption salt not available")
		}

		return salt.TypedSpec().DiskSalt, nil
	}
}

// systemDiskState returns the state of the system disk: the disk of the META volume.
//
// It is derived from the META volume status the volume manager maintains itself, not from the SystemDisk resource
// (which follows it): a volume on the system disk is not declared missing in the window between META being located
// and SystemDisk being updated. META has no provisioning, so it's processed before the volumes provisioned on
// the system disk, and the system disk is known for them in the same pass META is located.
func systemDiskState(metaStatus *block.VolumeStatus) volumes.DiskState {
	switch {
	case metaStatus == nil:
		return volumes.PendingDisk()
	case metaStatus.TypedSpec().ParentLocation != "":
		return volumes.KnownDisk(metaStatus.TypedSpec().ParentLocation)
	case metaStatus.TypedSpec().Phase == block.VolumePhaseMissing:
		return volumes.NoDisk()
	default:
		return volumes.PendingDisk()
	}
}

// ownershipAppliedInPlace reports whether the mount controller applies a change of the mode or owner of a mounted
// volume of the given type in place.
func ownershipAppliedInPlace(volumeType block.VolumeType) bool {
	switch volumeType { //nolint:exhaustive
	case block.VolumeTypeDirectory, block.VolumeTypeDisk, block.VolumeTypePartition, block.VolumeTypeTmpfs:
		return true
	default:
		return false
	}
}
