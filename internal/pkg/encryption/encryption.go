// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package encryption provides modules for the partition encryption handling.
package encryption

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/hashicorp/go-multierror"
	"github.com/siderolabs/go-blockdevice/v2/encryption"
	"github.com/siderolabs/go-blockdevice/v2/encryption/luks"
	"github.com/siderolabs/go-blockdevice/v2/encryption/token"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/internal/pkg/encryption/helpers"
	"github.com/siderolabs/talos/internal/pkg/encryption/keys"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

const (
	// keyHandlerTimeout limits getting a key from a key handler (e.g. TPM unseal, KMS call).
	//
	// It doesn't cover cryptsetup operations which use the key: Argon2 key derivation might be slow,
	// and killing cryptsetup halfway through luksOpen might leave the device open.
	keyHandlerTimeout = 20 * time.Second

	// staleCloseTimeout limits closing a device left open by an earlier attempt.
	staleCloseTimeout = 10 * time.Second
)

// Helpers provides helper methods for encryption handling.
type Helpers struct {
	GetSystemInformation helpers.SystemInformationGetter
	TPMLocker            helpers.TPMLockFunc
	SaltGetter           helpers.SaltGetter
}

// NewHandler creates new Handler.
func NewHandler(encryptionConfig block.EncryptionSpec, volumeID string, helpers Helpers) (*Handler, error) {
	cipher, err := luks.ParseCipherKind(encryptionConfig.Cipher)
	if err != nil {
		return nil, fmt.Errorf("failed to parse cipher kind: %w", err)
	}

	var opts []luks.Option

	if encryptionConfig.KeySize != 0 {
		opts = append(opts, luks.WithKeySize(encryptionConfig.KeySize))
	}

	if encryptionConfig.BlockSize != 0 {
		opts = append(opts, luks.WithBlockSize(encryptionConfig.BlockSize))
	}

	if encryptionConfig.PerfOptions != nil {
		for _, opt := range encryptionConfig.PerfOptions {
			if err = luks.ValidatePerfOption(opt); err != nil {
				return nil, fmt.Errorf("invalid luks performance options: %w", err)
			}
		}

		opts = append(opts, luks.WithPerfOptions(encryptionConfig.PerfOptions...))
	}

	if encryptionConfig.AllowDiscards {
		opts = append(opts, luks.WithAllowDiscards())
	}

	keyHandlers := make([]keys.Handler, 0, len(encryptionConfig.Keys))

	for _, cfg := range encryptionConfig.Keys {
		handler, err := keys.NewHandler(
			cfg,
			keys.WithVolumeID(volumeID),
			keys.WithSystemInformationGetter(helpers.GetSystemInformation),
			keys.WithTPMLocker(helpers.TPMLocker),
			keys.WithSaltGetter(helpers.SaltGetter),
		)
		if err != nil {
			return nil, err
		}

		keyHandlers = append(keyHandlers, handler)
	}

	slices.SortFunc(keyHandlers, func(a, b keys.Handler) int { return cmp.Compare(a.Slot(), b.Slot()) })

	provider := luks.New(
		cipher,
		opts...,
	)

	return &Handler{
		encryptionProvider: provider,
		keyHandlers:        keyHandlers,
		saltGetter:         helpers.SaltGetter,
	}, nil
}

// Handler reads encryption config, creates appropriate
// encryption provider, handles encrypted partition open and close.
type Handler struct {
	encryptionProvider encryption.Provider
	keyHandlers        []keys.Handler
	saltGetter         helpers.SaltGetter
}

// Name returns the name of the handler.
func (h *Handler) Name() string {
	return block.EncryptionProviderLUKS2.String()
}

