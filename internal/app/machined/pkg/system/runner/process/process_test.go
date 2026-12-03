// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package process_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/siderolabs/go-cmd/pkg/cmd/proc/reaper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"go.uber.org/goleak"

	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime/logging"
	"github.com/siderolabs/talos/internal/app/machined/pkg/system/events"
	"github.com/siderolabs/talos/internal/app/machined/pkg/system/runner"
	"github.com/siderolabs/talos/internal/app/machined/pkg/system/runner/process"
	"github.com/siderolabs/talos/internal/app/machined/pkg/system/runner/restart"
	"github.com/siderolabs/talos/internal/pkg/selinux/selabel"
)

// assertRunSucceeds runs the runner to completion and asserts it ended cleanly.
func (suite *ProcessSuite) assertRunSucceeds(r runner.Runner, onStart runner.OnStart) {
	_, err := r.Run(context.Background(), MockEventSink(suite.T()), onStart)

	suite.Assert().NoError(err)
}

func MockEventSink(t *testing.T) func(state events.ServiceState, message string, args ...any) {
	return func(state events.ServiceState, message string, args ...any) {
		t.Logf("state %s: %s", state, fmt.Sprintf(message, args...))
	}
}

// runningEventSink logs like MockEventSink, and closes running once the runner reports the process
// as running.
//
// The runner applies the process properties (priority, IO priority, scheduling policy) only after
// the process is launched, so the process can be observed before they are in place: the running
// state is reported once they are.
func runningEventSink(t *testing.T, running chan<- struct{}) func(state events.ServiceState, message string, args ...any) {
	var once sync.Once

	sink := MockEventSink(t)

	return func(state events.ServiceState, message string, args ...any) {
		sink(state, message, args...)

		if state == events.StateRunning {
			once.Do(func() { close(running) })
		}
	}
}

// waitRunning waits for runningEventSink to see the process running.
func (suite *ProcessSuite) waitRunning(running <-chan struct{}) {
	select {
	case <-running:
	case <-time.After(5 * time.Second):
		suite.Require().FailNow("timed out waiting for the process to be reported as running")
	}
}

type ProcessSuite struct {
	suite.Suite

	tmpDir    string
	runReaper bool

	loggingManager runtime.LoggingManager
}

func (suite *ProcessSuite) SetupSuite() {
	suite.tmpDir = suite.T().TempDir()

	suite.loggingManager = logging.NewFileLoggingManager(suite.tmpDir)

	if suite.runReaper {
		reaper.Run()
	}
}

func (suite *ProcessSuite) TearDownSuite() {
	if suite.runReaper {
		reaper.Shutdown()
	}
}

func (suite *ProcessSuite) TestRunSuccess() {
	r := process.NewRunner(false, &runner.Args{
		ID:          "test",
		ProcessArgs: []string{"/bin/bash", "-c", "exit 0"},
	}, runner.WithLoggingManager(suite.loggingManager))

	suite.Assert().NoError(r.Open())

	defer func() { suite.Assert().NoError(r.Close()) }()

	suite.assertRunSucceeds(r, nil)
}

func (suite *ProcessSuite) TestRunLogs() {
	r := process.NewRunner(false, &runner.Args{
		ID:          "logtest",
		ProcessArgs: []string{"/bin/bash", "-c", "echo -n \"Test 1\nTest 2\n\""},
	}, runner.WithLoggingManager(suite.loggingManager))

	suite.Assert().NoError(r.Open())

	defer func() { suite.Assert().NoError(r.Close()) }()

	suite.assertRunSucceeds(r, nil)

	// the log file is written asynchronously, so we need to wait a bit
	suite.EventuallyWithT(func(collect *assert.CollectT) {
		asrt := assert.New(collect)

		logContents, err := os.ReadFile(filepath.Join(suite.tmpDir, "logtest.log"))
		asrt.NoError(err)

		asrt.Equal([]byte("Test 1\nTest 2\n"), logContents)
	}, time.Second, 10*time.Millisecond)
}

