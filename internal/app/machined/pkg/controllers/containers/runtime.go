// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"github.com/siderolabs/gen/xslices"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/internal/lifecycle"
	machineruntime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/app/machined/pkg/system/pid"
	"github.com/siderolabs/talos/internal/app/machined/pkg/system/runner"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	runtimeres "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/v1alpha1"
)

// containerServicePID builds the ServicePID resource ID for a container.
func containerServicePID(containerSpecID string) string {
	return constants.ContainerServicePIDPrefix + containerSpecID
}

// TaskRunner runs one container execution against a container runtime.
//
// Everything platform-specific lives behind this interface: the containerd client, the cgroup, the
// OCI spec, the signal sequence on teardown. The controller above it only orchestrates. That split
// is also what makes the controller testable without containerd.
type TaskRunner interface {
	// List returns the IDs of containers currently present in the namespace.
	//
	// Used for the orphan sweep: containerd's state is persistent, so containers can outlive the
	// process that created them.
	List(ctx context.Context) ([]string, error)

	// Remove deletes a container along with its snapshot, tolerating absence.
	Remove(ctx context.Context, id string) error

	// Run creates the container and blocks until its task exits.
	//
	// started is called once with the task PID. Canceling ctx must stop the task gracefully
	// (SIGTERM, grace period, SIGKILL) and clean up everything it created, using a context that
	// outlives the cancellation.
	Run(ctx context.Context, id string, spec containers.ContainerInstanceSpecSpec, started func(pid uint32)) (exitCode int32, err error)

	// Close releases the underlying client.
	Close() error
}

// stopAllMargin is kept from the shutdown deadline for removing the containers and releasing the barrier.
const stopAllMargin = 15 * time.Second

// RuntimeController runs container instances by interacting with the container runtime.
type RuntimeController struct {
	// Runtime provides the logging manager for container logs.
	Runtime machineruntime.Runtime

	// RunnerProvider is overridable for testing.
	RunnerProvider func() (TaskRunner, error)

	// PIDRecorder is overridable for testing.
	PIDRecorder pid.Recorder

	// BridgePortAttacher is overridable for testing.
	BridgePortAttacher func(id string, interfaces []containers.ContainerNetworkInterfaceSpec) error

	// Everything below outlives a single Run: see init.
	instances map[string]*instanceRunState
	notifyCh  notifier
	// instanceCtx parents the per-instance run goroutines.
	instanceCtx context.Context //nolint:containedctx
	taskRunner  TaskRunner
	swept       bool
	// cpuPartitionFailure is the last CPU partition failure logged: it holds until reboot.
	cpuPartitionFailure string
}

// Name implements controller.Controller interface.
func (ctrl *RuntimeController) Name() string {
	return "containers.RuntimeController"
}

// Inputs implements controller.Controller interface.
func (ctrl *RuntimeController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: containers.NamespaceName,
			Type:      containers.ContainerInstanceSpecType,
			Kind:      controller.InputStrong,
		},
		{
			Namespace: containers.NamespaceName,
			Type:      containers.ContainerSpecType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: containers.NamespaceName,
			Type:      containers.ContainerLifecycleType,
			ID:        optional.Some(containers.ContainerLifecycleID),
			Kind:      controller.InputStrong,
		},
		{
			Namespace: v1alpha1.NamespaceName,
			Type:      v1alpha1.ServiceType,
			ID:        optional.Some(criServiceID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: containers.NamespaceName,
			Type:      containers.ContainerMountStatusType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: runtimeres.NamespaceName,
			Type:      runtimeres.CPUPartitionStatusType,
			ID:        optional.Some(runtimeres.CPUPartitionStatusID),
			Kind:      controller.InputWeak,
		},
		// A recreated bridge has none of the running containers' ports until they are re-attached.
		{
			Namespace: network.NamespaceName,
			Type:      network.LinkStatusType,
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *RuntimeController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: containers.ContainerInstanceStatusType,
			Kind: controller.OutputExclusive,
		},
	}
}

// notifier wakes the main loop when an instance run ends.
//
// It is a coalescing "something changed, look again" signal: a single slot, so a pending wake-up
// already covers every change made before the loop gets to it, and a second one is redundant.
//
// It is not runtime.QueueReconcile because it is also waited on outside the main loop: stopAll waits
// on it for instances to exit, including from Run's defer once its context is canceled. Waiting on
// runtime.EventCh there would swallow input changes meant for the next reconcile.
type notifier chan struct{}

