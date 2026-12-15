// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hypervisor

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/google/uuid"
	"github.com/siderolabs/gen/optional"
	"go.uber.org/zap"
	"libvirt.org/go/libvirtxml"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/hypervisor/internal/placement"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/internal/lifecycle"
	machineruntime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	libvirtdomain "github.com/siderolabs/talos/internal/pkg/libvirt/domain"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/hypervisorhelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/hardware"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	runtimeres "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/storage"
	"github.com/siderolabs/talos/pkg/machinery/resources/v1alpha1"
)

const (
	virtqemudServiceID       = "ext-virtqemud"
	virtualMachineLogMountID = "runtime.LogPersistenceController-" + constants.LogMountPoint
)

// VirtualMachineController reconciles running transient domains with virtqemud.
type VirtualMachineController struct {
	V1Alpha1Mode machineruntime.Mode
	Open         func(context.Context) (libvirtdomain.Client, error)

	// Rejected acquisitions never reached Start. Keep failed releases distinct
	// from existing attachments across controller retries.
	rejectedVolumeHolds map[string]resource.Pointer
	// GracefulStopRetryInterval overrides defaultGracefulStopRetryInterval when set.
	GracefulStopRetryInterval time.Duration

	// shutdownRequested maps virtual machines to the stop request last delivered, asking to power
	// itself off, so that a graceful stop presses the power button once per retry interval
	// rather than once per reconciliation. An entry is dropped when the stop it stands for ends,
	// however it ends.
	//
	// Deliberately not reset per Run: this controller restarts on any error,
	// including one a different virtual machine raises on every pass, and a reset would have each
	// restart press the button again on every guest which is slow to power off or refuses to.
	shutdownRequested map[string]shutdownPress

	// mediaPending holds VMs whose guest refused to release a tray; retried with back-off.
	mediaPending map[string]mediaRetry
}

// mediaRetry records the refused medium changes of one virtual machine.
type mediaRetry struct {
	// domainXML is the definition the refusals were for; a different one is tried at once.
	domainXML string
	attempts  int
	next      time.Time
}

// due reports whether the change for domainXML may be tried at now.
func (m mediaRetry) due(domainXML string, now time.Time) bool {
	return m.domainXML != domainXML || !now.Before(m.next)
}

// shutdownPress records a power button press delivered for a stop request.
type shutdownPress struct {
	request string
	at      time.Time
}

// defaultGracefulStopRetryInterval is how long a graceful stop waits before pressing the power
// button again.
//
// A press which arrives before the guest listens for it, in firmware or early boot, is lost, and a
// guest never asked again would hold its disks until someone forces the stop.
const defaultGracefulStopRetryInterval = 30 * time.Second

// Name implements controller.Controller interface.
func (ctrl *VirtualMachineController) Name() string {
	return "hypervisor.VirtualMachineController"
}

