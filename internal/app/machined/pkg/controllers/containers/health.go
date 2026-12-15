// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers

import (
	"context"
	"fmt"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/containers/probe"
	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
)

// HealthController runs the configured health checks against running container instances.
//
// It only observes: the outcome is published as ContainerHealthStatus, which StatusController folds
// into the container's health. A failing check never stops or restarts anything.
type HealthController struct {
	probeProvider func(probe.Target) probe.Probe

	probes map[string]*probe.Run
}

// HealthControllerOption customizes a HealthController.
type HealthControllerOption func(*HealthController)

// WithProbeProvider overrides how the controller builds the probe of a target; used for testing.
func WithProbeProvider(provider func(probe.Target) probe.Probe) HealthControllerOption {
	return func(ctrl *HealthController) {
		ctrl.probeProvider = provider
	}
}

// NewHealthController creates a HealthController.
func NewHealthController(opts ...HealthControllerOption) *HealthController {
	ctrl := &HealthController{
		probeProvider: probe.New,
	}

	for _, opt := range opts {
		opt(ctrl)
	}

	return ctrl
}

// Name implements controller.Controller interface.
func (ctrl *HealthController) Name() string {
	return "containers.HealthController"
}

// Inputs implements controller.Controller interface.
func (ctrl *HealthController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: containers.NamespaceName,
			Type:      containers.ContainerSpecType,
			Kind:      controller.InputWeak,
		},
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
func (ctrl *HealthController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: containers.ContainerHealthStatusType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
func (ctrl *HealthController) Run(ctx context.Context, runtime controller.Runtime, logger *zap.Logger) error {
	if ctrl.probeProvider == nil {
		ctrl.probeProvider = probe.New
	}

	ctrl.probes = map[string]*probe.Run{}

	// Probes and their outcomes do not outlive a Run: after a restart, a container reads pending
	// until its first check decides.
	defer func() {
		for id, run := range ctrl.probes {
			run.Stop()

			delete(ctrl.probes, id)
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-runtime.EventCh():
		}

		if err := ctrl.reconcile(ctx, runtime, logger); err != nil {
			return err
		}

		runtime.ResetRestartBackoff()
	}
}

// reconcile starts and stops probes to match the running instances, and publishes their outcomes.
func (ctrl *HealthController) reconcile(ctx context.Context, runtime controller.Runtime, logger *zap.Logger) error {
	desired, err := ctrl.desiredTargets(ctx, runtime)
	if err != nil {
		return err
	}

	// Replaced probes whose outcome the probe replacing them carries on from.
	replaced := map[string]*probe.Run{}

	for id, run := range ctrl.probes {
		target, ok := desired[id]
		if ok && target == run.Target() {
			continue
		}

		run.Stop()

		delete(ctrl.probes, id)

		// The outcome stands if only the schedule changed.
		if ok && run.Target().HealthCheck.SameCheck(target.HealthCheck) {
			replaced[id] = run
		}
	}

	for id, target := range desired {
		if _, running := ctrl.probes[id]; running {
			continue
		}

		ctrl.probes[id] = probe.Start(logger.With(zap.String("instance", id)), target, ctrl.probeProvider, replaced[id], runtime.QueueReconcile)
	}

	return ctrl.publish(ctx, runtime)
}

// publish writes the outcome of every decided probe, and removes the outcomes of stopped ones.
func (ctrl *HealthController) publish(ctx context.Context, runtime controller.Runtime) error {
	runtime.StartTrackingOutputs()

	for id, run := range ctrl.probes {
		result, ok := run.Result()
		if !ok {
			// No check has decided yet: no resource, which reads as pending.
			continue
		}

		containerID := run.Target().ContainerID

		if err := safe.WriterModify(ctx, runtime,
			containers.NewContainerHealthStatus(containers.NamespaceName, id),
			func(res *containers.ContainerHealthStatus) error {
				*res.TypedSpec() = result

				res.Metadata().Labels().Set(containers.ContainerSpecIdLabel, containerID)

				return nil
			},
		); err != nil {
			return fmt.Errorf("failed to write health status %q: %w", id, err)
		}
	}

	if err := safe.CleanupOutputs[*containers.ContainerHealthStatus](ctx, runtime); err != nil {
		return fmt.Errorf("failed to clean up outputs: %w", err)
	}

	return nil
}

// desiredTargets returns the probes which should be running, keyed by instance ID: one per running
// task whose container has a health check, even if its PID is not known, so that the failure is
// reported rather than the container left pending.
func (ctrl *HealthController) desiredTargets(ctx context.Context, reader controller.Reader) (map[string]probe.Target, error) {
	instanceStatuses, err := safe.ReaderListAll[*containers.ContainerInstanceStatus](ctx, reader)
	if err != nil {
		return nil, fmt.Errorf("failed to list instance statuses: %w", err)
	}

	desired := map[string]probe.Target{}

	for instanceStatus := range instanceStatuses.All() {
		target, ok, err := ctrl.desiredTarget(ctx, reader, instanceStatus)
		if err != nil {
			return nil, err
		}

		if ok {
			desired[instanceStatus.Metadata().ID()] = target
		}
	}

	return desired, nil
}

// desiredTarget returns the probe which should be running for an instance, if any.
func (ctrl *HealthController) desiredTarget(
	ctx context.Context, reader controller.Reader, instanceStatus *containers.ContainerInstanceStatus,
) (probe.Target, bool, error) {
	id := instanceStatus.Metadata().ID()
	status := instanceStatus.TypedSpec()

	if status.Phase != containers.ContainerInstancePhaseRunning {
		return probe.Target{}, false, nil
	}

	instanceSpec, err := safe.ReaderGetByID[*containers.ContainerInstanceSpec](ctx, reader, id)
	if err != nil {
		if state.IsNotFoundError(err) {
			return probe.Target{}, false, nil
		}

		return probe.Target{}, false, fmt.Errorf("failed to get instance spec %q: %w", id, err)
	}

	if instanceSpec.Metadata().Phase() == resource.PhaseTearingDown {
		return probe.Target{}, false, nil
	}

	containerSpec, err := safe.ReaderGetByID[*containers.ContainerSpec](ctx, reader, status.ContainerID)
	if err != nil {
		if state.IsNotFoundError(err) {
			return probe.Target{}, false, nil
		}

		return probe.Target{}, false, fmt.Errorf("failed to get container spec %q: %w", status.ContainerID, err)
	}

	healthCheck := containerSpec.TypedSpec().HealthCheck
	if !healthCheck.Enabled() {
		return probe.Target{}, false, nil
	}

	return probe.Target{
		ContainerID: status.ContainerID,
		PID:         status.PID,
		HostNetwork: instanceSpec.TypedSpec().Network.HostNetwork,
		HealthCheck: healthCheck,
	}, true, nil
}