func newNotifier() notifier {
	return make(notifier, 1)
}

// notify wakes the main loop, never blocking.
//
// Blocking here would deadlock the controller's shutdown: once the main loop has returned, nothing
// drains the notifier again.
func (n notifier) notify() {
	select {
	case n <- struct{}{}:
	default:
	}
}

// instanceRunState tracks one running execution.
type instanceRunState struct {
	containerID string
	stopTimeout time.Duration

	cancel context.CancelFunc
	// done is closed once the run has finished, before the controller is woken up for it.
	done chan struct{}

	mu            sync.Mutex
	phase         containers.ContainerInstancePhase
	pid           uint32
	exitCode      int32
	err           error
	errorLastLog  string
	startedAt     time.Time
	finishedAt    time.Time
	stopRequested bool
}

func (s *instanceRunState) snapshot() containers.ContainerInstanceStatusSpec {
	s.mu.Lock()
	defer s.mu.Unlock()

	containerInstanceStatusSpec := containers.ContainerInstanceStatusSpec{
		Phase:      s.phase,
		PID:        s.pid,
		ExitCode:   s.exitCode,
		StartedAt:  s.startedAt,
		FinishedAt: s.finishedAt,
	}

	if s.err != nil {
		containerInstanceStatusSpec.Error = s.err.Error()
		containerInstanceStatusSpec.ErrorLastLog = s.errorLastLog
	}

	return containerInstanceStatusSpec
}

// setStarted marks the instance as running.
//
// pid is the PID of the container init as machined sees it, or 0 if it is not known: the container
// runs all the same.
func (s *instanceRunState) setStarted(pid uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.phase = containers.ContainerInstancePhaseRunning
	s.pid = pid
	s.startedAt = time.Now()
}

func (s *instanceRunState) setFinished(exitCode int32, err error, everStarted bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// A task that never started is a setup failure, which is a different thing from a task that ran
	// and exited: the exit code is meaningless in the first case.
	if everStarted {
		s.phase = containers.ContainerInstancePhaseTerminated
		s.exitCode = exitCode
	} else {
		s.phase = containers.ContainerInstancePhaseFailed
	}

	s.pid = 0
	s.err = err
	s.finishedAt = time.Now()

	// Only an unwrapped LastLogError is split, so a wrapped one keeps its context.
	if lastLogErr, ok := err.(*runner.LastLogError); ok {
		s.err, s.errorLastLog = lastLogErr.Err, strings.ToValidUTF8(lastLogErr.LastLog, "\uFFFD")
	}
}

func (s *instanceRunState) finished() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

// requestStop asks the task to stop, reporting whether this is the first time it has been asked.
//
// The answer only drives logging. A stop that has to be retried across passes, which is what happens
// when the cleanup after it fails, would otherwise log the same line on every one of them, long after
// the task in question is gone.
func (s *instanceRunState) requestStop() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	first := !s.stopRequested
	s.stopRequested = true

	s.cancel()

	return first
}

// Run implements controller.Controller interface.
//
//nolint:gocyclo
func (ctrl *RuntimeController) Run(ctx context.Context, runtime controller.Runtime, logger *zap.Logger) error {
	if ctrl.RunnerProvider == nil {
		ctrl.RunnerProvider = func() (TaskRunner, error) {
			return newContainerdRunner(ctrl.Runtime.Logging(), logger)
		}
	}

	if ctrl.BridgePortAttacher == nil {
		ctrl.BridgePortAttacher = attachHostVeths
	}

	if ctrl.PIDRecorder == nil {
		ctrl.PIDRecorder = func(serviceName string, servicePID int32, clearEntry bool) error {
			return pid.NewStateRecorder(ctrl.Runtime.State().V1Alpha2().Resources()).
				Record(serviceName, servicePID, clearEntry)
		}
	}

	ctrl.init(ctx)

	// Returning an error is a restart, and a restart must leave containers running.
	// A done context is the controller runtime shutting down.
	defer func() {
		if ctx.Err() == nil {
			return
		}

		ctrl.stopAll(logger, time.Time{}, nil)

		// After the instances, never before: they wait on their tasks through this client.
		ctrl.closeRunner()
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-runtime.EventCh():
		case <-ctrl.notifyCh:
		}

		criUp, err := ctrl.criIsUp(ctx, runtime)
		if err != nil {
			return err
		}

		if criUp && ctrl.taskRunner == nil {
			if ctrl.taskRunner, err = ctrl.RunnerProvider(); err != nil {
				return fmt.Errorf("failed to create task runner: %w", err)
			}

			logger.Info("connected to the container runtime, containers can now be started")
		}

		if err := ctrl.reconcile(ctx, runtime, logger); err != nil {
			return err
		}

		runtime.ResetRestartBackoff()
	}
}