// Open encrypted partition.
//
// If the device is already open (e.g. an earlier attempt was interrupted after cryptsetup created the mapping),
// the mapping is reused, but one of the keys is still verified against the device, so that the slot used is known,
// and other key slots can be synced with it. If none of the keys match, the mapping is closed.
//
// If syncKeys is false, the keys are only used to open the device, and the key slots are left as they are
// (see SyncKeys).
func (h *Handler) Open(ctx context.Context, logger *zap.Logger, devicePath, mappedName string, syncKeys bool) (string, int, []string, error) {
	isOpen, path, err := h.encryptionProvider.IsOpen(ctx, devicePath, mappedName)
	if err != nil {
		return "", -1, nil, err
	}

	handler, usedKey, _, err := h.tryHandlers(ctx, logger, func(ctx context.Context, handler keys.Handler) (*encryption.Key, token.Token, error) {
		slotKey, err := h.getKey(ctx, devicePath, handler)
		if err != nil {
			return nil, nil, err
		}

		// if the key doesn't match, tryHandlers will try the next handler
		if isOpen {
			err = h.verifyKey(ctx, devicePath, slotKey)
		} else {
			path, err = h.encryptionProvider.Open(ctx, devicePath, mappedName, slotKey)
		}

		if err != nil {
			return nil, nil, err
		}

		return slotKey, nil, nil
	})
	if err != nil {
		if isOpen {
			h.closeStale(ctx, logger, path)

			return "", -1, nil, fmt.Errorf("encrypted device is already open, but no key could be verified: %w", err)
		}

		return "", -1, nil, err
	}

	if isOpen {
		logger.Info("verified key of the already open encrypted device", zap.Int("slot", handler.Slot()), zap.String("type", fmt.Sprintf("%T", handler)))
	} else {
		logger.Info("opened encrypted device", zap.Int("slot", handler.Slot()), zap.String("type", fmt.Sprintf("%T", handler)))
	}

	if !syncKeys {
		return path, usedKey.Slot, nil, nil
	}

	failedSyncs, err := h.syncKeys(ctx, logger, devicePath, usedKey)
	if err != nil {
		return "", -1, nil, err
	}

	return path, usedKey.Slot, failedSyncs, nil
}

// SyncKeys syncs the key slots of the device with the configured keys.
//
// One of the configured keys should match the device: it is used to add, update and remove other key slots.
// The device might be open, the mapping is not touched.
func (h *Handler) SyncKeys(ctx context.Context, logger *zap.Logger, devicePath string) (int, []string, error) {
	handler, usedKey, _, err := h.tryHandlers(ctx, logger, func(ctx context.Context, handler keys.Handler) (*encryption.Key, token.Token, error) {
		slotKey, err := h.getKey(ctx, devicePath, handler)
		if err != nil {
			return nil, nil, err
		}

		if err = h.verifyKey(ctx, devicePath, slotKey); err != nil {
			return nil, nil, err
		}

		return slotKey, nil, nil
	})
	if err != nil {
		return -1, nil, err
	}

	logger.Info("verified key of the encrypted device", zap.Int("slot", handler.Slot()), zap.String("type", fmt.Sprintf("%T", handler)))

	failedSyncs, err := h.syncKeys(ctx, logger, devicePath, usedKey)
	if err != nil {
		return -1, nil, err
	}

	return usedKey.Slot, failedSyncs, nil
}

// verifyKey checks that the key opens the device.
func (h *Handler) verifyKey(ctx context.Context, devicePath string, key *encryption.Key) error {
	valid, err := h.encryptionProvider.CheckKey(ctx, devicePath, key)
	if err != nil {
		return err
	}

	if !valid {
		return encryption.ErrEncryptionKeyRejected
	}

	return nil
}

// closeStale closes the device left open by an earlier attempt, so that the next attempt starts from scratch.
//
// It is best-effort: luksClose refuses to close a device which is in use.
func (h *Handler) closeStale(ctx context.Context, logger *zap.Logger, path string) {
	// the caller's context might have expired already
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), staleCloseTimeout)
	defer cancel()

	if err := h.Close(ctx, path); err != nil {
		logger.Warn("failed to close the already open encrypted device", zap.String("path", path), zap.Error(err))

		return
	}

	logger.Info("closed the already open encrypted device", zap.String("path", path))
}

