// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package volumes

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/siderolabs/gen/value"
	"github.com/siderolabs/gen/xerrors"
	"github.com/siderolabs/go-blockdevice/v2/blkid"
	blockdev "github.com/siderolabs/go-blockdevice/v2/block"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/internal/pkg/encryption"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

// HandleEncryption makes sure the encryption for the volumes is handled appropriately.
func HandleEncryption(ctx context.Context, logger *zap.Logger, volumeContext ManagerContext) error {
	switch volumeContext.Cfg.TypedSpec().Encryption.Provider {
	case block.EncryptionProviderNone:
		// nothing to do
		volumeContext.Status.Phase = block.VolumePhasePrepared
		volumeContext.Status.MountLocation = volumeContext.Status.Location
		volumeContext.Status.EncryptionProvider = block.EncryptionProviderNone
		volumeContext.Status.EncryptionFailedSyncs = nil
		volumeContext.Status.ConfiguredEncryptionKeys = nil
		volumeContext.Status.EncryptionKeySyncPending = false

		return nil
	case block.EncryptionProviderLUKS2:
		encryptionConfig := volumeContext.Cfg.TypedSpec().Encryption

		handler, err := encryption.NewHandler(encryptionConfig, volumeContext.Cfg.Metadata().ID(), volumeContext.EncryptionHelpers)
		if err != nil {
			return fmt.Errorf("failed to create encryption handler: %w", err)
		}

		return HandleEncryptionWithHandler(ctx, logger, volumeContext, handler)
	default:
		return fmt.Errorf("provider %s not implemented yet", volumeContext.Cfg.TypedSpec().Encryption.Provider)
	}
}

const encryptionTimeout = time.Minute

// HandleEncryptionWithHandler makes sure the encryption for the volumes is handled appropriately.
//
//nolint:gocyclo
func HandleEncryptionWithHandler(ctx context.Context, logger *zap.Logger, volumeContext ManagerContext, handler *encryption.Handler) error {
	ctx, cancel := context.WithTimeout(ctx, encryptionTimeout)
	defer cancel()

	unlock, err := lockDisk(ctx, volumeContext)
	if err != nil {
		return err
	}

	defer unlock()

	info, err := blkid.ProbePath(volumeContext.Status.Location, blkid.WithSkipLocking(true))
	if err != nil {
		return xerrors.NewTaggedf[Retryable]("error probing disk: %w", err)
	}

	switch info.Name {
	case "":
		// no filesystem, encrypt
		//
		// without provisioning instructions the volume is never formatted: e.g. the STATE volume without the machine configuration
		// is opened with the encryption config from META, which is only a hint, and should never be used to encrypt the volume
		if value.IsZero(volumeContext.Cfg.TypedSpec().Provisioning) {
			return fmt.Errorf("volume is not encrypted, and there are no provisioning instructions to encrypt it")
		}

		logger.Info("formatting and encrypting volume")

		if err = handler.FormatAndEncrypt(ctx, logger, volumeContext.Status.Location); err != nil {
			return xerrors.NewTaggedf[Retryable]("error formatting and encrypting volume: %w", err)
		}
	case "luks":
		// already encrypted
	default:
		// mismatch
		return fmt.Errorf("block dev type mismatch: %s != %s", info.Name, "luks")
	}

	logger.Info("opening encrypted volume")

	mappedName := handler.Name() + "-" + volumeContext.Cfg.Metadata().ID()

	// the key slots are synced right away unless the sync is deferred (see SyncEncryptionKeys)
	syncKeys := !volumeContext.Cfg.TypedSpec().Encryption.KeySyncDeferred

	mappedPath, usedSlot, failedSyncs, err := handler.Open(ctx, logger, volumeContext.Status.Location, mappedName, syncKeys)
	if err != nil {
		return xerrors.NewTaggedf[Retryable]("error opening encrypted volume: %w", err)
	}

	resolvedPath, err := filepath.EvalSymlinks(mappedPath)
	if err != nil {
		return fmt.Errorf("error resolving symlink: %w", err)
	}

	volumeContext.Status.Phase = block.VolumePhasePrepared
	volumeContext.Status.MountLocation = resolvedPath
	volumeContext.Status.EncryptionProvider = volumeContext.Cfg.TypedSpec().Encryption.Provider
	volumeContext.Status.EncryptionFailedSyncs = failedSyncs
	volumeContext.Status.EncryptionKeySyncPending = !syncKeys

	setEncryptionKeysStatus(volumeContext, usedSlot)

	return nil
}

// keySyncRetryTimeout is the time the failing sync of the key slots is retried for (since the first failure) before giving up.
const keySyncRetryTimeout = 3 * time.Minute

