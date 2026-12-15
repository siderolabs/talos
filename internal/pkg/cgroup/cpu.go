// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cgroup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/google/cadvisor/lib/utils/sysfs"
	"github.com/google/cadvisor/lib/utils/sysinfo"
)

var availableCPUCores = sync.OnceValue(func() int {
	_, cores, err := sysinfo.GetNodesInfo(sysfs.NewRealSysFs())
	if err != nil || cores < 1 {
		return runtime.NumCPU()
	}

	return cores
})

// MilliCores represents a CPU value in milli-cores.
type MilliCores uint

// AvailableMilliCores returns the number of available CPU cores in milli-cores.
func AvailableMilliCores() MilliCores {
	return MilliCores(availableCPUCores()) * 1000
}

// CPUShare represents a CPU share value.
type CPUShare uint64

// MilliCoresToShares converts milli-cores to CPU shares.
func MilliCoresToShares(milliCores MilliCores) CPUShare {
	return CPUShare(milliCores) * 1024 / 1000
}

// SharesToCPUWeight converts CPU shares to CPU weight.
//
// Shares are clamped to the kubelet range [2, 262144], so the weight stays within [1, 10000].
func SharesToCPUWeight(shares CPUShare) uint64 {
	if shares < 2 {
		return 1
	}

	if shares >= maxShares {
		return 10000
	}

	return uint64((((shares - 2) * 9999) / 262142) + 1)
}

// maxShares is the kubelet maximum of CPU shares, mapping to the maximum CPU weight.
const maxShares CPUShare = 262144

// WorkloadCPUWeight returns the CPU weight of a workload with the given CPU limit in millicores.
//
// Unlike MillicoresToCPUWeight it is not capped at the available CPUs: the kubelet weighs a pod by its
// request alone, and the weight stays the same on every host.
func WorkloadCPUWeight(limit uint64) uint64 {
	return SharesToCPUWeight(MilliCoresToShares(MilliCores(min(limit, maxWeightMillicores))))
}

// maxWeightMillicores maps to the maximum CPU weight: above it the shares exceed maxShares anyway, and
// clamping there avoids overflow.
const maxWeightMillicores = uint64(maxShares) * 1000 / 1024

// MillicoresToCPUWeight converts milli-cores to CPU weight.
//
// It limits millicores to available CPU cores.
func MillicoresToCPUWeight(requested MilliCores) uint64 {
	requested = min(requested, AvailableMilliCores())

	return SharesToCPUWeight(MilliCoresToShares(requested))
}

// GroupCPUWeight returns the CPU weight of a cgroup holding workloads with the given CPU limits.
//
// The group weighs as the sum of its children's limits, as the kubelet weighs the burstable QoS
// cgroup as the sum of its pods' requests, but never below floor; a workload without a limit
// (zero) adds nothing.
func GroupCPUWeight(floor MilliCores, limits ...uint64) uint64 {
	limit := uint64(AvailableMilliCores())

	var sum uint64

	for _, l := range limits {
		// MillicoresToCPUWeight caps at the available CPUs anyway; saturating there avoids overflow.
		sum = min(sum+min(l, limit), limit)
	}

	return MillicoresToCPUWeight(max(floor, MilliCores(sum)))
}

// PoolCPUWeight returns the CPU weight of a CPU partition pool holding workloads with the given CPU
// limits.
//
// Unlike GroupCPUWeight it is not capped at the available CPUs. The parent's weight is split across
// its CPUs in the ratio of its pools' weights, even though the pools' cpusets are disjoint, so capping
// overcommitted pools would hand the busier one's CPUs to the other cgroups there.
func PoolCPUWeight(floor MilliCores, limits ...uint64) uint64 {
	var sum uint64

	for _, l := range limits {
		sum = min(sum+min(l, maxWeightMillicores), maxWeightMillicores)
	}

	return WorkloadCPUWeight(max(uint64(floor), sum))
}

// CPUWeightFile is the cgroup v2 interface file holding the CPU weight.
const CPUWeightFile = "cpu.weight"

type cpuWeight uint64

func (w cpuWeight) String() string {
	return strconv.FormatUint(uint64(w), 10)
}

func readCPUWeight(dir string) (cpuWeight, error) {
	path := filepath.Join(dir, CPUWeightFile)

	contents, err := os.ReadFile(path)
	if err != nil {
		return 0, fmt.Errorf("error reading %s: %w", path, err)
	}

	value, err := strconv.ParseUint(strings.TrimSpace(string(contents)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("error parsing %s: %w", path, err)
	}

	return cpuWeight(value), nil
}

// Kernfs ignores O_TRUNC; regular-file test fixtures need it when the value becomes shorter.
func writeCPUWeight(dir string, value cpuWeight) error {
	path := filepath.Join(dir, CPUWeightFile)

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return fmt.Errorf("error opening %s: %w", path, err)
	}

	_, writeErr := f.WriteString(value.String())

	if err = errors.Join(writeErr, f.Close()); err != nil {
		return fmt.Errorf("error writing %s to %s: %w", value, path, err)
	}

	return nil
}

// EnsureCPUWeight makes cpu.weight of the cgroup directory hold the desired value.
//
// It returns the value found before any write and whether a write happened.
func EnsureCPUWeight(dir string, desired uint64) (uint64, bool, error) {
	previous, written, err := ensureLimit(dir, CPUWeightFile, cpuWeight(desired), readCPUWeight, writeCPUWeight)

	return uint64(previous), written, err
}
