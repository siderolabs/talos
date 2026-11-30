// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_api

package base

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"

	"github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

const (
	// MemoryPressureSettleTimeout bounds the wait for memory pressure to subside on the nodes
	// after the stress pods are removed.
	MemoryPressureSettleTimeout = 3 * time.Minute

	// memoryPressureQuietPeriod is how long every node has to stay below the pressure threshold
	// (with no new userspace OOM kills) before the nodes are considered settled.
	memoryPressureQuietPeriod = 15 * time.Second

	// memoryPressureFullAvg10Threshold is the upper bound on the PSI memory "full avg10" value for a node
	// to be considered free of memory pressure.
	//
	// The default OOM handler trigger (constants.DefaultOOMTriggerExpression) fires when the sum of "full avg10"
	// over the system and podruntime cgroups exceeds 5.0, so both that sum and the root cgroup value are
	// required to stay well below it.
	memoryPressureFullAvg10Threshold = 1.0
)

// memoryPressureCgroups lists the cgroups (relative to the cgroup root) sampled by the OOM handler trigger
// expression, plus the root cgroup which covers everything else (e.g. the pods).
var memoryPressureCgroups = []string{
	"",
	constants.CgroupInit,
	constants.CgroupSystem,
	constants.CgroupPodRuntimeRoot,
}

// WaitForMemoryPressureToSubside waits until every node stays below the memory pressure threshold for
// memoryPressureQuietPeriod, with no new userspace OOM kills happening in the meantime.
//
// It returns false if ctx expires before the nodes settle.
//
// A node which fails to report its state (which is likely while it's under memory pressure) is considered
// to be under pressure.
func (apiSuite *APISuite) WaitForMemoryPressureToSubside(ctx context.Context, nodes []string) bool {
	startTime := time.Now()

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	var (
		quietSince time.Time
		lastReason string
	)

	// userspace OOM kills already reported for each node, so that every kill restarts the quiet period
	// only once, instead of keeping the node under pressure until the timeout
	seenOOMActions := make([]map[resource.ID]struct{}, len(nodes))

	for i := range seenOOMActions {
		seenOOMActions[i] = map[resource.ID]struct{}{}
	}

	for {
		select {
		case <-ctx.Done():
			apiSuite.T().Logf("memory pressure didn't subside on the nodes in %s, last reason: %s", time.Since(startTime), lastReason)

			return false
		case <-ticker.C:
		}

		if reason := apiSuite.memoryPressureReason(ctx, nodes, startTime, seenOOMActions); reason != "" {
			if !quietSince.IsZero() {
				apiSuite.T().Logf("nodes are back under memory pressure: %s", reason)
			}

			quietSince = time.Time{}
			lastReason = reason

			continue
		}

		if quietSince.IsZero() {
			quietSince = time.Now()
		}

		if time.Since(quietSince) >= memoryPressureQuietPeriod {
			apiSuite.T().Logf("memory pressure on the nodes subsided in %s", time.Since(startTime))

			return true
		}
	}
}

// memoryPressureReason checks all the nodes in parallel, returning an empty string if none of them is
// under memory pressure, or a human-readable reason otherwise.
//
// seenOOMActions holds the userspace OOM kills already reported for each node (indexed as nodes).
func (apiSuite *APISuite) memoryPressureReason(ctx context.Context, nodes []string, since time.Time, seenOOMActions []map[resource.ID]struct{}) string {
	ctx, cancel := context.WithTimeout(ctx, kernelOOMReadTimeout)
	defer cancel()

	reasons := make([]string, len(nodes))

	var wg sync.WaitGroup

	for i, node := range nodes {
		wg.Go(func() {
			reasons[i] = apiSuite.nodeMemoryPressureReason(client.WithNode(ctx, node), since, seenOOMActions[i])
		})
	}

	wg.Wait()

	var nonEmpty []string

	for i, node := range nodes {
		if reasons[i] != "" {
			nonEmpty = append(nonEmpty, node+": "+reasons[i])
		}
	}

	return strings.Join(nonEmpty, "; ")
}

