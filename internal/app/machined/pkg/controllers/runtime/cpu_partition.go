// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package runtime

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"go.uber.org/zap"
	"k8s.io/utils/cpuset"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/runtime/internal/cpupartition"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/hardware"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

const (
	partitionMember = "member"
	partitionRoot   = "root"
)

// CPUPartitionController applies the CPU partition policy of the boot once.
//
// It sets every bounded cgroup, verifies them and publishes a ready CPUPartitionStatus, after which
// it never touches the cgroups again: the masks are not watched or repaired. A failed setup
// publishes a status with the error and is retried until it first succeeds.
// Without a policy, which container mode never has, the status is ready without any cgroup access.
//
// Exclusive slices are remote partition roots: the virtual machine root stays a member and
// delegates their CPUs through its cpuset.cpus.exclusive, every other cgroup stays a member.
type CPUPartitionController struct {
	// FS defaults to the host cgroup mount.
	FS cpupartition.CgroupFS
}

// Name implements controller.Controller interface.
func (ctrl *CPUPartitionController) Name() string {
	return "runtime.CPUPartitionController"
}

// Inputs implements controller.Controller interface.
func (ctrl *CPUPartitionController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: runtime.NamespaceName,
			Type:      runtime.CPUPartitionSpecType,
			ID:        optional.Some(runtime.CPUPartitionSpecID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: hardware.NamespaceName,
			Type:      hardware.NUMATopologyType,
			ID:        optional.Some(hardware.NUMATopologyID),
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *CPUPartitionController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: runtime.CPUPartitionStatusType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
//
// A failed setup returns an error, so the controller runtime logs it and retries with backoff. Once
// ready it returns nil, and the controller runtime never runs it again.
func (ctrl *CPUPartitionController) Run(ctx context.Context, r controller.Runtime, _ *zap.Logger) error {
	if ctrl.FS == nil {
		ctrl.FS = cpupartition.HostFS{CgroupRoot: constants.CgroupMountPath}
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		ready, err := ctrl.reconcile(ctx, r)
		if err != nil {
			return err
		}

		if ready {
			return nil
		}
	}
}

// reconcile applies the policy of the boot once it is captured and publishes the outcome.
func (ctrl *CPUPartitionController) reconcile(ctx context.Context, r controller.Runtime) (bool, error) {
	spec, err := safe.ReaderGetByID[*runtime.CPUPartitionSpec](ctx, r, runtime.CPUPartitionSpecID)
	if err != nil {
		if state.IsNotFoundError(err) {
			return false, nil
		}

		return false, fmt.Errorf("error getting CPU partition spec: %w", err)
	}

	if len(spec.TypedSpec().Roots) == 0 {
		return true, publishCPUPartitionStatus(ctx, r, runtime.CPUPartitionStatusSpec{Ready: true})
	}

	// The online CPUs are read once the policy needs them; container mode, which has no inventory,
	// never has a policy.
	topology, err := safe.ReaderGetByID[*hardware.NUMATopology](ctx, r, hardware.NUMATopologyID)
	if err != nil {
		if state.IsNotFoundError(err) {
			// No status while the inventory is pending: the waiters report a status Error as a failed policy.
			return false, nil
		}

		return false, fmt.Errorf("error getting NUMA topology: %w", err)
	}

	policy, applyErr := cpupartition.NewPolicy(spec.TypedSpec(), cpuset.New(topology.TypedSpec().OnlineCPUIDs()...))
	if applyErr == nil {
		applyErr = ctrl.setup(policy)
	}

	status := policy.Status()
	if applyErr != nil {
		status = runtime.CPUPartitionStatusSpec{Error: applyErr.Error()}
	}

	if err = publishCPUPartitionStatus(ctx, r, status); err != nil {
		return false, err
	}

	return applyErr == nil, applyErr
}

// setup writes every cgroup of the boot policy, parents first, then verifies all of them. It is
// idempotent, so a retry after a partial failure resumes towards the same policy.
func (ctrl *CPUPartitionController) setup(policy cpupartition.Policy) error {
	if err := ctrl.preflight(policy); err != nil {
		return err
	}

	for _, mask := range policy.Masks {
		if err := ctrl.write(mask); err != nil {
			return err
		}
	}

	var errs error

	for _, mask := range policy.Masks {
		errs = errors.Join(errs, ctrl.verify(mask))
	}

	return errs
}

// preflight refuses setup over a virtual machine root which already runs tasks: they were not
// started under the policy, and moving them is not done. The populated flag is hierarchical, so
// this covers its slices and any unknown children.
func (ctrl *CPUPartitionController) preflight(policy cpupartition.Policy) error {
	index := slices.IndexFunc(policy.Masks, cpupartition.Mask.IsVirtualMachinesRoot)
	if index < 0 {
		return nil
	}

	vmRoot := policy.Masks[index]

	// Talos creates the virtual machine root at boot, before any controller runs.
	populated, err := ctrl.FS.Populated(vmRoot.Path)
	if err != nil {
		return fmt.Errorf("error reading the tasks of %s: %w", vmRoot.Name, err)
	}

	if populated {
		return fmt.Errorf("%s: already runs tasks started before the CPU partition policy", vmRoot.Name)
	}

	return nil
}

// write creates the cgroup and writes its mask, its exclusive CPUs and its partition mode, in that order.
func (ctrl *CPUPartitionController) write(mask cpupartition.Mask) error {
	if err := ctrl.FS.Ensure(mask.Path); err != nil {
		return fmt.Errorf("error creating %s: %w", mask.Name, err)
	}

	if err := ctrl.FS.Write(mask.Path, cpupartition.FileCPUs, mask.CPUs.String()); err != nil {
		return fmt.Errorf("error writing %s: %w", mask.Name, err)
	}

	if !mask.ExclusiveCPUs.IsEmpty() {
		if err := ctrl.FS.Write(mask.Path, cpupartition.FileExclusive, mask.ExclusiveCPUs.String()); err != nil {
			return fmt.Errorf("error writing the exclusive CPUs of %s: %w", mask.Name, err)
		}
	}

	if !mask.Exclusive {
		return nil
	}

	// The kernel ignores a write of the current mode and retries an invalid root; verify reads the outcome.
	if err := ctrl.FS.Write(mask.Path, cpupartition.FilePartition, partitionRoot); err != nil {
		return fmt.Errorf("error making %s a partition root: %w", mask.Name, err)
	}

	return nil
}

// verify reads back the configured CPUs, the partition mode, the exclusive CPUs and the effective
// CPUs of the cgroup, each once.
func (ctrl *CPUPartitionController) verify(mask cpupartition.Mask) error {
	type check struct {
		what string
		want cpuset.CPUSet
		file string
	}

	checks := []check{{"configured CPUs", mask.CPUs, cpupartition.FileCPUs}}

	if err := ctrl.verifyPartition(mask); err != nil {
		return err
	}

	if !mask.ExclusiveCPUs.IsEmpty() {
		checks = append(checks, check{"exclusive CPUs", mask.ExclusiveCPUs, cpupartition.FileExclusive})
	}

	if mask.Exclusive {
		checks = append(checks, check{"effective exclusive CPUs", mask.ExclusiveCPUs, cpupartition.FileExclusiveEffective})
	}

	// When exclusive slices take every CPU of the virtual machine root the kernel falls back to the
	// parent's CPUs, which no machine may use.
	if want := mask.Effective(); !want.IsEmpty() {
		checks = append(checks, check{"effective CPUs", want, cpupartition.FileEffective})
	}

	for _, c := range checks {
		actual, err := cpupartition.ReadCPUs(ctrl.FS, mask.Path, c.file)
		if err != nil {
			return fmt.Errorf("error reading the %s of %s: %w", c.what, mask.Name, err)
		}

		if !actual.Equals(c.want) {
			return fmt.Errorf("%s: %s %q differ from %q", mask.Name, c.what, actual, c.want)
		}
	}

	return nil
}

func (ctrl *CPUPartitionController) verifyPartition(mask cpupartition.Mask) error {
	want := partitionMember
	if mask.Exclusive {
		want = partitionRoot
	}

	mode, err := ctrl.FS.Read(mask.Path, cpupartition.FilePartition)
	if err != nil {
		return fmt.Errorf("error reading the partition of %s: %w", mask.Name, err)
	}

	if mode != want {
		return fmt.Errorf("%s: partition %q, expected %q", mask.Name, mode, want)
	}

	return nil
}

func publishCPUPartitionStatus(ctx context.Context, r controller.Runtime, applied runtime.CPUPartitionStatusSpec) error {
	if err := safe.WriterModify(ctx, r, runtime.NewCPUPartitionStatus(), func(res *runtime.CPUPartitionStatus) error {
		*res.TypedSpec() = applied

		return nil
	}); err != nil {
		return fmt.Errorf("error publishing CPU partition status: %w", err)
	}

	return nil
}
