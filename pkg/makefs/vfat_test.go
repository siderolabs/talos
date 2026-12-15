// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//nolint:dupl
package makefs_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/siderolabs/go-cmd/pkg/cmd"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/makefs"
)

func TestVFATCustomSectorSize(t *testing.T) {
	if _, err := exec.LookPath("minfo"); err != nil {
		t.Skip("minfo not found in PATH, skipping test")
	}

	tempDir := t.TempDir()
	vfatImg := filepath.Join(tempDir, "test.img")

	f, err := os.Create(vfatImg)
	require.NoError(t, err)
	require.NoError(t, f.Truncate(32*1024*1024))
	require.NoError(t, f.Close())

	require.NoError(t, makefs.VFAT(t.Context(), vfatImg, makefs.WithLabel("TEST"), makefs.WithSectorSize(4096)))

	var stdout bytes.Buffer

	c := exec.CommandContext(t.Context(), "minfo", "-i", vfatImg)
	c.Stdout = &stdout
	require.NoError(t, c.Run())

	assert.Contains(t, stdout.String(), "sector size: 4096 bytes")
}

func TestVFATCustomClusterSize(t *testing.T) {
	if _, err := exec.LookPath("minfo"); err != nil {
		t.Skip("minfo not found in PATH, skipping test")
	}

	tempDir := t.TempDir()
	vfatImg := filepath.Join(tempDir, "test.img")

	f, err := os.Create(vfatImg)
	require.NoError(t, err)
	require.NoError(t, f.Truncate(100*1024*1024))
	require.NoError(t, f.Close())

	require.NoError(t, makefs.VFAT(t.Context(), vfatImg, makefs.WithLabel("TEST"), makefs.WithSectorsPerCluster(4)))

	var stdout bytes.Buffer

	c := exec.CommandContext(t.Context(), "minfo", "-i", vfatImg)
	c.Stdout = &stdout
	require.NoError(t, c.Run())

	assert.Contains(t, stdout.String(), "cluster size: 4 sectors")
}

func TestVFATWithSourceDirectory(t *testing.T) {
	_, err := exec.LookPath("mcopy")
	if err != nil {
		t.Skip("mcopy not found in PATH, skipping test")
	}

	tempDir := t.TempDir()

	// Create source directory structure
	sourceDir := filepath.Join(tempDir, "source")
	require.NoError(t, os.MkdirAll(filepath.Join(sourceDir, "subdir"), 0o755))

	// Create test files
	require.NoError(t, os.WriteFile(filepath.Join(sourceDir, "file1.txt"), []byte("content1"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(sourceDir, "file2.txt"), []byte("content2"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(sourceDir, "subdir", "file3.txt"), []byte("content3"), 0o644))

	// Create VFAT image
	vfatImg := filepath.Join(tempDir, "test.img")

	// Create a 10MB image file
	f, err := os.Create(vfatImg)
	require.NoError(t, err)
	require.NoError(t, f.Truncate(10*1024*1024))
	require.NoError(t, f.Close())

	// Format and populate VFAT
	err = makefs.VFAT(t.Context(), vfatImg, makefs.WithLabel("TEST"), makefs.WithSourceDirectory(sourceDir))
	require.NoError(t, err)

	// Verify file contents using mcopy
	extractDir := filepath.Join(tempDir, "extract")
	require.NoError(t, os.MkdirAll(extractDir, 0o755))

	// Extract all files
	_, err = cmd.RunWithOptions(t.Context(), "mcopy", []string{"-s", "-i", vfatImg, "::/", extractDir})
	require.NoError(t, err)

	// Verify extracted files with full filenames
	content, err := os.ReadFile(filepath.Join(extractDir, "file1.txt"))
	require.NoError(t, err)
	require.Equal(t, "content1", string(content))

	content, err = os.ReadFile(filepath.Join(extractDir, "file2.txt"))
	require.NoError(t, err)
	require.Equal(t, "content2", string(content))

	content, err = os.ReadFile(filepath.Join(extractDir, "subdir", "file3.txt"))
	require.NoError(t, err)
	require.Equal(t, "content3", string(content))
}

var blkidUUIDRe = regexp.MustCompile(`\bUUID="([^"]+)"`)

func TestVFATReproducibleVolumeID(t *testing.T) {
	if _, err := exec.LookPath("blkid"); err != nil {
		t.Skip("blkid not found in PATH, skipping test")
	}

	volumeID := func(opts ...makefs.Option) string {
		vfatImg := filepath.Join(t.TempDir(), "test.img")

		f, err := os.Create(vfatImg)
		require.NoError(t, err)
		require.NoError(t, f.Truncate(64*1024*1024))
		require.NoError(t, f.Close())

		require.NoError(t, makefs.VFAT(t.Context(), vfatImg, append([]makefs.Option{makefs.WithLabel("EFI"), makefs.WithReproducible(true)}, opts...)...))

		// busybox blkid (used in CI) ignores -o/-s flags, so parse the default output format,
		// which is the same for util-linux and busybox: `<path>: LABEL="..." UUID="..." TYPE="..."`
		out, err := exec.CommandContext(t.Context(), "blkid", vfatImg).Output()
		require.NoError(t, err)

		matches := blkidUUIDRe.FindStringSubmatch(string(out))
		require.Len(t, matches, 2, "no UUID in blkid output: %q", string(out))

		return matches[1]
	}

	// the fixed volume ID of --invariant
	assert.Equal(t, "1234-ABCD", volumeID())

	namespace := uuid.MustParse("6f5a6e8a-9c79-4c0f-8f35-0c2a1f1a0001")
	guid := makefs.GUIDFromLabel(namespace, "EFI")

	assert.Equal(t, strings.ToUpper(fmt.Sprintf("%x-%x", guid[0:2], guid[2:4])), volumeID(makefs.WithGUIDNamespace(namespace)))
}
