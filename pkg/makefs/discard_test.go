// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package makefs_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/pkg/makefs"
)

// TestNoDiscard verifies that the filesystems are created without discarding the device contents.
//
// The mkfs tools discard only block devices, except for mkfs.ext4 (see TestExt4NoDiscardPunchHoles),
// so the discard is verified by the arguments the mkfs tools are invoked with.
func TestNoDiscard(t *testing.T) { //nolint:tparallel
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")

	for _, test := range []struct {
		name     string
		makefs   func(context.Context, string, ...makefs.Option) error
		opts     []makefs.Option
		expected []string
	}{
		{
			name:     "xfs",
			makefs:   makefs.XFS,
			expected: []string{"-K"},
		},
		{
			name:     "btrfs",
			makefs:   makefs.BTRFS,
			expected: []string{"--nodiscard"},
		},
		{
			name:     "ext4",
			makefs:   makefs.Ext4,
			expected: []string{"-E", "nodiscard"},
		},
		{
			name:   "ext4 reproducible",
			makefs: makefs.Ext4,
			opts:   []makefs.Option{makefs.WithReproducible(true), makefs.WithLabel("TESTLABEL")},
			// mke2fs uses only the last -E flag, so both extended options must be in the same one
			expected: []string{"-E", "nodiscard,hash_seed=" + makefs.GUIDFromLabel(uuid.Nil, "TESTLABEL").String()},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			image := filepath.Join(t.TempDir(), "image.raw")

			f, err := os.Create(image)
			require.NoError(t, err)
			require.NoError(t, f.Truncate(512*1024*1024))
			require.NoError(t, f.Close())

			var args []string

			printf := func(format string, a ...any) {
				// "creating <fs> filesystem on <path> with args: [<args>]"
				if _, logged, found := strings.Cut(fmt.Sprintf(format, a...), " with args: "); found {
					args = strings.Fields(strings.Trim(logged, "[]"))
				}
			}

			require.NoError(t, test.makefs(t.Context(), image, append(test.opts, makefs.WithPrintf(printf))...))

			require.NotEmpty(t, args, "mkfs arguments were not logged")
			assert.True(t, containsSequence(args, test.expected), "expected %v in args %v", test.expected, args)
		})
	}
}

// TestExt4NoDiscardPunchHoles verifies that mkfs.ext4 doesn't discard the device contents.
//
// On a regular file, mkfs.ext4 discards by punching holes, so the discard deallocates the file contents.
func TestExt4NoDiscardPunchHoles(t *testing.T) {
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")

	const size = 64 * 1024 * 1024

	image := filepath.Join(t.TempDir(), "image.raw")

	f, err := os.Create(image)
	require.NoError(t, err)

	_, err = io.CopyN(f, rand.Reader, size)
	require.NoError(t, err)
	require.NoError(t, f.Close())

	require.NoError(t, makefs.Ext4(t.Context(), image, makefs.WithPrintf(t.Logf)))

	var st unix.Stat_t

	require.NoError(t, unix.Stat(image, &st))

	// st.Blocks is in 512-byte units: with the discard, almost nothing would remain allocated
	assert.Greater(t, st.Blocks*512, int64(size/2), "the file contents were discarded")
}

// containsSequence reports whether args contains expected as a contiguous sequence (e.g. a flag with its value).
func containsSequence(args, expected []string) bool {
	for i := range args {
		if slices.Equal(args[i:min(i+len(expected), len(args))], expected) {
			return true
		}
	}

	return false
}