func (suite *ProcessSuite) TestRunRestartFailed() {
	testFile := filepath.Join(suite.tmpDir, "talos-test")
	//nolint:errcheck
	_ = os.Remove(testFile)

	r := restart.New(process.NewRunner(false, &runner.Args{
		ID:          "restarter",
		ProcessArgs: []string{"/bin/bash", "-c", "echo \"ran\"; test -f " + testFile},
	}, runner.WithLoggingManager(suite.loggingManager)), restart.WithType(restart.UntilSuccess), restart.WithRestartInterval(time.Millisecond))

	suite.Assert().NoError(r.Open())

	defer func() { suite.Assert().NoError(r.Close()) }()

	var wg sync.WaitGroup

	wg.Go(func() {
		suite.assertRunSucceeds(r, nil)
	})

	fetchLog := func() []byte {
		logFile, err := os.Open(filepath.Join(suite.tmpDir, "restarter.log"))
		suite.Assert().NoError(err)

		//nolint:errcheck
		defer logFile.Close()

		logContents, err := io.ReadAll(logFile)
		suite.Assert().NoError(err)

		return logContents
	}

	for range 20 {
		time.Sleep(100 * time.Millisecond)

		if len(fetchLog()) > 20 {
			break
		}
	}

	f, err := os.Create(testFile)
	suite.Assert().NoError(err)
	suite.Assert().NoError(f.Close())

	wg.Wait()

	suite.Assert().GreaterOrEqual(len(fetchLog()), 20, fetchLog())
}

func (suite *ProcessSuite) TestStopFailingAndRestarting() {
	testFile := filepath.Join(suite.tmpDir, "talos-test")
	//nolint:errcheck
	_ = os.Remove(testFile)

	r := restart.New(process.NewRunner(false, &runner.Args{
		ID:          "endless",
		ProcessArgs: []string{"/bin/bash", "-c", "test -f " + testFile},
	}, runner.WithLoggingManager(suite.loggingManager)), restart.WithType(restart.Forever), restart.WithRestartInterval(5*time.Millisecond))

	suite.Assert().NoError(r.Open())

	defer func() { suite.Assert().NoError(r.Close()) }()

	runCtx, runCancel := context.WithCancel(context.Background())
	defer runCancel()

	done := make(chan error, 1)

	go func() {
		_, runErr := r.Run(runCtx, MockEventSink(suite.T()), nil)

		done <- runErr
	}()

	time.Sleep(40 * time.Millisecond)

	select {
	case <-done:
		suite.Assert().Fail("task should be running")

		return
	default:
	}

	f, err := os.Create(testFile)
	suite.Assert().NoError(err)
	suite.Assert().NoError(f.Close())

	time.Sleep(40 * time.Millisecond)

	select {
	case <-done:
		suite.Assert().Fail("task should be running")

		return
	default:
	}

	runCancel()
	<-done
}

// TestStopAfterReaped stops the runner after the reaper has already reaped the process: the runner
// then gets a PID-based process handle, which it signals while the waiter releases it.
//
// The runner signals only when it sees the cancellation before the exit, which is not ordered, so
// stop it several times.
func (suite *ProcessSuite) TestStopAfterReaped() {
	if !suite.runReaper {
		suite.T().Skip("the process is reaped before the runner looks it up only by the reaper")
	}

	r := process.NewRunner(false, &runner.Args{
		ID:          "reaped",
		ProcessArgs: []string{"/bin/bash", "-c", "exit 0"},
	}, runner.WithLoggingManager(suite.loggingManager))

	suite.Require().NoError(r.Open())

	defer func() { suite.Assert().NoError(r.Close()) }()

	for range 5 {
		ctx, cancel := context.WithCancel(context.Background())

		_, err := r.Run(ctx, MockEventSink(suite.T()), func(pid int32) {
			suite.Require().Eventually(func() bool {
				return errors.Is(syscall.Kill(int(pid), 0), syscall.ESRCH)
			}, 5*time.Second, time.Millisecond)

			cancel()
		})
		suite.Assert().NoError(err)

		cancel()
	}
}

func (suite *ProcessSuite) TestStopSigKill() {
	r := process.NewRunner(
		false, &runner.Args{
			ID:          "nokill",
			ProcessArgs: []string{"/bin/bash", "-c", "trap -- '' SIGTERM; while :; do :; done"},
		},
		runner.WithLoggingManager(suite.loggingManager),
		runner.WithGracefulShutdownTimeout(10*time.Millisecond),
	)

	suite.Assert().NoError(r.Open())

	defer func() { suite.Assert().NoError(r.Close()) }()

	runCtx, runCancel := context.WithCancel(context.Background())
	defer runCancel()

	done := make(chan error, 1)

	go func() {
		_, runErr := r.Run(runCtx, MockEventSink(suite.T()), nil)

		done <- runErr
	}()

	time.Sleep(100 * time.Millisecond)

	runCancel()
	<-done
}