// Inputs implements controller.Controller interface.
func (ctrl *VirtualMachineController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: block.NamespaceName,
			Type:      block.VolumeMountStatusType,
			ID:        optional.Some(virtualMachineLogMountID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: hypervisor.NamespaceName,
			Type:      hypervisor.VirtualMachineDomainSpecType,
			Kind:      controller.InputStrong,
		},
		{
			Namespace: hypervisor.NamespaceName,
			Type:      hypervisor.VirtualMachineSpecType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: hypervisor.NamespaceName,
			Type:      hypervisor.VirtualMachinePowerOverrideType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: hypervisor.NamespaceName,
			Type:      hypervisor.VirtualMachineProfileSpecType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: hypervisor.NamespaceName,
			Type:      hypervisor.CloudInitSpecType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: network.NamespaceName,
			Type:      network.LinkStatusType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: hardware.NamespaceName,
			Type:      hardware.SystemInformationType,
			ID:        optional.Some(hardware.SystemInformationID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: hardware.NamespaceName,
			Type:      hardware.NUMATopologyType,
			ID:        optional.Some(hardware.NUMATopologyID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: hypervisor.NamespaceName,
			Type:      hypervisor.VirtualMachineDomainStatusType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: storage.NamespaceName,
			Type:      storage.StoragePoolVolumeStatusType,
			Kind:      controller.InputStrong,
		},
		{
			Namespace: storage.NamespaceName,
			Type:      storage.StoragePoolStatusType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: hypervisor.NamespaceName,
			Type:      hypervisor.VirtualMachineDiskStatusType,
			Kind:      controller.InputStrong,
		},
		{
			Namespace: hypervisor.NamespaceName,
			Type:      hypervisor.CloudInitStatusType,
			Kind:      controller.InputStrong,
		},
		{
			Namespace: v1alpha1.NamespaceName,
			Type:      v1alpha1.ServiceType,
			ID:        optional.Some(virtqemudServiceID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: hypervisor.NamespaceName,
			Type:      hypervisor.VirtualMachineLifecycleType,
			ID:        optional.Some(hypervisor.VirtualMachineLifecycleID),
			Kind:      controller.InputStrong,
		},
		{
			Namespace: runtimeres.NamespaceName,
			Type:      runtimeres.CPUPartitionStatusType,
			ID:        optional.Some(runtimeres.CPUPartitionStatusID),
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *VirtualMachineController) Outputs() []controller.Output {
	return nil
}

// Run implements controller.Controller interface.
func (ctrl *VirtualMachineController) Run(ctx context.Context, runtime controller.Runtime, logger *zap.Logger) error {
	if ctrl.V1Alpha1Mode.InContainer() {
		return nil
	}

	ctrl.initState()

	// Fires when the guests still powering themselves off on the way down are destroyed instead,
	// nil while there are none.
	var force <-chan time.Time

	// Fires when the next power button press is due, nil while no stop waits on one.
	var retry <-chan time.Time

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-runtime.EventCh():
		case <-force:
		case <-retry:
		}

		forceAt, err := ctrl.reconcileWhenReady(ctx, runtime, logger)
		if err != nil {
			return err
		}

		force = fireAt(forceAt)
		retry = fireAt(ctrl.nextRetry(time.Now()))

		runtime.ResetRestartBackoff()
	}
}

// fireAt returns a channel which fires at the given time, or nil, which never fires, for the zero time.
func fireAt(at time.Time) <-chan time.Time {
	if at.IsZero() {
		return nil
	}

	return time.After(time.Until(at))
}

// initState prepares the state one Run works from.
func (ctrl *VirtualMachineController) initState() {
	if ctrl.shutdownRequested == nil {
		ctrl.shutdownRequested = map[string]shutdownPress{}
	}

	if ctrl.mediaPending == nil {
		ctrl.mediaPending = map[string]mediaRetry{}
	}
}

// mediaRetryLimit caps the back-off between medium change attempts, in retry intervals.
const mediaRetryLimit = 10

// mediaRestartAfter is how many refusals a medium change takes before the domain is replaced to
// apply it, as every medium change was before they were made live.
const mediaRestartAfter = 5

// mediaRefused records a refusal and schedules the next attempt with exponential back-off.
func (ctrl *VirtualMachineController) mediaRefused(name, domainXML string, now time.Time) {
	pending := ctrl.mediaPending[name]
	if pending.domainXML != domainXML {
		pending = mediaRetry{domainXML: domainXML}
	}

	pending.attempts++

	// Shift capped against overflow; 2^4 already exceeds mediaRetryLimit.
	interval := ctrl.gracefulStopRetryInterval()
	backoff := min(interval<<min(pending.attempts-1, 4), interval*mediaRetryLimit)

	pending.next = now.Add(backoff)
	ctrl.mediaPending[name] = pending
}

// pruneUnspecified drops the records of virtual machines which no longer have a domain spec.
func pruneUnspecified[V any](records map[string]V, known map[string]struct{}) {
	maps.DeleteFunc(records, func(name string, _ V) bool {
		_, stillSpecified := known[name]

		return !stillSpecified
	})
}

// reconcileWhenReady reconciles the domains once the daemon is up. On the way down it returns when
// the guests still powering themselves off are to be destroyed, if any are.
func (ctrl *VirtualMachineController) reconcileWhenReady(ctx context.Context, r controller.ReaderWriter, logger *zap.Logger) (time.Time, error) {
	barrier, err := lifecycle.Read[hypervisor.VirtualMachineLifecycle](ctx, r, hypervisor.VirtualMachineLifecycleID)
	if err != nil {
		return time.Time{}, err
	}

	shutdown := nodeShutdownFor(barrier)

	ready, err := virtqemudReady(ctx, r)
	if err != nil {
		return time.Time{}, err
	}

	if !ready {
		return ctrl.holdWhileDaemonDown(ctx, r, logger, barrier, shutdown)
	}

	// Held before the domains are reconciled, so that a pass failing on one spec does not leave every
	// other guest to be destroyed unasked on the way down. Never released here.
	if err = lifecycle.Reconcile(ctx, r, logger, barrier, ctrl.Name(), false); err != nil {
		return time.Time{}, err
	}

	if err = ctrl.reconcile(ctx, r, logger, shutdown); err != nil {
		if shutdown == nil {
			return time.Time{}, err
		}

		return ctrl.retryOnTheWayDown(ctx, r, logger, barrier, shutdown, err)
	}

	if err = lifecycle.Reconcile(ctx, r, logger, barrier, ctrl.Name(), shutdown.releasable()); err != nil {
		return time.Time{}, err
	}

	if shutdown == nil || shutdown.poweringOff == 0 {
		return time.Time{}, nil
	}

	return shutdown.forceAt, nil
}

// retryOnTheWayDown handles a failure to wind the domains down. It is retried here rather than
// returned: a controller restart backs off for up to a minute, which can carry the retry past the
// shutdown deadline. From the force point on nothing here can stop the guests, so the barrier is
// released and the shutdown goes on without them.
func (ctrl *VirtualMachineController) retryOnTheWayDown(
	ctx context.Context, r controller.ReaderWriter, logger *zap.Logger, barrier *hypervisor.VirtualMachineLifecycle, shutdown *nodeShutdown, err error,
) (time.Time, error) {
	if now := time.Now(); now.Before(shutdown.forceAt) {
		logger.Warn("failed to stop the guests, retrying", zap.Error(err))

		retryAt := now.Add(ctrl.gracefulStopRetryInterval())
		if retryAt.After(shutdown.forceAt) {
			retryAt = shutdown.forceAt
		}

		return retryAt, nil
	}

	if barrier != nil && barrier.Metadata().Finalizers().Has(ctrl.Name()) {
		logger.Warn("failed to stop the guests, releasing the shutdown barrier with them still there", zap.Error(err))
	}

	return time.Time{}, lifecycle.Reconcile(ctx, r, logger, barrier, ctrl.Name(), true)
}

// holdWhileDaemonDown handles the barrier while virtqemud is not ready. A claimed spec means a guest
// may still be running without the daemon, and only the daemon can stop it, so on the way down the
// barrier is held until the daemon is back or the force deadline passes. Past that deadline nothing
// here can stop the guest, so the barrier is released and the shutdown goes on without it.
func (ctrl *VirtualMachineController) holdWhileDaemonDown(
	ctx context.Context, r controller.ReaderWriter, logger *zap.Logger, barrier *hypervisor.VirtualMachineLifecycle, shutdown *nodeShutdown,
) (time.Time, error) {
	if shutdown == nil {
		return time.Time{}, lifecycle.Reconcile(ctx, r, logger, barrier, ctrl.Name(), false)
	}

	specs, err := safe.ReaderListAll[*hypervisor.VirtualMachineDomainSpec](ctx, r)
	if err != nil {
		return time.Time{}, fmt.Errorf("failed to list virtual machine domain specs: %w", err)
	}

	claimed := false

	for spec := range specs.All() {
		claimed = claimed || spec.Metadata().Finalizers().Has(ctrl.Name())
	}

	if claimed && time.Now().Before(shutdown.forceAt) {
		return shutdown.forceAt, lifecycle.Reconcile(ctx, r, logger, barrier, ctrl.Name(), false)
	}

	if claimed && barrier != nil && barrier.Metadata().Finalizers().Has(ctrl.Name()) {
		logger.Warn("virtqemud is not ready to stop the guests, releasing the shutdown barrier with them still there")
	}

	return time.Time{}, lifecycle.Reconcile(ctx, r, logger, barrier, ctrl.Name(), true)
}

// nodeShutdown is the node shutdown this controller winds the domains down for.
type nodeShutdown struct {
	// forceAt is when a guest still powering itself off is destroyed instead.
	forceAt time.Time
	// poweringOff counts the guests which were asked to power off and are still running.
	poweringOff int
}

// releasable reports whether the node is shutting down with no guest left powering itself off.
func (s *nodeShutdown) releasable() bool {
	return s != nil && s.poweringOff == 0
}

// shutdownForceMargin is kept from the shutdown deadline for destroying the domains still running
// and releasing the barrier.
const shutdownForceMargin = 30 * time.Second

// nodeShutdownStopRequest is the stop request the power button is pressed for on the way down. It
// differs from every request a spec carries, so a guest already asked to stop is asked again.
const nodeShutdownStopRequest = "node-shutdown"

// nodeShutdownFor returns the node shutdown the barrier is tearing down for, or nil while it is not.
func nodeShutdownFor(barrier *hypervisor.VirtualMachineLifecycle) *nodeShutdown {
	if !lifecycle.ShuttingDown(barrier) {
		return nil
	}

	if barrier == nil {
		return newNodeShutdown(time.Time{})
	}

	return newNodeShutdown(barrier.TypedSpec().ShutdownDeadline)
}

func newNodeShutdown(deadline time.Time) *nodeShutdown {
	if deadline.IsZero() {
		// No deadline to wait within: every domain left is destroyed.
		return &nodeShutdown{}
	}

	return &nodeShutdown{forceAt: deadline.Add(-shutdownForceMargin)}
}

func virtqemudReady(ctx context.Context, reader controller.Reader) (bool, error) {
	service, err := safe.ReaderGetByID[*v1alpha1.Service](ctx, reader, virtqemudServiceID)
	if err != nil {
		if state.IsNotFoundError(err) {
			return false, nil
		}

		return false, fmt.Errorf("get %q service: %w", virtqemudServiceID, err)
	}

	return service.TypedSpec().Running && (service.TypedSpec().Healthy || service.TypedSpec().Unknown), nil
}

//nolint:gocyclo
func (ctrl *VirtualMachineController) reconcile(ctx context.Context, r controller.ReaderWriter, logger *zap.Logger, shutdown *nodeShutdown) error {
	specs, err := safe.ReaderListAll[*hypervisor.VirtualMachineDomainSpec](ctx, r)
	if err != nil {
		return fmt.Errorf("failed to list virtual machine domain specs: %w", err)
	}

	known := make(map[string]struct{}, specs.Len())

	for spec := range specs.All() {
		known[spec.Metadata().ID()] = struct{}{}
	}

	// A virtual machine with no domain spec has no stop in flight. Swept here rather than only
	// where a stop ends, so that a spec destroyed mid-stop cannot leave a record behind which
	// would have a later stop of the same name skip its power button press and wait forever.
	pruneUnspecified(ctrl.shutdownRequested, known)
	pruneUnspecified(ctrl.mediaPending, known)

	// Seed holds require a daemon inventory even when no domain specs remain.
	logReady, err := virtualMachineLogsReady(ctx, r)
	if err != nil {
		return err
	}

	machineUUID, err := getMachineUUID(ctx, r)
	if err != nil {
		return err
	}

	client, err := ctrl.Open(ctx)
	if err != nil {
		return fmt.Errorf("waiting for QEMU daemon: %w", err)
	}
	defer client.Close()

	domains, err := client.Domains()
	if err != nil {
		return fmt.Errorf("failed to list libvirt domains: %w", err)
	}

	if err := ctrl.retryRejectedVolumeHolds(ctx, r); err != nil {
		return err
	}

	byName := make(map[string]libvirtdomain.Domain, len(domains))
	for _, domain := range domains {
		byName[domain.Name] = domain
		known[domain.Name] = struct{}{}
	}

	// Only authoritative inventory can release orphan backing holds. Failure to
	// contact the daemon says nothing about whether a guest is still reading.
	if err = ctrl.releaseOrphanHolds(ctx, r, known); err != nil {
		return err
	}

	if err := ctrl.releaseOrphanSeeds(ctx, r, byName); err != nil {
		return err
	}

	var (
		reconcileErrors error
		deferred        []*hypervisor.VirtualMachineDomainSpec
	)

	for spec := range specs.All() {
		err = ctrl.reconcileSpec(ctx, r, logger, client, machineUUID, byName, spec, logReady, shutdown, true, false)
		if errors.Is(err, libvirtdomain.ErrMediaChangeDeferred) {
			deferred = append(deferred, spec)

			continue
		}

		reconcileErrors = errors.Join(reconcileErrors, ctrl.reconciled(logger, spec, err))
	}

	// Medium changes run last, each in its own session: a timeout ends the session it runs in.
	for _, spec := range deferred {
		reconcileErrors = errors.Join(reconcileErrors,
			ctrl.changeMedia(ctx, r, logger, machineUUID, byName, spec, logReady))
	}

	return reconcileErrors
}

// changeMedia applies a deferred medium change in its own session, honoring the back-off.
func (ctrl *VirtualMachineController) changeMedia(ctx context.Context, r controller.ReaderWriter, logger *zap.Logger,
	machineUUID uuid.UUID, domains map[string]libvirtdomain.Domain, spec *hypervisor.VirtualMachineDomainSpec, logReady bool,
) error {
	name := spec.Metadata().ID()

	pending, ok := ctrl.mediaPending[name]
	if ok && !pending.due(spec.TypedSpec().DomainXML, time.Now()) {
		return nil
	}

	// A guest which never releases its tray would otherwise keep the old medium forever.
	restart := ok && pending.domainXML == spec.TypedSpec().DomainXML && pending.attempts >= mediaRestartAfter

	client, err := ctrl.Open(ctx)
	if err != nil {
		return fmt.Errorf("waiting for QEMU daemon: %w", err)
	}
	defer client.Close()

	err = ctrl.reconcileSpec(ctx, r, logger, client, machineUUID, domains, spec, logReady, nil, false, restart)

	switch {
	case err != nil:
	case restart:
		logger.Warn("restarted virtual machine to change the medium of a drive: guest did not release the tray",
			zap.String("virtual_machine", name), zap.Int("refusals", pending.attempts))
	default:
		// Only a medium change is ever deferred, so this pass applied one to the running domain.
		logger.Debug("changed the medium of a drive of a running virtual machine, without restarting it",
			zap.String("virtual_machine", name))
	}

	return ctrl.reconciled(logger, spec, err)
}

// reconciled logs conditions which retry on their own and returns any other error.
func (ctrl *VirtualMachineController) reconciled(logger *zap.Logger, spec *hypervisor.VirtualMachineDomainSpec, err error) error {
	name := spec.Metadata().ID()

	if errors.Is(err, libvirtdomain.ErrMediaChange) {
		ctrl.mediaRefused(name, spec.TypedSpec().DomainXML, time.Now())

		logger.Warn("virtual machine is waiting to change the medium of a drive",
			zap.String("virtual_machine", name), zap.Error(err))

		return nil
	}

	// Any other outcome ends the wait on the guest.
	delete(ctrl.mediaPending, name)

	switch {
	case errors.Is(err, errDiskNotReady):
		logger.Info("virtual machine is waiting for its disks",
			zap.String("virtual_machine", name), zap.Error(err))
	case placement.IsHeld(err):
		// Retried when the host NUMA topology or the definition changes.
		logger.Warn("virtual machine is held back by its host placement",
			zap.String("virtual_machine", name), zap.Error(err))
	case err != nil:
		return err
	}

	return nil
}

// The existing log persistence controller owns the LOG mount's lifetime. Observe
// it without taking a new mount hold: daemon shutdown must precede LOG teardown.
func virtualMachineLogsReady(ctx context.Context, reader controller.Reader) (bool, error) {
	mount, err := safe.ReaderGetByID[*block.VolumeMountStatus](ctx, reader, virtualMachineLogMountID)
	if state.IsNotFoundError(err) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("get virtual machine log mount: %w", err)
	}

	return mount.Metadata().Phase() == resource.PhaseRunning &&
		mount.TypedSpec().VolumeID == constants.LogVolumeID &&
		mount.TypedSpec().Target == constants.LogMountPoint &&
		!mount.TypedSpec().ReadOnly && !mount.TypedSpec().Detached, nil
}

func getMachineUUID(ctx context.Context, reader controller.Reader) (uuid.UUID, error) {
	machine, err := safe.ReaderGetByID[*hardware.SystemInformation](ctx, reader, hardware.SystemInformationID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("failed to get system information: %w", err)
	}

	return libvirtdomain.ParseMachineUUID(machine.TypedSpec().UUID)
}

func (ctrl *VirtualMachineController) reconcileSpec(ctx context.Context, r controller.ReaderWriter, logger *zap.Logger,
	client libvirtdomain.Client, machineUUID uuid.UUID, domains map[string]libvirtdomain.Domain,
	spec *hypervisor.VirtualMachineDomainSpec, logReady bool, shutdown *nodeShutdown, deferMedia, restartMedia bool,
) error {
	name := spec.Metadata().ID()
	_, exists := domains[name]
	claimed := spec.Metadata().Finalizers().Has(ctrl.Name())

	if shutdown != nil {
		return ctrl.stopForShutdown(ctx, r, logger, client, machineUUID, spec, exists, claimed, shutdown)
	}

	if spec.Metadata().Phase() != resource.PhaseRunning || spec.TypedSpec().PowerState == "stopped" {
		// Teardown is forced whatever the spec says: the definition is being withdrawn, and a guest
		// which refuses to power off would hold this controller's claim, and with it every disk, for
		// as long as it liked.
		graceful := spec.Metadata().Phase() == resource.PhaseRunning &&
			spec.TypedSpec().StopMode == hypervisorhelpers.StopModeGraceful.String()

		return ctrl.stopClaimed(ctx, r, logger, client, machineUUID, spec, exists, claimed, graceful, spec.TypedSpec().StopRequest)
	}

	if spec.TypedSpec().PowerState != hypervisorhelpers.PowerStateRunning.String() {
		return fmt.Errorf("unsupported power state %q for domain %q", spec.TypedSpec().PowerState, name)
	}

	if exists && !claimed {
		return fmt.Errorf("refusing to adopt unclaimed domain %q", name)
	}

	if !logReady {
		return nil
	}

	return ctrl.startSpec(ctx, r, client, machineUUID, spec, claimed, deferMedia, restartMedia)
}

// startSpec brings one domain up on its definition.
func (ctrl *VirtualMachineController) startSpec(ctx context.Context, r controller.ReaderWriter,
	client libvirtdomain.Client, machineUUID uuid.UUID, spec *hypervisor.VirtualMachineDomainSpec, claimed, deferMedia, restartMedia bool,
) error {
	name := spec.Metadata().ID()

	// Held before libvirt is handed the definition: a domain reads its disks from the moment it starts.
	if _, err := ctrl.holdDisks(ctx, r, name, spec.TypedSpec().Disks); err != nil {
		return err
	}

	if err := ctrl.holdSeed(ctx, r, spec); err != nil {
		return err
	}

	// Claimed before libvirt is handed the definition, so a domain this controller started is never
	// one the spec has no claim on: the claim says a domain may exist, not that one does.
	if !claimed {
		if err := r.AddFinalizer(ctx, spec.Metadata(), ctrl.Name()); err != nil {
			return fmt.Errorf("failed to claim domain spec %q: %w", name, err)
		}
	}

	if err := currentVMStartIntent(ctx, r, spec); err != nil {
		return err
	}

	// Admitted only when libvirt would create or replace the domain: an unchanged running domain
	// is never stopped because the host inventory changed under it.
	admission := libvirtdomain.WithStartAdmission(func() error {
		return checkDomainPlacement(ctx, r, name, spec.TypedSpec().DomainXML)
	})

	opts := []libvirtdomain.StartOption{admission}
	if deferMedia {
		opts = append(opts, libvirtdomain.WithDeferredMediaChange())
	}

	if restartMedia {
		opts = append(opts, libvirtdomain.WithMediaChangeRestart())
	}

	if err := client.Start(libvirtdomain.Domain{Name: name, UUID: libvirtdomain.UUID(machineUUID, name)},
		spec.TypedSpec().DomainXML, opts...); err != nil {
		return fmt.Errorf("failed to start domain %q: %w", name, err)
	}

	// Whatever was asked of the previous guest was asked of a stop which is over, so a later one
	// asks again. A guest which is still powering itself off is left alone: the press cannot be
	// recalled, and this controller cannot tell a guest which accepted it from one which refused
	// it, which is the very case an operator escapes by driving the machine back to running.
	delete(ctrl.shutdownRequested, name)

	if err := ctrl.releaseDisksExcept(ctx, r, name, spec.TypedSpec().Disks); err != nil {
		return err
	}

	return ctrl.releaseSeedsExcept(ctx, r, name, spec.TypedSpec().CloudInit)
}

// currentVMStartIntent checks the latest VM projection at the final start boundary. Directly
// authored domain specs have no VM projection and retain their existing start contract.
func currentVMStartIntent(ctx context.Context, r controller.Reader, spec *hypervisor.VirtualMachineDomainSpec) error {
	name := spec.Metadata().ID()

	vm, err := safe.ReaderGetByID[*hypervisor.VirtualMachineSpec](ctx, r, name)
	if state.IsNotFoundError(err) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("get virtual machine intent %q: %w", name, err)
	}

	pending := func() error {
		return fmt.Errorf("domain %q: definition does not match current VM intent: %w", name, errDiskNotReady)
	}

	powerState, err := effectiveVMPowerState(ctx, r, vm)
	if err != nil {
		return err
	}

	if vm.Metadata().Phase() != resource.PhaseRunning || powerState != hypervisorhelpers.PowerStateRunning.String() {
		return pending()
	}

	// A disk status can still be Ready between pool observation loss and its own
	// reconciliation. Reject new starts at the final boundary in that window.
	ready, err := writableDiskPoolsReady(ctx, r, vm.TypedSpec().Disks)
	if err != nil {
		return err
	}

	if !ready {
		return pending()
	}

	match, err := currentVMDefinitionMatches(ctx, r, spec, vm, powerState)
	if err != nil {
		return err
	}

	if !match {
		return pending()
	}

	return nil
}

