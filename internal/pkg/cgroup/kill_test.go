// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cgroup_test

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/cgroup"
	"github.com/siderolabs/talos/pkg/machinery/constants"
)

// writeFakeCgroup creates a fake cgroup directory with the given cgroup.procs and cgroup.events contents.
func writeFakeCgroup(t *testing.T, dir, procs, events string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "cgroup.procs"), []byte(procs), 0o644))

	if events != "" {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "cgroup.events"), []byte(events), 0o644))
	}
}

func TestListProcesses(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	child := filepath.Join(root, "besteffort", "pod1")

	self := os.Getpid()

	writeFakeCgroup(t, root, "", "")
	writeFakeCgroup(t, filepath.Join(root, "besteffort"), "", "")
	writeFakeCgroup(t, child, strconv.Itoa(self)+"\n", "")

	processes, err := cgroup.ListProcesses(root)
	require.NoError(t, err)
	require.Len(t, processes, 1)

	assert.Equal(t, self, processes[0].PID)
	assert.Equal(t, child, processes[0].Cgroup)
	assert.NotEqual(t, "<unknown>", processes[0].Comm)
	assert.NotEmpty(t, processes[0].Cmdline)

	_, err = cgroup.ListProcesses(filepath.Join(root, "missing"))
	require.ErrorIs(t, err, os.ErrNotExist)

	writeFakeCgroup(t, filepath.Join(root, "broken"), "not-a-pid\n", "")

	_, err = cgroup.ListProcesses(root)
	require.ErrorContains(t, err, "error parsing")
}

// startWithArg starts a shell blocked on stdin with arg in its command line, waits for it to run,
// and returns its PID. The process is stopped on cleanup.
func startWithArg(t *testing.T, arg string) int {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "sh", "-c", "echo; read -r _", "sh", arg)

	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)

	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)

	require.NoError(t, cmd.Start())

	t.Cleanup(func() {
		stdin.Close() //nolint:errcheck
		cmd.Wait()    //nolint:errcheck
	})

	// Start can return before the kernel has set up the new comm and command line
	_, err = bufio.NewReader(stdout).ReadString('\n')
	require.NoError(t, err)

	return cmd.Process.Pid
}

func TestListProcessesCmdlineTruncated(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 2*constants.ProcessCmdlineMaxBytes)
	pid := startWithArg(t, long)

	dir := t.TempDir()
	writeFakeCgroup(t, dir, strconv.Itoa(pid)+"\n", "")

	processes, err := cgroup.ListProcesses(dir)
	require.NoError(t, err)
	require.Len(t, processes, 1)

	assert.Equal(t, pid, processes[0].PID)
	assert.Equal(t, "sh", processes[0].Comm)
	assert.Equal(t, ("sh -c echo; read -r _ sh " + long)[:constants.ProcessCmdlineMaxBytes], processes[0].Cmdline)
}

func TestKillProcessesFake(t *testing.T) {
	t.Parallel()

	t.Run("missing", func(t *testing.T) {
		t.Parallel()

		killed, err := cgroup.KillProcesses(t.Context(), filepath.Join(t.TempDir(), "missing"))
		require.NoError(t, err)
		assert.Empty(t, killed)
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeFakeCgroup(t, dir, "", "populated 0\nfrozen 0\n")

		killed, err := cgroup.KillProcesses(t.Context(), dir)
		require.NoError(t, err)
		assert.Empty(t, killed)

		// nothing to kill, so cgroup.kill is not written
		assert.NoFileExists(t, filepath.Join(dir, "cgroup.kill"))
	})

	t.Run("exited", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		// the process is listed, and the cgroup is reported empty after the kill
		writeFakeCgroup(t, dir, "1\n", "populated 0\nfrozen 0\n")

		killed, err := cgroup.KillProcesses(t.Context(), dir)
		require.NoError(t, err)
		require.Len(t, killed, 1)
		assert.Equal(t, 1, killed[0].PID)

		contents, err := os.ReadFile(filepath.Join(dir, "cgroup.kill"))
		require.NoError(t, err)
		assert.Equal(t, "1", string(contents))
	})

	t.Run("stuck", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeFakeCgroup(t, dir, "1\n", "populated 1\nfrozen 0\n")

		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()

		killed, err := cgroup.KillProcesses(ctx, dir)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Len(t, killed, 1)
	})
}

func TestSignalProcesses(t *testing.T) {
	t.Parallel()

	t.Run("missing", func(t *testing.T) {
		t.Parallel()

		signaled, err := cgroup.SignalProcesses(filepath.Join(t.TempDir(), "missing"), syscall.SIGTERM)
		require.NoError(t, err)
		assert.Empty(t, signaled)
	})

	t.Run("signaled", func(t *testing.T) {
		t.Parallel()

		running := exec.CommandContext(t.Context(), "sleep", "3600")
		require.NoError(t, running.Start())

		// a process which exits before it is signaled is skipped
		exited := exec.CommandContext(t.Context(), "true")
		require.NoError(t, exited.Run())

		dir := t.TempDir()
		writeFakeCgroup(t, dir, strconv.Itoa(exited.Process.Pid)+"\n"+strconv.Itoa(running.Process.Pid)+"\n", "")

		signaled, err := cgroup.SignalProcesses(dir, syscall.SIGTERM)
		require.NoError(t, err)
		assert.Len(t, signaled, 2)

		err = running.Wait()

		var exitErr *exec.ExitError

		require.ErrorAs(t, err, &exitErr)
		assert.Equal(t, syscall.SIGTERM, exitErr.Sys().(syscall.WaitStatus).Signal()) //nolint:forcetypeassert
	})
}

