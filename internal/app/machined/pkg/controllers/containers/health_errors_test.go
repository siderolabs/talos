// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/cosi-project/runtime/pkg/state/impl/inmem"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"

	containersctrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/containers"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/containers/probe"
	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
)

var errInjected = errors.New("injected")

// faultyRuntime is a controller runtime over a state, failing the operations it is told to.
//
// Only what the controllers under test call is implemented: anything else panics on the nil
// embedded Runtime.
type faultyRuntime struct {
	controller.Runtime

	state  state.State
	events chan controller.ReconcileEvent

	failGet     resource.Type
	failList    resource.Type
	failModify  bool
	failCleanup bool

	// modifies counts the writes attempted, and reconciled gets a value for every pass which succeeded.
	modifies   atomic.Int32
	reconciled chan struct{}
}

func newFaultyRuntime() *faultyRuntime {
	return &faultyRuntime{
		state:  state.WrapCore(inmem.NewState()),
		events: make(chan controller.ReconcileEvent, 1),

		reconciled: make(chan struct{}, 16),
	}
}

func (r *faultyRuntime) Get(ctx context.Context, ptr resource.Pointer, opts ...state.GetOption) (resource.Resource, error) {
	if ptr.Type() == r.failGet {
		return nil, errInjected
	}

	return r.state.Get(ctx, ptr, opts...)
}

func (r *faultyRuntime) List(ctx context.Context, kind resource.Kind, opts ...state.ListOption) (resource.List, error) {
	if kind.Type() == r.failList {
		return resource.List{}, errInjected
	}

	return r.state.List(ctx, kind, opts...)
}

func (r *faultyRuntime) Modify(context.Context, resource.Resource, func(resource.Resource) error, ...controller.ModifyOption) error {
	r.modifies.Add(1)

	if r.failModify {
		return errInjected
	}

	return nil
}

func (r *faultyRuntime) StartTrackingOutputs() {}

func (r *faultyRuntime) CleanupOutputs(context.Context, ...resource.Kind) error {
	if r.failCleanup {
		return errInjected
	}

	return nil
}

func (r *faultyRuntime) EventCh() <-chan controller.ReconcileEvent { return r.events }

func (r *faultyRuntime) QueueReconcile() {
	select {
	case r.events <- controller.ReconcileEvent{}:
	default:
	}
}

func (r *faultyRuntime) ResetRestartBackoff() {
	select {
	case r.reconciled <- struct{}{}:
	default:
	}
}

const faultyTestContainer = "app"

var faultyTestHealthCheck = containers.ContainerHealthCheckSpec{
	Kind:             string(config.ContainerHealthCheckKindTCP),
	Port:             80,
	Interval:         10 * time.Millisecond,
	Timeout:          10 * time.Millisecond,
	FailureThreshold: 1,
}

// seedRunningContainer creates a health-checked container with a running instance, so that every
// read of a reconcile is reached.
func seedRunningContainer(t *testing.T, st state.State) {
	t.Helper()

	ctx := t.Context()
	id := containers.InstanceID(faultyTestContainer, 0)

	spec := containers.NewContainerSpec(containers.NamespaceName, faultyTestContainer)
	spec.TypedSpec().HealthCheck = faultyTestHealthCheck
	require.NoError(t, st.Create(ctx, spec))

	instanceSpec := containers.NewContainerInstanceSpec(containers.NamespaceName, id)
	instanceSpec.TypedSpec().ContainerID = faultyTestContainer
	require.NoError(t, st.Create(ctx, instanceSpec))

	instanceStatus := containers.NewContainerInstanceStatus(containers.NamespaceName, id)
	instanceStatus.TypedSpec().ContainerID = faultyTestContainer
	instanceStatus.TypedSpec().Phase = containers.ContainerInstancePhaseRunning
	instanceStatus.TypedSpec().PID = 42
	instanceStatus.Metadata().Labels().Set(containers.ContainerSpecIdLabel, faultyTestContainer)
	require.NoError(t, st.Create(ctx, instanceStatus))
}