func (suite *ProcessSuite) TestPriority() {
	if os.Geteuid() != 0 {
		suite.T().Skip("skipping test, need root privileges")
	}

	pidFile := filepath.Join(suite.tmpDir, "talos-test-pid-prio")
	//nolint:errcheck
	_ = os.Remove(pidFile)

	currentPriority, err := syscall.Getpriority(syscall.PRIO_PROCESS, os.Getpid())
	suite.Assert().NoError(err)

	if currentPriority <= 3 {
		suite.T().Skipf("skipping test, we already have low priority %d", currentPriority)
	}

	r := process.NewRunner(
		false, &runner.Args{
			ID:          "nokill",
			ProcessArgs: []string{"/bin/bash", "-c", "echo $BASHPID >> " + pidFile + "; trap -- '' SIGTERM; while :; do :; done"},
		},
		runner.WithLoggingManager(suite.loggingManager),
		runner.WithGracefulShutdownTimeout(10*time.Millisecond),
		runner.WithPriority(17),
	)
	suite.Assert().NoError(r.Open())

	defer func() { suite.Assert().NoError(r.Close()) }()

	runCtx, runCancel := context.WithCancel(context.Background())
	defer runCancel()

	done := make(chan error, 1)
	running := make(chan struct{})

	go func() {
		_, runErr := r.Run(runCtx, runningEventSink(suite.T(), running), nil)

		done <- runErr
	}()

	var pid uint64

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		data, err := os.ReadFile(pidFile)
		if !assert.NoError(collect, err) {
			return
		}

		var parseErr error

		pid, parseErr = strconv.ParseUint(strings.Trim(string(data), "\r\n"), 10, 32)
		assert.NoError(collect, parseErr)
	}, time.Second, 10*time.Millisecond)

	suite.waitRunning(running)

	currentPriority, err = syscall.Getpriority(syscall.PRIO_PROCESS, int(pid))
	suite.Assert().NoError(err)
	// 40..1 corresponds to -20..19 since system call interface must reserve -1 for error
	suite.Assert().Equalf(3, currentPriority, "process priority should be 3 (nice 17), got %d", currentPriority)

	time.Sleep(1000 * time.Millisecond)

	runCancel()
	<-done
}

func (suite *ProcessSuite) TestIOPriority() {
	if os.Geteuid() != 0 {
		suite.T().Skip("skipping test, need root privileges")
	}

	pidFile := filepath.Join(suite.tmpDir, "talos-test-pid-ionice")
	//nolint:errcheck
	_ = os.Remove(pidFile)

	//nolint:errcheck
	ioprio, _, _ := syscall.Syscall(syscall.SYS_IOPRIO_GET, uintptr(1), uintptr(os.Getpid()), 0)
	suite.Assert().NotEqual(-1, int(ioprio))

	if ioprio>>13 == runner.IoprioClassIdle {
		suite.T().Skipf("skipping test, we already have idle IO priority %d", ioprio)
	}

	r := process.NewRunner(
		false, &runner.Args{
			ID:          "nokill",
			ProcessArgs: []string{"/bin/bash", "-c", "echo $BASHPID >> " + pidFile + "; trap -- '' SIGTERM; while :; do :; done"},
		},
		runner.WithLoggingManager(suite.loggingManager),
		runner.WithGracefulShutdownTimeout(10*time.Millisecond),
		runner.WithIOPriority(runner.IoprioClassIdle, 6),
	)
	suite.Assert().NoError(r.Open())

	defer func() { suite.Assert().NoError(r.Close()) }()

	runCtx, runCancel := context.WithCancel(context.Background())
	defer runCancel()

	done := make(chan error, 1)
	running := make(chan struct{})

	go func() {
		_, runErr := r.Run(runCtx, runningEventSink(suite.T(), running), nil)

		done <- runErr
	}()

	var pid uint64

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		data, err := os.ReadFile(pidFile)
		if !assert.NoError(collect, err) {
			return
		}

		var parseErr error

		pid, parseErr = strconv.ParseUint(strings.Trim(string(data), "\r\n"), 10, 32)
		assert.NoError(collect, parseErr)
	}, time.Second, 10*time.Millisecond)

	suite.waitRunning(running)

	//nolint:errcheck
	ioprio, _, _ = syscall.Syscall(syscall.SYS_IOPRIO_GET, uintptr(1), uintptr(pid), 0)
	suite.Assert().NotEqual(-1, int(ioprio))
	suite.Assert().Equal(runner.IoprioClassIdle<<13+6, int(ioprio))

	time.Sleep(10 * time.Millisecond)

	runCancel()
	<-done
}