// init sets up the state that has to outlive a single Run.
func (ctrl *RuntimeController) init(ctx context.Context) {
	if ctrl.instances != nil {
		return
	}

	ctrl.instances = map[string]*instanceRunState{}
	ctrl.notifyCh = newNotifier()

	// Cancellation is what stops a container, so the instances are deliberately hung off a context
	// that nothing cancels: stopping is driven explicitly instead, per instance when its spec tears
	// down and for all of them at once through the shutdown barrier. The context handed to Run is the
	// controller runtime's own, canceled when the runtime shuts down, which is after the barrier has
	// already stopped everything and too late to be a useful signal.
	ctrl.instanceCtx = context.WithoutCancel(ctx)
}

// closeRunner releases the container runtime client, if one was ever created.
func (ctrl *RuntimeController) closeRunner() {
	if ctrl.taskRunner == nil {
		return
	}

	ctrl.taskRunner.Close() //nolint:errcheck

	ctrl.taskRunner = nil
}

func (ctrl *RuntimeController) criIsUp(ctx context.Context, reader controller.Reader) (bool, error) {
	criService, err := safe.ReaderGetByID[*v1alpha1.Service](ctx, reader, criServiceID)
	if err != nil {
		if state.IsNotFoundError(err) {
			return false, nil
		}

		return false, fmt.Errorf("failed to get %q service: %w", criServiceID, err)
	}

	return criService.TypedSpec().Running && criService.TypedSpec().Healthy, nil
}