// nodeMemoryPressureReason checks a single node for memory pressure.
func (apiSuite *APISuite) nodeMemoryPressureReason(nodeCtx context.Context, since time.Time, seenOOMActions map[resource.ID]struct{}) string {
	if reason := apiSuite.newOOMActionReason(nodeCtx, since, seenOOMActions); reason != "" {
		return reason
	}

	return apiSuite.psiMemoryPressureReason(nodeCtx)
}

// newOOMActionReason reports userspace OOM kills on the node since the given time which haven't been reported yet.
//
// Such a kill means the OOM handler considered the node to be under memory pressure moments ago.
// Every kill is reported (and recorded in seenOOMActions) once: a kill from the past doesn't mean the node is still
// under pressure, so it should only restart the quiet period, not prevent the node from ever settling.
func (apiSuite *APISuite) newOOMActionReason(nodeCtx context.Context, since time.Time, seenOOMActions map[resource.ID]struct{}) string {
	actions, err := safe.StateListAll[*runtime.OOMAction](nodeCtx, apiSuite.Client.State())
	if err != nil {
		return fmt.Sprintf("failed to list OOM actions: %v", err)
	}

	var reasons []string

	for action := range actions.All() {
		if action.Metadata().Created().Before(since) {
			continue
		}

		if _, seen := seenOOMActions[action.Metadata().ID()]; seen {
			continue
		}

		seenOOMActions[action.Metadata().ID()] = struct{}{}

		reasons = append(reasons, fmt.Sprintf("userspace OOM kill at %s: %v", action.Metadata().Created().Format(time.RFC3339), action.TypedSpec().Processes))
	}

	return strings.Join(reasons, ", ")
}

// psiMemoryPressureReason reports the node's PSI memory pressure if it's above the threshold.
func (apiSuite *APISuite) psiMemoryPressureReason(nodeCtx context.Context) string {
	var (
		rootFullAvg10    float64
		triggerFullAvg10 float64
	)

	for _, cgroup := range memoryPressureCgroups {
		fullAvg10, err := apiSuite.readMemoryPressureFullAvg10(nodeCtx, cgroup)
		if err != nil {
			return fmt.Sprintf("failed to read memory pressure of cgroup %q: %v", cgroup, err)
		}

		if cgroup == "" {
			rootFullAvg10 = fullAvg10
		} else {
			// mirrors the sum over the system and podruntime classes in the default trigger expression
			triggerFullAvg10 += fullAvg10
		}
	}

	if rootFullAvg10 >= memoryPressureFullAvg10Threshold || triggerFullAvg10 >= memoryPressureFullAvg10Threshold {
		return fmt.Sprintf("memory PSI full avg10: root %.2f, system+podruntime %.2f", rootFullAvg10, triggerFullAvg10)
	}

	return ""
}

// readMemoryPressureFullAvg10 reads the "full avg10" PSI value of the cgroup's memory.pressure file on the node.
func (apiSuite *APISuite) readMemoryPressureFullAvg10(nodeCtx context.Context, cgroup string) (float64, error) {
	reader, err := apiSuite.Client.Read(nodeCtx, filepath.Join(constants.CgroupMountPath, cgroup, "memory.pressure"))
	if err != nil {
		return 0, err
	}

	defer reader.Close() //nolint:errcheck

	contents, err := io.ReadAll(reader)
	if err != nil {
		return 0, err
	}

	return parsePSIFullAvg10(string(contents))
}

// parsePSIFullAvg10 extracts the "full avg10" value out of the contents of a PSI file, e.g.:
//
//	some avg10=0.00 avg60=0.00 avg300=0.00 total=0
//	full avg10=0.00 avg60=0.00 avg300=0.00 total=0
func parsePSIFullAvg10(contents string) (float64, error) {
	for line := range strings.Lines(contents) {
		fields := strings.Fields(line)

		if len(fields) < 2 || fields[0] != "full" {
			continue
		}

		for _, field := range fields[1:] {
			value, ok := strings.CutPrefix(field, "avg10=")
			if !ok {
				continue
			}

			avg10, err := strconv.ParseFloat(value, 64)
			if err != nil {
				return 0, fmt.Errorf("failed to parse %q: %w", line, err)
			}

			return avg10, nil
		}
	}

	return 0, errors.New("full avg10 not found in PSI contents")
}