// Close encrypted partition.
func (h *Handler) Close(ctx context.Context, encryptedPath string) error {
	if err := h.encryptionProvider.Close(ctx, encryptedPath); err != nil {
		if errors.Is(err, encryption.ErrDeviceNotReady) {
			return nil
		}

		return fmt.Errorf("error closing %s: %w", encryptedPath, err)
	}

	return nil
}

// FormatAndEncrypt formats and encrypts the volume.
func (h *Handler) FormatAndEncrypt(ctx context.Context, logger *zap.Logger, path string) error {
	_, key, token, err := h.tryHandlers(ctx, logger, newKey)
	if err != nil {
		return err
	}

	if err = h.encryptionProvider.Encrypt(ctx, path, key); err != nil {
		return err
	}

	if token != nil {
		if err = h.encryptionProvider.SetToken(ctx, path, key.Slot, token); err != nil {
			return err
		}
	}

	for _, handler := range h.keyHandlers {
		if handler.Slot() == key.Slot {
			continue
		}

		if err := h.addKey(ctx, path, key, handler); err != nil {
			return err
		}
	}

	return nil
}

//nolint:gocyclo
func (h *Handler) syncKeys(ctx context.Context, logger *zap.Logger, path string, k *encryption.Key) ([]string, error) {
	if k == nil {
		return nil, errors.New("no key to sync the key slots with")
	}

	keyslots, err := h.encryptionProvider.ReadKeyslots(path)
	if err != nil {
		return nil, err
	}

	var failedSyncs []string

	visited := map[string]bool{}

	for _, handler := range h.keyHandlers {
		slot := strconv.Itoa(handler.Slot())
		visited[slot] = true
		// no need to update the key which we already detected as unchanged
		if k.Slot == handler.Slot() {
			continue
		}

		// keyslot exists
		if _, ok := keyslots.Keyslots[slot]; ok {
			if err = h.updateKey(ctx, path, k, handler); err != nil {
				logger.Error("failed to update key", zap.Int("slot", handler.Slot()), zap.String("handler", fmt.Sprintf("%T", handler)), zap.Error(err))

				failedSyncs = append(failedSyncs, fmt.Sprintf("error updating key slot %s %T: %s", slot, handler, err))
			} else {
				logger.Info("updated encryption key", zap.Int("slot", handler.Slot()), zap.String("handler", fmt.Sprintf("%T", handler)))
			}
		} else {
			// keyslot does not exist so just add the key
			if err = h.addKey(ctx, path, k, handler); err != nil {
				logger.Error("failed to add key", zap.Int("slot", handler.Slot()), zap.String("handler", fmt.Sprintf("%T", handler)), zap.Error(err))

				failedSyncs = append(failedSyncs, fmt.Sprintf("error adding key slot %s %T: %s", slot, handler, err))
			} else {
				logger.Info("added encryption key", zap.Int("slot", handler.Slot()), zap.String("handler", fmt.Sprintf("%T", handler)))
			}
		}
	}

	// cleanup deleted key slots
	for slot := range keyslots.Keyslots {
		if !visited[slot] {
			s, err := strconv.ParseInt(slot, 10, 64)
			if err != nil {
				return nil, err
			}

			if err = h.encryptionProvider.RemoveKey(ctx, path, int(s), k); err != nil {
				logger.Error("failed to remove key", zap.Int("slot", int(s)), zap.Error(err))

				failedSyncs = append(failedSyncs, fmt.Sprintf("error removing key slot %s: %s", slot, err))
			} else {
				logger.Info("removed encryption key", zap.Int("slot", int(s)))
			}
		}
	}

	return failedSyncs, nil
}

func (h *Handler) updateKey(ctx context.Context, path string, existingKey *encryption.Key, handler keys.Handler) error {
	valid, err := h.checkKey(ctx, path, handler)
	if err != nil {
		return err
	}

	if valid {
		return nil
	}

	// re-add the key to the slot
	err = h.encryptionProvider.RemoveKey(ctx, path, handler.Slot(), existingKey)
	if err != nil {
		return fmt.Errorf("failed to drop old key during key update %w", err)
	}

	err = h.addKey(ctx, path, existingKey, handler)
	if err != nil {
		return fmt.Errorf("failed to add new key during key update %w", err)
	}

	return err
}

