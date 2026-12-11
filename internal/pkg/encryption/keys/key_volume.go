// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package keys

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/siderolabs/go-blockdevice/v2/encryption"
	"github.com/siderolabs/go-blockdevice/v2/encryption/luks"
	"github.com/siderolabs/go-blockdevice/v2/encryption/token"

	"github.com/siderolabs/talos/internal/pkg/encryption/keyvolume"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

const keyVolumeTokenVersion = 1

// KeyVolumeToken stores a versioned fingerprint, never the seed or passphrase.
type KeyVolumeToken struct {
	Version     int    `json:"version"`
	Fingerprint []byte `json:"fingerprint"`
}

type keyVolumeHandler struct {
	KeyHandler
	volumeID string
	open     func() (keyVolumeReader, error)
}

type keyVolumeReader interface {
	io.ReaderAt
	io.Closer
}

func newKeyVolumeHandler(key KeyHandler, device, volumeID string) (*keyVolumeHandler, error) {
	if !keyvolume.SupportsVolume(volumeID) {
		return nil, errors.New("key volume slots are limited to STATE and EPHEMERAL")
	}

	if err := block.ValidateKeyVolumeDevice(device); err != nil {
		return nil, err
	}

	return &keyVolumeHandler{
		KeyHandler: key,
		volumeID:   volumeID,
		open: func() (keyVolumeReader, error) {
			return keyvolume.OpenBlockDevice(device, os.O_RDONLY)
		},
	}, nil
}

func (h *keyVolumeHandler) NewKey(ctx context.Context) (*encryption.Key, token.Token, error) {
	passphrase, err := h.load(ctx)
	if err != nil {
		return nil, nil, err
	}

	fingerprint := sha256.Sum256(passphrase)

	return encryption.NewKey(h.Slot(), passphrase), &luks.Token[*KeyVolumeToken]{
		Type:     TokenTypeKeyVolume,
		UserData: &KeyVolumeToken{Version: keyVolumeTokenVersion, Fingerprint: fingerprint[:]},
	}, nil
}

func (h *keyVolumeHandler) GetKey(ctx context.Context, t token.Token) (*encryption.Key, error) {
	stored, ok := t.(*luks.Token[*KeyVolumeToken])
	if !ok || stored == nil || stored.Type != TokenTypeKeyVolume || stored.UserData == nil || stored.UserData.Version != keyVolumeTokenVersion ||
		len(stored.UserData.Fingerprint) != sha256.Size {
		// ErrTokenInvalid would authorize slot replacement during key synchronization.
		return nil, errors.New("missing or unsupported key volume enrollment token")
	}

	passphrase, err := h.load(ctx)
	if err != nil {
		return nil, err
	}

	fingerprint := sha256.Sum256(passphrase)
	if subtle.ConstantTimeCompare(fingerprint[:], stored.UserData.Fingerprint) != 1 {
		clear(passphrase)

		return nil, errors.New("attached key volume does not match the enrolled slot")
	}

	return encryption.NewKey(h.Slot(), passphrase), nil
}

func (h *keyVolumeHandler) load(ctx context.Context) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("wait for dedicated key volume: %w", err)
		}

		reader, err := h.open()
		if err == nil {
			defer reader.Close() //nolint:errcheck

			return keyvolume.Passphrase(reader, h.volumeID)
		}

		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("open dedicated key volume: %w", err)
		}

		// udev may create the stable device link after the first attempt to open it.
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}