// kernelOOMReadTimeout bounds a single read of the kernel OOM kill counter.
//
// A node under heavy memory pressure might be slow to respond or not respond at all, and the
// test should never block on it: the counters are a best-effort signal.
const kernelOOMReadTimeout = 5 * time.Second

// WaitForOOMKilled waits for OOM kills to be observed on the nodes.
//
// Two independent sources are counted and reported separately:
//   - userspace OOM kills performed by the Talos OOM handler (OOMAction resources) which
//     contain the specified process substring;
//   - kernel OOM kills, as reported by the `oom_kill` counter in /proc/vmstat, summed over
//     all nodes (the kernel counter is not process-specific).
//
// It returns true if at least n kills from either source are observed within the observation
// period or before the timeout expires. If a non-matching userspace OOM kill is observed, it
// returns false immediately when allowNotMatchingKills is false; otherwise, such events are
// ignored.
//
//nolint:gocyclo
func (apiSuite *APISuite) WaitForOOMKilled(ctx context.Context, nodes []string, timeToObserve, timeout time.Duration, substr string, n int, allowNotMatchingKills bool) bool {
	startTime := time.Now()

	watchCh := make(chan state.Event)

	// reads of the kernel counters should outlive the watch context below, as the last read
	// happens once the observation window is over
	readCtx := ctx

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// baseline for the kernel OOM kill counters, so that only the kills happening from now on are counted
	kernelOOM := apiSuite.newKernelOOMTracker(readCtx, nodes)

	// start watching OOM events on all nodes
	for _, node := range nodes {
		apiSuite.Assert().NoError(apiSuite.Client.State().WatchKind(
			client.WithNode(ctx, node),
			runtime.NewOOMActionSpec(runtime.NamespaceName, "").Metadata(),
			watchCh,
		))
	}

	timeoutCh := time.After(timeout)
	timeToObserveCh := time.After(timeToObserve)

	// the kernel counters are not exposed as an event stream, so they have to be polled
	kernelPollTicker := time.NewTicker(time.Second)
	defer kernelPollTicker.Stop()

	numOOMObserved, numKernelOOMObserved := 0, 0

	report := func() {
		apiSuite.T().Logf("observed %d userspace OOM events containing process substring %q, and %d kernel OOM kills",
			numOOMObserved, substr, numKernelOOMObserved)
	}

	for {
		select {
		case <-timeoutCh:
			numKernelOOMObserved = kernelOOM.poll(readCtx)

			report()

			return numOOMObserved >= n || numKernelOOMObserved >= n
		case <-kernelPollTicker.C:
			numKernelOOMObserved = kernelOOM.poll(readCtx)

			// don't bail out early when n is zero, as in that case the point is to observe
			// the whole period and report what happened
			if n > 0 && numKernelOOMObserved >= n {
				report()

				return true
			}
		case <-timeToObserveCh:
			numKernelOOMObserved = kernelOOM.poll(readCtx)

			if numOOMObserved >= n || numKernelOOMObserved >= n {
				// if we already observed enough OOM kills, consider it a success
				report()

				return true
			}
		case ev := <-watchCh:
			if ev.Type != state.Created || ev.Resource.Metadata().Created().Before(startTime) {
				continue
			}

			res := ev.Resource.(*runtime.OOMAction).TypedSpec()

			matched, bailOut := matchOOMActionProcesses(res.Processes, substr)

			if matched {
				numOOMObserved++

				if numOOMObserved >= n {
					// if we already observed enough OOM events, consider it a success
					report()

					return true
				}
			}

			if bailOut {
				// the kernel OOM killer might have been the one doing the killing here,
				// so refresh its counters before declaring a failure
				numKernelOOMObserved = kernelOOM.poll(readCtx)

				apiSuite.T().Logf("observed an OOM event not containing process substring %q: %v (%d containing, %d kernel OOM kills, ignoring it: %v)",
					substr, res.Processes, numOOMObserved, numKernelOOMObserved, allowNotMatchingKills)

				if !allowNotMatchingKills && numKernelOOMObserved < n {
					return false
				}
			}
		}
	}
}

