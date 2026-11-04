// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cpupartition_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/utils/cpuset"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/runtime/internal/cpupartition"
)

const (
	controllers  = "cpuset cpu io memory hugetlb pids"
	delegation   = "+cpu +cpuset +io +memory +pids"
	sharedPath   = "virtualmachines.partition/shared.partition"
	databasePath = "virtualmachines.partition/database.partition"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func readFile(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(data)
}

// newHostFS returns a HostFS over a temporary tree with a cgroup root delegating nothing and an
// existing virtual machine root no slice was ever created under.
func newHostFS(t *testing.T) (cpupartition.HostFS, string) {
	t.Helper()

	root := t.TempDir()

	for _, dir := range []string{root, filepath.Join(root, "virtualmachines.partition")} {
		writeFile(t, filepath.Join(dir, "cgroup.controllers"), controllers)
		writeFile(t, filepath.Join(dir, "cgroup.subtree_control"), "")
	}

	return cpupartition.HostFS{CgroupRoot: root}, root
}

// Only offered controllers are delegated, so a host booted without memory accounting still partitions.
func TestHostFSEnsureDelegatesOfferedControllers(t *testing.T) {
	t.Parallel()

	hostFS, root := newHostFS(t)
	vmRoot := filepath.Join(root, "virtualmachines.partition")

	writeFile(t, filepath.Join(vmRoot, "cgroup.controllers"), "cpuset cpu pids")
	require.NoError(t, hostFS.Ensure(sharedPath))
	assert.Equal(t, "+cpu +cpuset +pids", readFile(t, filepath.Join(vmRoot, "cgroup.subtree_control")))

	writeFile(t, filepath.Join(vmRoot, "cgroup.controllers"), "cpu io memory")
	require.ErrorContains(t, hostFS.Ensure(databasePath), "controller cpuset is not available")
	assert.NoDirExists(t, filepath.Join(vmRoot, "database.partition"))
}

func TestHostFSEnsureDelegatesOnUnusedParents(t *testing.T) {
	t.Parallel()

	hostFS, root := newHostFS(t)
	vmRoot := filepath.Join(root, "virtualmachines.partition")

	require.NoError(t, hostFS.Ensure(sharedPath))

	assert.DirExists(t, filepath.Join(vmRoot, "shared.partition"))
	assert.Equal(t, delegation, readFile(t, filepath.Join(root, "cgroup.subtree_control")))
	assert.Equal(t, delegation, readFile(t, filepath.Join(vmRoot, "cgroup.subtree_control")))
	assert.NoFileExists(t, filepath.Join(vmRoot, "shared.partition", "cgroup.subtree_control"), "the target itself delegates nothing")

	// Existing cgroups are delegated again: a parent may have lost cpuset since.
	writeFile(t, filepath.Join(vmRoot, "cgroup.subtree_control"), "")
	require.NoError(t, hostFS.Ensure(sharedPath))
	assert.Equal(t, delegation, readFile(t, filepath.Join(vmRoot, "cgroup.subtree_control")))
}

func TestHostFSEnsureRoot(t *testing.T) {
	t.Parallel()

	hostFS, root := newHostFS(t)

	require.NoError(t, hostFS.Ensure("system"))

	assert.DirExists(t, filepath.Join(root, "system"))
	assert.Equal(t, delegation, readFile(t, filepath.Join(root, "cgroup.subtree_control")))
	assert.Empty(t, readFile(t, filepath.Join(root, "virtualmachines.partition", "cgroup.subtree_control")))
}

// TestHostFSEnsureDelegationFailure checks that a child is never created under a parent which
// could not delegate, and that ancestors are delegated top-down.
func TestHostFSEnsureDelegationFailure(t *testing.T) {
	t.Parallel()

	t.Run("parent", func(t *testing.T) {
		t.Parallel()

		hostFS, root := newHostFS(t)
		vmRoot := filepath.Join(root, "virtualmachines.partition")

		require.NoError(t, os.Remove(filepath.Join(vmRoot, "cgroup.subtree_control")))

		err := hostFS.Ensure(databasePath)
		require.ErrorIs(t, err, fs.ErrNotExist)
		assert.ErrorContains(t, err, vmRoot)

		assert.NoDirExists(t, filepath.Join(vmRoot, "database.partition"))
		assert.NoFileExists(t, filepath.Join(vmRoot, "cgroup.subtree_control"), "delegation never creates the control file")
		assert.Equal(t, delegation, readFile(t, filepath.Join(root, "cgroup.subtree_control")))
	})

	t.Run("root", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		hostFS := cpupartition.HostFS{CgroupRoot: root}

		require.ErrorIs(t, hostFS.Ensure(sharedPath), fs.ErrNotExist)
		assert.NoDirExists(t, filepath.Join(root, "virtualmachines.partition"))
	})

	t.Run("write", func(t *testing.T) {
		t.Parallel()

		hostFS, root := newHostFS(t)
		control := filepath.Join(root, "virtualmachines.partition", "cgroup.subtree_control")

		require.NoError(t, os.Remove(control))
		require.NoError(t, os.Mkdir(control, 0o755))

		require.Error(t, hostFS.Ensure(sharedPath))
		assert.NoDirExists(t, filepath.Join(root, "virtualmachines.partition", "shared.partition"))
	})
}