// reconcile brings the running instances in line with the instance specs.
//
// ctrl.taskRunner is nil while the container runtime is not up yet. The shutdown barrier is still
// handled in that case: the finalizer may have been taken before a controller restart, and this
// controller is the only one that releases it, so the shutdown sequence would otherwise wait out its
// whole timeout with the runtime down.
//
//nolint:gocyclo,cyclop
func (ctrl *RuntimeController) reconcile(
	ctx context.Context,
	runtime controller.Runtime,
	logger *zap.Logger,
) error {
	containerLifecycle, err := lifecycle.Read[containers.ContainerLifecycle](ctx, runtime, containers.ContainerLifecycleID)
	if err != nil {
		return err
	}

	// The barrier tearing down is the node on its way down, and it is torn down before the phase that
	// stops containerd, which is the only window in which a task can still be stopped gracefully.
	// Everything is wound down here and nothing is started again: returning before the pass below is
	// what makes that stick, since the instance specs outlive the barrier and are still PhaseRunning,
	// so the pass would start them straight back up.
	//
	// An absent barrier means the same thing. It is created by a startup task that completes before
	// the controller runtime starts, so it is not missing at boot; it goes missing only when the
	// shutdown phase destroys it, one pass after releasing it. Treating that as normal operation is
	// what previously restarted every container immediately after stopping it, leaving containers
	// running into the phase that kills containerd, and their records behind to be swept as orphans on
	// the next boot.
	if lifecycle.ShuttingDown(containerLifecycle) {
		var deadline time.Time

		if containerLifecycle != nil {
			deadline = containerLifecycle.TypedSpec().ShutdownDeadline
		}

		dependsOn, err := containerDependencies(ctx, runtime)
		if err != nil {
			// The order is best effort, but stopping is not: the shutdown deadline is already running.
			logger.Warn("failed to read container dependencies, stopping containers without ordering", zap.Error(err))

			dependsOn = nil
		}

		ctrl.stopAll(logger, deadline, dependsOn)

		return lifecycle.Reconcile(ctx, runtime, logger, containerLifecycle, ctrl.Name(), len(ctrl.instances) == 0)
	}

	if ctrl.taskRunner == nil {
		logger.Debug("waiting for the container runtime")

		return lifecycle.Reconcile(ctx, runtime, logger, containerLifecycle, ctrl.Name(), len(ctrl.instances) == 0)
	}

	cpuPartition, failure, err := runtimeres.ReadyCPUPartitionStatus(ctx, runtime)
	if err != nil {
		return err
	}

	if cpuPartition == nil {
		if failure != "" && failure != ctrl.cpuPartitionFailure {
			ctrl.cpuPartitionFailure = failure

			logger.Warn("waiting for the CPU partition policy of the boot", zap.String("error", failure))
		} else {
			logger.Debug("waiting for the CPU partition policy of the boot")
		}

		return lifecycle.Reconcile(ctx, runtime, logger, containerLifecycle, ctrl.Name(), len(ctrl.instances) == 0)
	}

	containerInstanceSpecs, err := safe.ReaderListAll[*containers.ContainerInstanceSpec](ctx, runtime)
	if err != nil {
		return fmt.Errorf("failed to list instance specs: %w", err)
	}

	// Sweep before creating anything. Instance resources are in-memory and gone after a machined
	// restart, but the container runtime's are not, so generations restart from zero and a leftover
	// container would collide with a new one of the same ID. Deleting first makes that a non-event,
	// and it only works because one controller owns both halves.
	//
	// Once per process, not per Run: a controller restart leaves the instances it started running and
	// still tracked, so there is nothing for a second sweep to find that is not still wanted. Nothing
	// below relies on a later sweep either: a removal that fails is retried by the pass itself, held
	// there by the spec's finalizer while it has one and by the instance map once it does not.
	if !ctrl.swept {
		if err := ctrl.sweepOrphans(ctx, logger, containerInstanceSpecs); err != nil {
			return err
		}

		ctrl.swept = true
	}

	runtime.StartTrackingOutputs()

	live := map[string]struct{}{}

	// Per-instance failures are collected rather than returned on the spot: one container that cannot
	// be removed must not stop the rest of this pass from starting, stopping and reporting on the
	// others. The joined error still goes back to the controller runtime, which is what retries.
	var instanceErrs error

	for containerInstanceSpec := range containerInstanceSpecs.All() {
		if err := ctrl.reconcileInstanceSpec(ctx, runtime, logger, containerInstanceSpec, live); err != nil {
			instanceErrs = errors.Join(instanceErrs, err)
		}
	}

	// Any goroutine whose spec vanished outright.
	for instanceSpecID, instanceRun := range ctrl.instances {
		if _, exists := live[instanceSpecID]; exists {
			continue
		}

		if instanceRun.requestStop() {
			logger.Info("instance spec is gone, stopping the container", zap.String("instance", instanceSpecID))
		}

		if !instanceRun.finished() {
			continue
		}

		// The tearing-down path can afford to fail here because the finalizer stays on the spec and
		// brings the next pass back to it. A vanished spec leaves nothing to hold a finalizer on, so
		// this map entry is the only remaining record that the container exists: dropping it on a
		// failure would leave the container behind with nothing left that knows about it, and no second
		// orphan sweep coming to find it either. Keeping it costs a repeated stop request on the retry,
		// which is free: the cancel is idempotent.
		if err := ctrl.taskRunner.Remove(ctx, instanceSpecID); err != nil {
			instanceErrs = errors.Join(instanceErrs, fmt.Errorf("failed to remove vanished container %q: %w", instanceSpecID, err))

			continue
		}

		delete(ctrl.instances, instanceSpecID)
	}

	if instanceErrs != nil {
		// CleanupOutputs reclaims every status not written during this pass, and a status whose write
		// failed above is one of those. Running it here would destroy the record of a generation that
		// has already run, which is the only thing stopping it from being run again.
		//
		// This also skips the barrier finalizer, which only ever delays taking it by a pass: the
		// shutdown half of it is handled above, before any of this.
		return instanceErrs
	}

	if err := safe.CleanupOutputs[*containers.ContainerInstanceStatus](ctx, runtime); err != nil {
		return fmt.Errorf("failed to clean up outputs: %w", err)
	}

	return lifecycle.Reconcile(ctx, runtime, logger, containerLifecycle, ctrl.Name(), len(ctrl.instances) == 0)
}

