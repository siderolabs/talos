// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package cpupartition resolves the CPU partition policy of the boot into cgroup masks and operates
// on the cgroup v2 hierarchy.
package cpupartition

import (
	"fmt"

	"k8s.io/utils/cpuset"

	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/container"
	runtimecfg "github.com/siderolabs/talos/pkg/machinery/config/types/runtime"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

// Mask is the CPUs one cgroup of a policy is bounded to.
type Mask struct {
	// Name labels the mask in errors, e.g. "root kubepods" or "slice database".
	Name string
	// Path is the cgroup path relative to the cgroup root.
	Path string
	// Pool is the slice name of a virtual machine pool, the shared remainder included; empty for a root.
	Pool string
	CPUs cpuset.CPUSet
	// Exclusive is set on an exclusive slice, which becomes a partition root.
	Exclusive bool
	// ExclusiveCPUs is the cpuset.cpus.exclusive of the cgroup, empty when it has none.
	ExclusiveCPUs cpuset.CPUSet
}

// Policy is the CPU partition policy of the boot resolved against the online CPUs.
type Policy struct {
	// Masks are ordered parents first: the fixed roots, then the shared remainder and the slices of
	// the virtual machine root, exclusive slices last.
	Masks []Mask

	kubeletReservedCPUs string
}

// NewPolicy resolves the policy of the boot against the online CPUs.
//
// The spec is projected from a validated document, so only what depends on the CPUs online at boot
// is checked here.
func NewPolicy(spec *runtime.CPUPartitionSpecSpec, online cpuset.CPUSet) (Policy, error) {
	var policy Policy

	if err := container.CheckCPUPartitionOnline(spec, online.List()); err != nil {
		return policy, err
	}

	slices, err := sliceMasks(spec.Slices)
	if err != nil {
		return policy, err
	}

	sliced, exclusiveCPUs, vmRoot := cpuset.New(), cpuset.New(), cpuset.New()

	for _, mask := range slices {
		sliced = sliced.Union(mask.CPUs)
		exclusiveCPUs = exclusiveCPUs.Union(mask.ExclusiveCPUs)
	}

	for _, root := range config.CPUPartitionRoots() {
		list, ok := spec.Roots[string(root)]
		if !ok {
			continue
		}

		mask := Mask{Name: "root " + string(root), Path: string(root)}

		if mask.CPUs, err = parseCPUs(mask.Name, list); err != nil {
			return policy, err
		}

		switch root {
		case constants.CgroupKubepods:
			policy.kubeletReservedCPUs = online.Difference(mask.CPUs).String()
		case constants.CgroupVirtualMachinesRoot:
			// The virtual machine root delegates the CPUs of its exclusive slices.
			mask.Path = constants.CgroupVirtualMachines
			mask.ExclusiveCPUs = exclusiveCPUs
			vmRoot = mask.CPUs
		}

		policy.Masks = append(policy.Masks, mask)
	}

	// A fully carved root has no shared remainder: machines without a slice have no CPUs to run on.
	if shared := vmRoot.Difference(sliced); !shared.IsEmpty() {
		policy.Masks = append(policy.Masks, sliceMask(runtimecfg.CPUPartitionSharedSliceName, shared))
	}

	policy.Masks = append(policy.Masks, slices...)

	return policy, nil
}

// sliceMasks resolves the slices of the virtual machine root. Exclusive slices go last: the virtual
// machine root delegates their CPUs before they claim them.
func sliceMasks(slices []runtime.CPUPartitionSliceSpec) ([]Mask, error) {
	var plain, exclusive []Mask

	for _, slice := range slices {
		set, err := parseCPUs("slice "+slice.Name, slice.CPUs)
		if err != nil {
			return nil, err
		}

		mask := sliceMask(slice.Name, set)

		if slice.Exclusive {
			mask.Exclusive, mask.ExclusiveCPUs = true, set
			exclusive = append(exclusive, mask)
		} else {
			plain = append(plain, mask)
		}
	}

	return append(plain, exclusive...), nil
}

// sliceMask maps a slice to its cgroup; slice names are validated, so the path stays below the
// virtual machine root.
func sliceMask(name string, cpus cpuset.CPUSet) Mask {
	return Mask{
		Name: "slice " + name,
		Path: constants.CgroupVirtualMachines + "/" + name + ".partition",
		Pool: name,
		CPUs: cpus,
	}
}

// IsVirtualMachinesRoot reports whether the mask bounds the virtual machine root.
func (mask Mask) IsVirtualMachinesRoot() bool {
	return mask.Path == constants.CgroupVirtualMachines
}

// Effective returns the CPUs the cgroup is expected to run on: the virtual machine root keeps only
// the CPUs its exclusive slices do not take.
func (mask Mask) Effective() cpuset.CPUSet {
	if mask.IsVirtualMachinesRoot() {
		return mask.CPUs.Difference(mask.ExclusiveCPUs)
	}

	return mask.CPUs
}

// Status is the ready status of the applied policy, with the CPU sets its consumers use.
func (policy Policy) Status() runtime.CPUPartitionStatusSpec {
	status := runtime.CPUPartitionStatusSpec{Ready: true, KubeletReservedCPUs: policy.kubeletReservedCPUs}

	for _, mask := range policy.Masks {
		if mask.Pool == "" {
			continue
		}

		status.VirtualMachinePools = append(status.VirtualMachinePools, runtime.CPUPartitionPoolSpec{
			Name:      mask.Pool,
			CPUs:      mask.CPUs.String(),
			Partition: "/" + mask.Path,
		})
	}

	return status
}

func parseCPUs(name, list string) (cpuset.CPUSet, error) {
	set, err := cpuset.Parse(list)
	if err != nil {
		return set, fmt.Errorf("%s: invalid CPU list %q: %w", name, list, err)
	}

	return set, nil
}
