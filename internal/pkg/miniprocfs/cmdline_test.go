// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build linux

package miniprocfs_test

import (
	"bufio"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/miniprocfs"
)

func TestReadCmdline(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 1024)

	cmd := exec.CommandContext(t.Context(), "sh", "-c", "echo; read -r _", "sh", long)

	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)

	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)

	require.NoError(t, cmd.Start())

	t.Cleanup(func() {
		stdin.Close() //nolint:errcheck
		cmd.Wait()    //nolint:errcheck
	})

	// Start can return before the kernel has set up the new command line, so wait for the shell to run
	_, err = bufio.NewReader(stdout).ReadString('\n')
	require.NoError(t, err)

	pid := int32(cmd.Process.Pid)
	full := "sh -c echo; read -r _ sh " + long

	t.Run("full", func(t *testing.T) {
		t.Parallel()

		cmdline, err := miniprocfs.ReadCmdline(pid, 1<<20)
		require.NoError(t, err)
		assert.Equal(t, full, cmdline)
	})

	t.Run("truncated", func(t *testing.T) {
		t.Parallel()

		cmdline, err := miniprocfs.ReadCmdline(pid, 512)
		require.NoError(t, err)
		assert.Equal(t, full[:512], cmdline)
	})

	t.Run("truncated at separator", func(t *testing.T) {
		t.Parallel()

		// the trailing NUL separator is trimmed, not turned into a space
		cmdline, err := miniprocfs.ReadCmdline(pid, len("sh\x00-c\x00"))
		require.NoError(t, err)
		assert.Equal(t, "sh -c", cmdline)
	})

	t.Run("missing", func(t *testing.T) {
		t.Parallel()

		_, err := miniprocfs.ReadCmdline(-1, 512)
		require.ErrorIs(t, err, os.ErrNotExist)
	})
}
