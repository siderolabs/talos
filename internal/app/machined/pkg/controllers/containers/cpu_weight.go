// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"go.uber.org/zap"

	machineruntime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/pkg/cgroup"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
)

// CPUWeightController sets cpu.weight of the taloscontainers root from the CPU limits of its containers.
//
// Each container weighs as its CPU limit (see the container resources adapter), so the root weighs as
// the sum over its running containers against the other roots, never below its boot-time weight: as
// the kubelet counts only active pods, a container that is not running claims nothing. The controller
// is the only writer of cpu.weight on the root after boot.
//
// Limits are read from the instances whose task is running, not from the container specs: a changed
// spec whose replacement is blocked leaves the previous instance running with its own limit, and an
// instance being torn down still runs its task until the stop timeout.
type CPUWeightController struct {
	V1Alpha1Mode machineruntime.Mode

	// CgroupRoot is the cgroup2 mount point, defaults to constants.CgroupMountPath. Overridable for testing.
	CgroupRoot string
}

// Name implements controller.Controller interface.
func (ctrl *CPUWeightController) Name() string {
	return "containers.CPUWeightController"
}

// Inputs implements controller.Controller interface.
func (ctrl *CPUWeightController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: containers.NamespaceName,
			Type:      containers.ContainerInstanceSpecType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: containers.NamespaceName,
			Type:      containers.ContainerInstanceStatusType,
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *CPUWeightController) Outputs() []controller.Output {
	return nil
}

// Run implements controller.Controller interface.
func (ctrl *CPUWeightController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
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

func (ctrl *CPUWeightController) reconcile(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	// An instance spec in any phase, tearing down included, is listed: it is destroyed only once its
	// task is gone.
	instances, err := safe.ReaderListAll[*containers.ContainerInstanceSpec](ctx, r)
	if err != nil {
		return fmt.Errorf("error listing container instance specs: %w", err)
	}

	limits := make([]uint64, 0, instances.Len())

	for instance := range instances.All() {
		status, err := safe.ReaderGetByID[*containers.ContainerInstanceStatus](ctx, r, instance.Metadata().ID())
		if err != nil {
			if state.IsNotFoundError(err) {
				continue
			}

			return fmt.Errorf("error getting container instance status %q: %w", instance.Metadata().ID(), err)
		}

		if status.TypedSpec().Phase == containers.ContainerInstancePhaseRunning {
			limits = append(limits, instance.TypedSpec().Resources.CPULimit)
		}
	}

	weight := cgroup.GroupCPUWeight(constants.CgroupTalosContainersMillicores, limits...)

	previous, written, err := cgroup.EnsureCPUWeight(filepath.Join(ctrl.CgroupRoot, cgroup.Path(constants.CgroupTalosContainersRoot)), weight)
	if err != nil {
		return fmt.Errorf("error setting cpu weight on cgroup %q: %w", constants.CgroupTalosContainersRoot, err)
	}

	if written {
		logger.Info(
			"cpu weight updated",
			zap.String("cgroup", constants.CgroupTalosContainersRoot),
			zap.Uint64("previous", previous),
			zap.Uint64("weight", weight),
		)
	}

	return nil
}
