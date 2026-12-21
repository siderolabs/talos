// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package encryption_test

import (
	"context"
	"errors"
	"fmt"
	randv2 "math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/freddierice/go-losetup/v2"
	blockdevenc "github.com/siderolabs/go-blockdevice/v2/encryption"
	"github.com/siderolabs/go-blockdevice/v2/encryption/luks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/internal/pkg/encryption"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

func checkRequirements(t *testing.T) {
	t.Helper()

	if os.Geteuid() != 0 {
		t.Skip("test requires root privileges")
	}

	if hostname, _ := os.Hostname(); hostname == "buildkitsandbox" { //nolint:errcheck
		t.Skip("test not supported under buildkit as device-mapper devices are not propagated from /dev")
	}

	if _, err := exec.LookPath("cryptsetup"); err != nil {
		t.Skip("test requires cryptsetup")
	}
}

func prepareLoopDevice(t *testing.T) string {
	t.Helper()

	rawImage := filepath.Join(t.TempDir(), "image.raw")

	f, err := os.Create(rawImage)
	require.NoError(t, err)

	require.NoError(t, f.Truncate(64*1024*1024))
	require.NoError(t, f.Close())

	for range 10 {
		loDev, err := losetup.Attach(rawImage, 0, false)
		if errors.Is(err, unix.EBUSY) {
			time.Sleep(time.Duration(max(randv2.ExpFloat64(), 2.0) * float64(time.Second)))

			continue
		}

		require.NoError(t, err)

		t.Cleanup(func() {
			assert.NoError(t, loDev.Detach())
		})

		return loDev.Path()
	}

	t.Fatal("failed to attach loop device")

	return ""
}

func staticKey(slot int, passphrase string) block.EncryptionKey {
	return block.EncryptionKey{
		Slot:             slot,
		Type:             block.EncryptionKeyStatic,
		StaticPassphrase: []byte(passphrase),
	}
}

func newHandler(t *testing.T, keys ...block.EncryptionKey) *encryption.Handler {
	t.Helper()

	handler, err := encryption.NewHandler(
		block.EncryptionSpec{
			Provider: block.EncryptionProviderLUKS2,
			Keys:     keys,
		},
		"TEST",
		encryption.Helpers{},
	)
	require.NoError(t, err)

	return handler
}

func checkKey(t *testing.T, devPath string, slot int, passphrase string) bool {
	t.Helper()

	valid, err := luks.New(luks.AESXTSPlain64Cipher).CheckKey(t.Context(), devPath, blockdevenc.NewKey(slot, []byte(passphrase)))
	require.NoError(t, err)

	return valid
}

func hasKeyslot(t *testing.T, devPath string, slot int) bool {
	t.Helper()

	keyslots, err := luks.New(luks.AESXTSPlain64Cipher).ReadKeyslots(devPath)
	require.NoError(t, err)

	_, ok := keyslots.Keyslots[strconv.Itoa(slot)]

	return ok
}

func isOpen(t *testing.T, devPath, mappedName string) bool {
	t.Helper()

	open, _, err := luks.New(luks.AESXTSPlain64Cipher).IsOpen(t.Context(), devPath, mappedName)
	require.NoError(t, err)

	return open
}

// TestOpenAlreadyOpen covers opening a device which was left open by an earlier attempt,
// e.g. when cryptsetup was killed on a timeout after it had created the mapping.
func TestOpenAlreadyOpen(t *testing.T) {
	checkRequirements(t)

	ctx := t.Context()
	logger := zaptest.NewLogger(t)
	devPath := prepareLoopDevice(t)
	mappedName := fmt.Sprintf("luks2-test-%d", randv2.Uint32())

	handler := newHandler(t, staticKey(0, "first"))

	require.NoError(t, handler.FormatAndEncrypt(ctx, logger, devPath))

	path, slot, failedSyncs, err := handler.Open(ctx, logger, devPath, mappedName, true)
	require.NoError(t, err)
	require.Equal(t, filepath.Join("/dev/mapper", mappedName), path)
	require.Equal(t, 0, slot)
	require.Empty(t, failedSyncs)

	t.Cleanup(func() {
		// t.Context() is canceled before the cleanup functions run
		assert.NoError(t, handler.Close(context.WithoutCancel(ctx), path))
	})

	// the device is already open: the key is still verified, so the slot is known, and the keys are synced
	path, slot, failedSyncs, err = newHandler(t, staticKey(0, "first"), staticKey(1, "second")).Open(ctx, logger, devPath, mappedName, true)
	require.NoError(t, err)
	require.Equal(t, filepath.Join("/dev/mapper", mappedName), path)
	require.Equal(t, 0, slot)
	require.Empty(t, failedSyncs)

	assert.True(t, checkKey(t, devPath, 1, "second"))

	// the first key slot is gone from the config: the device is verified with the second one, and the first one is removed
	_, slot, failedSyncs, err = newHandler(t, staticKey(1, "second")).Open(ctx, logger, devPath, mappedName, true)
	require.NoError(t, err)
	require.Equal(t, 1, slot)
	require.Empty(t, failedSyncs)

	assert.False(t, hasKeyslot(t, devPath, 0))

	// none of the keys match: the device is closed, so that the next attempt starts from scratch
	_, slot, _, err = newHandler(t, staticKey(1, "wrong")).Open(ctx, logger, devPath, mappedName, true)
	require.Error(t, err)
	require.Equal(t, -1, slot)

	assert.False(t, isOpen(t, devPath, mappedName))

	// the device is opened again from scratch
	_, slot, failedSyncs, err = newHandler(t, staticKey(1, "second")).Open(ctx, logger, devPath, mappedName, true)
	require.NoError(t, err)
	require.Equal(t, 1, slot)
	require.Empty(t, failedSyncs)

	assert.True(t, isOpen(t, devPath, mappedName))
}

// TestOpenWithoutSync covers opening a device with the keys which should not be used to change the key slots,
// and syncing the key slots later with other keys.
func TestOpenWithoutSync(t *testing.T) {
	checkRequirements(t)

	ctx := t.Context()
	logger := zaptest.NewLogger(t)
	devPath := prepareLoopDevice(t)
	mappedName := fmt.Sprintf("luks2-test-%d", randv2.Uint32())

	require.NoError(t, newHandler(t, staticKey(0, "first"), staticKey(1, "second")).FormatAndEncrypt(ctx, logger, devPath))

	// the keys used to open the device don't match the key slots: nothing is added, updated or removed
	path, slot, failedSyncs, err := newHandler(t, staticKey(0, "first"), staticKey(2, "third")).Open(ctx, logger, devPath, mappedName, false)
	require.NoError(t, err)
	require.Equal(t, filepath.Join("/dev/mapper", mappedName), path)
	require.Equal(t, 0, slot)
	require.Empty(t, failedSyncs)

	t.Cleanup(func() {
		// t.Context() is canceled before the cleanup functions run
		assert.NoError(t, newHandler(t, staticKey(0, "first")).Close(context.WithoutCancel(ctx), path))
	})

	assert.True(t, checkKey(t, devPath, 1, "second"))
	assert.False(t, hasKeyslot(t, devPath, 2))

	// the key slots are synced with other keys, the device stays open
	slot, failedSyncs, err = newHandler(t, staticKey(0, "first"), staticKey(2, "third")).SyncKeys(ctx, logger, devPath)
	require.NoError(t, err)
	require.Equal(t, 0, slot)
	require.Empty(t, failedSyncs)

	assert.False(t, hasKeyslot(t, devPath, 1))
	assert.True(t, checkKey(t, devPath, 2, "third"))
	assert.True(t, isOpen(t, devPath, mappedName))

	// none of the keys match: the key slots are left as they are, the device stays open
	_, _, err = newHandler(t, staticKey(0, "wrong"), staticKey(3, "fourth")).SyncKeys(ctx, logger, devPath)
	require.Error(t, err)

	assert.False(t, hasKeyslot(t, devPath, 3))
	assert.True(t, checkKey(t, devPath, 0, "first"))
	assert.True(t, isOpen(t, devPath, mappedName))
}
