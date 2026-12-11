// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package block_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/machinery/config/configloader"
	"github.com/siderolabs/talos/pkg/machinery/config/types/block"
)

func TestVolumeConfigKeyVolume(t *testing.T) {
	t.Parallel()

	const device = "/dev/disk/by-id/scsi-key-disk"

	for _, tt := range []struct {
		name, volume, key, err string
	}{
		{name: "state", volume: "STATE", key: "    keyVolume:\n      device: " + device + "\n"},
		{name: "ephemeral", volume: "EPHEMERAL", key: "    keyVolume:\n      device: " + device + "\n"},
		{name: "other system volume", volume: "IMAGECACHE", key: "    keyVolume:\n      device: " + device + "\n", err: "supported only"},
		{name: "multiple key types", volume: "STATE", key: "    nodeID: {}\n    keyVolume:\n      device: " + device + "\n", err: "cannot be combined"},
		{name: "not a stable path", volume: "STATE", key: "    keyVolume:\n      device: /dev/sdb\n", err: "must be a path"},
		{name: "path traversal", volume: "STATE", key: "    keyVolume:\n      device: /dev/disk/by-id/../by-id/scsi-key-disk\n", err: "must be a path"},
		{name: "missing device", volume: "STATE", key: "    keyVolume: {}\n", err: "must be a path"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data := "apiVersion: v1alpha1\nkind: VolumeConfig\nname: " + tt.volume + "\nencryption:\n  provider: luks2\n  keys:\n  - slot: 1\n" + tt.key
			cfg, err := configloader.NewFromBytes([]byte(data))
			require.NoError(t, err)

			volume, ok := cfg.Volumes().ByName(tt.volume)
			require.True(t, ok)
			typed, ok := volume.(*block.VolumeConfigV1Alpha1)
			require.True(t, ok)

			_, err = typed.Validate(validationMode{})
			if tt.err != "" {
				require.ErrorContains(t, err, tt.err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, device, volume.Encryption().Keys()[0].KeyVolume().Device())

			deepCopy := typed.DeepCopy()
			deepCopy.EncryptionSpec.EncryptionKeys[0].KeyVolumeSpec.DevicePath = "/dev/disk/by-id/changed"

			assert.Equal(t, device, volume.Encryption().Keys()[0].KeyVolume().Device())
		})
	}
}