func currentVMDefinitionMatches(ctx context.Context, r controller.Reader, spec *hypervisor.VirtualMachineDomainSpec,
	vm *hypervisor.VirtualMachineSpec, powerState string,
) (bool, error) {
	name := spec.Metadata().ID()

	links, err := safe.ReaderListAll[*network.LinkStatus](ctx, r)
	if err != nil {
		return false, fmt.Errorf("list links for domain %q: %w", name, err)
	}

	disks, err := listResolvedDisks(ctx, r)
	if err != nil {
		return false, err
	}

	rendered, err := renderVirtualMachineDomainWithSeed(ctx, r, name, vm.TypedSpec(), newHostLinks(links), disks)
	if err != nil {
		if isHeldBack(err) {
			return false, nil
		}

		return false, err
	}

	return matchesVMStartIntent(spec.TypedSpec(), rendered, powerState), nil
}

func effectiveVMPowerState(ctx context.Context, r controller.Reader, vm *hypervisor.VirtualMachineSpec) (string, error) {
	override, err := safe.ReaderGetByID[*hypervisor.VirtualMachinePowerOverride](ctx, r, vm.Metadata().ID())
	if state.IsNotFoundError(err) {
		return vm.TypedSpec().PowerState, nil
	}

	if err != nil {
		return "", fmt.Errorf("get virtual machine power override %q: %w", vm.Metadata().ID(), err)
	}

	return override.TypedSpec().PowerState, nil
}