func (h *Handler) checkKey(ctx context.Context, path string, handler keys.Handler) (bool, error) {
	key, err := h.getKey(ctx, path, handler)
	if err != nil {
		if errors.Is(err, keys.ErrTokenInvalid) {
			return false, nil
		}

		return false, err
	}

	return h.encryptionProvider.CheckKey(ctx, path, key)
}

func (h *Handler) addKey(ctx context.Context, path string, existingKey *encryption.Key, handler keys.Handler) error {
	key, token, err := newKey(ctx, handler)
	if err != nil {
		return err
	}

	if token != nil {
		if err = h.encryptionProvider.SetToken(ctx, path, key.Slot, token); err != nil {
			return err
		}
	}

	err = h.encryptionProvider.AddKey(ctx, path, existingKey, key)
	if err != nil {
		return fmt.Errorf("failed to add new key during key update %w", err)
	}

	return nil
}

// tryHandlers tries to get encryption keys from all available handlers.
//
// It returns the first handler that successfully returns a key.
func (h *Handler) tryHandlers(
	ctx context.Context, logger *zap.Logger,
	cb func(ctx context.Context, h keys.Handler) (*encryption.Key, token.Token, error),
) (
	keys.Handler, *encryption.Key, token.Token, error,
) {
	if len(h.keyHandlers) == 0 {
		return nil, nil, nil, errors.New("no encryption keys found")
	}

	var errs error

	for _, h := range h.keyHandlers {
		key, token, err := cb(ctx, h)
		if err != nil {
			errs = multierror.Append(errs, err)

			logger.Warn("failed to call key handler", zap.Int("slot", h.Slot()), zap.String("handler", fmt.Sprintf("%T", h)), zap.Error(err))

			continue
		}

		return h, key, token, nil
	}

	return nil, nil, nil, fmt.Errorf("no handlers available to get encryption keys from: %w", errs)
}

// getKey gets the key of the handler's slot, using the token stored in the slot.
//
// Getting the key is limited by keyHandlerTimeout.
func (h *Handler) getKey(ctx context.Context, path string, handler keys.Handler) (*encryption.Key, error) {
	ctx, cancel := context.WithTimeout(ctx, keyHandlerTimeout)
	defer cancel()

	slotToken, err := h.readToken(ctx, path, handler.Slot())
	if err != nil {
		return nil, err
	}

	return handler.GetKey(ctx, slotToken)
}

// newKey creates a new key with the handler.
//
// Creating the key is limited by keyHandlerTimeout.
func newKey(ctx context.Context, handler keys.Handler) (*encryption.Key, token.Token, error) {
	ctx, cancel := context.WithTimeout(ctx, keyHandlerTimeout)
	defer cancel()

	return handler.NewKey(ctx)
}

func (h *Handler) readToken(ctx context.Context, path string, id int) (token.Token, error) {
	token := luks.Token[json.RawMessage]{}

	err := h.encryptionProvider.ReadToken(ctx, path, id, &token)
	if err != nil {
		if errors.Is(err, encryption.ErrTokenNotFound) {
			return nil, nil //nolint:nilnil
		}

		return nil, err
	}

	switch token.Type {
	case keys.TokenTypeKMS:
		kmsData := &keys.KMSToken{}

		if err = json.Unmarshal(token.UserData, &kmsData); err != nil {
			return nil, err
		}

		return &luks.Token[*keys.KMSToken]{
			Type:     token.Type,
			UserData: kmsData,
		}, nil
	case keys.TokenTypeTPM:
		tpmData := &keys.TPMToken{}

		if err = json.Unmarshal(token.UserData, &tpmData); err != nil {
			return nil, err
		}

		return &luks.Token[*keys.TPMToken]{
			Type:     token.Type,
			UserData: tpmData,
		}, nil
	default:
		return nil, fmt.Errorf("unknown token type %s", token.Type)
	}
}
