// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hypervisor

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"go.uber.org/zap"

	domainbuilder "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/hypervisor/internal/domain"
	machineruntime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/pkg/cgroup"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/hypervisorhelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

// VirtualMachineCPUWeightController sets cpu.weight of the virtual machine root and of its CPU
// partition pools from the CPU limits of the virtual machines.
//
// Each virtual machine weighs as its CPU limit (libvirt cputune shares), so a pool weighs as the sum
// over its virtual machines and the root as the sum over all of them, never below the root's
// boot-time weight: as the kubelet counts only active pods, a stopped virtual machine claims nothing.
// The controller is the only writer of cpu.weight on these cgroups after boot.
//
// A virtual machine without a limit weighs as a core per vCPU. The limit, the vCPUs and the pool are
// read from what libvirt reports running, not from the spec: a definition held back by placement,
// the CPU partition policy or a storage outage keeps running as it was. A virtual machine counts
// until it is seen stopped, so an unknown power state, as while libvirt is unreachable, keeps its
// share; an idle cgroup takes no CPU whatever its weight.
type VirtualMachineCPUWeightController struct {
	V1Alpha1Mode machineruntime.Mode

	// CgroupRoot is the cgroup2 mount point, defaults to constants.CgroupMountPath. Overridable for testing.
	CgroupRoot string
}

// Name implements controller.Controller interface.
func (ctrl *VirtualMachineCPUWeightController) Name() string {
	return "hypervisor.VirtualMachineCPUWeightController"
}

// Inputs implements controller.Controller interface.
func (ctrl *VirtualMachineCPUWeightController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: hypervisor.NamespaceName,
			Type:      hypervisor.VirtualMachineDomainStatusType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: runtime.NamespaceName,
			Type:      runtime.CPUPartitionStatusType,
			ID:        optional.Some(runtime.CPUPartitionStatusID),
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *VirtualMachineCPUWeightController) Outputs() []controller.Output {
	return nil
}

// Run implements controller.Controller interface.
func (ctrl *VirtualMachineCPUWeightController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	if ctrl.V1Alpha1Mode.InContainer() {
		return nil
	}

	if ctrl.CgroupRoot == "" {
		ctrl.CgroupRoot = constants.CgroupMountPath
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		if err := ctrl.reconcile(ctx, r, logger); err != nil {
			return err
		}

		r.ResetRestartBackoff()
	}
}

func (ctrl *VirtualMachineCPUWeightController) reconcile(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	all, byPartition, err := activeCPULimits(ctx, r)
	if err != nil {
		return err
	}

	errs := ctrl.enforce(logger, constants.CgroupVirtualMachines, cgroup.GroupCPUWeight(constants.CgroupVirtualMachinesMillicores, all...))

	status, err := safe.ReaderGetByID[*runtime.CPUPartitionStatus](ctx, r, runtime.CPUPartitionStatusID)
	if err != nil && !state.IsNotFoundError(err) {
		return errors.Join(errs, fmt.Errorf("error getting CPU partition status: %w", err))
	}

	// the pool cgroups exist once the partition is applied; until then every virtual machine is
	// directly below the root
	if status == nil || !status.TypedSpec().Ready {
		return errs
	}

	for _, pool := range status.TypedSpec().VirtualMachinePools {
		weight := cgroup.PoolCPUWeight(constants.CgroupVirtualMachinesMillicores, byPartition[pool.Partition]...)

		errs = errors.Join(errs, ctrl.enforce(logger, strings.TrimPrefix(pool.Partition, "/"), weight))
	}

	return errs
}

// activeCPULimits returns the CPU demand of the virtual machines below the root which are not
// stopped, all of them and by resource partition.
func activeCPULimits(ctx context.Context, r controller.Reader) ([]uint64, map[string][]uint64, error) {
	domains, err := safe.ReaderListAll[*hypervisor.VirtualMachineDomainStatus](ctx, r)
	if err != nil {
		return nil, nil, fmt.Errorf("error listing virtual machine domain statuses: %w", err)
	}

	root := "/" + constants.CgroupVirtualMachines

	var all []uint64

	byPartition := map[string][]uint64{}

	for domain := range domains.All() {
		status := domain.TypedSpec()

		if status.PowerState == hypervisorhelpers.VirtualMachinePowerStateStopped ||
			(status.Partition != root && !strings.HasPrefix(status.Partition, root+"/")) {
			continue
		}

		demand := domainbuilder.CPUDemand(status.CPULimit, status.VCPUs)

		all = append(all, demand)
		byPartition[status.Partition] = append(byPartition[status.Partition], demand)
	}

	return all, byPartition, nil
}

func (ctrl *VirtualMachineCPUWeightController) enforce(logger *zap.Logger, name string, weight uint64) error {
	previous, written, err := cgroup.EnsureCPUWeight(filepath.Join(ctrl.CgroupRoot, cgroup.Path(name)), weight)
	if err != nil {
		return fmt.Errorf("error setting cpu weight on cgroup %q: %w", name, err)
	}

	if written {
		logger.Info(
			"cpu weight updated",
			zap.String("cgroup", name),
			zap.Uint64("previous", previous),
			zap.Uint64("weight", weight),
		)
	}

	return nil
}