func writableDiskPoolsReady(ctx context.Context, r controller.Reader, disks []hypervisor.VirtualMachineDiskSpec) (bool, error) {
	for _, disk := range disks {
		if !disk.ProvisionsVolume() && !disk.IsWritableImage() {
			continue
		}

		pool, err := safe.ReaderGetByID[*storage.StoragePoolStatus](ctx, r, disk.Pool)
		if state.IsNotFoundError(err) {
			return false, nil
		}

		if err != nil {
			return false, err
		}

		if pool.Metadata().Phase() != resource.PhaseRunning || pool.TypedSpec().Phase != storage.StoragePoolPhaseReady {
			return false, nil
		}
	}

	return true, nil
}

func matchesVMStartIntent(spec *hypervisor.VirtualMachineDomainSpecSpec, rendered renderedDomain, powerState string) bool {
	return rendered.DomainXML == spec.DomainXML && slices.Equal(rendered.Disks, spec.Disks) &&
		rendered.CloudInit == spec.CloudInit && powerState == spec.PowerState
}

// holdSeed pins the status before inspecting its pool backing or handing XML to libvirt.
func (ctrl *VirtualMachineController) holdSeed(ctx context.Context, r controller.ReaderWriter, spec *hypervisor.VirtualMachineDomainSpec) error {
	id := spec.TypedSpec().CloudInit
	if id == "" {
		return nil
	}

	name := spec.Metadata().ID()
	pending := func(reason string) error {
		return fmt.Errorf("domain %q: seed %q is %w: %s", name, id, errDiskNotReady, reason)
	}

	seed, err := safe.ReaderGetByID[*hypervisor.CloudInitStatus](ctx, r, id)
	if state.IsNotFoundError(err) {
		return pending("not published")
	}

	if err != nil {
		return err
	}

	if !seed.Metadata().Finalizers().Has(ctrl.Name()) && seed.Metadata().Phase() != resource.PhaseRunning {
		return pending("tearing down")
	}
	// Do not pin an unpublished/failed seed indefinitely while its producer needs to retire it.
	if seed.TypedSpec().Phase != hypervisor.CloudInitPhaseReady || seed.TypedSpec().VirtualMachine != name {
		return pending("status invalid or not ready")
	}

	if !seed.Metadata().Finalizers().Has(ctrl.Name()) {
		if err := r.AddFinalizer(ctx, seed.Metadata(), ctrl.Name()); err != nil {
			return fmt.Errorf("hold seed %q: %w", id, err)
		}
	}

	return ctrl.verifyHeldSeed(ctx, r, spec, seed)
}

