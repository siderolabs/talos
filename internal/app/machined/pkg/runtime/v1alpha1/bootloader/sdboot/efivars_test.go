// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package sdboot_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/siderolabs/go-blockdevice/v2/blkid"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime/v1alpha1/bootloader/sdboot"
	"github.com/siderolabs/talos/internal/pkg/efivarfs"
	"github.com/siderolabs/talos/pkg/machinery/constants"
)

type mockLogger struct {
	strings.Builder
}

func (m *mockLogger) Printf(format string, v ...any) {
	m.WriteString(fmt.Sprintf(format, v...) + "\n")
}

func TestSetBootEntry(t *testing.T) {
	t.Parallel()

	loadOption := &efivarfs.LoadOption{
		Description: "Default Boot Entry",
		FilePath: efivarfs.DevicePath{
			efivarfs.FilePath("/default.efi"),
		},
	}

	defaultBootEntry, err := loadOption.Marshal()
	require.NoError(t, err)

	talosLoadOption := &efivarfs.LoadOption{
		Description: sdboot.TalosBootEntryDescription,
		FilePath: efivarfs.DevicePath{
			efivarfs.FilePath("/EFI/TALOS/UKI.efi"),
		},
	}

	talosBootEntry, err := talosLoadOption.Marshal()
	require.NoError(t, err)

	// Firmware is known to write load options which can't be decoded.
	undecodableBootEntry := defaultBootEntry[:len(defaultBootEntry)-2]

	blkidInfo := &blkid.Info{
		Name:       "loop0",
		SectorSize: 512,
		Parts: []blkid.NestedProbeResult{
			{
				PartitionUUID:   new(uuid.MustParse("3c8f4e2e-1dd2-4a5b-9f6d-8f3c9e6d7c3b")),
				PartitionLabel:  new(constants.EFIPartitionLabel),
				PartitionOffset: 2048,
				PartitionSize:   409600,
				PartitionIndex:  1,
				PartitionType:   new(uuid.MustParse("c12a7328-f81f-11d2-ba4b-00a0c93ec93b")),
			},
		},
	}

	for _, testData := range []struct {
		name         string
		efivarfsMock *efivarfs.Mock

		expectedEntries map[int]string
		expectedBroken  []int
	}{
		{
			name:         "empty efivarfs", // both BootOrder and BootEntries are initially empty
			efivarfsMock: &efivarfs.Mock{},

			expectedEntries: map[int]string{
				0: sdboot.TalosBootEntryDescription,
			},
		},
		{
			name: "existing BootEntry but empty BootOrder", // BootOrder is empty but there is already a BootEntry
			efivarfsMock: &efivarfs.Mock{
				Variables: map[uuid.UUID]map[string]efivarfs.MockVariable{
					efivarfs.ScopeGlobal: {
						"Boot0000": {
							Attrs: 0,
							Data:  defaultBootEntry,
						},
					},
				},
			},

			expectedEntries: map[int]string{
				0: "Default Boot Entry",
				1: sdboot.TalosBootEntryDescription,
			},
		},
		{
			name: "existing BootOrder but empty BootEntries", // BootOrder has an entry but there are no BootEntries
			efivarfsMock: &efivarfs.Mock{
				Variables: map[uuid.UUID]map[string]efivarfs.MockVariable{
					efivarfs.ScopeGlobal: {
						"BootOrder": {
							Attrs: 0,
							Data:  []byte{0x00, 0x00},
						},
					},
				},
			},

			expectedEntries: map[int]string{
				0: sdboot.TalosBootEntryDescription,
			},
		},
		{
			name: "existing BootOrder and BootEntries matching", // both BootOrder and BootEntries have an entry and they match
			efivarfsMock: &efivarfs.Mock{
				Variables: map[uuid.UUID]map[string]efivarfs.MockVariable{
					efivarfs.ScopeGlobal: {
						"BootOrder": {
							Attrs: 0,
							Data:  []byte{0x00, 0x00}, // BootOrder: [0]
						},
						"Boot0000": {
							Attrs: 0,
							Data:  defaultBootEntry,
						},
					},
				},
			},

			expectedEntries: map[int]string{
				0: "Default Boot Entry",
				1: sdboot.TalosBootEntryDescription,
			},
		},
		{
			name: "existing BootOrder and BootEntries not matching", // both BootOrder and BootEntries have an entry but they don't match
			efivarfsMock: &efivarfs.Mock{
				Variables: map[uuid.UUID]map[string]efivarfs.MockVariable{
					efivarfs.ScopeGlobal: {
						"BootOrder": {
							Attrs: 0,
							Data:  []byte{0x01, 0x00}, // BootOrder: [1]
						},
						"Boot0000": {
							Attrs: 0,
							Data:  defaultBootEntry,
						},
					},
				},
			},

			expectedEntries: map[int]string{
				0: "Default Boot Entry",
				1: sdboot.TalosBootEntryDescription,
			},
		},
		{
			name: "existing BootOrder and BootEntries not matching multiple", // both BootOrder and BootEntries have an entry but they don't match
			efivarfsMock: &efivarfs.Mock{
				Variables: map[uuid.UUID]map[string]efivarfs.MockVariable{
					efivarfs.ScopeGlobal: {
						"BootOrder": {
							Attrs: 0,
							Data:  []byte{0x01, 0x00, 0x00, 0x00, 0x03, 0x00, 0x02, 0x00}, // BootOrder: [1, 0, 3, 2]
						},
						"Boot0000": {
							Attrs: 0,
							Data:  defaultBootEntry,
						},
						"Boot0002": {
							Attrs: 0,
							Data:  defaultBootEntry,
						},
					},
				},
			},

			expectedEntries: map[int]string{
				0: "Default Boot Entry",
				1: sdboot.TalosBootEntryDescription,
				2: "Default Boot Entry",
			},
		},
		{
			name: "existing BootOrder and BootEntries not matching multiple-1", // both BootOrder and BootEntries have an entry but they don't match
			efivarfsMock: &efivarfs.Mock{
				Variables: map[uuid.UUID]map[string]efivarfs.MockVariable{
					efivarfs.ScopeGlobal: {
						"BootOrder": {
							Attrs: 0,
							Data:  []byte{0x05, 0x00, 0x00, 0x00, 0x03, 0x00, 0x02, 0x00}, // BootOrder: [5, 0, 3, 2]
						},
						"Boot0000": {
							Attrs: 0,
							Data:  defaultBootEntry,
						},
						"Boot0003": {
							Attrs: 0,
							Data:  defaultBootEntry,
						},
					},
				},
			},

			expectedEntries: map[int]string{
				0: "Default Boot Entry",
				1: sdboot.TalosBootEntryDescription,
				3: "Default Boot Entry",
			},
		},
		{
			name: "duplicate entries in BootOrder but not BootEntries", // BootOrder has duplicate entries and no matching BootEntries
			efivarfsMock: &efivarfs.Mock{
				Variables: map[uuid.UUID]map[string]efivarfs.MockVariable{
					efivarfs.ScopeGlobal: {
						"BootOrder": {
							Attrs: 0,
							Data:  []byte{0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x03, 0x00, 0x02, 0x00, 0x03, 0x00}, // BootOrder: [1, 0, 0, 3, 2, 3]
						},
					},
				},
			},

			expectedEntries: map[int]string{
				0: sdboot.TalosBootEntryDescription,
			},
		},
		{
			name: "duplicate Talos entries in BootEntries", // BootOrder has unique entries but there are multiple Talos BootEntries
			efivarfsMock: &efivarfs.Mock{
				Variables: map[uuid.UUID]map[string]efivarfs.MockVariable{
					efivarfs.ScopeGlobal: {
						"BootOrder": {
							Attrs: 0,
							Data:  []byte{0x01, 0x00, 0x02, 0x00}, // BootOrder: [1, 2]
						},
						"Boot0000": {
							Attrs: 0,
							Data:  defaultBootEntry,
						},
						"Boot0001": {
							Attrs: 0,
							Data:  talosBootEntry,
						},
						"Boot0002": {
							Attrs: 0,
							Data:  talosBootEntry,
						},
					},
				},
			},

			expectedEntries: map[int]string{
				0: "Default Boot Entry",
				1: sdboot.TalosBootEntryDescription,
			},
		},
		{
			name: "duplicate Talos entries in BootEntries and duplicate BootOrder", // BootOrder has duplicate entries and there are multiple Talos BootEntries
			efivarfsMock: &efivarfs.Mock{
				Variables: map[uuid.UUID]map[string]efivarfs.MockVariable{
					efivarfs.ScopeGlobal: {
						"BootOrder": {
							Attrs: 0,
							Data:  []byte{0x01, 0x00, 0x02, 0x00, 0x02, 0x00, 0x00, 0x00}, // BootOrder: [1, 2, 2, 0]
						},
						"Boot0000": {
							Attrs: 0,
							Data:  defaultBootEntry,
						},
						"Boot0001": {
							Attrs: 0,
							Data:  talosBootEntry,
						},
						"Boot0002": {
							Attrs: 0,
							Data:  talosBootEntry,
						},
					},
				},
			},

			expectedEntries: map[int]string{
				0: "Default Boot Entry",
				1: sdboot.TalosBootEntryDescription,
			},
		},
		{
			name: "duplicate entries in BootOrder and BootEntries", // BootOrder has duplicate entries and has multiple BootEntries
			efivarfsMock: &efivarfs.Mock{
				Variables: map[uuid.UUID]map[string]efivarfs.MockVariable{
					efivarfs.ScopeGlobal: {
						"BootOrder": {
							Attrs: 0,
							Data:  []byte{0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x03, 0x00, 0x02, 0x00, 0x03, 0x00}, // BootOrder: [1, 0, 0, 3, 2, 3]
						},
						"Boot0000": {
							Attrs: 0,
							Data:  defaultBootEntry,
						},
						"Boot0001": {
							Attrs: 0,
							Data:  defaultBootEntry,
						},
						"Boot0003": {
							Attrs: 0,
							Data:  defaultBootEntry,
						},
						"Boot002a": {
							Attrs: 0,
							Data:  defaultBootEntry,
						},
					},
				},
			},

			expectedEntries: map[int]string{
				0:  "Default Boot Entry",
				1:  "Default Boot Entry",
				2:  sdboot.TalosBootEntryDescription,
				3:  "Default Boot Entry",
				42: "Default Boot Entry",
			},
		},
		{
			name: "undecodable entry", // the broken entry is skipped, but keeps its index
			efivarfsMock: &efivarfs.Mock{
				Variables: map[uuid.UUID]map[string]efivarfs.MockVariable{
					efivarfs.ScopeGlobal: {
						"BootOrder": {
							Attrs: 0,
							Data:  []byte{0x00, 0x00}, // BootOrder: [0]
						},
						"Boot0000": {
							Attrs: 0,
							Data:  undecodableBootEntry,
						},
					},
				},
			},

			expectedEntries: map[int]string{
				1: sdboot.TalosBootEntryDescription,
			},
			expectedBroken: []int{0},
		},
		{
			name: "undecodable entry with existing Talos entry",
			efivarfsMock: &efivarfs.Mock{
				Variables: map[uuid.UUID]map[string]efivarfs.MockVariable{
					efivarfs.ScopeGlobal: {
						"BootOrder": {
							Attrs: 0,
							Data:  []byte{0x02, 0x00, 0x00, 0x00}, // BootOrder: [2, 0]
						},
						"Boot0000": {
							Attrs: 0,
							Data:  undecodableBootEntry,
						},
						"Boot0002": {
							Attrs: 0,
							Data:  talosBootEntry,
						},
					},
				},
			},

			expectedEntries: map[int]string{
				2: sdboot.TalosBootEntryDescription,
			},
			expectedBroken: []int{0},
		},
	} {
		t.Run(testData.name, func(t *testing.T) {
			t.Parallel()

			if testData.efivarfsMock == nil {
				t.Fatal("efivarfsMock must be set")
			}

			logger := &mockLogger{}

			require.NoError(t, sdboot.CreateBootEntry(testData.efivarfsMock, blkidInfo, logger.Printf, "test-entry"))

			bootEntries, err := efivarfs.ListBootEntries(testData.efivarfsMock)
			require.NoError(t, err)

			require.Len(t, bootEntries, len(testData.expectedEntries)+len(testData.expectedBroken), "number of boot entries does not match expected value")

			for idx, desc := range testData.expectedEntries {
				require.NoError(t, bootEntries[idx].Err)
				require.Equal(t, desc, bootEntries[idx].Option.Description, "boot entry description does not match expected value")
			}

			for _, idx := range testData.expectedBroken {
				require.Error(t, bootEntries[idx].Err)
				require.Contains(t, logger.String(), fmt.Sprintf("Skipping boot entry at index %d: ", idx))
			}
		})
	}
}

func TestIsMeasuredUKI(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name           string
		pcrBanks       string
		pcrKernelImage string
		expected       bool
		wantErr        bool
	}{
		{
			name: "no variables",
		},
		{
			name:           "measured into PCR 11",
			pcrBanks:       "0x00000002",
			pcrKernelImage: "11",
			expected:       true,
		},
		{
			name:           "firmware does not report PCR banks",
			pcrBanks:       "0xffffffff",
			pcrKernelImage: "11",
			expected:       true,
		},
		{
			name:           "no TPM in firmware",
			pcrBanks:       "0x00000000",
			pcrKernelImage: "11",
		},
		{
			name:     "booted without sd-stub measurement",
			pcrBanks: "0x00000002",
		},
		{
			name:           "measured into another PCR",
			pcrBanks:       "0x00000002",
			pcrKernelImage: "12",
		},
		{
			name:           "malformed PCR banks",
			pcrBanks:       "garbage",
			pcrKernelImage: "11",
			wantErr:        true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			measured, err := sdboot.IsMeasuredUKI(tt.pcrBanks, tt.pcrKernelImage)
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			require.Equal(t, tt.expected, measured)
		})
	}
}
