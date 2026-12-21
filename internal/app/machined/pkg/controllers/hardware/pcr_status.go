// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hardware

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"go.uber.org/zap"

	runtimetalos "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/pkg/secureboot"
	"github.com/siderolabs/talos/internal/pkg/secureboot/tpm2"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/hardware"
)

// DefaultPCRLockWarningInterval is the default interval between warnings about the PCR not being locked yet.
const DefaultPCRLockWarningInterval = 5 * time.Minute

// PCRStatusController manages TPM PCR extension.
type PCRStatusController struct {
	V1Alpha1Mode runtimetalos.Mode
	TPMExtender  func(pcr int, data []byte) error

	// LockWarningInterval is the interval between warnings logged while the PCR is not locked yet.
	//
	// If not set, DefaultPCRLockWarningInterval is used.
	LockWarningInterval time.Duration

	numberOfExtensions int
	unlockedSince      time.Time
	lockStatusCreated  bool
}

// Name implements controller.Controller interface.
func (ctrl *PCRStatusController) Name() string {
	return "hardware.PCRStatusController"
}

// Inputs implements controller.Controller interface.
func (ctrl *PCRStatusController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: block.NamespaceName,
			Type:      block.VolumeStatusType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: block.NamespaceName,
			Type:      block.VolumeConfigType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: hardware.NamespaceName,
			Type:      hardware.PCRStatusType,
			Kind:      controller.InputDestroyReady,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *PCRStatusController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: hardware.PCRStatusType,
			Kind: controller.OutputExclusive,
		},
		{
			Type: hardware.PCRLockStatusType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
//
//nolint:gocyclo,cyclop
func (ctrl *PCRStatusController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	// PCR status doesn't make sense inside a container, so skip the controller
	if ctrl.V1Alpha1Mode == runtimetalos.ModeContainer {
		return nil
	}

	if ctrl.TPMExtender == nil {
		ctrl.TPMExtender = tpm2.PCRExtend
	}

	if ctrl.LockWarningInterval == 0 {
		ctrl.LockWarningInterval = DefaultPCRLockWarningInterval
	}

	// warn periodically while the PCR is not locked yet, as the TPM-sealed keys can be unsealed until then
	var warnCh <-chan time.Time

	if ctrl.numberOfExtensions < 2 {
		warnTicker := time.NewTicker(ctrl.LockWarningInterval)
		defer warnTicker.Stop()

		warnCh = warnTicker.C
	}

	for {
		warn := false

		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		case <-warnCh:
			warn = true
		}

		switch ctrl.numberOfExtensions {
		case 0:
			// extend the PCR for the first time
			// this unlocks initial PCR extension
			if err := ctrl.TPMExtender(constants.UKIPCR, []byte(secureboot.EnterMachined)); err != nil {
				return fmt.Errorf("error performing initial PCR extension: %w", err)
			}

			if err := r.Create(ctx, hardware.NewPCCRStatus(constants.UKIPCR)); err != nil {
				return fmt.Errorf("error creating PCRStatus resource: %w", err)
			}

			logger.Info("TPM is ready for disk encryption operations (if available)")

			ctrl.numberOfExtensions++
			ctrl.unlockedSince = time.Now()
		case 1:
			// as long as Volumes were provisioned, we extend the PCR once again locking further access to the TPM
			waitingFor, err := ctrl.lockPCR(ctx, r)
			if err != nil {
				return err
			}

			if len(waitingFor) > 0 {
				if warn {
					logger.Warn("TPM is not locked yet, privileged processes can unseal TPM-sealed disk encryption keys, CRI won't start until the TPM is locked",
						zap.Duration("unlocked_for", time.Since(ctrl.unlockedSince).Round(time.Second)),
						zap.Strings("waiting_for", waitingFor),
					)
				} else {
					logger.Debug("skipping PCR extension", zap.Strings("waiting_for", waitingFor))
				}

				continue
			}

			logger.Info("TPM is locked to block any disk encryption operation (if available)")

			ctrl.numberOfExtensions++
			warnCh = nil

			fallthrough
		case 2:
			// the PCR is locked, announce it (e.g. CRI waits for it to start)
			if !ctrl.lockStatusCreated {
				if err := safe.WriterModify(ctx, r, hardware.NewPCRLockStatus(constants.UKIPCR), func(*hardware.PCRLockStatus) error {
					return nil
				}); err != nil {
					return fmt.Errorf("error creating PCRLockStatus resource: %w", err)
				}

				ctrl.lockStatusCreated = true
			}
		}

		r.ResetRestartBackoff()
	}
}

// lockPCR extends the PCR to lock access to the TPM-sealed keys once all volumes which need the TPM are ready.
//
// If the PCR can't be locked yet, it returns the human-readable list of the reasons the PCR extension is waiting for.
func (ctrl *PCRStatusController) lockPCR(ctx context.Context, r controller.Runtime) ([]string, error) {
	waitingFor, err := pendingVolumes(ctx, r)
	if err != nil {
		return nil, err
	}

	if len(waitingFor) > 0 {
		return waitingFor, nil
	}

	// ready to extend
	pcrStatusMD := hardware.NewPCCRStatus(constants.UKIPCR).Metadata()

	readyToDestroy, err := r.Teardown(ctx, pcrStatusMD)
	if err != nil {
		return nil, fmt.Errorf("error tearing down PCRStatus resource: %w", err)
	}

	if !readyToDestroy {
		return pcrLockHolders(ctx, r)
	}

	if err = r.Destroy(ctx, pcrStatusMD); err != nil {
		return nil, fmt.Errorf("error destroying PCRStatus resource: %w", err)
	}

	if err = ctrl.TPMExtender(constants.UKIPCR, []byte(secureboot.StartTheWorld)); err != nil {
		return nil, fmt.Errorf("error performing PCR extension: %w", err)
	}

	return nil, nil
}