// verifyHeldSeed checks that the held status still points to the attached pool volume.
func (ctrl *VirtualMachineController) verifyHeldSeed(ctx context.Context, r controller.Reader, spec *hypervisor.VirtualMachineDomainSpec, seed *hypervisor.CloudInitStatus) error {
	name, id := spec.Metadata().ID(), seed.Metadata().ID()
	pending := func(reason string) error {
		return fmt.Errorf("domain %q: seed %q is %w: %s", name, id, errDiskNotReady, reason)
	}

	asset := seed.TypedSpec()
	if !validHeldSeedAsset(asset, name) {
		return pending("status invalid or not ready")
	}

	pool, err := safe.ReaderGetByID[*storage.StoragePoolStatus](ctx, r, asset.Pool)
	if state.IsNotFoundError(err) {
		return pending("pool missing")
	}

	if err != nil {
		return err
	}

	if !cloudInitPoolBackingMatches(pool, asset) {
		return pending("pool backing changed or not ready")
	}

	return ctrl.verifyAttachedSeed(spec.TypedSpec().DomainXML, asset, pending)
}

// validHeldSeedAsset checks the status fields required to locate the owned ISO.
func validHeldSeedAsset(asset *hypervisor.CloudInitStatusSpec, name string) bool {
	return asset.Phase == hypervisor.CloudInitPhaseReady && asset.VirtualMachine == name && asset.Pool != "" && asset.Path != "" &&
		cloudInitAssetNameValid(asset) && asset.VolumeID != "" && asset.InputDigest != ""
}

// verifyAttachedSeed checks that the definition attaches the held pool seed read-only.
func (ctrl *VirtualMachineController) verifyAttachedSeed(domainXML string, asset *hypervisor.CloudInitStatusSpec, pending func(string) error) error {
	path, err := cloudInitObjectPath(asset)
	if err != nil {
		return pending("invalid seed path")
	}

	var domain libvirtxml.Domain
	if err := domain.Unmarshal(domainXML); err != nil {
		return pending("invalid domain XML")
	}

	for _, disk := range domain.Devices.Disks {
		if seedDiskIsAttached(disk, path) {
			return nil
		}
	}

	return pending("definition does not attach the seed read-only")
}

// seedDiskIsAttached recognizes only a read-only CD-ROM backed by the held seed.
func seedDiskIsAttached(disk libvirtxml.DomainDisk, path string) bool {
	return disk.Device == "cdrom" && disk.ReadOnly != nil && disk.Source != nil &&
		disk.Source.File != nil && disk.Source.File.File == path
}

// releaseSeedsExcept releases this VM's old seed holds after its new definition starts or stops.
func (ctrl *VirtualMachineController) releaseSeedsExcept(ctx context.Context, r controller.ReaderWriter, name, keep string) error {
	seeds, err := safe.ReaderListAll[*hypervisor.CloudInitStatus](ctx, r)
	if err != nil {
		return err
	}

	for seed := range seeds.All() {
		md := seed.Metadata()
		if seed.TypedSpec().VirtualMachine != name || md.ID() == keep || !md.Finalizers().Has(ctrl.Name()) {
			continue
		}

		if err := r.RemoveFinalizer(ctx, md, ctrl.Name()); err != nil && !state.IsNotFoundError(err) {
			return err
		}
	}

	return nil
}

// releaseOrphanSeeds drops holds when neither a domain nor a pending running spec needs them.
func (ctrl *VirtualMachineController) releaseOrphanSeeds(ctx context.Context, r controller.ReaderWriter, domains map[string]libvirtdomain.Domain) error {
	seeds, err := safe.ReaderListAll[*hypervisor.CloudInitStatus](ctx, r)
	if err != nil {
		return err
	}

	for seed := range seeds.All() {
		if !seed.Metadata().Finalizers().Has(ctrl.Name()) {
			continue
		}

		keep, err := seedHasDomainOrRunningSpec(ctx, r, domains, seed.TypedSpec().VirtualMachine, seed.Metadata().ID())
		if err != nil {
			return err
		}

		if keep {
			continue
		}

		if err := r.RemoveFinalizer(ctx, seed.Metadata(), ctrl.Name()); err != nil && !state.IsNotFoundError(err) {
			return err
		}
	}

	return nil
}

