// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos //nolint:testpackage // to test unexported function

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"
)

func TestWriteScreenshot(t *testing.T) {
	t.Parallel()

	t.Run("new file", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "vm.png")

		size, err := writeScreenshot(path, strings.NewReader("image"), false)
		require.NoError(t, err)
		require.EqualValues(t, 5, size)
		requireFile(t, path, "image")
		requireOnlyFile(t, path)
	})

	t.Run("existing file is kept", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "vm.png")
		require.NoError(t, os.WriteFile(path, []byte("unrelated"), 0o600))

		_, err := writeScreenshot(path, strings.NewReader("image"), false)
		require.EqualError(t, err, `file "`+path+`" already exists, use --force to overwrite`)
		requireFile(t, path, "unrelated")
		requireOnlyFile(t, path)
	})

	t.Run("force overwrites", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "vm.png")
		require.NoError(t, os.WriteFile(path, []byte("a longer unrelated file"), 0o600))

		_, err := writeScreenshot(path, strings.NewReader("image"), true)
		require.NoError(t, err)
		requireFile(t, path, "image")
		requireOnlyFile(t, path)
	})

	t.Run("failed stream leaves no file", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "vm.png")
		streamErr := errors.New("stream aborted")

		_, err := writeScreenshot(path, io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(streamErr)), false)
		require.ErrorIs(t, err, streamErr)

		entries, err := os.ReadDir(filepath.Dir(path))
		require.NoError(t, err)
		require.Empty(t, entries)
	})

	t.Run("failed stream keeps the forced file", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "vm.png")
		require.NoError(t, os.WriteFile(path, []byte("unrelated"), 0o600))

		streamErr := errors.New("stream aborted")

		_, err := writeScreenshot(path, io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(streamErr)), true)
		require.ErrorIs(t, err, streamErr)
		requireFile(t, path, "unrelated")
		requireOnlyFile(t, path)
	})
}

// requireOnlyFile checks no temporary file is left next to path.
func requireOnlyFile(t *testing.T, path string) {
	t.Helper()

	entries, err := os.ReadDir(filepath.Dir(path))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, filepath.Base(path), entries[0].Name())
}

func requireFile(t *testing.T, path, want string) {
	t.Helper()

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, want, string(got))
}
