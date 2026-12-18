// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package encryption_test

import (
	"context"
	"encoding/json"
	"testing"

	blockencryption "github.com/siderolabs/go-blockdevice/v2/encryption"
	"github.com/siderolabs/go-blockdevice/v2/encryption/luks"
	"github.com/siderolabs/go-blockdevice/v2/encryption/token"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/encryption"
	"github.com/siderolabs/talos/internal/pkg/encryption/keys"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

type fakeTokenProvider struct {
	blockencryption.Provider
	data []byte
}

func (p fakeTokenProvider) ReadToken(_ context.Context, _ string, _ int, dst token.Token) error {
	if p.data == nil {
		return blockencryption.ErrTokenNotFound
	}

	return json.Unmarshal(p.data, dst)
}

func TestReadKeyVolumeToken(t *testing.T) {
	t.Parallel()

	original := &luks.Token[*keys.KeyVolumeToken]{
		Type:     keys.TokenTypeKeyVolume,
		UserData: &keys.KeyVolumeToken{Version: 1, Fingerprint: make([]byte, 32)},
	}
	data, err := json.Marshal(original)
	require.NoError(t, err)

	h := encryption.NewHandlerWithProviderForTest(fakeTokenProvider{data: data})
	restored, err := h.ReadTokenForTest(t.Context(), "unused", 1)
	require.NoError(t, err)
	assert.Equal(t, original, restored)
}

func TestKeyVolumeSlotWithoutTokenIsNotReplaced(t *testing.T) {
	t.Parallel()

	// The fake implements only token reads: any attempt to remove or add a slot fails this test.
	h := encryption.NewHandlerWithProviderForTest(fakeTokenProvider{})

	keyHandler, err := keys.NewHandler(block.EncryptionKey{
		Slot:            1,
		Type:            block.EncryptionKeyVolume,
		KeyVolumeDevice: "/dev/disk/by-id/scsi-test-key-disk",
	}, keys.WithVolumeID(constants.StatePartitionLabel))
	require.NoError(t, err)

	err = h.UpdateKeyForTest(t.Context(), "unused", &blockencryption.Key{Slot: 0}, keyHandler)
	require.ErrorContains(t, err, "missing or unsupported key volume enrollment token")
}