// matchOOMActionProcesses inspects the processes killed in a single userspace OOM event.
//
// It reports whether the event contains a process matching substr, and whether it contains
// a process which is not expected to be killed at all.
func matchOOMActionProcesses(processes []string, substr string) (matched, bailOut bool) {
	for _, proc := range processes {
		if strings.Contains(proc, substr) {
			return true, bailOut
		}

		// Sometimes OOM catches containers in restart phase (while the
		// cgroup has previously accumulated OOM score).
		// Consider an OOM event wrong if something other than that is found.
		if !strings.Contains(proc, "runc init") && !strings.Contains(proc, "/pause") && proc != "" {
			bailOut = true
		}
	}

	return false, bailOut
}

// kernelOOMTracker tracks the number of kernel OOM kills across the nodes.
//
// Reads are best-effort: a node which fails to report its counter (which is likely, as the node
// is under memory pressure) keeps its last known value, so that the number of kills observed
// never goes down.
type kernelOOMTracker struct {
	apiSuite *APISuite
	nodes    []string
	baseline map[string]int
	latest   map[string]int
}

// newKernelOOMTracker captures the baseline of the kernel OOM kill counters.
func (apiSuite *APISuite) newKernelOOMTracker(ctx context.Context, nodes []string) *kernelOOMTracker {
	baseline := apiSuite.readKernelOOMCounters(ctx, nodes)

	return &kernelOOMTracker{
		apiSuite: apiSuite,
		nodes:    nodes,
		baseline: baseline,
		latest:   maps.Clone(baseline),
	}
}

// poll refreshes the counters, returning the total number of kills observed since the baseline.
func (tracker *kernelOOMTracker) poll(ctx context.Context) int {
	for node, count := range tracker.apiSuite.readKernelOOMCounters(ctx, tracker.nodes) {
		// a node without a baseline can't be counted, as the number of kills can't be established
		if _, ok := tracker.baseline[node]; ok {
			tracker.latest[node] = count
		}
	}

	var total int

	for node, count := range tracker.latest {
		total += count - tracker.baseline[node]
	}

	return total
}

// readKernelOOMCounters reads the cumulative kernel OOM kill counter from each node in parallel.
//
// Every read is bounded by kernelOOMReadTimeout, and nodes which fail to answer are skipped
// (with a log message) instead of failing the test.
func (apiSuite *APISuite) readKernelOOMCounters(ctx context.Context, nodes []string) map[string]int {
	ctx, cancel := context.WithTimeout(ctx, kernelOOMReadTimeout)
	defer cancel()

	counts := make([]int, len(nodes))
	errs := make([]error, len(nodes))

	var wg sync.WaitGroup

	for i, node := range nodes {
		wg.Go(func() {
			counts[i], errs[i] = apiSuite.readKernelOOMCounter(client.WithNode(ctx, node))
		})
	}

	wg.Wait()

	counters := make(map[string]int, len(nodes))

	// the results are processed here (and not in the goroutines above) to keep the logging
	// on the goroutine running the test
	for i, node := range nodes {
		if errs[i] != nil {
			apiSuite.T().Logf("failed to read kernel OOM kill counter from %s: %v", node, errs[i])

			continue
		}

		counters[node] = counts[i]
	}

	return counters
}

// readKernelOOMCounter reads the `oom_kill` counter from /proc/vmstat on a single node.
func (apiSuite *APISuite) readKernelOOMCounter(nodeCtx context.Context) (int, error) {
	reader, err := apiSuite.Client.Read(nodeCtx, "/proc/vmstat")
	if err != nil {
		return 0, err
	}

	defer reader.Close() //nolint:errcheck

	contents, err := io.ReadAll(reader)
	if err != nil {
		return 0, err
	}

	for line := range strings.Lines(string(contents)) {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), "oom_kill ")
		if !ok {
			continue
		}

		count, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return 0, fmt.Errorf("failed to parse %q from /proc/vmstat: %w", line, err)
		}

		return count, nil
	}

	return 0, errors.New("oom_kill counter not found in /proc/vmstat")
}