// seedHasDomainOrRunningSpec retains a hold for an existing domain or a current failed attempt.
func seedHasDomainOrRunningSpec(ctx context.Context, r controller.Reader, domains map[string]libvirtdomain.Domain, name, seedID string) (bool, error) {
	if _, exists := domains[name]; exists {
		return true, nil
	}

	spec, err := safe.ReaderGetByID[*hypervisor.VirtualMachineDomainSpec](ctx, r, name)
	if state.IsNotFoundError(err) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	if spec.Metadata().Phase() != resource.PhaseRunning || spec.TypedSpec().PowerState != hypervisorhelpers.PowerStateRunning.String() ||
		spec.TypedSpec().CloudInit != seedID {
		return false, nil
	}

	return seedMatchesCurrentVM(ctx, r, name, seedID)
}

func seedMatchesCurrentVM(ctx context.Context, r controller.Reader, name, seedID string) (bool, error) {
	vm, err := safe.ReaderGetByID[*hypervisor.VirtualMachineSpec](ctx, r, name)
	if state.IsNotFoundError(err) {
		return true, nil // Externally authored domain definition.
	}

	if err != nil {
		return false, err
	}

	powerState, err := effectiveVMPowerState(ctx, r, vm)
	if err != nil {
		return false, err
	}

	if vm.Metadata().Phase() != resource.PhaseRunning || powerState != hypervisorhelpers.PowerStateRunning.String() || vm.TypedSpec().CloudInit == nil {
		return false, nil
	}

	desired := vm.TypedSpec().CloudInit

	return hypervisor.CloudInitStatusID(name, hypervisor.CloudInitSpecSpec{
		Pool:          desired.Pool,
		MetaData:      desired.MetaData,
		UserData:      desired.UserData,
		NetworkConfig: desired.NetworkConfig,
	}) == seedID, nil
}

// holdDisks takes a hold on every disk status the definition attaches, and reports what it holds.
//
// Every disk is looked at before any is held: a hold taken for a domain which then turns out not to
// be startable is one nothing gives back while it waits.
func (ctrl *VirtualMachineController) holdDisks(
	ctx context.Context, r controller.ReaderWriter, name string, disks []string,
) ([]*hypervisor.VirtualMachineDiskStatus, error) {
	statuses := make([]*hypervisor.VirtualMachineDiskStatus, 0, len(disks))

	for _, id := range disks {
		diskStatus, err := safe.ReaderGetByID[*hypervisor.VirtualMachineDiskStatus](ctx, r, id)

		switch {
		case state.IsNotFoundError(err):
			return nil, fmt.Errorf("domain %q: disk status %q is %w: not published yet", name, id, errDiskNotReady)
		case err != nil:
			return nil, fmt.Errorf("failed to get disk status %q of domain %q: %w", id, name, err)
		}

		// One already held is one this controller is already keeping alive, whatever phase it is in.
		if !diskStatus.Metadata().Finalizers().Has(ctrl.Name()) && diskStatus.Metadata().Phase() != resource.PhaseRunning {
			return nil, fmt.Errorf("domain %q: disk status %q is %w: going away", name, id, errDiskNotReady)
		}

		statuses = append(statuses, diskStatus)
	}

	for _, diskStatus := range statuses {
		if err := ctrl.holdDisk(ctx, r, name, diskStatus); err != nil {
			return nil, err
		}
	}

	if err := ctrl.checkNotBeingReplaced(ctx, r, name, statuses); err != nil {
		return nil, err
	}

	return statuses, nil
}

// holdDisk commits both ownership links before the final mutation-marker check.
func (ctrl *VirtualMachineController) holdDisk(ctx context.Context, r controller.ReaderWriter, name string, disk *hypervisor.VirtualMachineDiskStatus) error {
	if !disk.Metadata().Finalizers().Has(ctrl.Name()) {
		if err := r.AddFinalizer(ctx, disk.Metadata(), ctrl.Name()); err != nil {
			return fmt.Errorf("failed to hold disk status %q of domain %q: %w", disk.Metadata().ID(), name, err)
		}
	}

	return ctrl.holdVolume(ctx, r, disk)
}

func (ctrl *VirtualMachineController) holdVolume(ctx context.Context, r controller.ReaderWriter, disk *hypervisor.VirtualMachineDiskStatus) (retErr error) {
	spec := disk.TypedSpec()
	if spec.Pool == "" || spec.Volume == "" {
		return nil
	}

	id := storage.StoragePoolVolumeID(spec.Pool, spec.Volume)

	volume, err := safe.ReaderGetByID[*storage.StoragePoolVolumeStatus](ctx, r, id)
	if state.IsNotFoundError(err) {
		return fmt.Errorf("volume %q is %w: not published", id, errDiskNotReady)
	}

	if err != nil {
		return err
	}

	// Separate holds let attached disks share a backing volume without early release.
	finalizer := ctrl.Name() + "/" + disk.Metadata().ID()
	if !volume.Metadata().Finalizers().Has(finalizer) {
		if volume.Metadata().Phase() != resource.PhaseRunning {
			return fmt.Errorf("volume %q is %w: going away", id, errDiskNotReady)
		}

		if err := r.AddFinalizer(ctx, volume.Metadata(), finalizer); err != nil {
			return err
		}

		metadata := volume.Metadata()

		defer func() {
			if retErr != nil {
				retErr = ctrl.releaseRejectedVolumeHold(ctx, r, metadata, finalizer, retErr)
			}
		}()
	}

	return checkHeldVolume(ctx, r, id, spec)
}

func (ctrl *VirtualMachineController) releaseRejectedVolumeHold(ctx context.Context, r controller.Writer, metadata resource.Pointer, finalizer string, cause error) error {
	if err := r.RemoveFinalizer(ctx, metadata, finalizer); err != nil && !state.IsNotFoundError(err) {
		if ctrl.rejectedVolumeHolds == nil {
			ctrl.rejectedVolumeHolds = map[string]resource.Pointer{}
		}

		ctrl.rejectedVolumeHolds[finalizer] = metadata

		return fmt.Errorf("failed to release rejected volume hold %q: %w", metadata.ID(), err)
	}

	delete(ctrl.rejectedVolumeHolds, finalizer)

	return cause
}

func (ctrl *VirtualMachineController) retryRejectedVolumeHolds(ctx context.Context, r controller.Writer) error {
	for finalizer, metadata := range ctrl.rejectedVolumeHolds {
		if err := ctrl.releaseRejectedVolumeHold(ctx, r, metadata, finalizer, nil); err != nil {
			return err
		}
	}

	return nil
}

