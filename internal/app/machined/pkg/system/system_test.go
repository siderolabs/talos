// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package system_test

import (
	"context"
	"errors"
	"log"
	"sync"
	"testing"
	"time"

	"github.com/siderolabs/go-retry/retry"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"golang.org/x/sync/errgroup"

	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime/logging"
	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime/v1alpha1"
	"github.com/siderolabs/talos/internal/app/machined/pkg/system"
	"github.com/siderolabs/talos/internal/app/machined/pkg/system/events"
	"github.com/siderolabs/talos/internal/app/machined/pkg/system/runner"
)

var (
	onceRuntime    sync.Once
	runtimeRuntime runtime.Runtime
)

func newRuntime(t *testing.T) runtime.Runtime {
	onceRuntime.Do(func() {
		e := v1alpha1.NewEvents(1000, 10)

		t.Setenv("PLATFORM", "container")

		s, err := v1alpha1.NewState()
		require.NoError(t, err)

		l := logging.NewCircularBufferLoggingManager(log.New(t.Output(), "fallback logger: ", log.Flags()))

		runtimeRuntime = v1alpha1.NewRuntime(s, e, l)
	})

	return runtimeRuntime
}

type SystemServicesSuite struct {
	suite.Suite
}

func (suite *SystemServicesSuite) TestStartShutdown() {
	system.Services(newRuntime(suite.T())).LoadAndStart(
		&MockService{name: "containerd"},
		&MockService{name: "trustd", dependencies: []string{"containerd"}},
		&MockService{name: "machined", dependencies: []string{"containerd", "trustd"}},
	)
	time.Sleep(10 * time.Millisecond)

	suite.Require().NoError(system.Services(nil).Unload(context.Background(), "trustd", "notrunning"))
}

func (suite *SystemServicesSuite) TestStartStop() {
	system.Services(newRuntime(suite.T())).LoadAndStart(
		&MockService{name: "yolo"},
	)

	time.Sleep(10 * time.Millisecond)

	err := system.Services(nil).Stop(
		context.TODO(), "yolo",
	)
	suite.Assert().NoError(err)
}

func (suite *SystemServicesSuite) TestStopWithRevDeps() {
	system.Services(newRuntime(suite.T())).LoadAndStart(
		&MockService{name: "cri"},
		&MockService{name: "networkd", dependencies: []string{"cri"}},
		&MockService{name: "vland", dependencies: []string{"networkd"}},
	)
	time.Sleep(10 * time.Millisecond)

	// stopping cri should stop all services
	suite.Require().NoError(system.Services(newRuntime(suite.T())).StopWithRevDepenencies(context.Background(), "cri"))

	// no services should be running
	for _, name := range []string{"cri", "networkd", "vland"} {
		svc, running, err := system.Services(nil).IsRunning(name)
		suite.Require().NoError(err)
		suite.Assert().NotNil(svc)
		suite.Assert().False(running)
	}

	system.Services(nil).Shutdown(context.TODO())
}

func serviceState(id string) string {
	for _, svcRunner := range system.Services(nil).List() {
		if proto := svcRunner.AsProto(); proto.Id == id {
			return proto.State
		}
	}

	return ""
}

// TestStopDuringCondition verifies that stopping a service while it is still
// waiting on its start condition is treated as a clean stop, and doesn't leave
// the service stuck in the Failed state (regression test).
func (suite *SystemServicesSuite) TestStopDuringCondition() {
	cond := NewMockCondition("test condition")

	system.Services(newRuntime(suite.T())).LoadAndStart(
		&MockService{name: "stopcond", condition: cond},
	)

	// wait until the service is waiting on the condition
	suite.Require().NoError(retry.Constant(time.Minute, retry.WithUnits(10*time.Millisecond)).Retry(func() error {
		if state := serviceState("stopcond"); state != events.StateWaiting.String() {
			return retry.ExpectedErrorf("service should be waiting, got %q", state)
		}

		return nil
	}))

	// stopping the service while it waits on the condition should be a clean
	// stop, not a failure (it used to stick in StateFailed)
	suite.Require().NoError(system.Services(nil).Stop(context.Background(), "stopcond"))

	suite.Assert().Equal(events.StateFinished.String(), serviceState("stopcond"))
}

// TestStartAfterStopFailed verifies that stopping a service which has already failed
// doesn't stop the service when it is started the next time (regression test).
func (suite *SystemServicesSuite) TestStartAfterStopFailed() {
	svc := &MockService{name: "stopfailed", preError: errors.New("pre failed")}

	system.Services(newRuntime(suite.T())).LoadAndStart(svc)

	waitForState := func(expected events.ServiceState) {
		suite.Require().NoError(retry.Constant(time.Minute, retry.WithUnits(10*time.Millisecond)).Retry(func() error {
			if state := serviceState("stopfailed"); state != expected.String() {
				return retry.ExpectedErrorf("service should be %s, got %q", expected, state)
			}

			return nil
		}))
	}

	waitForState(events.StateFailed)

	// the service is not running, so there is nothing to stop
	suite.Require().NoError(system.Services(nil).Stop(context.Background(), "stopfailed"))

	state, err := system.Services(nil).GetState("stopfailed")
	suite.Require().NoError(err)
	suite.Assert().Equal(events.StateFailed, state)

	// the failure is fixed, and the service is started again
	svc.preError = nil

	suite.Require().NoError(system.Services(nil).Start("stopfailed"))

	waitForState(events.StateRunning)

	// the service keeps running
	time.Sleep(100 * time.Millisecond)

	suite.Assert().Equal(events.StateRunning.String(), serviceState("stopfailed"))

	suite.Require().NoError(system.Services(nil).Stop(context.Background(), "stopfailed"))
}

