// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package block

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/siderolabs/go-blockdevice/v2/blkid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKernelPartitionMatches(t *testing.T) {
	t.Parallel()

	const MiB = 1024 * 1024

	// the partition in the table on disk: 1 MiB at 1 MiB
	nested := blkid.NestedProbeResult{
		PartitionOffset: 1 * MiB,
		PartitionSize:   1 * MiB,
	}

	for _, test := range []struct {
		name string

		// sysfs attributes, in 512-byte sectors, a missing one is not written
		start, size string

		expected bool
	}{
		{
			name:     "same start and size",
			start:    "2048",
			size:     "2048",
			expected: true,
		},
		{
			// the kernel kept the layout from before the partition table was rewritten
			name:     "different start",
			start:    "4096",
			size:     "2048",
			expected: false,
		},
		{
			name:     "different size",
			start:    "2048",
			size:     "4096",
			expected: false,
		},
		{
			name:     "unreadable size",
			start:    "2048",
			expected: false,
		},
		{
			// a device-mapper partition map has no start, it is laid from the table on disk
			name:     "partition map",
			size:     "4096",
			expected: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			sysfsPath := t.TempDir()

			for name, contents := range map[string]string{"start": test.start, "size": test.size} {
				if contents != "" {
					require.NoError(t, os.WriteFile(filepath.Join(sysfsPath, name), []byte(contents+"\n"), 0o644))
				}
			}

			assert.Equal(t, test.expected, kernelPartitionMatches(sysfsPath, nested))
		})
	}
}
