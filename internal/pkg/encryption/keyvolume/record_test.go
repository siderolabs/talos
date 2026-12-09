// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package keyvolume_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/encryption/keyvolume"
	"github.com/siderolabs/talos/pkg/machinery/constants"
)

func TestInitializeKeyVolume(t *testing.T) {
	t.Parallel()

	const size = 2 * 1024 * 1024

	f, err := os.Create(filepath.Join(t.TempDir(), "blank.img"))
	require.NoError(t, err)

	defer f.Close() //nolint:errcheck

	require.NoError(t, f.Truncate(size))

	_, err = f.WriteAt([]byte{1}, size-1)
	require.NoError(t, err)
	require.ErrorContains(t, keyvolume.Initialize(f, size), "not blank")
	_, err = f.WriteAt([]byte{0}, size-1)
	require.NoError(t, err)

	require.NoError(t, keyvolume.Initialize(f, size))
	stateKey, err := keyvolume.Passphrase(f, constants.StatePartitionLabel)
	require.NoError(t, err)
	require.Len(t, stateKey, 32)

	ephemeralKey, err := keyvolume.Passphrase(f, constants.EphemeralPartitionLabel)
	require.NoError(t, err)
	assert.NotEqual(t, stateKey, ephemeralKey)

	require.ErrorContains(t, keyvolume.Initialize(f, size), "not blank")
	current, err := keyvolume.Passphrase(f, constants.StatePartitionLabel)
	require.NoError(t, err)
	assert.Equal(t, stateKey, current)

	_, err = f.WriteAt([]byte{0}, 0)
	require.NoError(t, err)
	_, err = keyvolume.Passphrase(f, constants.StatePartitionLabel)
	require.ErrorContains(t, err, "corrupt")
}