func (suite *ProcessSuite) TestSchedulingPolicy() {
	if os.Geteuid() != 0 {
		suite.T().Skip("skipping test, need root privileges")
	}

	pidFile := filepath.Join(suite.tmpDir, "talos-test-pid-sched")
	//nolint:errcheck
	_ = os.Remove(pidFile)

	pol, _, errno := syscall.Syscall(syscall.SYS_SCHED_GETSCHEDULER, uintptr(os.Getpid()), 0, 0)
	suite.Assert().Equal(0, int(errno))

	if pol == runner.SchedulingPolicyIdle {
		suite.T().Skipf("skipping test, we already have idle scheduling policy")
	}

	r := process.NewRunner(
		false, &runner.Args{
			ID:          "nokill",
			ProcessArgs: []string{"/bin/bash", "-c", "echo $BASHPID >> " + pidFile + "; trap -- '' SIGTERM; while :; do :; done"},
		},
		runner.WithLoggingManager(suite.loggingManager),
		runner.WithGracefulShutdownTimeout(10*time.Millisecond),
		runner.WithSchedulingPolicy(runner.SchedulingPolicyIdle),
	)
	suite.Assert().NoError(r.Open())

	defer func() { suite.Assert().NoError(r.Close()) }()

	runCtx, runCancel := context.WithCancel(context.Background())
	defer runCancel()

	done := make(chan error, 1)
	running := make(chan struct{})

	go func() {
		_, runErr := r.Run(runCtx, runningEventSink(suite.T(), running), nil)

		done <- runErr
	}()

	var pid uint64

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		data, err := os.ReadFile(pidFile)
		if !assert.NoError(collect, err) {
			return
		}

		var parseErr error

		pid, parseErr = strconv.ParseUint(strings.Trim(string(data), "\r\n"), 10, 32)
		assert.NoError(collect, parseErr)
	}, time.Second, 10*time.Millisecond)

	suite.waitRunning(running)

	pol, _, errno = syscall.Syscall(syscall.SYS_SCHED_GETSCHEDULER, uintptr(pid), 0, 0)
	suite.Assert().Equal(0, int(errno))
	suite.Assert().Equal(runner.SchedulingPolicyIdle, int(pol))

	time.Sleep(10 * time.Millisecond)

	runCancel()
	<-done
}

// mockSandboxHandle is a runtime.SandboxHandle for exercising the sandbox launch
// path without a real sandboxd. Wait blocks until either the handle is unblocked
// or the first signal is delivered.
type mockSandboxHandle struct {
	hostPID int

	unblock  chan struct{} // closed to make Wait return
	once     sync.Once
	signalCh chan syscall.Signal

	mu     sync.Mutex
	closed bool
}

func (h *mockSandboxHandle) HostPID() int { return h.hostPID }

func (h *mockSandboxHandle) Signal(sig syscall.Signal) error {
	select {
	case h.signalCh <- sig:
	default:
	}

	h.once.Do(func() { close(h.unblock) }) // first signal ends Wait

	return nil
}

func (h *mockSandboxHandle) Wait() (int, error) {
	<-h.unblock

	return 0, nil
}

func (h *mockSandboxHandle) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.closed = true

	return nil
}

func (h *mockSandboxHandle) isClosed() bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.closed
}

func newMockSandboxHandle(hostPID int) *mockSandboxHandle {
	return &mockSandboxHandle{
		hostPID:  hostPID,
		unblock:  make(chan struct{}),
		signalCh: make(chan syscall.Signal, 4),
	}
}

// mockSandboxLauncher is a runtime.SandboxLauncher returning a fixed handle (or
// error) and recording the LaunchConfig it received.
type mockSandboxLauncher struct {
	handle   runtime.SandboxHandle
	err      error
	launched chan runtime.LaunchConfig
}

func (l *mockSandboxLauncher) Launch(cfg runtime.LaunchConfig) (runtime.SandboxHandle, error) {
	if l.err != nil {
		return nil, l.err
	}

	select {
	case l.launched <- cfg:
	default:
	}

	return l.handle, nil
}

// TestSandboxUnavailable verifies that when the sandbox launcher getter returns
// nil (namespace not up yet), Run fails fast instead of launching on the host.
func (suite *ProcessSuite) TestSandboxUnavailable() {
	r := process.NewRunner(false, &runner.Args{
		ID:          "sb-unavail",
		ProcessArgs: []string{"/bin/true"},
	},
		runner.WithLoggingManager(suite.loggingManager),
		runner.WithSandbox(func() runtime.SandboxLauncher { return nil }),
	)

	suite.Require().NoError(r.Open())

	defer func() { suite.Assert().NoError(r.Close()) }()

	_, err := r.Run(context.Background(), MockEventSink(suite.T()), nil)
	suite.Assert().Error(err)
	suite.Assert().Contains(err.Error(), "sandbox namespace not available")
}