func TestHostFSEnsureInvalidPath(t *testing.T) {
	t.Parallel()

	for _, path := range []string{
		"",
		"/virtualmachines.partition",
		"virtualmachines.partition/../kubepods",
		"virtualmachines.partition//shared.partition",
		"virtualmachines.partition/",
	} {
		hostFS, root := newHostFS(t)

		require.Error(t, hostFS.Ensure(path), path)

		entries, err := os.ReadDir(root)
		require.NoError(t, err)
		assert.Len(t, entries, 3, path)
		assert.Empty(t, readFile(t, filepath.Join(root, "cgroup.subtree_control")), path)
	}
}

func TestHostFSReadWrite(t *testing.T) {
	t.Parallel()

	for _, file := range []string{
		cpupartition.FileCPUs, cpupartition.FileEffective, cpupartition.FileExclusive,
		cpupartition.FileExclusiveEffective, cpupartition.FilePartition,
	} {
		t.Run(file, func(t *testing.T) {
			t.Parallel()

			hostFS, root := newHostFS(t)
			path := filepath.Join(root, databasePath, file)

			writeFile(t, path, "root invalid (Parent is not a partition root)\n")

			value, err := hostFS.Read(databasePath, file)
			require.NoError(t, err)
			assert.Equal(t, "root invalid (Parent is not a partition root)", value, "the value is read verbatim")

			require.NoError(t, hostFS.Write(databasePath, file, "4-5"))
			assert.Equal(t, "4-5\n", readFile(t, path), "a shorter value truncates the previous one")

			cpus, err := cpupartition.ReadCPUs(hostFS, databasePath, file)
			require.NoError(t, err)
			assert.Equal(t, cpuset.New(4, 5), cpus)

			require.NoError(t, hostFS.Write(databasePath, file, ""))
			assert.Equal(t, "\n", readFile(t, path), "an empty write restores inheritance")

			cpus, err = cpupartition.ReadCPUs(hostFS, databasePath, file)
			require.NoError(t, err)
			assert.True(t, cpus.IsEmpty())

			writeFile(t, path, "4-\n")

			_, err = cpupartition.ReadCPUs(hostFS, databasePath, file)
			assert.Error(t, err)
		})
	}
}

// TestHostFSMissingFile checks a write never creates an interface file: a missing one means the
// controller is not delegated to the cgroup or the kernel does not support it.
func TestHostFSMissingFile(t *testing.T) {
	t.Parallel()

	hostFS, root := newHostFS(t)
	slice := filepath.Join(root, databasePath)

	require.NoError(t, os.Mkdir(slice, 0o755))

	require.ErrorIs(t, hostFS.Write(databasePath, cpupartition.FileCPUs, "4-5"), fs.ErrNotExist)
	assert.NoFileExists(t, filepath.Join(slice, cpupartition.FileCPUs))

	_, err := hostFS.Read(databasePath, cpupartition.FileCPUs)
	require.ErrorIs(t, err, fs.ErrNotExist)

	// A directory in place of the interface file makes the open fail without creating anything.
	require.NoError(t, os.Mkdir(filepath.Join(slice, cpupartition.FilePartition), 0o755))
	require.Error(t, hostFS.Write(databasePath, cpupartition.FilePartition, "root"))

	_, err = hostFS.Read(databasePath, cpupartition.FilePartition)
	require.Error(t, err)
}

func TestHostFSPopulated(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name      string
		events    string
		populated bool
		err       string
	}{
		{name: "populated", events: "populated 1\nfrozen 0\n", populated: true},
		{name: "empty", events: "populated 0\nfrozen 0\n"},
		{name: "missing entry", events: "frozen 0\n", err: `cgroup.events of "kubepods" has no populated entry`},
		{name: "malformed", events: "populated\n", err: "invalid format"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			hostFS, root := newHostFS(t)

			writeFile(t, filepath.Join(root, "kubepods", "cgroup.events"), test.events)

			populated, err := hostFS.Populated("kubepods")

			if test.err != "" {
				require.ErrorContains(t, err, test.err)
				assert.False(t, populated)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, test.populated, populated)
		})
	}

	hostFS, _ := newHostFS(t)

	_, err := hostFS.Populated("kubepods")
	require.ErrorIs(t, err, fs.ErrNotExist)
}