// gatedProvider is a probe provider whose checks pass once gate is closed.
func gatedProvider(gate <-chan struct{}) func(probe.Target) probe.Probe {
	return func(probe.Target) probe.Probe {
		return func(ctx context.Context) error {
			select {
			case <-gate:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
}

// runController runs the controller until it returns, or the context is canceled.
func runController(ctx context.Context, ctrl controller.Controller, rt *faultyRuntime, logger *zap.Logger) <-chan error {
	errCh := make(chan error, 1)

	go func() { errCh <- ctrl.Run(ctx, rt, logger) }()

	return errCh
}

func waitReconciled(t *testing.T, rt *faultyRuntime) {
	t.Helper()

	select {
	case <-rt.reconciled:
	case <-t.Context().Done():
		t.Fatal("canceled before the reconcile finished")
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for the reconcile to finish")
	}
}

func waitReturned(t *testing.T, errCh <-chan error) error {
	t.Helper()

	select {
	case err := <-errCh:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for the controller to return")

		return nil
	}
}

// TestHealthReconcileErrors covers the reads and writes of a reconcile failing: the error is
// returned, so that the controller is restarted, rather than read as nothing to probe.
func TestHealthReconcileErrors(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name    string
		fault   func(*faultyRuntime)
		wantErr string
	}{
		{
			name:    "list instance statuses",
			fault:   func(r *faultyRuntime) { r.failList = containers.ContainerInstanceStatusType },
			wantErr: "failed to list instance statuses",
		},
		{
			name:    "get instance spec",
			fault:   func(r *faultyRuntime) { r.failGet = containers.ContainerInstanceSpecType },
			wantErr: `failed to get instance spec "app-0"`,
		},
		{
			name:    "get container spec",
			fault:   func(r *faultyRuntime) { r.failGet = containers.ContainerSpecType },
			wantErr: `failed to get container spec "app"`,
		},
		{
			name:    "write outcome",
			fault:   func(r *faultyRuntime) { r.failModify = true },
			wantErr: `failed to write health status "app-0"`,
		},
		{
			name:    "clean up outputs",
			fault:   func(r *faultyRuntime) { r.failCleanup = true },
			wantErr: "failed to clean up outputs",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rt := newFaultyRuntime()
			seedRunningContainer(t, rt.state)

			gate := make(chan struct{})
			ctrl := containersctrl.NewHealthController(containersctrl.WithProbeProvider(gatedProvider(gate)))

			errCh := runController(t.Context(), ctrl, rt, zaptest.NewLogger(t))

			// A first pass starts the probe. Once the gate opens it decides, which queues the next
			// pass: that one reaches every read and write, including that of the outcome.
			rt.events <- controller.ReconcileEvent{}

			waitReconciled(t, rt)

			test.fault(rt)

			close(gate)

			err := waitReturned(t, errCh)
			assert.ErrorIs(t, err, errInjected)
			assert.ErrorContains(t, err, test.wantErr)
		})
	}
}

// TestHealthRestartStartsUndecided covers a probe started by a new Run over an outcome published by an
// earlier one: the outcome is not carried over, and the container reads pending until the first
// check decides.
func TestHealthRestartStartsUndecided(t *testing.T) {
	t.Parallel()

	rt := newFaultyRuntime()
	seedRunningContainer(t, rt.state)

	published := containers.NewContainerHealthStatus(containers.NamespaceName, containers.InstanceID(faultyTestContainer, 0))
	published.TypedSpec().Healthy = true
	require.NoError(t, rt.state.Create(t.Context(), published))

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	// Never decides by itself: whether the probe is decided is down to a carried outcome.
	ctrl := containersctrl.NewHealthController(containersctrl.WithProbeProvider(gatedProvider(nil)))

	errCh := runController(ctx, ctrl, rt, zaptest.NewLogger(t))

	rt.events <- controller.ReconcileEvent{}

	waitReconciled(t, rt)

	// Nothing is written for a probe which has not decided.
	assert.Zero(t, rt.modifies.Load())

	cancel()

	assert.NoError(t, waitReturned(t, errCh))
}

// TestHealthRunReturnsReconcileError covers Run giving up on a failed reconcile, with the default
// probe provider in place.
func TestHealthRunReturnsReconcileError(t *testing.T) {
	t.Parallel()

	rt := newFaultyRuntime()

	rt.failList = containers.ContainerInstanceStatusType
	rt.events <- controller.ReconcileEvent{}

	ctrl := containersctrl.NewHealthController()

	assert.ErrorIs(t, ctrl.Run(t.Context(), rt, zaptest.NewLogger(t)), errInjected)
}

// TestStatusHealthStatusReadError covers the health outcome of the latest instance failing to be
// read: the error is returned rather than the container reported without its health.
func TestStatusHealthStatusReadError(t *testing.T) {
	t.Parallel()

	rt := newFaultyRuntime()
	seedRunningContainer(t, rt.state)

	rt.failGet = containers.ContainerHealthStatusType
	rt.events <- controller.ReconcileEvent{}

	err := (&containersctrl.StatusController{}).Run(t.Context(), rt, zaptest.NewLogger(t))
	assert.ErrorIs(t, err, errInjected)
	assert.ErrorContains(t, err, `failed to get health status "app-0"`)
}