func checkHeldVolume(ctx context.Context, r controller.Reader, id resource.ID, spec *hypervisor.VirtualMachineDiskStatusSpec) error {
	// AddFinalizer permits tearing-down resources. Validate a fresh observation
	// after acquisition, and never release a hold belonging to an existing attachment.
	volume, err := safe.ReaderGetByID[*storage.StoragePoolVolumeStatus](ctx, r, id)
	if err != nil {
		return err
	}

	if volume.Metadata().Phase() != resource.PhaseRunning || volume.TypedSpec().Phase != storage.StoragePoolVolumePhaseReady {
		return fmt.Errorf("volume %q is %w: backing unavailable", id, errDiskNotReady)
	}

	if volume.TypedSpec().Pool != spec.Pool || volume.TypedSpec().Name != spec.Volume ||
		volume.TypedSpec().Path != spec.SourcePath || volume.TypedSpec().Format != spec.Format {
		return fmt.Errorf("volume %q is %w: backing observation changed", id, errDiskNotReady)
	}

	return nil
}

// checkNotBeingReplaced refuses disks whose owned pool volume is being mutated.
// Read under the disk/volume holds: a source library is not part of the runtime
// attachment after the independent copy has been published.
func (ctrl *VirtualMachineController) checkNotBeingReplaced(
	ctx context.Context, r controller.Reader, name string, statuses []*hypervisor.VirtualMachineDiskStatus,
) error {
	for _, diskStatus := range statuses {
		if err := checkVolumeNotBeingResized(ctx, r, name, diskStatus.TypedSpec()); err != nil {
			return err
		}
	}

	return nil
}

// checkVolumeNotBeingResized checks the pool's exclusion under the caller's disk hold.
func checkVolumeNotBeingResized(ctx context.Context, r controller.Reader, name string, disk *hypervisor.VirtualMachineDiskStatusSpec) error {
	if disk.Pool == "" || disk.Volume == "" {
		return nil
	}

	pool, err := safe.ReaderGetByID[*storage.StoragePoolStatus](ctx, r, disk.Pool)
	if state.IsNotFoundError(err) {
		return fmt.Errorf("domain %q: disk %q is %w: pool status missing", name, disk.Name, errDiskNotReady)
	}

	if err != nil {
		return fmt.Errorf("get pool status for domain %q: %w", name, err)
	}

	if pool.Metadata().Finalizers().Has("storage.StoragePoolController/mutating/backing") {
		return fmt.Errorf("domain %q: disk %q is %w: pool backing is changing", name, disk.Name, errDiskNotReady)
	}

	if pool.Metadata().Finalizers().Has(storage.StoragePoolVolumeMutationFinalizer(disk.Volume)) {
		return fmt.Errorf("domain %q: disk %q is %w: volume is being resized", name, disk.Name, errDiskNotReady)
	}

	if pool.Metadata().Phase() != resource.PhaseRunning || pool.TypedSpec().Phase != storage.StoragePoolPhaseReady {
		return fmt.Errorf("domain %q: disk %q is %w: pool unavailable", name, disk.Name, errDiskNotReady)
	}

	return nil
}

// releaseHolds gives back every hold this controller has on a disk status keep does not name.
func (ctrl *VirtualMachineController) releaseHolds(
	ctx context.Context, r controller.ReaderWriter, keep func(*hypervisor.VirtualMachineDiskStatus) bool,
) error {
	diskStatuses, err := safe.ReaderListAll[*hypervisor.VirtualMachineDiskStatus](ctx, r)
	if err != nil {
		return fmt.Errorf("failed to list virtual machine disk statuses: %w", err)
	}

	for diskStatus := range diskStatuses.All() {
		md := diskStatus.Metadata()

		if !md.Finalizers().Has(ctrl.Name()) || keep(diskStatus) {
			continue
		}

		if err := r.RemoveFinalizer(ctx, md, ctrl.Name()); err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("failed to release disk status %q: %w", md.ID(), err)
		}
	}

	return ctrl.releaseVolumeHolds(ctx, r, diskStatuses, keep)
}

func (ctrl *VirtualMachineController) releaseVolumeHolds(
	ctx context.Context,
	r controller.ReaderWriter,
	disks safe.List[*hypervisor.VirtualMachineDiskStatus],
	keep func(*hypervisor.VirtualMachineDiskStatus) bool,
) error {
	statuses := map[string]*hypervisor.VirtualMachineDiskStatus{}

	for disk := range disks.All() {
		statuses[disk.Metadata().ID()] = disk
	}

	volumes, err := safe.ReaderListAll[*storage.StoragePoolVolumeStatus](ctx, r)
	if err != nil {
		return err
	}

	for volume := range volumes.All() {
		for _, finalizer := range *volume.Metadata().Finalizers() {
			if !strings.HasPrefix(finalizer, ctrl.Name()+"/") {
				continue
			}

			id := strings.TrimPrefix(finalizer, ctrl.Name()+"/")
			if disk := volumeHoldDisk(id, statuses); disk != nil && keep(disk) {
				continue
			}

			if err := r.RemoveFinalizer(ctx, volume.Metadata(), finalizer); err != nil && !state.IsNotFoundError(err) {
				return err
			}
		}
	}

	return nil
}

func volumeHoldDisk(id string, statuses map[string]*hypervisor.VirtualMachineDiskStatus) *hypervisor.VirtualMachineDiskStatus {
	if disk, present := statuses[id]; present {
		return disk
	}

	// A missing disk status still has a VM identity in its canonical ID.
	name, _, found := strings.CutLast(id, "/")
	if !found {
		return nil
	}

	disk := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, id)
	disk.TypedSpec().VirtualMachine = name

	return disk
}

// releaseDisksExcept gives back the hold on every disk status of a domain which the definition now
// running does not attach.
func (ctrl *VirtualMachineController) releaseDisksExcept(ctx context.Context, r controller.ReaderWriter, name string, keep []string) error {
	return ctrl.releaseHolds(ctx, r, func(diskStatus *hypervisor.VirtualMachineDiskStatus) bool {
		return diskStatus.TypedSpec().VirtualMachine != name || slices.Contains(keep, diskStatus.Metadata().ID())
	})
}

// releaseOrphanHolds gives back the holds left on the disks of a virtual machine which has no domain
// spec any more.
func (ctrl *VirtualMachineController) releaseOrphanHolds(ctx context.Context, r controller.ReaderWriter, known map[string]struct{}) error {
	return ctrl.releaseHolds(ctx, r, func(diskStatus *hypervisor.VirtualMachineDiskStatus) bool {
		_, stillSpecified := known[diskStatus.TypedSpec().VirtualMachine]

		return stillSpecified
	})
}