// reconcileInstanceSpec brings one instance in line with its spec, recording it in live if it is
// still wanted.
//
// Errors are per-instance and the caller collects them: nothing here is fatal to the pass as a whole.
//
//nolint:gocyclo
func (ctrl *RuntimeController) reconcileInstanceSpec(
	ctx context.Context,
	runtime controller.Runtime,
	logger *zap.Logger,
	containerInstanceSpec *containers.ContainerInstanceSpec,
	live map[string]struct{},
) error {
	instanceSpecID := containerInstanceSpec.Metadata().ID()

	switch containerInstanceSpec.Metadata().Phase() {
	case resource.PhaseRunning:
		live[instanceSpecID] = struct{}{}

		if !containerInstanceSpec.Metadata().Finalizers().Has(ctrl.Name()) {
			// The finalizer is the handshake with the instance controller: it will not destroy
			// this instance until the task is stopped and cleaned up.
			if err := runtime.AddFinalizer(ctx, containerInstanceSpec.Metadata(), ctrl.Name()); err != nil {
				return fmt.Errorf("failed to add finalizer on %q: %w", instanceSpecID, err)
			}
		}

		instanceRun, exists := ctrl.instances[instanceSpecID]
		if !exists {
			// A terminated instance stays PhaseRunning until the controller above decides to replace
			// it, which for a restart is only once the restart interval has elapsed. ctrl.instances
			// survives a controller restart, but not a machined one, and the status is this
			// controller's own output, so it is the record of what already ran either way.
			finished, err := ctrl.retainFinished(ctx, runtime, instanceSpecID)
			if err != nil {
				return err
			}

			if finished {
				return nil
			}

			refused, err := ctrl.refuseStale(ctx, runtime, logger, containerInstanceSpec)
			if err != nil || refused {
				return err
			}

			instanceRun = ctrl.start(logger, containerInstanceSpec)
			ctrl.instances[instanceSpecID] = instanceRun
		}

		// Best effort: failing the pass would hold back every other instance and the shutdown barrier,
		// and the next link change retries it anyway.
		if interfaces := containerInstanceSpec.TypedSpec().Network.Interfaces; len(interfaces) > 0 && !instanceRun.finished() {
			if err := ctrl.BridgePortAttacher(instanceSpecID, interfaces); err != nil {
				logger.Warn("failed to attach container interfaces to their bridges", zap.String("instance", instanceSpecID), zap.Error(err))
			}
		}

		return ctrl.writeStatus(ctx, runtime, containerInstanceSpec, instanceRun)
	case resource.PhaseTearingDown:
		instanceRun, exists := ctrl.instances[instanceSpecID]
		if exists {
			if instanceRun.requestStop() {
				logger.Info("stopping container instance", zap.String("instance", instanceSpecID))
			}

			// the task must be gone before the instance controller is allowed to destroy the resource,
			// the end of the run wakes the controller up again
			if !instanceRun.finished() {
				return ctrl.writeStatus(ctx, runtime, containerInstanceSpec, instanceRun)
			}

			delete(ctrl.instances, instanceSpecID)

			logger.Info("container instance stopped", zap.String("instance", instanceSpecID))
		}

		// A failure here leaves the finalizer in place, which is what makes the next pass come back
		// and try the removal again rather than hand a half-cleaned instance over to be destroyed.
		if err := ctrl.taskRunner.Remove(ctx, instanceSpecID); err != nil {
			return fmt.Errorf("failed to remove container %q: %w", instanceSpecID, err)
		}

		if containerInstanceSpec.Metadata().Finalizers().Has(ctrl.Name()) {
			if err := runtime.RemoveFinalizer(ctx, containerInstanceSpec.Metadata(), ctrl.Name()); err != nil {
				return fmt.Errorf("failed to remove finalizer on %q: %w", instanceSpecID, err)
			}

			logger.Debug("released the container instance for destruction", zap.String("instance", instanceSpecID))
		}
	}

	return nil
}

// stopAll stops every running instance, synchronously.
//
// Used on the way down: the caller releases the shutdown barrier once this returns, so this has to
// leave nothing running behind it.
//
// An instance is stopped once no instance of a container depending on it is running any more, so
// containers stop in the reverse order of dependsOn, and all the others concurrently. Waiting for the
// dependents ends when the instance would otherwise not be stopped by the deadline.
func (ctrl *RuntimeController) stopAll(logger *zap.Logger, deadline time.Time, dependsOn map[string][]string) {
	if deadline.IsZero() {
		deadline = time.Now().Add(constants.ContainerShutdownTimeout)
	}

	deadline = deadline.Add(-stopAllMargin)

	stopping := map[string]struct{}{}

	for {
		nextForced := ctrl.stopReady(logger, deadline, dependsOn, stopping)

		if len(ctrl.instances) == 0 {
			return
		}

		ctrl.waitForRunOrTime(nextForced)
	}
}

