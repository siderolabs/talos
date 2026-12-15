// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package makefs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/makefs"
)

func TestPartitionGUIDFromLabel(t *testing.T) {
	tests := []struct {
		label    string
		expected string
	}{
		{
			label:    constants.EFIPartitionLabel,
			expected: "bca5174b-0118-8a6a-af0b-2c6e1585acae",
		},
		{
			label:    constants.BootPartitionLabel,
			expected: "24c73076-4092-85dd-9d98-686a2dbf6d81",
		},
		{
			label:    constants.MetaPartitionLabel,
			expected: "cf04f137-101e-8ec6-9627-fa3f51cdabb8",
		},
		{
			label:    constants.ImageCachePartitionLabel,
			expected: "3b5449bc-c21f-8009-8b51-18945967f8df",
		},
	}

	for _, tt := range tests {
		t.Run(tt.label, func(t *testing.T) {
			require.Equal(t, tt.expected, makefs.GUIDFromLabel(uuid.Nil, tt.label).String())
		})
	}
}

func TestGUIDFromLabelNamespace(t *testing.T) {
	namespace := uuid.MustParse("6f5a6e8a-9c79-4c0f-8f35-0c2a1f1a0001")

	guid := makefs.GUIDFromLabel(namespace, constants.EFIPartitionLabel)

	// deterministic
	require.Equal(t, guid, makefs.GUIDFromLabel(namespace, constants.EFIPartitionLabel))
	require.EqualValues(t, 8, guid.Version())

	// the namespace and the label both matter
	require.NotEqual(t, makefs.GUIDFromLabel(uuid.Nil, constants.EFIPartitionLabel), guid)
	require.NotEqual(t, makefs.GUIDFromLabel(namespace, constants.BootPartitionLabel), guid)
}

// populateTestDir is a helper function to populate a test directory with files,
// it can handle nested files and directories, file content is populated with the name of the file.
// All files are created relative to the provided dir.
func populateTestDir(t *testing.T, dir string, files []string) {
	t.Helper()

	for _, file := range files {
		fullPath := filepath.Join(dir, file)

		if strings.HasSuffix(file, "/") {
			require.NoError(t, os.MkdirAll(fullPath, 0o755))
		} else {
			require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
			require.NoError(t, os.WriteFile(fullPath, []byte(file), 0o644))
		}
	}
}