func (ctrl *VirtualMachineController) stopClaimed(
	ctx context.Context,
	r controller.ReaderWriter,
	logger *zap.Logger,
	client libvirtdomain.Client,
	machineUUID uuid.UUID,
	spec *hypervisor.VirtualMachineDomainSpec,
	exists bool,
	claimed bool,
	graceful bool,
	request string,
) error {
	name := spec.Metadata().ID()

	if exists && !claimed {
		// Not this controller's domain to remove, and it goes on reading whatever it was given.
		logger.Warn("keeping the disks of an unclaimed domain which is still there",
			zap.String("virtual_machine", name))

		return nil
	}

	if exists {
		if graceful {
			// The guest is still running and still reading its disks, so the claim and every hold
			// stay. Nothing here bounds the wait; the domain going away is what ends this stop, and
			// that arrives as a libvirt lifecycle event through VirtualMachineDomainStatus.
			//
			// That a guest powering itself off takes its domain with it is libvirt's default
			// <on_poweroff>destroy</on_poweroff>, which nothing in the rendered definition overrides.
			_, err := ctrl.askGuestToPowerOff(logger, client, machineUUID, name, request)

			return err
		}

		if err := client.Remove(libvirtdomain.Domain{Name: name, UUID: libvirtdomain.UUID(machineUUID, name)}); err != nil {
			return fmt.Errorf("failed to remove domain %q: %w", name, err)
		}
	}

	return ctrl.releaseStopped(ctx, r, spec, claimed)
}

// stopForShutdown stops a domain on the way down. The spec outlives the barrier and is still
// running, so every domain is stopped whatever the spec says. Every guest is asked to power off, as
// its stop mode describes an operator's stop request rather than the host going down. One which
// cannot be asked, or is still running as the deadline draws near, is destroyed: services cannot be
// stopped while it reads its disks.
func (ctrl *VirtualMachineController) stopForShutdown(
	ctx context.Context,
	r controller.ReaderWriter,
	logger *zap.Logger,
	client libvirtdomain.Client,
	machineUUID uuid.UUID,
	spec *hypervisor.VirtualMachineDomainSpec,
	exists bool,
	claimed bool,
	shutdown *nodeShutdown,
) error {
	if exists && claimed && time.Now().Before(shutdown.forceAt) {
		asked, err := ctrl.askGuestToPowerOff(logger, client, machineUUID, spec.Metadata().ID(), nodeShutdownStopRequest)
		if err != nil {
			// Failing the pass would leave the force timer unarmed. The attempt is recorded instead,
			// so the press is retried an interval from now rather than the guest only being
			// destroyed at the deadline.
			logger.Warn("failed to ask the guest to power off on the way down",
				zap.String("virtual_machine", spec.Metadata().ID()), zap.Error(err))

			ctrl.shutdownRequested[spec.Metadata().ID()] = shutdownPress{request: nodeShutdownStopRequest, at: time.Now()}

			asked = true
		}

		if asked {
			shutdown.poweringOff++

			return nil
		}
	}

	if exists && claimed {
		logger.Warn("destroying the guest on the way down", zap.String("virtual_machine", spec.Metadata().ID()))
	}

	return ctrl.stopClaimed(ctx, r, logger, client, machineUUID, spec, exists, claimed, false, nodeShutdownStopRequest)
}

func (ctrl *VirtualMachineController) gracefulStopRetryInterval() time.Duration {
	if ctrl.GracefulStopRetryInterval > 0 {
		return ctrl.GracefulStopRetryInterval
	}

	return defaultGracefulStopRetryInterval
}

// nextPress returns when the next power button press is due, or the zero time if no stop waits on
// one.
//
// The wake-up is timed from the last press rather than taken from a fixed ticker: a ticker running
// on its own phase lands a hair short of the interval after each press it triggers, so the
// throttle in askGuestToPowerOff skips every other tick. A press already due which the reconcile
// just done did not deliver, such as one held back while virtqemud is down, is retried an interval
// from now rather than at once, which would spin.
func (ctrl *VirtualMachineController) nextPress(now time.Time) time.Time {
	interval := ctrl.gracefulStopRetryInterval()

	var next time.Time

	for _, press := range ctrl.shutdownRequested {
		due := press.at.Add(interval)
		if !due.After(now) {
			due = now.Add(interval)
		}

		if next.IsZero() || due.Before(next) {
			next = due
		}
	}

	return next
}

// nextRetry returns when the next power button press or refused medium change is due again, or the
// zero time while neither waits.
func (ctrl *VirtualMachineController) nextRetry(now time.Time) time.Time {
	next := ctrl.nextPress(now)

	for _, pending := range ctrl.mediaPending {
		due := pending.next
		if !due.After(now) {
			due = now.Add(ctrl.gracefulStopRetryInterval())
		}

		if next.IsZero() || due.Before(next) {
			next = due
		}
	}

	return next
}

// askGuestToPowerOff presses the virtual power button, again only once the retry interval has
// passed since the last press for the same stop: the request is delivered rather than obeyed,
// and asking every reconcile would say nothing new. It reports false for a guest which cannot be
// asked at all.
func (ctrl *VirtualMachineController) askGuestToPowerOff(
	logger *zap.Logger, client libvirtdomain.Client, machineUUID uuid.UUID, name, request string,
) (bool, error) {
	if previous, asked := ctrl.shutdownRequested[name]; asked && previous.request == request &&
		time.Since(previous.at) < ctrl.gracefulStopRetryInterval() {
		return true, nil
	}

	if err := client.Shutdown(libvirtdomain.Domain{Name: name, UUID: libvirtdomain.UUID(machineUUID, name)}); err != nil {
		if errors.Is(err, libvirtdomain.ErrDomainNotRunning) {
			// A paused guest cannot be asked anything. Nothing was delivered; the attempt is still
			// recorded so the retry interval, rather than every reconcile, asks again.
			ctrl.shutdownRequested[name] = shutdownPress{request: request, at: time.Now()}

			logger.Warn("guest cannot be asked to power off", zap.String("virtual_machine", name), zap.Error(err))

			return false, nil
		}

		return false, fmt.Errorf("failed to ask domain %q to power off: %w", name, err)
	}

	// Recorded only once libvirt has taken the request, so an ask which failed is asked again.
	ctrl.shutdownRequested[name] = shutdownPress{request: request, at: time.Now()}

	logger.Info("asked the guest to power itself off", zap.String("virtual_machine", name))

	return true, nil
}

// releaseStopped gives back everything a domain which is gone was holding.
func (ctrl *VirtualMachineController) releaseStopped(
	ctx context.Context, r controller.ReaderWriter, spec *hypervisor.VirtualMachineDomainSpec, claimed bool,
) error {
	name := spec.Metadata().ID()

	// The domain is gone, so whichever way this stop ended, it has ended.
	delete(ctrl.shutdownRequested, name)

	// No domain of this virtual machine reads a disk any more. Released even when the spec was never
	// claimed: a start refused before the claim leaves holds behind no claim.
	if err := ctrl.releaseDisksExcept(ctx, r, name, nil); err != nil {
		return err
	}

	if err := ctrl.releaseSeedsExcept(ctx, r, name, ""); err != nil {
		return err
	}

	if !claimed {
		return nil
	}

	if err := r.RemoveFinalizer(ctx, spec.Metadata(), ctrl.Name()); err != nil {
		return fmt.Errorf("failed to release domain spec %q: %w", name, err)
	}

	return nil
}