// TestStopBeforeStart verifies that stopping a service which is loaded, but not started yet
// doesn't block, and doesn't affect the following start (regression test).
func TestStopBeforeStart(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	services := system.NewServices(newRuntime(t))
	t.Cleanup(func() { services.Shutdown(context.Background()) })

	services.Load(&MockService{name: "notstarted"})

	// there is nothing to stop yet
	require.NoError(t, services.Stop(ctx, "notstarted"))

	waitForServiceState(t, services, "notstarted", events.StateInitialized)

	require.NoError(t, services.Start("notstarted"))

	waitForServiceState(t, services, "notstarted", events.StateRunning)

	// the service keeps running
	time.Sleep(100 * time.Millisecond)

	waitForServiceState(t, services, "notstarted", events.StateRunning)

	require.NoError(t, services.Stop(ctx, "notstarted"))

	waitForServiceState(t, services, "notstarted", events.StateFinished)
}

// TestStopWithRevDepsNotStarted verifies that a reverse dependency which was never started
// doesn't delay stopping the service (regression test).
func TestStopWithRevDepsNotStarted(t *testing.T) {
	// less than the time to wait for the reverse dependencies
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	services := system.NewServices(newRuntime(t))
	t.Cleanup(func() { services.Shutdown(context.Background()) })

	services.LoadAndStart(&MockService{name: "base"})
	services.Load(&MockService{name: "dependent", dependencies: []string{"base"}})

	waitForServiceState(t, services, "base", events.StateRunning)

	require.NoError(t, services.StopWithRevDepenencies(ctx, "base"))

	waitForServiceState(t, services, "base", events.StateFinished)
	waitForServiceState(t, services, "dependent", events.StateInitialized)
}

// slowStopRunner reports that it was asked to stop, and stops only when it is allowed to.
type slowStopRunner struct {
	MockRunner

	stoppingCh chan struct{}
	allowCh    chan struct{}
}

func (r *slowStopRunner) Run(ctx context.Context, eventSink events.Recorder, onStart runner.OnStart) (runner.Status, error) {
	status, err := r.MockRunner.Run(ctx, eventSink, onStart)

	close(r.stoppingCh)
	<-r.allowCh

	return status, err
}

// TestStopServiceExitedAndRestarted verifies that Stop doesn't block on a service which exits on its own before it is
// asked to stop, and is started again while the other services are still being stopped (regression test).
func TestStopServiceExitedAndRestarted(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	services := system.NewServices(newRuntime(t))
	t.Cleanup(func() { services.Shutdown(context.Background()) })

	newSlowStopRunner := func() (*slowStopRunner, func()) {
		r := &slowStopRunner{
			stoppingCh: make(chan struct{}),
			allowCh:    make(chan struct{}),
		}

		allow := sync.OnceFunc(func() { close(r.allowCh) })
		t.Cleanup(allow)

		return r, allow
	}

	exitCh := make(chan error)
	dependentRunner, allowDependent := newSlowStopRunner()
	otherDependentRunner, allowOtherDependent := newSlowStopRunner()

	services.LoadAndStart(
		&MockService{name: "base", runner: &MockRunner{exitCh: exitCh}},
		&MockService{name: "dependent", dependencies: []string{"base"}, runner: dependentRunner},
		&MockService{name: "other"},
		&MockService{name: "other-dependent", dependencies: []string{"other"}, runner: otherDependentRunner},
	)

	waitForServiceState(t, services, "dependent", events.StateRunning)
	waitForServiceState(t, services, "other-dependent", events.StateRunning)

	errCh := make(chan error, 1)

	go func() { errCh <- services.StopWithRevDepenencies(ctx, "base", "other") }()

	<-dependentRunner.stoppingCh
	<-otherDependentRunner.stoppingCh

	// the dependent is still stopping, so the base service is not asked to stop yet
	exitCh <- errors.New("exited")

	waitForServiceState(t, services, "base", events.StateFailed)

	// now it is the turn of the base service to be stopped, but it is not running
	allowDependent()
	waitForServiceState(t, services, "dependent", events.StateFinished)
	time.Sleep(100 * time.Millisecond)

	require.NoError(t, services.Start("base"))

	waitForServiceState(t, services, "base", events.StateRunning)

	allowOtherDependent()

	require.NoError(t, <-errCh)
}

// TestStopStartRace verifies that Stop never blocks, no matter how it is interleaved with Start.
func TestStopStartRace(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	services := system.NewServices(newRuntime(t))
	t.Cleanup(func() { services.Shutdown(context.Background()) })

	services.Load(&MockService{name: "racy"})

	for range 200 {
		var eg errgroup.Group

		eg.Go(func() error { return services.Stop(ctx, "racy") })
		eg.Go(func() error { return services.Start("racy") })
		eg.Go(func() error { return services.Stop(ctx, "racy") })

		require.NoError(t, eg.Wait())
	}

	require.NoError(t, services.Stop(ctx, "racy"))

	_, running, err := services.IsRunning("racy")
	require.NoError(t, err)
	require.False(t, running)
}

func TestSystemServicesSuite(t *testing.T) {
	suite.Run(t, new(SystemServicesSuite))
}