// SyncEncryptionKeys syncs the key slots of an open encrypted volume, if the sync was deferred when the volume was opened.
//
// The volume is in use, so the failure to sync the key slots doesn't affect the volume phase: it is reported
// in the list of failed syncs.
//
// The failed sync is left pending to be retried (see KeySyncFailedSince) for keySyncRetryTimeout, after that
// the key slots are left as they are.
func SyncEncryptionKeys(ctx context.Context, logger *zap.Logger, volumeContext ManagerContext) {
	if !volumeContext.Status.EncryptionKeySyncPending {
		return
	}

	encryptionConfig := volumeContext.Cfg.TypedSpec().Encryption

	if encryptionConfig.KeySyncDeferred {
		// wait for the configuration to allow the sync
		return
	}

	volumeID := volumeContext.Cfg.Metadata().ID()

	if encryptionConfig.Provider != volumeContext.Status.EncryptionProvider {
		logger.Warn(
			"skipping the sync of the encryption key slots, as the encryption provider doesn't match",
			zap.Stringer("configured", encryptionConfig.Provider),
			zap.Stringer("actual", volumeContext.Status.EncryptionProvider),
		)

		volumeContext.Status.EncryptionFailedSyncs = []string{
			fmt.Sprintf("key slots not synced: configured encryption provider %s doesn't match the actual provider %s",
				encryptionConfig.Provider, volumeContext.Status.EncryptionProvider),
		}

		delete(volumeContext.KeySyncFailedSince, volumeID)

		volumeContext.Status.EncryptionKeySyncPending = false

		return
	}

	handler, err := encryption.NewHandler(encryptionConfig, volumeID, volumeContext.EncryptionHelpers)

	// invalid encryption configuration is not going to fix itself
	canRetry := err == nil

	if err == nil {
		err = syncEncryptionKeys(ctx, logger, volumeContext, handler)
	}

	if err != nil {
		if ctx.Err() != nil {
			// retry on the next run
			return
		}

		volumeContext.Status.EncryptionFailedSyncs = []string{fmt.Sprintf("error syncing key slots: %s", err)}

		if canRetry && volumeContext.keySyncRetryAllowed() {
			logger.Warn("failed to sync the encryption key slots, will retry", zap.Error(err))

			return
		}

		logger.Error("failed to sync the encryption key slots, giving up", zap.Error(err))
	}

	delete(volumeContext.KeySyncFailedSince, volumeID)

	volumeContext.Status.EncryptionKeySyncPending = false
}

// keySyncRetryAllowed reports whether the failed sync of the key slots should be retried, recording the time of the first failure.
func (ctx ManagerContext) keySyncRetryAllowed() bool {
	if ctx.KeySyncFailedSince == nil {
		return false
	}

	volumeID := ctx.Cfg.Metadata().ID()

	failedSince, ok := ctx.KeySyncFailedSince[volumeID]
	if !ok {
		ctx.KeySyncFailedSince[volumeID] = time.Now()

		return true
	}

	return time.Since(failedSince) < keySyncRetryTimeout
}

func syncEncryptionKeys(ctx context.Context, logger *zap.Logger, volumeContext ManagerContext, handler *encryption.Handler) error {
	ctx, cancel := context.WithTimeout(ctx, encryptionTimeout)
	defer cancel()

	unlock, err := lockDisk(ctx, volumeContext)
	if err != nil {
		return err
	}

	defer unlock()

	logger.Info("syncing the encryption key slots")

	usedSlot, failedSyncs, err := handler.SyncKeys(ctx, logger, volumeContext.Status.Location)
	if err != nil {
		return err
	}

	volumeContext.Status.EncryptionFailedSyncs = failedSyncs

	setEncryptionKeysStatus(volumeContext, usedSlot)

	return nil
}

// lockDisk locks either the parent device or the device itself.
func lockDisk(ctx context.Context, volumeContext ManagerContext) (func(), error) {
	devPath := volumeContext.Status.ParentLocation
	if devPath == "" {
		devPath = volumeContext.Status.Location
	}

	dev, err := blockdev.NewFromPath(devPath, blockdev.OpenForWrite())
	if err != nil {
		return nil, xerrors.NewTaggedf[Retryable]("error opening disk: %w", err)
	}

	if err = dev.RetryLockWithTimeout(ctx, true, 10*time.Second); err != nil {
		dev.Close() //nolint:errcheck

		return nil, xerrors.NewTaggedf[Retryable]("error locking disk: %w", err)
	}

	return func() {
		dev.Unlock() //nolint:errcheck
		dev.Close()  //nolint:errcheck
	}, nil
}

// setEncryptionKeysStatus fills in the status of the configured keys, and the key slot used to open the volume.
func setEncryptionKeysStatus(volumeContext ManagerContext, usedSlot int) {
	volumeContext.Status.ConfiguredEncryptionKeys = nil
	volumeContext.Status.EncryptionSlot = &usedSlot
	volumeContext.Status.EncryptionLockedToState = false
	volumeContext.Status.TPMEncryptionOptions = block.TPMEncryptionOptionsInfo{}

	for _, key := range volumeContext.Cfg.TypedSpec().Encryption.Keys {
		provider := key.Type.String()

		if key.Slot == usedSlot {
			volumeContext.Status.EncryptionLockedToState = key.LockToSTATE

			if provider == "tpm" {
				volumeContext.Status.TPMEncryptionOptions = block.TPMEncryptionOptionsInfo{
					PCRs:       key.TPMPCRs,
					PubKeyPCRs: key.TPMPubKeyPCRs,
				}
			}
		}

		if slices.Index(volumeContext.Status.ConfiguredEncryptionKeys, provider) == -1 {
			volumeContext.Status.ConfiguredEncryptionKeys = append(volumeContext.Status.ConfiguredEncryptionKeys, provider)
		}
	}

	slices.Sort(volumeContext.Status.ConfiguredEncryptionKeys)
}
