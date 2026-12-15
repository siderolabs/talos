// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package probe_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/containers/probe"
	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
)

var runTestTarget = probe.Target{
	ContainerID: "app",
	HealthCheck: containers.ContainerHealthCheckSpec{
		Kind:             string(config.ContainerHealthCheckKindTCP),
		Port:             80,
		Interval:         10 * time.Millisecond,
		Timeout:          10 * time.Millisecond,
		FailureThreshold: 1,
	},
}

// blockingProvider never decides by itself: whether a run is decided is down to a carried outcome.
func blockingProvider(probe.Target) probe.Probe {
	return func(ctx context.Context) error {
		<-ctx.Done()

		return ctx.Err()
	}
}

// TestRunReportsChanges covers a run changing its outcome: onChange is called once for the first
// outcome, not for the checks repeating it, and the outcome is readable.
func TestRunReportsChanges(t *testing.T) {
	t.Parallel()

	var (
		checks  atomic.Int32
		changes atomic.Int32
	)

	run := probe.Start(zaptest.NewLogger(t), runTestTarget, func(probe.Target) probe.Probe {
		return func(context.Context) error {
			checks.Add(1)

			return nil
		}
	}, nil, func() { changes.Add(1) })

	t.Cleanup(run.Stop)

	assert.Eventually(t, func() bool { return checks.Load() >= 3 }, 5*time.Second, 10*time.Millisecond)

	result, decided := run.Result()
	assert.True(t, decided)
	assert.True(t, result.Healthy)
	assert.Equal(t, int32(1), changes.Load())
	assert.Equal(t, runTestTarget, run.Target())
}

// TestRunStartsUndecided covers a run which is not replacing another: it reads undecided until its
// first check decides.
func TestRunStartsUndecided(t *testing.T) {
	t.Parallel()

	run := probe.Start(zaptest.NewLogger(t), runTestTarget, blockingProvider, nil, func() {})

	t.Cleanup(run.Stop)

	_, decided := run.Result()
	assert.False(t, decided)
}

// TestRunCarriesOverOutcome covers a run replacing another: the outcome of the stopped one stands
// while the new one has not checked yet.
func TestRunCarriesOverOutcome(t *testing.T) {
	t.Parallel()

	first := probe.Start(zaptest.NewLogger(t), runTestTarget, func(probe.Target) probe.Probe {
		return func(context.Context) error { return errors.New("failing") }
	}, nil, func() {})

	require.Eventually(t, func() bool {
		_, decided := first.Result()

		return decided
	}, 5*time.Second, 10*time.Millisecond)

	first.Stop()

	want, _ := first.Result()

	second := probe.Start(zaptest.NewLogger(t), runTestTarget, blockingProvider, first, func() {})

	t.Cleanup(second.Stop)

	got, decided := second.Result()
	assert.True(t, decided)
	assert.Equal(t, want, got)
	assert.False(t, got.Healthy)
}

// TestRunPanicReported covers a probe which panics: the run reports it as a failure rather than
// staying pending.
func TestRunPanicReported(t *testing.T) {
	t.Parallel()

	run := probe.Start(zaptest.NewLogger(t), runTestTarget, func(probe.Target) probe.Probe {
		return func(context.Context) error { panic("boom") }
	}, nil, func() {})

	t.Cleanup(run.Stop)

	require.Eventually(t, func() bool {
		_, decided := run.Result()

		return decided
	}, 5*time.Second, 10*time.Millisecond)

	result, _ := run.Result()
	assert.False(t, result.Healthy)
	assert.Contains(t, result.Message, "boom")
}