// refuseStale marks an instance failed instead of starting it if MountController no longer holds its
// mounts and devices.
func (ctrl *RuntimeController) refuseStale(
	ctx context.Context,
	runtime controller.Runtime,
	logger *zap.Logger,
	containerInstanceSpec *containers.ContainerInstanceSpec,
) (bool, error) {
	instanceSpec := containerInstanceSpec.TypedSpec()

	resolved, err := containers.GetResolvedMountStatus(ctx, runtime, instanceSpec.ContainerID)
	if err != nil {
		return false, err
	}

	if instanceSpec.ResolvedEqual(resolved) {
		return false, nil
	}

	logger.Info("mounts or devices changed before the container was started, not starting it",
		zap.String("instance", containerInstanceSpec.Metadata().ID()),
	)

	now := time.Now()

	if err := safe.WriterModify(ctx, runtime,
		containers.NewContainerInstanceStatus(containers.NamespaceName, containerInstanceSpec.Metadata().ID()),
		func(res *containers.ContainerInstanceStatus) error {
			res.Metadata().Labels().Set(containers.ContainerSpecIdLabel, instanceSpec.ContainerID)

			*res.TypedSpec() = containers.ContainerInstanceStatusSpec{
				ContainerID: instanceSpec.ContainerID,
				Generation:  instanceSpec.Generation,
				Phase:       containers.ContainerInstancePhaseFailed,
				Error:       "mounts or devices changed before the container was started",
				FinishedAt:  now,
				Refused:     true,
			}

			return nil
		},
	); err != nil {
		return false, fmt.Errorf("failed to write instance status %q: %w", containerInstanceSpec.Metadata().ID(), err)
	}

	return true, nil
}

// stopReady forgets the instances which have stopped, and asks those to stop which are no longer waiting
// for dependents.
//
// It returns the earliest time an instance still waiting has to be stopped regardless.
func (ctrl *RuntimeController) stopReady(
	logger *zap.Logger, deadline time.Time, dependsOn map[string][]string, stopping map[string]struct{},
) time.Time {
	var nextForced time.Time

	for instanceSpecID, instanceRun := range ctrl.instances {
		if instanceRun.finished() {
			delete(ctrl.instances, instanceSpecID)

			logger.Info("container instance stopped", zap.String("instance", instanceSpecID))

			continue
		}

		if _, ok := stopping[instanceSpecID]; ok {
			continue
		}

		forceAt := deadline.Add(-instanceRun.stopTimeout - constants.TaskKillWaitTimeout)

		if ctrl.hasRunningDependents(instanceRun, dependsOn) && time.Now().Before(forceAt) {
			if nextForced.IsZero() || forceAt.Before(nextForced) {
				nextForced = forceAt
			}

			continue
		}

		if instanceRun.requestStop() {
			logger.Info("stopping container instance", zap.String("instance", instanceSpecID))
		}

		stopping[instanceSpecID] = struct{}{}
	}

	return nextForced
}

// waitForRunOrTime waits for a run to end, or until t if it is set.
func (ctrl *RuntimeController) waitForRunOrTime(t time.Time) {
	if t.IsZero() {
		<-ctrl.notifyCh

		return
	}

	timer := time.NewTimer(time.Until(t))
	defer timer.Stop()

	select {
	case <-ctrl.notifyCh:
	case <-timer.C:
	}
}

// recordMachinedAccessPID publishes the PID of a container granted machined access, which is what the
// PID authorizer of the machined socket admits its calls by.
func (ctrl *RuntimeController) recordMachinedAccessPID(logger *zap.Logger, instanceSpecID, containerID string, taskPID uint32) {
	// A zero PID is a task whose PID is not known (it has already exited, or could not be resolved):
	// there is nothing to authorize by.
	if taskPID == 0 {
		logger.Warn("container PID is not known, its machined API calls will be denied", zap.String("instance", instanceSpecID))

		return
	}

	if err := ctrl.PIDRecorder(containerServicePID(containerID), int32(taskPID), false); err != nil { //nolint:gosec
		logger.Error("failed to record container PID", zap.String("instance", instanceSpecID), zap.Error(err))
	}
}