func TestWaitUnpopulated(t *testing.T) {
	t.Parallel()

	t.Run("missing", func(t *testing.T) {
		t.Parallel()

		require.NoError(t, cgroup.WaitUnpopulated(t.Context(), filepath.Join(t.TempDir(), "missing")))
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeFakeCgroup(t, dir, "", "populated 0\nfrozen 0\n")

		require.NoError(t, cgroup.WaitUnpopulated(t.Context(), dir))
	})

	t.Run("emptied", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeFakeCgroup(t, dir, "1\n", "populated 1\nfrozen 0\n")

		go func() {
			time.Sleep(100 * time.Millisecond)

			// replaced atomically: os.WriteFile truncates first, and the poller could read an empty file
			tmp := filepath.Join(dir, "cgroup.events.tmp")

			os.WriteFile(tmp, []byte("populated 0\nfrozen 0\n"), 0o644) //nolint:errcheck
			os.Rename(tmp, filepath.Join(dir, "cgroup.events"))         //nolint:errcheck
		}()

		require.NoError(t, cgroup.WaitUnpopulated(t.Context(), dir))
	})

	t.Run("populated", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeFakeCgroup(t, dir, "1\n", "populated 1\nfrozen 0\n")

		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()

		require.ErrorIs(t, cgroup.WaitUnpopulated(ctx, dir), context.DeadlineExceeded)
	})
}

// kernelTestDir returns the cgroup v2 directory the kernel tests may use, or skips the test.
//
// It is named by TALOS_CGROUP_KILL_TEST_DIR, which should be a delegated, otherwise unused cgroup
// the test may create child cgroups in and start processes in.
func kernelTestDir(t *testing.T) string {
	t.Helper()

	dir := os.Getenv("TALOS_CGROUP_KILL_TEST_DIR")
	if dir == "" {
		t.Skip("TALOS_CGROUP_KILL_TEST_DIR is not set")
	}

	return dir
}

// mkCgroups creates the cgroups (parents first), and removes them on cleanup.
func mkCgroups(t *testing.T, dirs ...string) {
	t.Helper()

	for _, dir := range dirs {
		require.NoError(t, os.Mkdir(dir, 0o755))
	}

	t.Cleanup(func() {
		for _, dir := range slices.Backward(dirs) {
			assert.NoError(t, os.Remove(dir))
		}
	})
}

// startStuckProcesses starts a process ignoring SIGTERM in the cgroup, which forks a child, as a stuck
// workload would, and waits for both to be in the cgroup.
//
// A process can't be started in a threaded cgroup, so it is started in the parent cgroup and moved
// before it forks, as runc does.
func startStuckProcesses(t *testing.T, cgroupDir string, threaded bool) <-chan error {
	t.Helper()

	startDir := cgroupDir
	if threaded {
		startDir = filepath.Dir(cgroupDir)
	}

	cgroupFD, err := os.Open(startDir)
	require.NoError(t, err)

	t.Cleanup(func() { cgroupFD.Close() }) //nolint:errcheck

	// the child is forked once the shell reads a line
	cmd := exec.CommandContext(t.Context(), "sh", "-c", "trap '' TERM; read -r _; sleep 3600 & wait")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		UseCgroupFD: true,
		CgroupFD:    int(cgroupFD.Fd()),
	}

	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)

	require.NoError(t, cmd.Start())

	waitErr := make(chan error, 1)

	go func() { waitErr <- cmd.Wait() }()

	if threaded {
		require.NoError(t, os.WriteFile(filepath.Join(cgroupDir, "cgroup.procs"), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644))
	}

	_, err = stdin.Write([]byte("\n"))
	require.NoError(t, err)

	// wait for the shell to fork sleep
	require.Eventually(t, func() bool {
		processes, err := cgroup.ListProcesses(cgroupDir)

		return err == nil && len(processes) == 2
	}, 5*time.Second, 10*time.Millisecond)

	return waitErr
}

// TestKillProcessesKernel exercises KillProcesses against a real cgroup v2 directory.
func TestKillProcessesKernel(t *testing.T) {
	dir := kernelTestDir(t)

	child := filepath.Join(dir, "kill-test", "nested")
	mkCgroups(t, filepath.Dir(child), child)

	waitErr := startStuckProcesses(t, child, false)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	killed, err := cgroup.KillProcesses(ctx, filepath.Dir(child))
	require.NoError(t, err)
	require.Len(t, killed, 2)

	for _, process := range killed {
		assert.Equal(t, child, process.Cgroup)
	}

	remaining, err := cgroup.ListProcesses(dir)
	require.NoError(t, err)
	assert.Empty(t, remaining)

	require.Error(t, <-waitErr, "the shell must be killed")
}

// TestKillProcessesKernelThreaded exercises KillProcesses against a threaded cgroup, which can't be
// killed with cgroup.kill.
func TestKillProcessesKernelThreaded(t *testing.T) {
	dir := kernelTestDir(t)

	child := filepath.Join(dir, "kill-test-threaded", "nested")
	mkCgroups(t, filepath.Dir(child), child)

	require.NoError(t, os.WriteFile(filepath.Join(child, "cgroup.type"), []byte("threaded"), 0o644))

	waitErr := startStuckProcesses(t, child, true)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	killed, err := cgroup.KillProcesses(ctx, child)
	require.NoError(t, err)
	require.Len(t, killed, 2)

	remaining, err := cgroup.ListProcesses(dir)
	require.NoError(t, err)
	assert.Empty(t, remaining)

	require.Error(t, <-waitErr, "the shell must be killed")
}
