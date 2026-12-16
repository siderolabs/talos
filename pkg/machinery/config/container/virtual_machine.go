// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package container

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/hashicorp/go-multierror"

	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/hypervisorhelpers"
	"github.com/siderolabs/talos/pkg/machinery/internal/cpuset"
)

// validateVirtualMachinePoolReferences checks pools for virtual machine disks and cloud-init seeds.
func validateVirtualMachinePoolReferences(container *Container) error {
	configs := container.VirtualMachineConfigs()

	if len(configs) == 0 {
		return nil
	}

	// Sorted by name, so the same configuration always reports its problems in the same order.
	sorted := slices.SortedFunc(slices.Values(configs), func(a, b config.VirtualMachineConfig) int {
		return cmp.Compare(a.Name(), b.Name())
	})

	declaredPools := map[string]struct{}{}

	for _, storagePoolConfig := range container.StoragePoolConfigs() {
		declaredPools[storagePoolConfig.Name()] = struct{}{}
	}

	var errs *multierror.Error

	for _, virtualMachineConfig := range sorted {
		if cloudInit, ok := virtualMachineConfig.Guest().CloudInit().Get(); ok && cloudInit.Pool() != "" {
			if _, declared := declaredPools[cloudInit.Pool()]; !declared {
				errs = multierror.Append(errs, fmt.Errorf(
					"virtual machine %q: guest.cloudInit: no StoragePoolConfig document declares storage pool %q",
					virtualMachineConfig.Name(), cloudInit.Pool()))
			}
		}

		for i, disk := range virtualMachineConfig.Disks() {
			poolName := disk.Pool()

			if poolName == "" {
				// Empty cdrom drives have no pool.
				continue
			}

			if _, declared := declaredPools[poolName]; !declared {
				errs = multierror.Append(errs, fmt.Errorf(
					"virtual machine %q: disks[%d]: no StoragePoolConfig document declares storage pool %q",
					virtualMachineConfig.Name(), i, poolName))
			}
		}
	}

	return errs.ErrorOrNil()
}

// validateVirtualMachineCPUSlices checks cpu.slice and the host CPU pins against the CPU partition
// policy as written; the running node keeps the slices of its boot policy until a reboot. A virtual
// machine without a slice runs on the CPUs of the root outside every named slice, and a slice needs
// a policy which bounds the virtual machine root.
func validateVirtualMachineCPUSlices(container *Container) error {
	pools, bounded := virtualMachineCPUPools(container.CPUPartitionConfig())

	var errs *multierror.Error

	for _, virtualMachineConfig := range container.VirtualMachineConfigs() {
		name, cpu := virtualMachineConfig.Name(), virtualMachineConfig.CPU()

		if !bounded {
			if cpu.Slice() != "" {
				errs = multierror.Append(errs, fmt.Errorf(
					"virtual machine %q: cpu.slice: CPUPartitionConfig does not bound the virtual machine root", name))
			}

			continue
		}

		pool, ok := pools[cpu.Slice()]

		switch {
		case !ok && cpu.Slice() != "":
			errs = multierror.Append(errs, fmt.Errorf(
				"virtual machine %q: cpu.slice: CPUPartitionConfig declares no slice %q", name, cpu.Slice()))
		case !ok:
			errs = multierror.Append(errs, fmt.Errorf(
				"virtual machine %q: cpu.slice: the CPUPartitionConfig slices take every CPU of the virtual machine root, select one of them",
				name))
		default:
			errs = multierror.Append(errs, checkVirtualMachinePins(name, cpu.Topology().Pinning(), pool))
		}
	}

	return errs.ErrorOrNil()
}

func checkVirtualMachinePins(name string, pinning config.VirtualMachineCPUPinningConfig, pool cpuset.CPUSet) error {
	var errs *multierror.Error

	for _, pin := range pinning.VCPUs() {
		if err := hypervisorhelpers.CheckHostIDListWithin(fmt.Sprintf("vCPU %d pin", pin.VCPU()), pin.CPUs(), pool.List()); err != nil {
			errs = multierror.Append(errs, fmt.Errorf("virtual machine %q: %w", name, err))
		}
	}

	if emulator := pinning.Emulator(); emulator != "" {
		if err := hypervisorhelpers.CheckHostIDListWithin("emulator pin", emulator, pool.List()); err != nil {
			errs = multierror.Append(errs, fmt.Errorf("virtual machine %q: %w", name, err))
		}
	}

	return errs.ErrorOrNil()
}

// virtualMachineCPUPools returns the CPUs of every declared slice, and of the shared remainder under
// the empty name when any is left, and whether the policy bounds a valid virtual machine root at all.
// Invalid lists are reported by the document's own validation.
func virtualMachineCPUPools(partition config.CPUPartitionConfig) (map[string]cpuset.CPUSet, bool) {
	if partition == nil {
		return nil, false
	}

	shared, err := cpuset.Parse(partition.Roots()[constants.CgroupVirtualMachinesRoot])
	if err != nil || shared.IsEmpty() {
		return nil, false
	}

	pools := map[string]cpuset.CPUSet{}

	for _, slice := range partition.Slices() {
		cpus, err := cpuset.Parse(slice.CPUs())
		if err != nil {
			cpus = cpuset.New()
		}

		pools[slice.Name()] = cpus
		shared = shared.Difference(cpus)
	}

	if !shared.IsEmpty() {
		pools[""] = shared
	}

	return pools, true
}