// containerDependencies returns the containers each container depends on, as currently configured.
func containerDependencies(ctx context.Context, r controller.Reader) (map[string][]string, error) {
	containerSpecs, err := safe.ReaderListAll[*containers.ContainerSpec](ctx, r)
	if err != nil {
		return nil, fmt.Errorf("failed to list container specs: %w", err)
	}

	dependsOn := map[string][]string{}

	for containerSpec := range containerSpecs.All() {
		dependsOn[containerSpec.Metadata().ID()] = xslices.Map(containerSpec.TypedSpec().DependsOn.Containers,
			func(dependency containers.ContainerDependencySpec) string { return dependency.Name })
	}

	return dependsOn, nil
}

// hasRunningDependents reports whether an instance of a container depending on the one of instanceRun is still running.
func (ctrl *RuntimeController) hasRunningDependents(instanceRun *instanceRunState, dependsOn map[string][]string) bool {
	for _, other := range ctrl.instances {
		if other != instanceRun && !other.finished() && slices.Contains(dependsOn[other.containerID], instanceRun.containerID) {
			return true
		}
	}

	return false
}

// retainFinished reports whether the instance already ran to completion, keeping its status if so.
//
// The status is read back rather than trusted from memory because ctrl.instances does not survive a
// controller restart, while the status, being an output, does. A caller that gets true must not start
// the instance.
func (ctrl *RuntimeController) retainFinished(ctx context.Context, runtime controller.Runtime, instanceSpecID string) (bool, error) {
	containerInstanceStatus, err := safe.ReaderGetByID[*containers.ContainerInstanceStatus](ctx, runtime, instanceSpecID)
	if err != nil {
		if state.IsNotFoundError(err) {
			return false, nil
		}

		return false, fmt.Errorf("failed to get instance status %q: %w", instanceSpecID, err)
	}

	if !containerInstanceStatus.TypedSpec().Phase.Done() {
		// Reported running, but nothing is running it: this is the interrupted case rather than the
		// finished one, so it is started again and the status corrected.
		return false, nil
	}

	previousStatusSpec := *containerInstanceStatus.TypedSpec()

	// Rewritten unchanged purely to mark it as still wanted: an output left untouched during a pass
	// is reclaimed by CleanupOutputs, and this status is the only record that this generation ran.
	if err := safe.WriterModify(ctx, runtime,
		containers.NewContainerInstanceStatus(containers.NamespaceName, instanceSpecID),
		func(res *containers.ContainerInstanceStatus) error {
			*res.TypedSpec() = previousStatusSpec
			res.Metadata().Labels().Set(containers.ContainerSpecIdLabel, previousStatusSpec.ContainerID)

			return nil
		},
	); err != nil {
		return false, fmt.Errorf("failed to retain instance status %q: %w", instanceSpecID, err)
	}

	return true, nil
}

// sweepOrphans removes containers with no corresponding instance spec.
func (ctrl *RuntimeController) sweepOrphans(
	ctx context.Context,
	logger *zap.Logger,
	containerInstanceSpecs safe.List[*containers.ContainerInstanceSpec],
) error {
	existing, err := ctrl.taskRunner.List(ctx)
	if err != nil {
		return fmt.Errorf("failed to list containers: %w", err)
	}

	wanted := map[string]struct{}{}

	for containerInstanceSpec := range containerInstanceSpecs.All() {
		wanted[containerInstanceSpec.Metadata().ID()] = struct{}{}
	}

	for _, instanceSpecID := range existing {
		if _, exists := wanted[instanceSpecID]; exists {
			continue
		}

		logger.Info("removing orphaned container", zap.String("container", instanceSpecID))

		if err := ctrl.taskRunner.Remove(ctx, instanceSpecID); err != nil {
			return fmt.Errorf("failed to remove orphaned container %q: %w", instanceSpecID, err)
		}
	}

	return nil
}