// pendingVolumes returns the human-readable list of volumes which should become ready before the PCR is locked.
//
// STATE and EPHEMERAL should always be ready, and any other volume which needs the TPM to be unlocked should be
// either ready or not going to be provisioned.
func pendingVolumes(ctx context.Context, r controller.Reader) ([]string, error) {
	volumeStatuses, err := safe.ReaderListAll[*block.VolumeStatus](ctx, r)
	if err != nil {
		return nil, fmt.Errorf("error listing volume statuses: %w", err)
	}

	volumeConfigs, err := safe.ReaderListAll[*block.VolumeConfig](ctx, r)
	if err != nil {
		return nil, fmt.Errorf("error listing volume configs: %w", err)
	}

	volumeStatusByID := make(map[string]*block.VolumeStatus, volumeStatuses.Len())

	for volumeStatus := range volumeStatuses.All() {
		volumeStatusByID[volumeStatus.Metadata().ID()] = volumeStatus
	}

	// STATE and EPHEMERAL should always be ready before the PCR is locked
	waitingFor := pendingRequiredVolumes(volumeStatusByID)

	// any other volume should be either ready or not going to be provisioned, but only if it needs the TPM to be unlocked
	return append(waitingFor, pendingTPMVolumes(volumeConfigs, volumeStatusByID)...), nil
}

// pendingRequiredVolumes returns the human-readable list of the required volumes which are not ready yet.
//
// A required volume which is ready, but whose key slots are not synced yet, is pending as well:
// the sync might need the TPM.
func pendingRequiredVolumes(volumeStatusByID map[string]*block.VolumeStatus) []string {
	var waitingFor []string

	for _, volumeID := range requiredVolumeIDs {
		if volumeStatus := volumeStatusByID[volumeID]; volumeStatus == nil || !volumeStatus.TypedSpec().IsReady() || volumeStatus.TypedSpec().EncryptionKeySyncPending {
			waitingFor = append(waitingFor, describePendingVolume(volumeID, volumeStatus))
		}
	}

	return waitingFor
}

// pendingTPMVolumes returns the human-readable list of the volumes encrypted with a TPM key which are still pending.
func pendingTPMVolumes(volumeConfigs safe.List[*block.VolumeConfig], volumeStatusByID map[string]*block.VolumeStatus) []string {
	var waitingFor []string

	for volumeConfig := range volumeConfigs.All() {
		volumeID := volumeConfig.Metadata().ID()

		if !volumeConfig.TypedSpec().UsesTPMKey() || slices.Contains(requiredVolumeIDs, volumeID) {
			continue
		}

		// if we have a volume config, but no status, it means the volume is pending, so stay on the safe side and don't extend the PCR yet
		if volumeStatus := volumeStatusByID[volumeID]; volumeStatus == nil || volumeStatus.TypedSpec().IsPending() {
			waitingFor = append(waitingFor, describePendingVolume(volumeID, volumeStatus))
		}
	}

	return waitingFor
}

// pcrLockHolders returns the human-readable list of the holders of the PCRStatus resource lock.
func pcrLockHolders(ctx context.Context, r controller.Reader) ([]string, error) {
	pcrStatus, err := safe.ReaderGetByID[*hardware.PCRStatus](ctx, r, strconv.Itoa(constants.UKIPCR))
	if err != nil && !state.IsNotFoundError(err) {
		return nil, fmt.Errorf("error getting PCRStatus resource: %w", err)
	}

	var holders []string

	if pcrStatus != nil {
		for _, finalizer := range *pcrStatus.Metadata().Finalizers() {
			holders = append(holders, fmt.Sprintf("TPM in use by %q", finalizer))
		}
	}

	if len(holders) == 0 {
		holders = append(holders, "TPM in use")
	}

	return holders, nil
}

// requiredVolumeIDs are the volumes which should always be ready before the PCR is locked.
var requiredVolumeIDs = []string{constants.StatePartitionLabel, constants.EphemeralPartitionLabel}

func describePendingVolume(volumeID string, volumeStatus *block.VolumeStatus) string {
	if volumeStatus == nil {
		return fmt.Sprintf("volume %q (no status)", volumeID)
	}

	if volumeStatus.TypedSpec().ErrorMessage != "" {
		return fmt.Sprintf("volume %q (%s: %s)", volumeID, volumeStatus.TypedSpec().Phase, volumeStatus.TypedSpec().ErrorMessage)
	}

	if volumeStatus.TypedSpec().IsReady() && volumeStatus.TypedSpec().EncryptionKeySyncPending {
		return fmt.Sprintf("volume %q (%s, key slots not synced yet)", volumeID, volumeStatus.TypedSpec().Phase)
	}

	return fmt.Sprintf("volume %q (%s)", volumeID, volumeStatus.TypedSpec().Phase)
}
