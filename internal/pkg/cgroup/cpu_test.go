// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cgroup_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/cgroup"
)

func TestAvailableMillicores(t *testing.T) {
	t.Logf("Available CPU milli-cores: %d", cgroup.AvailableMilliCores())

	assert.GreaterOrEqual(t, cgroup.AvailableMilliCores(), cgroup.MilliCores(1000))
}

func TestMillicoresToShares(t *testing.T) {
	assert.Equal(t, cgroup.CPUShare(102), cgroup.MilliCoresToShares(100))
	assert.Equal(t, cgroup.CPUShare(1024), cgroup.MilliCoresToShares(1000))
	assert.Equal(t, cgroup.CPUShare(2560), cgroup.MilliCoresToShares(2500))
}

func TestSharesToCPUWeight(t *testing.T) {
	assert.Equal(t, uint64(1), cgroup.SharesToCPUWeight(0))
	assert.Equal(t, uint64(1), cgroup.SharesToCPUWeight(1))
	assert.Equal(t, uint64(1), cgroup.SharesToCPUWeight(2))
	assert.Equal(t, uint64(4), cgroup.SharesToCPUWeight(102))
	assert.Equal(t, uint64(79), cgroup.SharesToCPUWeight(2048))
	assert.Equal(t, uint64(313), cgroup.SharesToCPUWeight(8192))
	assert.Equal(t, uint64(10000), cgroup.SharesToCPUWeight(262144))
	assert.Equal(t, uint64(10000), cgroup.SharesToCPUWeight(1<<40))
}

func TestMillicoresToCPUWeight(t *testing.T) {
	// depends on number of CPUs available, but for < 1000 millicores it should be same result
	assert.Equal(t, uint64(1), cgroup.MillicoresToCPUWeight(0))
	assert.Equal(t, uint64(1), cgroup.MillicoresToCPUWeight(1))
	assert.Equal(t, uint64(4), cgroup.MillicoresToCPUWeight(100))
	assert.Equal(t, uint64(20), cgroup.MillicoresToCPUWeight(500))
	assert.Equal(t, uint64(39), cgroup.MillicoresToCPUWeight(1000))
}

func TestWorkloadCPUWeight(t *testing.T) {
	assert.Equal(t, uint64(1), cgroup.WorkloadCPUWeight(0))
	assert.Equal(t, uint64(39), cgroup.WorkloadCPUWeight(1000))
	// not capped at the CPUs of the test host
	assert.Equal(t, uint64(98), cgroup.WorkloadCPUWeight(2500))
	assert.Equal(t, uint64(1250), cgroup.WorkloadCPUWeight(32000))
	assert.Equal(t, uint64(10000), cgroup.WorkloadCPUWeight(256000))
	assert.Equal(t, uint64(10000), cgroup.WorkloadCPUWeight(math.MaxUint64))
}

func TestGroupCPUWeight(t *testing.T) {
	// depends on number of CPUs available, but sums up to 1000 millicores are the same everywhere
	assert.Equal(t, uint64(39), cgroup.GroupCPUWeight(1000))
	assert.Equal(t, uint64(39), cgroup.GroupCPUWeight(1000, 0, 0))
	assert.Equal(t, uint64(39), cgroup.GroupCPUWeight(1000, 300, 200))
	assert.Equal(t, uint64(20), cgroup.GroupCPUWeight(0, 300, 200))
	assert.Equal(t, cgroup.MillicoresToCPUWeight(cgroup.AvailableMilliCores()), cgroup.GroupCPUWeight(1000, math.MaxUint64, math.MaxUint64))
}

func TestPoolCPUWeight(t *testing.T) {
	assert.Equal(t, uint64(39), cgroup.PoolCPUWeight(1000))
	assert.Equal(t, uint64(39), cgroup.PoolCPUWeight(1000, 300, 200))
	// not capped at the host: overcommitted pools keep their ratio on any number of CPUs
	assert.Equal(t, uint64(157), cgroup.PoolCPUWeight(1000, 2000, 2000))
	assert.Equal(t, uint64(313), cgroup.PoolCPUWeight(1000, 4000, 4000))
	assert.Equal(t, uint64(10000), cgroup.PoolCPUWeight(1000, math.MaxUint64, math.MaxUint64))
}

func TestEnsureCPUWeight(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, cgroup.CPUWeightFile)
	require.NoError(t, os.WriteFile(path, []byte("100\n"), 0o644))

	previous, written, err := cgroup.EnsureCPUWeight(dir, 157)
	require.NoError(t, err)
	assert.True(t, written)
	assert.Equal(t, uint64(100), previous)

	contents, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "157", string(contents))

	previous, written, err = cgroup.EnsureCPUWeight(dir, 157)
	require.NoError(t, err)
	assert.False(t, written)
	assert.Equal(t, uint64(157), previous)

	_, _, err = cgroup.EnsureCPUWeight(t.TempDir(), 39)
	assert.ErrorContains(t, err, cgroup.CPUWeightFile)
}
