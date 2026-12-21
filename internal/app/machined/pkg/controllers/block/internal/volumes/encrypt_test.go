// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package volumes_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/block/internal/volumes"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

// TestSyncEncryptionKeysNoSync covers the cases when the key slots are not touched (so no device is needed).
func TestSyncEncryptionKeysNoSync(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string

		provider      block.EncryptionProviderType
		keySyncDefer  bool
		statusPending bool

		expectedPending     bool
		expectedFailedSyncs []string
	}{
		{
			name:     "not pending",
			provider: block.EncryptionProviderLUKS2,
		},
		{
			name:            "deferred",
			provider:        block.EncryptionProviderLUKS2,
			keySyncDefer:    true,
			statusPending:   true,
			expectedPending: true,
		},
		{
			name:          "provider mismatch",
			provider:      block.EncryptionProviderNone,
			statusPending: true,
			expectedFailedSyncs: []string{
				"key slots not synced: configured encryption provider none doesn't match the actual provider luks2",
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := block.NewVolumeConfig(block.NamespaceName, "TEST")
			cfg.TypedSpec().Encryption = block.EncryptionSpec{
				Provider: test.provider,
				Keys: []block.EncryptionKey{
					{
						Slot:             0,
						Type:             block.EncryptionKeyStatic,
						StaticPassphrase: []byte("first"),
					},
				},
				KeySyncDeferred: test.keySyncDefer,
			}

			slot := 3

			status := &block.VolumeStatusSpec{
				Phase:                    block.VolumePhaseReady,
				Location:                 "/dev/does-not-exist",
				EncryptionProvider:       block.EncryptionProviderLUKS2,
				EncryptionKeySyncPending: test.statusPending,
				EncryptionSlot:           &slot,
				ConfiguredEncryptionKeys: []string{"tpm"},
			}

			volumes.SyncEncryptionKeys(t.Context(), zaptest.NewLogger(t), volumes.ManagerContext{
				Cfg:    cfg,
				Status: status,
			})

			assert.Equal(t, test.expectedPending, status.EncryptionKeySyncPending)

			assert.Equal(t, test.expectedFailedSyncs, status.EncryptionFailedSyncs)

			// nothing else is changed
			assert.Equal(t, block.VolumePhaseReady, status.Phase)
			assert.Equal(t, 3, *status.EncryptionSlot)
			assert.Equal(t, []string{"tpm"}, status.ConfiguredEncryptionKeys)
		})
	}
}

// TestSyncEncryptionKeysRetry covers the failing sync of the key slots: it is retried for a limited time.
func TestSyncEncryptionKeysRetry(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string

		failedSince map[string]time.Time

		expectedPending bool
	}{
		{
			name: "no retries",
		},
		{
			name:            "first failure",
			failedSince:     map[string]time.Time{},
			expectedPending: true,
		},
		{
			name:            "failing for a short time",
			failedSince:     map[string]time.Time{"TEST": time.Now().Add(-time.Second)},
			expectedPending: true,
		},
		{
			name:        "failing for too long",
			failedSince: map[string]time.Time{"TEST": time.Now().Add(-time.Hour)},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := block.NewVolumeConfig(block.NamespaceName, "TEST")
			cfg.TypedSpec().Encryption = block.EncryptionSpec{
				Provider: block.EncryptionProviderLUKS2,
				Keys: []block.EncryptionKey{
					{
						Slot:             0,
						Type:             block.EncryptionKeyStatic,
						StaticPassphrase: []byte("first"),
					},
				},
			}

			status := &block.VolumeStatusSpec{
				Phase:                    block.VolumePhaseReady,
				Location:                 "/dev/does-not-exist",
				EncryptionProvider:       block.EncryptionProviderLUKS2,
				EncryptionKeySyncPending: true,
			}

			volumes.SyncEncryptionKeys(t.Context(), zaptest.NewLogger(t), volumes.ManagerContext{
				Cfg:                cfg,
				Status:             status,
				KeySyncFailedSince: test.failedSince,
			})

			assert.Equal(t, test.expectedPending, status.EncryptionKeySyncPending)

			// the failure is reported, but the volume stays ready
			assert.Equal(t, block.VolumePhaseReady, status.Phase)
			assert.Len(t, status.EncryptionFailedSyncs, 1)

			if test.expectedPending {
				assert.Contains(t, test.failedSince, "TEST")
			} else {
				assert.NotContains(t, test.failedSince, "TEST")
			}
		})
	}
}

// TestHandleEncryptionNoProvisioning verifies that a volume without provisioning instructions is never encrypted.
func TestHandleEncryptionNoProvisioning(t *testing.T) {
	t.Parallel()

	// empty "device": no filesystem, no LUKS header
	devPath := filepath.Join(t.TempDir(), "image.raw")

	require.NoError(t, os.WriteFile(devPath, make([]byte, 1<<24), 0o600))

	cfg := block.NewVolumeConfig(block.NamespaceName, "TEST")
	cfg.TypedSpec().Encryption = block.EncryptionSpec{
		Provider: block.EncryptionProviderLUKS2,
		Keys: []block.EncryptionKey{
			{
				Slot:             0,
				Type:             block.EncryptionKeyStatic,
				StaticPassphrase: []byte("first"),
			},
		},
		KeySyncDeferred: true,
	}

	status := &block.VolumeStatusSpec{
		Phase:    block.VolumePhaseProvisioned,
		Location: devPath,
	}

	err := volumes.HandleEncryption(t.Context(), zaptest.NewLogger(t), volumes.ManagerContext{
		Cfg:    cfg,
		Status: status,
	})
	require.ErrorContains(t, err, "no provisioning instructions")

	assert.Equal(t, block.VolumePhaseProvisioned, status.Phase)

	// nothing was written
	contents, err := os.ReadFile(devPath)
	require.NoError(t, err)
	assert.Equal(t, make([]byte, 1<<24), contents)
}
