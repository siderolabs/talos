// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package keys_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/siderolabs/go-blockdevice/v2/encryption/luks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/encryption/keys"
	"github.com/siderolabs/talos/internal/pkg/encryption/keyvolume"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

func TestKeyVolumeBootAndMismatch(t *testing.T) {
	t.Parallel()

	newVolume := func(initialize bool) string {
		t.Helper()

		const size = 2 * 1024 * 1024

		name := filepath.Join(t.TempDir(), "device.img")
		f, err := os.Create(name)
		require.NoError(t, err)

		defer f.Close() //nolint:errcheck

		require.NoError(t, f.Truncate(size))

		if initialize {
			require.NoError(t, keyvolume.Initialize(f, size))
		}

		return name
	}

	original := newVolume(true)
	path := original

	newHandler := func(volumeID string) keys.Handler {
		t.Helper()

		h, err := keys.NewHandler(block.EncryptionKey{
			Slot:            1,
			Type:            block.EncryptionKeyVolume,
			KeyVolumeDevice: "/dev/disk/by-id/scsi-test-key-disk",
		}, keys.WithVolumeID(volumeID))
		require.NoError(t, err)
		require.True(t, keys.SetKeyVolumeOpenerForTest(h, func() (keys.KeyVolumeReaderForTest, error) {
			return os.Open(path)
		}))

		return h
	}

	h := newHandler(constants.StatePartitionLabel)
	ctx := t.Context()
	key, enrolled, err := h.NewKey(ctx)
	require.NoError(t, err)

	enrollment, ok := enrolled.(*luks.Token[*keys.KeyVolumeToken])
	require.True(t, ok)
	assert.Equal(t, keys.TokenTypeKeyVolume, enrollment.Type)
	assert.Len(t, enrollment.UserData.Fingerprint, 32)
	assert.Equal(t, 1, key.Slot)

	opened, err := h.GetKey(ctx, enrollment)
	require.NoError(t, err)
	assert.Equal(t, key, opened)

	path = newVolume(true)
	_, err = h.GetKey(ctx, enrollment)
	require.ErrorContains(t, err, "does not match")
	require.NotErrorIs(t, err, keys.ErrTokenInvalid)

	path = newVolume(false)
	_, err = h.GetKey(ctx, enrollment)
	require.ErrorContains(t, err, "missing or corrupt key volume record")
	require.NotErrorIs(t, err, keys.ErrTokenInvalid)

	_, err = h.GetKey(ctx, nil)
	require.ErrorContains(t, err, "missing or unsupported key volume enrollment token")
	require.NotErrorIs(t, err, keys.ErrTokenInvalid)

	path = filepath.Join(t.TempDir(), "missing")

	bounded, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
	defer cancel()

	_, err = h.GetKey(bounded, enrollment)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	path = original
	opened, err = h.GetKey(ctx, enrollment)
	require.NoError(t, err)
	assert.Equal(t, key, opened)

	ephemeral := newHandler(constants.EphemeralPartitionLabel)
	_, err = ephemeral.GetKey(ctx, enrollment)
	require.ErrorContains(t, err, "does not match")
}
