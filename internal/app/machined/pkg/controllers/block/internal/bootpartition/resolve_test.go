// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package bootpartition_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/block/internal/bootpartition"
)

// talosDisk returns the volumes of a disk with a Talos layout: the boot partition (EFI) and META.
func talosDisk(disk, bootPartitionUUID string) []bootpartition.Volume {
	return []bootpartition.Volume{
		partition(disk, 1, "EFI", bootPartitionUUID),
		partition(disk, 4, "META", "00000000-0000-0000-0000-00000000000"+disk[len(disk)-1:]),
	}
}

func partition(disk string, index int, label, partitionUUID string) bootpartition.Volume {
	devPath := fmt.Sprintf("/dev/%s%d", disk, index)
	if strings.HasPrefix(disk, "md") || strings.HasPrefix(disk, "nvme") {
		devPath = fmt.Sprintf("/dev/%sp%d", disk, index)
	}

	return bootpartition.Volume{
		DevPath:        devPath,
		Parent:         disk,
		ParentDevPath:  "/dev/" + disk,
		PartitionUUID:  partitionUUID,
		PartitionLabel: label,
	}
}

func concat(volumes ...[]bootpartition.Volume) []bootpartition.Volume {
	var result []bootpartition.Volume

	for _, v := range volumes {
		result = append(result, v...)
	}

	return result
}

func TestResolveDisk(t *testing.T) {
	t.Parallel()

	const otherUUID = "11111111-2222-3333-4444-555555555555"

	for _, test := range []struct {
		name string

		partitionUUID string
		volumes       []bootpartition.Volume
		disks         []bootpartition.Disk

		expectedDisk      string
		expectedAmbiguous bool
		expectedTentative bool
	}{
		{
			name:    "boot partition unknown",
			volumes: talosDisk("sda", bootPartitionUUID),
		},
		{
			name:          "unique",
			partitionUUID: bootPartitionUUID,
			volumes:       concat(talosDisk("dm-0", otherUUID), talosDisk("sda", bootPartitionUUID)),
			expectedDisk:  "sda",
		},
		{
			name:          "case-insensitive",
			partitionUUID: strings.ToUpper(bootPartitionUUID),
			volumes:       talosDisk("sda", bootPartitionUUID),
			expectedDisk:  "sda",
		},
		{
			name:          "not discovered",
			partitionUUID: bootPartitionUUID,
			volumes:       talosDisk("sda", otherUUID),
		},
		{
			name:              "same UUID on two Talos disks (disk images)",
			partitionUUID:     bootPartitionUUID,
			volumes:           concat(talosDisk("dm-0", bootPartitionUUID), talosDisk("sda", bootPartitionUUID)),
			expectedAmbiguous: true,
			expectedTentative: true,
		},
		{
			name:          "same UUID on a disk without META",
			partitionUUID: bootPartitionUUID,
			volumes: concat(
				[]bootpartition.Volume{partition("sdb", 1, "EFI", bootPartitionUUID)},
				talosDisk("sda", bootPartitionUUID),
			),
			expectedDisk: "sda",
		},
		{
			name:          "installation media (no META)",
			partitionUUID: bootPartitionUUID,
			volumes: concat(
				[]bootpartition.Volume{partition("sdb", 2, "", bootPartitionUUID)},
				talosDisk("sda", otherUUID),
			),
			expectedTentative: true,
		},
		{
			name:          "boot disk discovered partially (META is not published yet)",
			partitionUUID: bootPartitionUUID,
			volumes: concat(
				talosDisk("dm-0", otherUUID),
				[]bootpartition.Volume{partition("sda", 1, "EFI", bootPartitionUUID)},
			),
			expectedTentative: true,
		},
		{
			name:          "MD array members, array layout is not published yet",
			partitionUUID: bootPartitionUUID,
			volumes:       concat(talosDisk("sda", bootPartitionUUID), talosDisk("sdb", bootPartitionUUID), talosDisk("md127", bootPartitionUUID)),
			disks: []bootpartition.Disk{
				{ID: "sda"},
				{ID: "sdb"},
			},
			expectedAmbiguous: true,
			expectedTentative: true,
		},
		{
			name:          "CD-ROM (no device)",
			partitionUUID: bootPartitionUUID,
			volumes: concat(
				[]bootpartition.Volume{{Parent: "sr0", ParentDevPath: "/dev/sr0", PartitionUUID: bootPartitionUUID}},
				talosDisk("sda", otherUUID),
			),
		},
		{
			name:          "MD array members",
			partitionUUID: bootPartitionUUID,
			volumes:       concat(talosDisk("sda", bootPartitionUUID), talosDisk("sdb", bootPartitionUUID), talosDisk("md127", bootPartitionUUID)),
			disks: []bootpartition.Disk{
				{ID: "sda"},
				{ID: "sdb"},
				{ID: "md127", SecondaryDisks: []string{"sda", "sdb"}},
			},
			expectedDisk: "md127",
		},
		{
			name:          "multipath",
			partitionUUID: bootPartitionUUID,
			volumes:       concat(talosDisk("dm-0", bootPartitionUUID), talosDisk("sda", bootPartitionUUID), talosDisk("sdb", bootPartitionUUID)),
			disks: []bootpartition.Disk{
				{ID: "dm-0", SecondaryDisks: []string{"sda", "sdb"}},
				{ID: "sda"},
				{ID: "sdb"},
			},
			expectedDisk: "dm-0",
		},
		{
			name:          "secondary disk of a disk which doesn't hold the boot partition",
			partitionUUID: bootPartitionUUID,
			volumes:       concat(talosDisk("sda", bootPartitionUUID), talosDisk("dm-1", otherUUID)),
			disks: []bootpartition.Disk{
				{ID: "sda"},
				{ID: "dm-1", SecondaryDisks: []string{"sda"}},
			},
			expectedDisk: "sda",
		},
		{
			name:          "loop device",
			partitionUUID: bootPartitionUUID,
			volumes:       concat(talosDisk("loop0", bootPartitionUUID), talosDisk("sda", bootPartitionUUID)),
			expectedDisk:  "sda",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			resolution := bootpartition.ResolveDisk(test.partitionUUID, test.volumes, test.disks)

			assert.Equal(t, test.expectedDisk, resolution.DiskID)
			assert.Equal(t, test.expectedAmbiguous, resolution.Ambiguous)
			assert.Equal(t, test.expectedTentative, resolution.Tentative)

			if test.expectedDisk != "" {
				assert.Equal(t, "/dev/"+test.expectedDisk, resolution.DevPath)
				assert.Empty(t, resolution.Reason)
			} else {
				assert.NotEmpty(t, resolution.Reason)
			}
		})
	}
}
