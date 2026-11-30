// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package logfile_test

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/internal/pkg/containers/logfile"
)

// setup creates a pod log directory with one container log and a secret file outside of it.
func setup(t *testing.T) (root, logDir, secret string) {
	t.Helper()

	base := t.TempDir()

	root = filepath.Join(base, "pods")
	logDir = filepath.Join(root, "ns_pod_uid", "ctr")

	require.NoError(t, os.MkdirAll(logDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(logDir, "0.log"), []byte("log line\n"), 0o644))

	secret = filepath.Join(base, "secret.key")

	require.NoError(t, os.WriteFile(secret, []byte("secret\n"), 0o600))

	return root, logDir, secret
}

func TestOpen(t *testing.T) {
	t.Parallel()

	root, logDir, _ := setup(t)

	f, err := logfile.Open(root, filepath.Join(logDir, "0.log"))
	require.NoError(t, err)

	t.Cleanup(func() { f.Close() }) //nolint:errcheck

	contents, err := io.ReadAll(f)
	require.NoError(t, err)

	assert.Equal(t, "log line\n", string(contents))
}

func TestOpenRejected(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name    string
		prepare func(t *testing.T, root, logDir, secret string) string
		errIs   error
	}{
		{
			name: "path outside of root",
			prepare: func(_ *testing.T, _, _, secret string) string {
				return secret
			},
		},
		{
			name: "path escaping root with dot-dot",
			prepare: func(_ *testing.T, root, _, _ string) string {
				return root + "/../secret.key"
			},
		},
		{
			name: "relative path",
			prepare: func(_ *testing.T, _, _, _ string) string {
				return "ns_pod_uid/ctr/0.log"
			},
		},
		{
			name: "root itself",
			prepare: func(_ *testing.T, root, _, _ string) string {
				return root
			},
		},
		{
			name: "log file is an absolute symlink",
			prepare: func(t *testing.T, _, logDir, secret string) string {
				path := filepath.Join(logDir, "1.log")

				require.NoError(t, os.Symlink(secret, path))

				return path
			},
			errIs: unix.ELOOP,
		},
		{
			name: "log file is a symlink within root",
			prepare: func(t *testing.T, _, logDir, _ string) string {
				path := filepath.Join(logDir, "1.log")

				require.NoError(t, os.Symlink("0.log", path))

				return path
			},
			errIs: unix.ELOOP,
		},
		{
			name: "container directory is a symlink out of root",
			prepare: func(t *testing.T, root, _, secret string) string {
				require.NoError(t, os.Symlink(filepath.Dir(secret), filepath.Join(root, "ns_pod_uid", "evil")))

				return filepath.Join(root, "ns_pod_uid", "evil", "secret.key")
			},
			errIs: unix.EXDEV,
		},
		{
			name: "container directory is a relative symlink out of root",
			prepare: func(t *testing.T, root, _, _ string) string {
				require.NoError(t, os.Symlink("../..", filepath.Join(root, "ns_pod_uid", "evil")))

				return filepath.Join(root, "ns_pod_uid", "evil", "secret.key")
			},
			errIs: unix.EXDEV,
		},
		{
			name: "log file is a FIFO",
			prepare: func(t *testing.T, _, logDir, _ string) string {
				path := filepath.Join(logDir, "1.log")

				require.NoError(t, unix.Mkfifo(path, 0o644))

				return path
			},
		},
		{
			name: "log file is a directory",
			prepare: func(t *testing.T, _, logDir, _ string) string {
				path := filepath.Join(logDir, "1.log")

				require.NoError(t, os.Mkdir(path, 0o755))

				return path
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			root, logDir, secret := setup(t)

			f, err := logfile.Open(root, test.prepare(t, root, logDir, secret))
			if f != nil {
				f.Close() //nolint:errcheck
			}

			require.Error(t, err)
			assert.Nil(t, f)

			if test.errIs != nil {
				assert.ErrorIs(t, err, test.errIs)
			}
		})
	}
}