// TestSandboxRetryWhenUnavailable verifies the launcher getter is re-resolved on
// each (re)launch, so a service recovers once the sandbox namespace comes up.
func (suite *ProcessSuite) TestSandboxRetryWhenUnavailable() {
	handle := newMockSandboxHandle(424242)
	close(handle.unblock) // Wait returns immediately (clean exit)

	launcher := &mockSandboxLauncher{handle: handle, launched: make(chan runtime.LaunchConfig, 1)}

	var calls atomic.Int32

	getter := func() runtime.SandboxLauncher {
		if calls.Add(1) < 3 {
			return nil // unavailable for the first two attempts
		}

		return launcher
	}

	r := restart.New(process.NewRunner(false, &runner.Args{
		ID:          "sb-retry",
		ProcessArgs: []string{"/bin/true"},
	},
		runner.WithLoggingManager(suite.loggingManager),
		runner.WithSandbox(getter),
	), restart.WithType(restart.UntilSuccess), restart.WithRestartInterval(time.Millisecond))

	suite.Require().NoError(r.Open())

	defer func() { suite.Assert().NoError(r.Close()) }()

	suite.assertRunSucceeds(r, nil)

	select {
	case <-launcher.launched:
	default:
		suite.Fail("launcher was never invoked after retries")
	}

	suite.Assert().GreaterOrEqual(calls.Load(), int32(3))
}

// TestSandboxSuccess verifies the launch config is forwarded, the host PID from
// the handle is recorded, and the handle is closed when Run returns.
func (suite *ProcessSuite) TestSandboxSuccess() {
	const hostPID = 424242

	handle := newMockSandboxHandle(hostPID)
	close(handle.unblock) // Wait returns immediately

	launcher := &mockSandboxLauncher{handle: handle, launched: make(chan runtime.LaunchConfig, 1)}

	recorded := make(chan int32, 4)
	onStart := func(pid int32) {
		recorded <- pid
	}

	r := process.NewRunner(false, &runner.Args{
		ID:          "sb-ok",
		ProcessArgs: []string{"/bin/true"},
	},
		runner.WithLoggingManager(suite.loggingManager),
		runner.WithSelinuxLabel(selabel.PodContainerd()),
		runner.WithSandbox(func() runtime.SandboxLauncher { return launcher }),
	)

	suite.Require().NoError(r.Open())

	defer func() { suite.Assert().NoError(r.Close()) }()

	suite.assertRunSucceeds(r, onStart)

	select {
	case p := <-recorded:
		suite.Assert().Equal(int32(hostPID), p, "host PID from the handle should be recorded")
	default:
		suite.Fail("host PID was not recorded")
	}

	cfg := <-launcher.launched
	suite.Assert().Equal([]string{"/bin/true"}, cfg.Args)
	suite.Assert().Equal(selabel.PodContainerd(), cfg.SelinuxLabel)

	suite.Assert().True(handle.isClosed(), "handle should be closed on Run return")
}

// TestSandboxStopSignal verifies that stopping the runner signals the service
// through the handle (not the host process table).
func (suite *ProcessSuite) TestSandboxStopSignal() {
	handle := newMockSandboxHandle(424242) // Wait blocks until first signal

	launcher := &mockSandboxLauncher{handle: handle, launched: make(chan runtime.LaunchConfig, 1)}

	r := process.NewRunner(false, &runner.Args{
		ID:          "sb-stop",
		ProcessArgs: []string{"/bin/true"},
	},
		runner.WithLoggingManager(suite.loggingManager),
		runner.WithSandbox(func() runtime.SandboxLauncher { return launcher }),
	)

	suite.Require().NoError(r.Open())

	defer func() { suite.Assert().NoError(r.Close()) }()

	runCtx, runCancel := context.WithCancel(context.Background())
	defer runCancel()

	done := make(chan error, 1)

	go func() {
		_, runErr := r.Run(runCtx, MockEventSink(suite.T()), nil)

		done <- runErr
	}()

	select {
	case <-launcher.launched:
	case <-time.After(time.Second):
		suite.Fail("launch did not happen")
	}

	runCancel()

	select {
	case err := <-done:
		suite.Assert().NoError(err)
	case <-time.After(time.Second):
		suite.Fail("Run did not return after Stop")
	}

	select {
	case sig := <-handle.signalCh:
		suite.Assert().Equal(syscall.SIGTERM, sig)
	default:
		suite.Fail("no signal was delivered through the handle")
	}
}

func TestProcessSuite(t *testing.T) {
	for _, runReaper := range []bool{true, false} {
		t.Run(
			fmt.Sprintf("runReaper=%v", runReaper),
			func(t *testing.T) {
				suite.Run(t, &ProcessSuite{runReaper: runReaper})
			},
		)
	}
}

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