// start launches the goroutine that runs one instance to completion.
func (ctrl *RuntimeController) start(
	logger *zap.Logger,
	containerInstanceSpec *containers.ContainerInstanceSpec,
) *instanceRunState {
	instanceSpecID := containerInstanceSpec.Metadata().ID()

	instanceRun := &instanceRunState{
		containerID: containerInstanceSpec.TypedSpec().ContainerID,
		stopTimeout: cmp.Or(containerInstanceSpec.TypedSpec().StopTimeout, constants.ContainerDefaultStopTimeout),
		done:        make(chan struct{}),
		phase:       containers.ContainerInstancePhaseCreated,
	}

	// Derived from ctrl.instanceCtx, not from a Run's context: canceling this is how the task is
	// stopped, and a controller restart is not a reason to stop anything. The runner is responsible
	// for using a context that outlives the cancellation for its own teardown, or the stop sequence
	// would be canceled before it could run.
	runCtx, cancel := context.WithCancel(ctrl.instanceCtx)
	instanceRun.cancel = cancel

	containerInstanceSpecSpec := *containerInstanceSpec.TypedSpec()

	// Captured rather than read from ctrl inside the goroutine: the main loop is the only writer of
	// ctrl.taskRunner, and reading it from here would race with it.
	taskRunner := ctrl.taskRunner

	// The notifier belongs to the controller rather than to one Run for the same reason as the map it
	// wakes the loop to look at: an instance that exits just after a restart still has to reach the
	// next loop.
	notify := ctrl.notifyCh.notify

	go func() {
		var everStarted bool

		defer func() {
			if p := recover(); p != nil {
				// One bad container must not take down machined.
				instanceRun.setFinished(0, fmt.Errorf("panic: %v", p), everStarted)

				logger.Error("container run panicked", zap.Stack("stack"), zap.String("instance", instanceSpecID))
			}

			// Clearing the ServicePID from the defer covers every way the run can end, panics
			// included: once the started callback has recorded the PID, leaving it behind would
			// hand out a stale ctr-<name> -> PID mapping.
			if everStarted && containerInstanceSpecSpec.Security.MachinedAccess {
				if err := ctrl.PIDRecorder(containerServicePID(containerInstanceSpecSpec.ContainerID), 0, true); err != nil {
					logger.Error("failed to clear container PID", zap.String("instance", instanceSpecID), zap.Error(err))
				}
			}

			close(instanceRun.done)

			// Wake the controller so the terminal status is published even if nothing else changes.
			notify()
		}()

		logger.Info("starting container",
			zap.String("instance", instanceSpecID),
			zap.String("image", containerInstanceSpecSpec.Image),
		)

		exitCode, err := taskRunner.Run(runCtx, instanceSpecID, containerInstanceSpecSpec, func(taskPID uint32) {
			everStarted = true

			instanceRun.setStarted(taskPID)

			if taskPID == 0 {
				logger.Warn("container started, its PID is not known", zap.String("instance", instanceSpecID))
			} else {
				logger.Info("container started", zap.String("instance", instanceSpecID), zap.Uint32("pid", taskPID))
			}

			if containerInstanceSpecSpec.Security.MachinedAccess {
				ctrl.recordMachinedAccessPID(logger, instanceSpecID, containerInstanceSpecSpec.ContainerID, taskPID)
			}

			notify()
		})

		instanceRun.setFinished(exitCode, err, everStarted)

		switch {
		case err != nil:
			logger.Error("container run failed", zap.String("instance", instanceSpecID), zap.Error(err))
		case exitCode != 0:
			logger.Warn("container exited non-zero", zap.String("instance", instanceSpecID), zap.Int32("exitCode", exitCode))
		default:
			logger.Info("container exited", zap.String("instance", instanceSpecID))
		}
	}()

	return instanceRun
}

func (ctrl *RuntimeController) writeStatus(
	ctx context.Context,
	runtime controller.Runtime,
	containerInstanceSpec *containers.ContainerInstanceSpec,
	instanceRun *instanceRunState,
) error {
	snapshot := instanceRun.snapshot()

	if err := safe.WriterModify(ctx, runtime,
		containers.NewContainerInstanceStatus(containers.NamespaceName, containerInstanceSpec.Metadata().ID()),
		func(res *containers.ContainerInstanceStatus) error {
			instanceStatus := res.TypedSpec()

			instanceStatus.ContainerID = containerInstanceSpec.TypedSpec().ContainerID
			instanceStatus.Generation = containerInstanceSpec.TypedSpec().Generation
			instanceStatus.Phase = snapshot.Phase
			instanceStatus.PID = snapshot.PID
			instanceStatus.ExitCode = snapshot.ExitCode
			instanceStatus.Error = snapshot.Error
			instanceStatus.ErrorLastLog = snapshot.ErrorLastLog
			instanceStatus.StartedAt = snapshot.StartedAt
			instanceStatus.FinishedAt = snapshot.FinishedAt

			res.Metadata().Labels().Set(containers.ContainerSpecIdLabel, containerInstanceSpec.TypedSpec().ContainerID)

			return nil
		},
	); err != nil {
		return fmt.Errorf("failed to write instance status %q: %w", containerInstanceSpec.Metadata().ID(), err)
	}

	return nil
}
