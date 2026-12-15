// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package probe

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/siderolabs/gen/panicsafe"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
)

// Run tracks one running probe, and the outcome of its checks.
type Run struct {
	target Target
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu      sync.Mutex
	decided bool
	status  containers.ContainerHealthStatusSpec
}

// Start starts probing target in the background, on the schedule of its health check.
//
// The probe is built by provider. If replaced is set, the outcome of that stopped run carries over, and
// the first check follows right away rather than after the initial delay.
//
// onChange is called whenever the outcome changes between healthy and unhealthy, including the first one.
func Start(logger *zap.Logger, target Target, provider func(Target) Probe, replaced *Run, onChange func()) *Run {
	ctx, cancel := context.WithCancel(context.Background())

	run := &Run{
		target: target,
		cancel: cancel,
	}

	if replaced != nil {
		run.status, run.decided = replaced.Result()
	}

	// A decided execution is past its start-up.
	waitInitialDelay := !run.decided

	report := func(healthy bool, message string) {
		if run.report(healthy, message) {
			onChange()
		}
	}

	run.wg.Go(func() {
		if err := panicsafe.Run(func() { RunLoop(ctx, target.HealthCheck, waitInitialDelay, provider(target), report) }); err != nil {
			logger.Error("container health check panicked", zap.Error(err))

			// Not restarted while the target is unchanged: report rather than stay pending. The
			// stack after the first line is for the log only.
			message, _, _ := strings.Cut(err.Error(), "\n")

			report(false, message)
		}
	})

	return run
}

// Target returns the target the run probes.
func (run *Run) Target() Target {
	return run.target
}

// Stop stops the probe, and waits for it to finish.
func (run *Run) Stop() {
	run.cancel()
	run.wg.Wait()
}

// Result returns the outcome of the probe, and whether a check has decided on one yet.
func (run *Run) Result() (containers.ContainerHealthStatusSpec, bool) {
	run.mu.Lock()
	defer run.mu.Unlock()

	return run.status, run.decided
}

// report records an outcome, returning true on a change between healthy and unhealthy. A new
// failure message alone is not a change: it often varies on every check, e.g. by source port.
func (run *Run) report(healthy bool, message string) bool {
	run.mu.Lock()
	defer run.mu.Unlock()

	if run.decided && run.status.Healthy == healthy {
		return false
	}

	run.status.LastChange = time.Now()
	run.decided = true
	run.status.Healthy = healthy
	run.status.Message = message

	return true
}
