// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_api

package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math/rand"
	"net/netip"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/siderolabs/gen/xslices"
	"github.com/stretchr/testify/assert"
	"go.yaml.in/yaml/v4"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"

	"github.com/siderolabs/talos/cmd/talosctl/pkg/talos/helpers"
	"github.com/siderolabs/talos/internal/integration/base"
	"github.com/siderolabs/talos/pkg/images"
	"github.com/siderolabs/talos/pkg/machinery/api/common"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/api/storage"
	"github.com/siderolabs/talos/pkg/machinery/cel"
	"github.com/siderolabs/talos/pkg/machinery/cel/celenv"
	"github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/config"
	configcontainer "github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/configpatcher"
	cfgcontainer "github.com/siderolabs/talos/pkg/machinery/config/container"
	machinetype "github.com/siderolabs/talos/pkg/machinery/config/machine"
	blockcfg "github.com/siderolabs/talos/pkg/machinery/config/types/block"
	containercfg "github.com/siderolabs/talos/pkg/machinery/config/types/container"
	cricfg "github.com/siderolabs/talos/pkg/machinery/config/types/cri"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
	networkcfg "github.com/siderolabs/talos/pkg/machinery/config/types/network"
	runtimecfg "github.com/siderolabs/talos/pkg/machinery/config/types/runtime"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
	crires "github.com/siderolabs/talos/pkg/machinery/resources/cri"
	"github.com/siderolabs/talos/pkg/machinery/resources/files"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	runtimeres "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
	"github.com/siderolabs/talos/pkg/machinery/role"
)

const (
	// containerPauseImage never writes anything and never exits, which is what the lifecycle tests
	// want.
	//
	// Note: this image is part of the default image cache in `talosctl image integration`.
	containerPauseImage = images.DefaultSandboxImage

	// containerShellImage is used wherever a test needs the container to run a command and say
	// something about itself. The pause image has no shell and produces no output, so it cannot
	// carry any assertion about what the container actually got.
	//
	// Note: this image is part of the default image cache in `talosctl image integration`.
	containerShellImage = "docker.io/library/alpine:3.23"

	// containerSocatImage carries a unix-socket client, needed for machined socket access testing.
	//
	// Note: this image is part of the default image cache in `talosctl image integration`.
	containerSocatImage = "docker.io/alpine/socat:1.8.1.3"

	// containerGRPCHealthImage serves the gRPC health checking protocol, which nothing in the shell
	// images can: its grpc-health-checking command answers grpc.health.v1.Health/Check on --port.
	//
	// Note: this image is part of the default image cache in `talosctl image integration`.
	containerGRPCHealthImage = "registry.k8s.io/e2e-test-images/agnhost:2.61"
)

// containerStartTimeout covers an image pull on a cold node plus the controller chain.
const containerStartTimeout = 5 * time.Minute

// parkCommand keeps a shell container running until it is stopped, for the tests that need it to
// stay up while they look at it: a container which exits is restarted, which would race them.
//
// A plain sleep would hold up every stop for the whole stop timeout: the shell is PID 1 of the
// container, which ignores SIGTERM unless it installs a handler, so the stop only completes with the
// SIGKILL that follows. The sleep runs in the background, as the shell runs a trap only once the
// foreground command returns, while wait returns as soon as a trapped signal arrives.
const parkCommand = "trap 'exit 0' TERM; sleep 3600 & wait"

// To help track finalizers.
const containerMountControllerName = "containers.MountController"

// containerMountRequestID builds the ID of the volume mount request, and so of the resulting
// block.VolumeMountStatus, for one container mounting one user volume.
//
// Per container rather than per volume, which is what lets two containers hold the same volume
// independently.
func containerMountRequestID(containerName, volumeName string) string {
	return containerMountControllerName + "/" + containerName + "/" + constants.UserVolumePrefix + volumeName
}

// ContainersSuite verifies containers declared via ContainerConfig.
type ContainersSuite struct {
	base.APISuite

	ctx       context.Context //nolint:containedctx
	ctxCancel context.CancelFunc

	// ownedVolumes maps a container name to the names of the volumes declared for it.
	ownedVolumes map[string][]string
	// ownedSeccompProfiles maps a container name to the names of the seccomp profiles declared for it.
	ownedSeccompProfiles map[string][]string
}

// SuiteName ...
func (suite *ContainersSuite) SuiteName() string {
	return "api.ContainersSuite"
}

// SetupTest ...
func (suite *ContainersSuite) SetupTest() {
	// Enough for an image pull; the reboot test extends its own deadline.
	suite.ctx, suite.ctxCancel = context.WithTimeout(context.Background(), 10*time.Minute)
}

// TearDownTest ...
func (suite *ContainersSuite) TearDownTest() {
	if suite.ctxCancel != nil {
		suite.ctxCancel()
	}
}

// TestContainerLifecycle covers the life of a declared container that does not involve a reboot: it
// starts, it is replaced rather than mutated when its configuration changes, and it is gone once
// that configuration is removed.
func (suite *ContainersSuite) TestContainerLifecycle() {
	ctx, name, _ := suite.setupContainer("lifecycle")

	suite.applyContainers(ctx, suite.newContainer(name, containerPauseImage))

	oldInstanceID, oldInstance := suite.assertContainerRunning(ctx, name, "initial start")

	suite.T().Logf("adding an environment variable to container config %q", name)

	const envVar = "FOO=BAR"

	updated := suite.newContainer(name, containerPauseImage)
	updated.ContainerEnvironment = []string{envVar}

	suite.applyContainers(ctx, updated)

	rtestutils.AssertNoResource[*containers.ContainerInstanceSpec](ctx, suite.T(), suite.Client.State(), oldInstanceID)

	newInstanceID, newInstance := suite.assertContainerRunning(ctx, name, "after the environment change")

	suite.Assert().NotEqual(oldInstanceID, newInstanceID, "instance was reused across the change")
	suite.Assert().Greater(newInstance.Generation, oldInstance.Generation,
		"expected a generation later than %d, got %d", oldInstance.Generation, newInstance.Generation)
	suite.Assert().NotEqual(oldInstance.PID, newInstance.PID,
		"container %q is still running as PID %d, so it was not restarted", name, oldInstance.PID)

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), newInstanceID,
		func(instance *containers.ContainerInstanceSpec, asrt *assert.Assertions) {
			asrt.Contains(instance.TypedSpec().Environment, envVar)
		})

	suite.T().Logf("removing container config %q", name)

	suite.RemoveMachineConfigDocumentsByName(ctx, containercfg.ContainerConfigKind, name)

	rtestutils.AssertNoResource[*containers.ContainerSpec](ctx, suite.T(), suite.Client.State(), name)

	suite.assertNoContainerdContainer(ctx, name)
}

// TestSELinuxLevel verifies that a container runs at the MCS categories allocated to it, taken from the share of
// the Talos containers.
func (suite *ContainersSuite) TestSELinuxLevel() {
	ctx, name, _ := suite.setupContainer("selinux")

	securityState, err := safe.StateGetByID[*runtimeres.SecurityState](ctx, suite.Client.State(), runtimeres.SecurityStateID)
	suite.Require().NoError(err)

	if !securityState.TypedSpec().SELinuxCategories {
		suite.T().Skip("skipping the test since containers run without SELinux categories")
	}

	// The container reads its own label: with workload isolation the reported PID belongs to the sandbox
	// PID namespace, so it cannot be looked up in the /proc of the host.
	suite.applyContainers(ctx, suite.shellContainer(name, `echo "label=$(tr -d '\000' < /proc/self/attr/current);"`))

	logs := suite.assertContainerLogged(ctx, name, "label=")

	spec, err := safe.StateGetByID[*containers.ContainerSpec](ctx, suite.Client.State(), name)
	suite.Require().NoError(err)

	level := spec.TypedSpec().Security.SELinuxLevel

	var low, high int

	_, err = fmt.Sscanf(level, "s0:c%d,c%d", &low, &high)
	suite.Require().NoError(err)

	suite.Assert().GreaterOrEqual(low, constants.SELinuxCRICategoryRange)
	suite.Assert().Less(high, constants.SELinuxReservedCategoryStart)

	suite.Assert().Contains(logs, "label=system_u:system_r:taloscontainer_t:"+level+";")

	suite.RemoveMachineConfigDocumentsByName(ctx, containercfg.ContainerConfigKind, name)

	rtestutils.AssertNoResource[*containers.ContainerSpec](ctx, suite.T(), suite.Client.State(), name)
}

// TestSurvivesReboot verifies that a declared container is stopped on the way down and started again
// as a new task on the way up.
func (suite *ContainersSuite) TestSurvivesReboot() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	if !suite.Capabilities().SupportsReboot {
		suite.T().Skip("cluster doesn't support reboots")
	}

	// A reboot is slower than anything else in this suite, so this test gets a deadline of its own.
	suite.ctxCancel()
	suite.ctx, suite.ctxCancel = context.WithTimeout(context.Background(), 20*time.Minute)

	ctx, name, node := suite.setupContainer("reboot")

	suite.applyContainers(ctx, suite.newContainer(name, containerPauseImage))

	_, beforeInstance := suite.assertContainerRunning(ctx, name, "before the reboot")

	suite.T().Logf("rebooting node %s", node)

	// AssertRebooted reads boot_id either side of the reboot, so the reboot itself is verified here.
	suite.AssertRebooted(
		suite.ctx, node, func(nodeCtx context.Context) error {
			return base.IgnoreGRPCUnavailable(suite.Client.Reboot(nodeCtx))
		}, 10*time.Minute,
	)

	_, afterInstance := suite.assertContainerRunning(ctx, name, "after the reboot")

	// What came back is a new task, not the one that was running before the node went down.
	//
	// Neither the instance ID nor the generation can show this: COSI state does not survive a reboot,
	// so the instance controller finds no instances on the way up and numbers the first one 0 again,
	// reusing the ID it had before. StartedAt is the one field that distinguishes them.
	//
	// Compared for inequality rather than order: the node's clock can step backwards early in boot,
	// before it has synced, which is the whole reason dependsOn.time exists. Requiring the later
	// timestamp to be greater would turn that into a failure of this test.
	suite.Assert().NotEqual(beforeInstance.StartedAt, afterInstance.StartedAt,
		"container %q reports the same start time as before the reboot, so this is the pre-reboot task", name)
}

// TestRestartAfterTermination verifies that a container which exits on its own is replaced by a new
// instance once the restart interval has elapsed, whether it exited cleanly or not.
func (suite *ContainersSuite) TestRestartAfterTermination() {
	for _, test := range []struct {
		name     string
		command  string
		exitCode int32
	}{
		{name: "clean-exit", command: "exit 0", exitCode: 0},
		{name: "failed-exit", command: "exit 3", exitCode: 3},
	} {
		suite.Run(test.name, func() {
			ctx, name, _ := suite.setupContainer(test.name)

			// A short restart delay keeps the wait for the replacement short; the default delay is
			// exercised by TestContainerStatus.
			doc := suite.shellContainer(name, test.command)
			doc.LifecycleConfig = &containercfg.ContainerLifecycle{
				RestartConfig: &containercfg.ContainerRestart{RestartDelay: new(time.Second)},
			}

			suite.applyContainers(ctx, doc)

			firstID, first := suite.assertNewestInstance(ctx, name, "first exit",
				func(status *containers.ContainerInstanceStatusSpec, asrt *assert.Assertions) bool {
					return asrt.Equal(containers.ContainerInstancePhaseTerminated, status.Phase,
						"phase is %s (error %q)", status.Phase, status.Error) &&
						asrt.Equal(test.exitCode, status.ExitCode)
				})

			suite.Assert().False(first.FinishedAt.IsZero(), "FinishedAt was not recorded")

			// The replacement is due one RestartInterval after the exit, so this wait has to outlast
			// it by a comfortable margin.
			suite.T().Logf("waiting for container %q to be restarted", name)

			suite.assertNewestInstance(ctx, name, "restart",
				func(status *containers.ContainerInstanceStatusSpec, asrt *assert.Assertions) bool {
					return asrt.Greater(status.Generation, first.Generation,
						"still on generation %d, no replacement instance yet", first.Generation)
				})

			// And the instance that exited is not kept around: zero instances are retained.
			rtestutils.AssertNoResource[*containers.ContainerInstanceSpec](ctx, suite.T(), suite.Client.State(), firstID)
		})
	}
}

// TestStopTimeout verifies that a container ignoring SIGTERM is killed once its stop timeout is over,
// when it is replaced and when it is restarted.
//
// The container logs the time it gets SIGTERM and the time it starts, so the stop is measured on the
// node: from SIGTERM to the container starting again.
func (suite *ContainersSuite) TestStopTimeout() {
	for _, test := range []struct {
		name        string
		restart     bool
		stopTimeout time.Duration
		minStop     time.Duration
		maxStop     time.Duration
	}{
		{name: "configured", stopTimeout: 2 * time.Second, minStop: 2 * time.Second, maxStop: constants.ContainerDefaultStopTimeout},
		{name: "default", minStop: constants.ContainerDefaultStopTimeout},
		// a restarted container is started again one restart delay (1s here) after it has exited
		{name: "restart", restart: true, stopTimeout: 2 * time.Second, minStop: 3 * time.Second, maxStop: constants.ContainerDefaultStopTimeout + time.Second},
	} {
		suite.Run(test.name, func() {
			if test.stopTimeout == 0 && testing.Short() {
				suite.T().Skip("skipping the default stop timeout in short mode, it takes the whole default timeout")
			}

			ctx, name, _ := suite.setupContainer("stop-timeout-" + test.name)

			doc := suite.shellContainer(name, "date +start=%s; trap 'date +term=%s' TERM; while true; do sleep 1 & wait $!; done")
			if test.stopTimeout != 0 {
				doc.LifecycleConfig = &containercfg.ContainerLifecycle{StopTimeoutConfig: new(test.stopTimeout)}
			}

			if test.restart {
				doc.LifecycleConfig.RestartConfig = &containercfg.ContainerRestart{RestartDelay: new(time.Second)}
			}

			suite.applyContainers(ctx, doc)

			instanceID, _ := suite.assertContainerRunning(ctx, name, "initial start")
			suite.assertContainerLogged(ctx, name, "start=")

			if test.restart {
				suite.Require().NoError(suite.Client.Restart(ctx, constants.TalosContainersContainerdNamespace, common.ContainerDriver_CONTAINERD, instanceID))
			} else {
				// replacing the container stops the running one with its stop timeout; only the environment is
				// patched, as patching the lists again would append to them
				replaced := suite.newContainer(name, containerShellImage)
				replaced.ContainerEnvironment = []string{"REPLACED=1"}

				suite.applyContainers(ctx, replaced)
			}

			stopped := suite.stopDuration(ctx, name)

			suite.Assert().GreaterOrEqual(stopped, test.minStop)

			if test.maxStop > 0 {
				suite.Assert().Less(stopped, test.maxStop)
			}
		})
	}
}

// stopDuration waits for the container to log one SIGTERM and a second start, and returns the
// time between them.
func (suite *ContainersSuite) stopDuration(ctx context.Context, name string) time.Duration {
	var term, restart int64

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		log, err := suite.readContainerLog(ctx, name)
		if !assert.NoError(collect, err) {
			return
		}

		starts, terms := logTimes(log, "start="), logTimes(log, "term=")

		if assert.Len(collect, starts, 2, "not started again yet:\n%s", log) && assert.Len(collect, terms, 1, "no SIGTERM logged:\n%s", log) {
			term, restart = terms[0], starts[1]
		}
	}, containerStartTimeout, time.Second)

	return time.Duration(restart-term) * time.Second
}

// TestRestartPolicy verifies that a container which isn't restarted keeps its outcome, and that
// on-failure restarts a failing container up to maxRetries.
func (suite *ContainersSuite) TestRestartPolicy() {
	// Short, so that waiting out a few restart delays to see nothing happen stays cheap.
	const restartDelay = time.Second

	for _, test := range []struct {
		name     string
		command  string
		restart  *containercfg.ContainerRestart
		state    containers.ContainerState
		exitCode int32
		runs     uint64
	}{
		{
			name:    "never",
			command: "exit 0",
			restart: &containercfg.ContainerRestart{
				RestartPolicy: configcontainer.ContainerRestartPolicyNever,
				RestartDelay:  new(restartDelay),
			},
			state: containers.ContainerStateSucceeded,
			runs:  1,
		},
		{
			name:    "on-failure-success",
			command: "exit 0",
			restart: &containercfg.ContainerRestart{
				RestartPolicy: configcontainer.ContainerRestartPolicyOnFailure,
				RestartDelay:  new(restartDelay),
			},
			state: containers.ContainerStateSucceeded,
			runs:  1,
		},
		{
			name:    "on-failure-retries",
			command: "exit 3",
			restart: &containercfg.ContainerRestart{
				RestartPolicy:     configcontainer.ContainerRestartPolicyOnFailure,
				RestartMaxRetries: new(2),
				RestartDelay:      new(restartDelay),
			},
			state:    containers.ContainerStateFailed,
			exitCode: 3,
			runs:     3,
		},
	} {
		suite.Run(test.name, func() {
			ctx, name, _ := suite.setupContainer("restart-" + test.name)

			doc := suite.shellContainer(name, test.command)
			doc.LifecycleConfig = &containercfg.ContainerLifecycle{RestartConfig: test.restart}

			suite.applyContainers(ctx, doc)

			finished := suite.assertContainerStatus(ctx, name, "finished",
				func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
					asrt.Equal(test.state, status.State, "error %q", status.Error)
					asrt.Equal(test.exitCode, status.ExitCode)
				})

			suite.Assert().Equal(test.runs-1, finished.Generation)

			// longer than the restart delay: it stays where it is
			time.Sleep(3 * restartDelay)

			suite.assertContainerStatus(ctx, name, "still finished",
				func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
					asrt.Equal(test.state, status.State)
					asrt.Equal(finished.Generation, status.Generation)
				})
		})
	}
}

// TestRestartBackoff verifies that the restart delay doubles for a container which keeps exiting.
//
// The container logs when it starts and exits right away, so the time between two starts bounds the
// restart delay from below. It doesn't log its exit: output written just before a quick exit isn't
// guaranteed to reach the log. The exact doubling and the cap are covered by the unit tests.
func (suite *ContainersSuite) TestRestartBackoff() {
	ctx, name, _ := suite.setupContainer("restart-backoff")

	doc := suite.shellContainer(name, "date +start=%s; exit 1")
	doc.LifecycleConfig = &containercfg.ContainerLifecycle{
		RestartConfig: &containercfg.ContainerRestart{RestartDelay: new(time.Second), RestartMaxDelay: new(2 * time.Second)},
	}

	suite.applyContainers(ctx, doc)

	var starts []int64

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		log, err := suite.readContainerLog(ctx, name)
		if !assert.NoError(collect, err) {
			return
		}

		starts = logTimes(log, "start=")

		assert.GreaterOrEqual(collect, len(starts), 4, "not restarted often enough yet:\n%s", log)
	}, containerStartTimeout, time.Second)

	// doubled once, then held at the cap
	for i, delay := range []int64{1, 2, 2} {
		suite.Assert().GreaterOrEqual(starts[i+1]-starts[i], delay, "restart %d", i+1)
	}
}

// logTimes returns the Unix times logged after prefix, one per line.
func logTimes(log, prefix string) []int64 {
	var times []int64

	for line := range strings.Lines(log) {
		_, value, found := strings.Cut(strings.TrimSpace(line), prefix)
		if !found {
			continue
		}

		if t, err := strconv.ParseInt(value, 10, 64); err == nil {
			times = append(times, t)
		}
	}

	return times
}

// TestDependsOnSucceeded verifies that a container depending on another one having succeeded starts
// only once that one is done.
func (suite *ContainersSuite) TestDependsOnSucceeded() {
	ctx, name, node := suite.setupContainer("dependson-succeeded")

	initName := name + "-init"

	// init can't go while the other container depends on it
	suite.T().Cleanup(func() {
		suite.RemoveMachineConfigDocumentsByName(client.WithNode(context.Background(), node), containercfg.ContainerConfigKind, name, initName)
	})

	initDoc := suite.shellContainer(initName, "sleep 2 && date +done=%s")
	initDoc.LifecycleConfig = &containercfg.ContainerLifecycle{
		RestartConfig: &containercfg.ContainerRestart{RestartPolicy: configcontainer.ContainerRestartPolicyNever},
	}

	doc := suite.shellContainer(name, "date +start=%s && sleep 3600")
	doc.LifecycleConfig = &containercfg.ContainerLifecycle{
		DependsOnConfig: &containercfg.ContainerDependsOn{
			ContainersConfig: []containercfg.ContainerDependency{
				{DependencyName: initName, DependencyCondition: configcontainer.ContainerDependencyConditionSucceeded},
			},
		},
	}

	suite.applyContainers(ctx, initDoc, doc)

	suite.assertContainerStatus(ctx, name, "waiting for "+initName,
		func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
			asrt.Equal(containers.ContainerStatePending, status.State)
			asrt.Contains(status.WaitingFor, "container: "+initName+" to succeed")
		})

	suite.assertContainerStatus(ctx, initName, "succeeded",
		func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
			asrt.Equal(containers.ContainerStateSucceeded, status.State, "error %q", status.Error)
		})

	suite.assertContainerRunning(ctx, name, "after "+initName+" succeeded")

	// the containers can't share a volume, as each gets its own SELinux categories, so the order is
	// checked by the times they log
	done := logTimes(suite.assertContainerLogged(ctx, initName, "done="), "done=")
	start := logTimes(suite.assertContainerLogged(ctx, name, "start="), "start=")

	suite.Require().Len(done, 1)
	suite.Require().Len(start, 1)
	suite.Assert().GreaterOrEqual(start[0], done[0], "started before %s was done", initName)
}

// TestContainerStatus verifies the aggregated, user-facing ContainerStatus.
func (suite *ContainersSuite) TestContainerStatus() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	ctx, name, _ := suite.setupContainer("status")

	// Runs long enough for "running" to be observable, then exits with a code nothing else here
	// produces, so the exit reported afterwards is unambiguously this container's. shellContainer
	// restarts it, so every stage below recurs and a missed window is caught on the next cycle.
	const exitCode = 7

	suite.applyContainers(ctx, suite.shellContainer(name, fmt.Sprintf("sleep 15; exit %d", exitCode)))

	running := suite.assertContainerStatus(ctx, name, "running",
		func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
			asrt.Equal(containers.ContainerStateRunning, status.State,
				"state is %s (error %q)", status.State, status.Error)
			asrt.Equal(containers.ContainerHealthHealthy, status.Health)
			asrt.NotZero(status.PID, "no PID reported")
			asrt.Empty(status.WaitingFor, "a running container is waiting on something")
			asrt.Empty(status.Error)
		})

	// What is reported is what the pull resolved to, not the reference that was asked for: the
	// instance runs the digest, so that is what the status has to show.
	suite.Assert().True(strings.HasPrefix(running.Image, "sha256:"),
		"reported image %q is not the resolved digest", running.Image)

	exited := suite.assertContainerStatus(ctx, name, "exited",
		func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
			asrt.Equal(containers.ContainerStateExited, status.State,
				"state is %s (error %q)", status.State, status.Error)
			asrt.Equal(containers.ContainerHealthDegraded, status.Health)
			asrt.Equal(int32(exitCode), status.ExitCode)
			asrt.Zero(status.PID, "a container that has exited still reports a PID")
		})

	// The replacement instance is created a restart interval after the exit, and for that whole
	// window there is no instance status to fold at all. The counter still has to climb across it:
	// the last execution's outcome is exactly what an operator is looking at while the restart is
	// pending.
	suite.T().Logf("waiting for container %q to be restarted", name)

	suite.assertContainerStatus(ctx, name, "restarted",
		func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
			asrt.Greater(status.RestartCount, exited.RestartCount,
				"still at restart %d, no replacement instance yet", exited.RestartCount)
		})

	suite.T().Logf("removing container config %q", name)

	suite.RemoveMachineConfigDocumentsByName(ctx, containercfg.ContainerConfigKind, name)

	rtestutils.AssertNoResource[*containers.ContainerStatus](ctx, suite.T(), suite.Client.State(), name)
}

// TestContainerStatusWaitingFor verifies that the gates holding a container back reach the
// aggregated status, which is the only place an operator can see why it has not started.
func (suite *ContainersSuite) TestContainerStatusWaitingFor() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	ctx, name, node := suite.setupContainer("status-gates")

	// Declared, but never found, so the mount never becomes ready and the container is withheld. The
	// same gate TestVolumeMountGate covers at the mount-status level; what is asserted here is that
	// the verdict is relayed all the way to the user-facing status.
	volumeName := fmt.Sprintf("itv-stgate-%04x", rand.Int31())

	doc := suite.newContainer(name, containerPauseImage)
	doc.MountsConfig = []containercfg.ContainerMount{
		{
			VolumeMount: &containercfg.VolumeMount{
				VolumeName:       volumeName,
				MountDestination: "/mnt/data",
			},
		},
	}

	suite.declareUnmountableVolume(ctx, node, name, volumeName, doc)

	suite.assertContainerStatus(ctx, name, "pending on the volume which is never mounted",
		func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
			asrt.Equal(containers.ContainerStatePending, status.State,
				"state is %s (error %q)", status.State, status.Error)
			asrt.Equal(containers.ContainerHealthPending, status.Health)
			asrt.Contains(status.WaitingFor, "mounts")
			asrt.Zero(status.PID)
		})

	suite.replaceWithUserVolume(ctx, node, volumeName)

	// The state and health of the started container are asserted by the helper; that the gate list
	// empties out again is what this adds.
	suite.assertContainerRunning(ctx, name, "once the volume was mounted")

	suite.assertContainerStatus(ctx, name, "no gates left",
		func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
			asrt.Empty(status.WaitingFor)
		})
}

// TestUnresolvableImage verifies that a container whose image cannot be pulled is withheld while the
// pull keeps retrying, and starts once the reference is corrected.
func (suite *ContainersSuite) TestUnresolvableImage() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	ctx, name, _ := suite.setupContainer("bad-image")

	// Built off the pause image rather than the shell one: the corrected container has to stay up
	// long enough for "running" to be observable, and alpine's default command exits at once.
	const badImage = containerPauseImage + "-no-such-tag"

	suite.applyContainers(ctx, suite.newContainer(name, badImage))

	// Pulling, not failed. Failed attempts are retried for image.PullTimeout, twenty minutes, so that a registry which is briefly unreachable or a mirror which comes up late
	// resolves without anything upstream re-triggering. A reference that will never resolve is
	// indistinguishable from those until the timeout expires, which is well beyond any deadline this
	// test should have, so the failed phase is not what gets asserted here.
	suite.T().Logf("waiting for the image pull of %q to be under way", name)

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), name,
		func(status *containers.ContainerImageStatus, asrt *assert.Assertions) {
			asrt.Equal(containers.ContainerImagePhasePulling, status.TypedSpec().Phase,
				"image is in phase %s (error %q)", status.TypedSpec().Phase, status.TypedSpec().Error)
			asrt.Empty(status.TypedSpec().Digest, "an unresolvable reference produced a digest")
			asrt.NotEmpty(status.TypedSpec().Error, "the failed pull attempt is not reported while retrying")
		})

	// The image phase is what the aggregate reports in its own right here: there is no instance to
	// fold, so pulling is read straight off the image status rather than from the gate list.
	suite.assertContainerStatus(ctx, name, "pulling an image that will not resolve",
		func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
			asrt.Equal(containers.ContainerStatePulling, status.State,
				"state is %s (error %q)", status.State, status.Error)
			asrt.Equal(containers.ContainerHealthPulling, status.Health)
		})

	// The point of the test: ContainerSpec.Ready withholds the container while the digest is
	// unresolved, so no instance is created however long the pull goes on.
	suite.assertNoInstance(ctx, name)

	suite.T().Logf("correcting the image reference of %q", name)

	// Changing the reference invalidates the in-flight pull, so this does not wait out the retries.
	suite.applyContainers(ctx, suite.newContainer(name, containerPauseImage))

	suite.assertContainerRunning(ctx, name, "after the image reference was corrected")
}

// TestEntrypointAndArgs verifies that entrypoint and args reach the container's process.
func (suite *ContainersSuite) TestEntrypointAndArgs() {
	suite.Run("entrypoint-and-args", func() {
		ctx, name, _ := suite.setupContainer("entrypoint-args")

		doc := suite.newContainer(name, containerShellImage)
		doc.ContainerEntrypoint = []string{"/bin/echo"}
		doc.ContainerArgs = []string{"entrypoint-and-args-ok"}

		suite.applyContainers(ctx, doc)

		suite.assertContainerLogged(ctx, name, "entrypoint-and-args-ok")
	})

	// The alpine image declares no ENTRYPOINT, so args alone become the command. The complementary
	// case -- args overriding CMD while the image's ENTRYPOINT is preserved -- needs an image that
	// declares one, and no such image is available to this suite.
	suite.Run("args-only", func() {
		ctx, name, _ := suite.setupContainer("args-only")

		doc := suite.newContainer(name, containerShellImage)
		doc.ContainerArgs = []string{"/bin/echo", "args-only-ok"}

		suite.applyContainers(ctx, doc)

		suite.assertContainerLogged(ctx, name, "args-only-ok")
	})
}

// TestWorkingDir verifies that workingDir is where the container's process starts.
func (suite *ContainersSuite) TestWorkingDir() {
	ctx, name, _ := suite.setupContainer("workingdir")

	doc := suite.shellContainer(name, "echo cwd=$(pwd)")
	doc.ContainerWorkingDir = "/tmp"

	suite.applyContainers(ctx, doc)

	logs := suite.assertContainerLogged(ctx, name, "cwd=")

	suite.Assert().Contains(logs, "cwd=/tmp", "the container did not start in its configured workingDir")
}

// TestRunAs verifies that runAs sets the container process's user and group.
func (suite *ContainersSuite) TestRunAs() {
	ctx, name, _ := suite.setupContainer("runas")

	var (
		uid uint32 = 1234
		gid uint32 = 5678
	)

	doc := suite.shellContainer(name, "echo uid=$(id -u) gid=$(id -g)")
	doc.RunAsConfig = &containercfg.ContainerRunAs{
		RunAsUID: &uid,
		RunAsGID: &gid,
	}

	suite.applyContainers(ctx, doc)

	logs := suite.assertContainerLogged(ctx, name, "uid=")

	suite.Assert().Contains(logs, fmt.Sprintf("uid=%d gid=%d", uid, gid),
		"the container process did not run as the configured user and group")
}

// TestDefaultRlimits verifies that containers get the Talos default open file limit instead of
// containerd's 1024.
func (suite *ContainersSuite) TestDefaultRlimits() {
	ctx, name, _ := suite.setupContainer("rlimits")

	doc := suite.shellContainer(name, "echo nofile=$(ulimit -Sn)/$(ulimit -Hn)")

	suite.applyContainers(ctx, doc)

	logs := suite.assertContainerLogged(ctx, name, "nofile=")

	suite.Assert().Contains(logs,
		fmt.Sprintf("nofile=%d/%d", constants.TalosContainersDefaultNofile, constants.TalosContainersDefaultNofile),
		"the container did not get the default open file limit")
}

// TestCapabilities verifies that the capability set the container ends up with follows the profile
// and the explicit add/drop lists.
func (suite *ContainersSuite) TestCapabilities() {
	// Reading CapEff rather than probing a privileged operation: it is the effective set itself, so
	// the assertion cannot pass for an unrelated reason.
	const readCapEff = "grep '^CapEff:' /proc/self/status"

	suite.Run("privileged-has-capabilities", func() {
		ctx, name, _ := suite.setupContainer("caps-privileged")

		doc := suite.shellContainer(name, readCapEff)
		doc.SecurityConfig = &containercfg.ContainerSecurity{
			SecurityProfile: configcontainer.ContainerSecurityProfilePrivileged,
		}

		suite.applyContainers(ctx, doc)

		logs := suite.assertContainerLogged(ctx, name, "CapEff:")
		suite.Assert().NotContains(logs, "CapEff:\t0000000000000000",
			"privileged container has an empty effective capability set")
	})

	// drop is applied on top of the profile, so pairing it with privileged is the only way to tell a
	// working drop apart from a profile that had dropped everything anyway.
	suite.Run("drop-all-overrides-privileged", func() {
		ctx, name, _ := suite.setupContainer("caps-drop-all")

		doc := suite.shellContainer(name, readCapEff)
		doc.SecurityConfig = &containercfg.ContainerSecurity{
			SecurityProfile: configcontainer.ContainerSecurityProfilePrivileged,
			SecurityCapabilities: &containercfg.ContainerCapabilities{
				CapabilitiesDropConfig: []string{"ALL"},
			},
		}

		suite.applyContainers(ctx, doc)

		logs := suite.assertContainerLogged(ctx, name, "CapEff:")

		suite.Assert().Contains(logs, "CapEff:\t0000000000000000",
			"dropping ALL did not clear the capability set the privileged profile granted")
	})

	suite.Run("restricted-has-no-capabilities", func() {
		ctx, name, _ := suite.setupContainer("caps-restricted")

		// No security stanza at all: restricted is the default.
		suite.applyContainers(ctx, suite.shellContainer(name, readCapEff))

		logs := suite.assertContainerLogged(ctx, name, "CapEff:")

		suite.Assert().Contains(logs, "CapEff:\t0000000000000000",
			"the restricted profile left capabilities in the effective set")
	})

	// A non-root process loses every capability that is not ambient on execve, so this is the case
	// that tells an added capability that is merely bounded apart from one that is actually usable.
	suite.Run("non-root-added-capability-effective", func() {
		ctx, name, _ := suite.setupContainer("caps-non-root-add")

		var (
			uid uint32 = 65534
			gid uint32 = 65534
		)

		doc := suite.shellContainer(name, readCapSets)
		doc.RunAsConfig = &containercfg.ContainerRunAs{
			RunAsUID: &uid,
			RunAsGID: &gid,
		}
		doc.SecurityConfig = &containercfg.ContainerSecurity{
			SecurityCapabilities: &containercfg.ContainerCapabilities{
				CapabilitiesDropConfig: []string{"ALL"},
				CapabilitiesAddConfig:  []string{"NET_BIND_SERVICE"},
			},
		}

		suite.applyContainers(ctx, doc)

		logs := suite.assertContainerLogged(ctx, name, "CapAmb:")

		// CAP_NET_BIND_SERVICE is bit 10. Every set is checked, so that a capability leaking into
		// bounding or permitted alongside it is caught too, not only a missing one.
		for _, set := range capSets {
			suite.Assert().Equal("0000000000000400", suite.capSet(logs, set),
				"%s is not exactly the added capability for a non-root process", set)
		}
	})

	// The privileged profile has no add list at all, so this is what tells a non-root fix tied to
	// add apart from one covering every capability the container ends up with.
	suite.Run("non-root-privileged-effective", func() {
		ctx, name, _ := suite.setupContainer("caps-non-root-privileged")

		var (
			uid uint32 = 65534
			gid uint32 = 65534
		)

		doc := suite.shellContainer(name, readCapSets)
		doc.RunAsConfig = &containercfg.ContainerRunAs{
			RunAsUID: &uid,
			RunAsGID: &gid,
		}
		doc.SecurityConfig = &containercfg.ContainerSecurity{
			SecurityProfile: configcontainer.ContainerSecurityProfilePrivileged,
		}

		suite.applyContainers(ctx, doc)

		logs := suite.assertContainerLogged(ctx, name, "CapAmb:")

		// The grantable set depends on the kernel, so compare the sets against one another rather
		// than against a fixed mask.
		bounding := suite.capSet(logs, "CapBnd")

		suite.Assert().NotEqual("0000000000000000", bounding, "privileged container has an empty bounding set")

		for _, set := range []string{"CapInh", "CapPrm", "CapEff", "CapAmb"} {
			suite.Assert().Equal(bounding, suite.capSet(logs, set),
				"%s differs from the bounding set for a non-root privileged process", set)
		}
	})
}

// readCapSets prints every capability set of the container process.
const readCapSets = "grep -E '^Cap(Inh|Prm|Eff|Bnd|Amb):' /proc/self/status"

// capSets lists the capability sets readCapSets prints.
var capSets = []string{"CapInh", "CapPrm", "CapEff", "CapBnd", "CapAmb"}

// capSet extracts the hex mask of the named capability set from the container logs.
func (suite *ContainersSuite) capSet(logs, set string) string {
	_, rest, found := strings.Cut(logs, set+":\t")
	suite.Require().True(found, "no %s line in the container logs:\n%s", set, logs)

	mask, _, _ := strings.Cut(rest, "\n")

	return strings.TrimSpace(mask)
}

// TestSeccompProfile verifies that every container is filtered by the default seccomp profile, the
// privileged ones included, unless it explicitly asks to run unconfined or with a localhost profile.
func (suite *ContainersSuite) TestSeccompProfile() {
	// Reading the Seccomp mode rather than probing a filtered syscall: 2 is filter mode, 0 is none, so
	// the assertion cannot pass for an unrelated reason.
	const readSeccomp = "grep '^Seccomp:' /proc/self/status"

	suite.Run("privileged-is-filtered", func() {
		ctx, name, _ := suite.setupContainer("seccomp-privileged")

		doc := suite.shellContainer(name, readSeccomp)
		doc.SecurityConfig = &containercfg.ContainerSecurity{
			SecurityProfile: configcontainer.ContainerSecurityProfilePrivileged,
		}

		suite.applyContainers(ctx, doc)

		logs := suite.assertContainerLogged(ctx, name, "Seccomp:")

		suite.Assert().Contains(logs, "Seccomp:\t2", "a privileged container should still be filtered by the default seccomp profile")
	})

	suite.Run("privileged-unconfined", func() {
		ctx, name, _ := suite.setupContainer("seccomp-unconfined")

		doc := suite.shellContainer(name, readSeccomp)
		doc.SecurityConfig = &containercfg.ContainerSecurity{
			SecurityProfile: configcontainer.ContainerSecurityProfilePrivileged,
			SecuritySeccompProfile: &containercfg.ContainerSeccomp{
				SeccompType: configcontainer.ContainerSeccompProfileUnconfined,
			},
		}

		suite.applyContainers(ctx, doc)

		logs := suite.assertContainerLogged(ctx, name, "Seccomp:")

		suite.Assert().Contains(logs, "Seccomp:\t0", "seccompProfile: unconfined should leave the container unfiltered")
	})

	suite.Run("localhost", func() {
		ctx, name, _ := suite.setupContainer("seccomp-localhost")

		const probe = "grep '^Seccomp:' /proc/self/status; " +
			"mkdir /probe/dir >/dev/null 2>&1 && echo MKDIR-ALLOWED || echo MKDIR-DENIED; " +
			"sleep 3600"

		profile := suite.newSeccompProfile(name, "deny-mkdir", map[string]any{
			"defaultAction": "SCMP_ACT_ALLOW",
			"syscalls": []any{
				map[string]any{
					"names":    []any{"mkdir", "mkdirat"},
					"action":   "SCMP_ACT_ERRNO",
					"errnoRet": 1,
				},
			},
		})

		doc := suite.shellContainer(name, probe)
		// The shell is PID 1 and ignores SIGTERM, so the restart on the profile edit below would
		// otherwise wait out the whole default stop timeout.
		doc.LifecycleConfig = &containercfg.ContainerLifecycle{StopTimeoutConfig: new(time.Second)}
		doc.MountsConfig = []containercfg.ContainerMount{
			{
				TmpfsMount: &containercfg.TmpfsMount{
					MountDestination: "/probe",
					MountSize:        "1Mi",
				},
			},
		}
		doc.SecurityConfig = &containercfg.ContainerSecurity{
			SecuritySeccompProfile: &containercfg.ContainerSeccomp{
				SeccompType:             configcontainer.ContainerSeccompProfileLocalhost,
				SeccompLocalhostProfile: profile.Name(),
			},
		}

		suite.PatchMachineConfig(ctx, profile, doc)

		logs := suite.assertContainerLogged(ctx, name, "MKDIR-ALLOWED", "MKDIR-DENIED")

		suite.Assert().Contains(logs, "Seccomp:\t2", "a localhost profile should filter the container")
		suite.Assert().Contains(logs, "MKDIR-DENIED", "the localhost profile should replace the default one")
		suite.Assert().NotContains(logs, "MKDIR-ALLOWED", "the localhost profile should replace the default one")

		// The profile is also published for the kubelet, like any other declared profile.
		rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), profile.Name(),
			func(res *crires.SeccompProfile, asrt *assert.Assertions) {
				asrt.Equal(profile.Name(), res.TypedSpec().Name)
			})

		// Editing only the profile restarts the container with the edited profile: the first
		// instance is still sleeping, so nothing else could log the marker.
		edited := cricfg.NewSeccompProfileConfigV1Alpha1(profile.Name())
		edited.ProfileConfig.Object = map[string]any{"defaultAction": "SCMP_ACT_ALLOW"}

		suite.PatchMachineConfig(ctx, edited)

		suite.assertContainerLogged(ctx, name, "MKDIR-ALLOWED")
	})
}

// TestSecurityProfileRootfs verifies that the restricted profile mounts the rootfs read-only and that
// privileged does not.
func (suite *ContainersSuite) TestSecurityProfileRootfs() {
	suite.assertSecurityProfileProbe("rootfs",
		"touch /rootfs-probe && echo WRITABLE || echo READONLY",
		"READONLY", "WRITABLE",
		"the restricted profile should mount the rootfs read-only",
		"the privileged profile should not mount the rootfs read-only",
	)
}

// TestReadOnlyRootFSOverride verifies that readOnlyRootFS overrides the profile's rootfs default in
// both directions, and that a writable rootfs leaves sysfs read-only without the privileged profile.
func (suite *ContainersSuite) TestReadOnlyRootFSOverride() {
	const probe = `touch /rootfs-probe && echo ROOTFS_WRITABLE || echo ROOTFS_READONLY; ` +
		`awk '$2 == "/sys" { split($4, o, ","); print "SYSFS_" toupper(o[1]) }' /proc/mounts`

	suite.Run("restricted writable", func() {
		ctx, name, _ := suite.setupContainer("rootfs-override-restricted")

		doc := suite.shellContainer(name, probe)
		doc.SecurityConfig = &containercfg.ContainerSecurity{
			SecurityReadOnlyRootFS: new(false),
		}

		suite.applyContainers(ctx, doc)

		logs := suite.assertContainerLogged(ctx, name, "SYSFS_RO", "SYSFS_RW")

		suite.Assert().Contains(logs, "ROOTFS_WRITABLE", "readOnlyRootFS: false should make the rootfs writable")
		suite.Assert().Contains(logs, "SYSFS_RO", "a writable rootfs should not make sysfs writable")
	})

	suite.Run("privileged read-only", func() {
		ctx, name, _ := suite.setupContainer("rootfs-override-privileged")

		doc := suite.shellContainer(name, probe)
		doc.SecurityConfig = &containercfg.ContainerSecurity{
			SecurityProfile:        configcontainer.ContainerSecurityProfilePrivileged,
			SecurityReadOnlyRootFS: new(true),
		}

		suite.applyContainers(ctx, doc)

		logs := suite.assertContainerLogged(ctx, name, "SYSFS_RO", "SYSFS_RW")

		suite.Assert().Contains(logs, "ROOTFS_READONLY", "readOnlyRootFS: true should make the rootfs read-only")
		suite.Assert().Contains(logs, "SYSFS_RW", "the privileged profile should still mount sysfs read-write")
	})
}

// TestSecurityProfileSysfs verifies that the restricted profile mounts sysfs read-only and that
// privileged mounts it read-write.
//
// Reading the mount options rather than writing a sysfs attribute: a successful write would change
// the host, since sysfs is not namespaced.
func (suite *ContainersSuite) TestSecurityProfileSysfs() {
	suite.assertSecurityProfileProbe("sysfs",
		`awk '$2 == "/sys" { split($4, o, ","); print "SYSFS_" toupper(o[1]) }' /proc/mounts`,
		"SYSFS_RO", "SYSFS_RW",
		"the restricted profile should mount sysfs read-only",
		"the privileged profile should mount sysfs read-write",
	)
}

// assertSecurityProfileProbe runs probe in a restricted and in a privileged container, and asserts
// that each logs its expected marker. The probe must print exactly one of the two markers.
func (suite *ContainersSuite) assertSecurityProfileProbe(
	prefix, probe, restrictedWant, privilegedWant, restrictedMsg, privilegedMsg string,
) {
	suite.Run("restricted", func() {
		ctx, name, _ := suite.setupContainer(prefix + "-restricted")

		suite.applyContainers(ctx, suite.shellContainer(name, probe))

		logs := suite.assertContainerLogged(ctx, name, restrictedWant, privilegedWant)

		suite.Assert().Contains(logs, restrictedWant, restrictedMsg)
	})

	suite.Run("privileged", func() {
		ctx, name, _ := suite.setupContainer(prefix + "-privileged")

		doc := suite.shellContainer(name, probe)
		doc.SecurityConfig = &containercfg.ContainerSecurity{
			SecurityProfile: configcontainer.ContainerSecurityProfilePrivileged,
		}

		suite.applyContainers(ctx, doc)

		logs := suite.assertContainerLogged(ctx, name, restrictedWant, privilegedWant)

		suite.Assert().Contains(logs, privilegedWant, privilegedMsg)
	})
}

// TestResourceLimits verifies that resource limits reach the instance spec and the container's cgroup.
func (suite *ContainersSuite) TestResourceLimits() {
	ctx, name, _ := suite.setupContainer("resources")

	const (
		memoryLimit      = "64Mi"
		memoryLimitBytes = 64 * 1024 * 1024
		swapLimit        = "16Mi"
		swapLimitBytes   = 16 * 1024 * 1024
		cpuLimit         = "500m"
		// 500 millicores as a quota over the 100000us period the runner uses.
		cpuMaxWant = "50000 100000"
	)

	doc := suite.newContainer(name, containerPauseImage)
	doc.ResourcesConfig = &containercfg.ContainerResources{
		Limits: &containercfg.ContainerResourceLimits{
			CPU:    cpuLimit,
			Memory: memoryLimit,
			Swap:   swapLimit,
		},
	}

	suite.applyContainers(ctx, doc)

	instanceID, _ := suite.assertContainerRunning(ctx, name, "with resource limits")

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), instanceID,
		func(instance *containers.ContainerInstanceSpec, asrt *assert.Assertions) {
			asrt.EqualValues(memoryLimitBytes, instance.TypedSpec().Resources.MemoryLimit)
			asrt.NotZero(instance.TypedSpec().Resources.CPULimit)

			if asrt.NotNil(instance.TypedSpec().Resources.SwapLimit) {
				asrt.EqualValues(swapLimitBytes, *instance.TypedSpec().Resources.SwapLimit)
			}
		})

	if !suite.Capabilities().RunsTalosKernel {
		suite.T().Log("skipping the cgroup assertions: cgroups are nested in container mode, so the " +
			"container's cgroup is not at a path this test can predict")

		return
	}

	// The cgroup is keyed by container, not by instance, so the path is stable across restarts.
	cgroupPath := fmt.Sprintf("/sys/fs/cgroup/%s/%s", constants.CgroupTalosContainersRoot, name)

	suite.Assert().Equal(fmt.Sprintf("%d", memoryLimitBytes), suite.ReadFile(ctx, cgroupPath+"/memory.max"))
	suite.Assert().Equal(fmt.Sprintf("%d", swapLimitBytes), suite.ReadFile(ctx, cgroupPath+"/memory.swap.max"))
	suite.Assert().Equal(cpuMaxWant, suite.ReadFile(ctx, cgroupPath+"/cpu.max"))
}

// TestNetworkModes verifies that the network mode decides both the container's network namespace and
// whether the host's network files are visible in it.
func (suite *ContainersSuite) TestNetworkModes() {
	const describeNetwork = "echo IFACES=$(grep -o '^[^:]*:' /proc/net/dev | tr -d ' :' | tr '\n' ',')END; " +
		"if [ \"$(wc -l < /proc/net/route)\" -le 1 ]; then echo NO-ROUTES; else echo HAS-ROUTES; fi; " +
		"grep -q nameserver /etc/resolv.conf 2>/dev/null && echo RESOLV=present || echo RESOLV=absent"

	suite.Run("none", func() {
		ctx, name, _ := suite.setupContainer("net-none")

		hostOnly := suite.hostOnlyInterfaces(ctx)

		// No network stanza at all: none is the default.
		suite.applyContainers(ctx, suite.shellContainer(name, describeNetwork))

		logs := suite.assertContainerLogged(ctx, name, "RESOLV=present", "RESOLV=absent")

		for _, iface := range hostOnly {
			suite.Assert().NotContains(logs, iface+",",
				"a container in network mode none should not see the host interface %q", iface)
		}

		suite.Assert().Contains(logs, "NO-ROUTES",
			"a container in network mode none should have no routes")
		suite.Assert().Contains(logs, "RESOLV=absent",
			"a container with its own network namespace should not see the host's resolv.conf")
	})

	suite.Run("host", func() {
		ctx, name, _ := suite.setupContainer("net-host")

		hostOnly := suite.hostOnlyInterfaces(ctx)

		doc := suite.shellContainer(name, describeNetwork)
		doc.NetworkConfig = &containercfg.ContainerNetwork{
			NetworkMode: configcontainer.ContainerNetworkModeHost,
		}

		suite.applyContainers(ctx, doc)

		logs := suite.assertContainerLogged(ctx, name, "RESOLV=present", "RESOLV=absent")

		// Any one of them is proof that the namespace is shared, and only one is asserted because the
		// host's list includes pod veth devices which come and go: requiring all of them would fail
		// whenever one was torn down between reading the list and running the container.
		seesHostInterface := slices.ContainsFunc(hostOnly, func(iface string) bool {
			return strings.Contains(logs, iface+",")
		})

		suite.Assert().True(seesHostInterface,
			"a container sharing the host network saw none of the host's own interfaces %v", hostOnly)

		suite.Assert().Contains(logs, "HAS-ROUTES",
			"a container sharing the host network should see the host's routes")
		suite.Assert().Contains(logs, "RESOLV=present",
			"a container sharing the host network should see the host's resolv.conf")
	})

	suite.Run("bridge", func() {
		node := suite.RandomDiscoveredNodeInternalIP()
		bridgeName := suite.setupBridge(node)

		ctx, serverName := suite.setupContainerOn("net-bridge-server", node)
		_, clientName := suite.setupContainerOn("net-bridge-client", node)

		server := bridgedContainer(suite.shellContainer(serverName, bridgeServerCommand), bridgeName, "198.18.250.11/24")
		clientDoc := bridgedContainer(suite.shellContainer(clientName, describeNetwork+"; "+bridgeClientCommand("198.18.250.11")), bridgeName, "198.18.250.10/24")

		suite.applyContainers(ctx, server, clientDoc)

		logs := suite.assertContainerLogged(ctx, clientName, "REACH=ok", "REACH=fail")

		suite.Assert().Contains(logs, "eth0,", "a container in network mode bridge should have its interface")
		suite.Assert().Contains(logs, "HAS-ROUTES", "a container in network mode bridge should have its routes")
		suite.Assert().Contains(logs, "REACH=ok", "containers on the same bridge should reach each other")
	})

	// A container declared before its bridge waits for it, and one whose bridge is recreated under it
	// is put back on the new bridge without being restarted.
	suite.Run("bridge lifecycle", func() {
		node := suite.RandomDiscoveredNodeInternalIP()
		nodeCtx := client.WithNode(suite.ctx, node)
		bridgeName := fmt.Sprintf("brtest%04x", rand.Int31n(0x10000))

		bridgeDoc := networkcfg.NewBridgeConfigV1Alpha1(bridgeName)
		deleteBridge := map[string]any{
			"apiVersion": "v1alpha1",
			"kind":       networkcfg.BridgeKind,
			"name":       bridgeName,
			"$patch":     "delete",
		}

		bridgeDeclared := false

		// registered first, so it runs after the containers are gone
		suite.T().Cleanup(func() {
			if bridgeDeclared {
				suite.PatchMachineConfig(client.WithNode(context.Background(), node), deleteBridge)
			}
		})

		ctx, serverName := suite.setupContainerOn("net-bridge-lifecycle-server", node)
		_, clientName := suite.setupContainerOn("net-bridge-lifecycle-client", node)

		suite.applyContainers(ctx, bridgedContainer(suite.shellContainer(serverName, bridgeServerCommand), bridgeName, "198.18.251.11/24"))

		rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), serverName,
			func(res *containers.ContainerDependencyStatus, asrt *assert.Assertions) {
				asrt.Contains(res.TypedSpec().WaitingFor, "link: "+bridgeName)
			})

		suite.PatchMachineConfig(nodeCtx, bridgeDoc)

		bridgeDeclared = true

		instanceID, _ := suite.assertContainerRunning(ctx, serverName, "once its bridge exists")

		suite.PatchMachineConfig(nodeCtx, deleteBridge)

		bridgeDeclared = false

		rtestutils.AssertNoResource[*network.LinkStatus](ctx, suite.T(), suite.Client.State(), bridgeName)

		suite.PatchMachineConfig(nodeCtx, bridgeDoc)

		bridgeDeclared = true

		rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), bridgeName,
			func(res *network.LinkStatus, asrt *assert.Assertions) {
				asrt.Equal("bridge", res.TypedSpec().Kind)
			})

		suite.applyContainers(ctx, bridgedContainer(suite.shellContainer(clientName, bridgeClientCommand("198.18.251.11")), bridgeName, "198.18.251.10/24"))

		logs := suite.assertContainerLogged(ctx, clientName, "REACH=ok", "REACH=fail")

		suite.Assert().Contains(logs, "REACH=ok", "a container should be reachable again once its bridge is recreated")

		newestID, _ := suite.assertContainerRunning(ctx, serverName, "after its bridge was recreated")
		suite.Assert().Equal(instanceID, newestID, "re-attaching to a recreated bridge should not restart the container")
	})

	// Removing a bridged container takes its host veth and its pinned namespace with it.
	suite.Run("bridge teardown", func() {
		node := suite.RandomDiscoveredNodeInternalIP()
		bridgeName := suite.setupBridge(node)

		ctx, name := suite.setupContainerOn("net-bridge-teardown", node)

		suite.applyContainers(ctx, bridgedContainer(suite.shellContainer(name, bridgeServerCommand), bridgeName, "198.18.240.11/24"))

		instanceID, _ := suite.assertContainerRunning(ctx, name, "on its bridge")

		suite.Assert().Len(suite.bridgePorts(ctx, bridgeName), 1, "a running container should be a port of its bridge")
		suite.Assert().True(suite.netnsPinned(ctx, instanceID), "a running container should have its namespace pinned")

		suite.RemoveMachineConfigDocumentsByName(ctx, containercfg.ContainerConfigKind, name)

		rtestutils.AssertNoResource[*containers.ContainerSpec](ctx, suite.T(), suite.Client.State(), name)
		suite.assertNoContainerdContainer(ctx, name)

		suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
			asrt := assert.New(collect)

			asrt.Empty(suite.bridgePorts(ctx, bridgeName), "the host veth of a removed container should be gone")
			asrt.False(suite.netnsPinned(ctx, instanceID), "the pinned namespace of a removed container should be gone")
		}, time.Minute, time.Second)
	})

	// A container that exits and is restarted gets a fresh namespace and veth, on the same address.
	suite.Run("bridge restart", func() {
		node := suite.RandomDiscoveredNodeInternalIP()
		bridgeName := suite.setupBridge(node)

		ctx, serverName := suite.setupContainerOn("net-bridge-restart-server", node)
		_, firstClientName := suite.setupContainerOn("net-bridge-restart-client-first", node)
		_, secondClientName := suite.setupContainerOn("net-bridge-restart-client-second", node)

		// answers once and exits, so serving a client is what makes it restart
		server := bridgedContainer(suite.shellContainer(serverName, "echo bridge-hello | nc -l -p 8080"), bridgeName, "198.18.241.11/24")
		firstClient := bridgedContainer(suite.shellContainer(firstClientName, bridgeClientCommand("198.18.241.11")+"; sleep 3600"), bridgeName, "198.18.241.10/24")

		suite.applyContainers(ctx, server, firstClient)

		suite.Assert().Contains(suite.assertContainerLogged(ctx, firstClientName, "REACH=ok", "REACH=fail"), "REACH=ok")

		_, first := suite.assertNewestInstance(ctx, serverName, "after serving",
			func(status *containers.ContainerInstanceStatusSpec, _ *assert.Assertions) bool {
				return status.Phase == containers.ContainerInstancePhaseRunning
			})

		suite.assertNewestInstance(ctx, serverName, "restarted",
			func(status *containers.ContainerInstanceStatusSpec, asrt *assert.Assertions) bool {
				return asrt.Greater(status.Generation, first.Generation) && asrt.Equal(containers.ContainerInstancePhaseRunning, status.Phase)
			})

		suite.applyContainers(ctx, bridgedContainer(
			suite.shellContainer(secondClientName, bridgeClientCommand("198.18.241.11")+"; sleep 3600"), bridgeName, "198.18.241.12/24"))

		suite.Assert().Contains(suite.assertContainerLogged(ctx, secondClientName, "REACH=ok", "REACH=fail"), "REACH=ok",
			"a restarted container should be reachable at its address again")
	})

	// A change to the interfaces replaces the instance, and leaves only the new one on the bridge.
	suite.Run("bridge reconfigure", func() {
		node := suite.RandomDiscoveredNodeInternalIP()
		bridgeName := suite.setupBridge(node)

		ctx, serverName := suite.setupContainerOn("net-bridge-reconfigure-server", node)
		_, clientName := suite.setupContainerOn("net-bridge-reconfigure-client", node)

		suite.applyContainers(ctx, bridgedContainer(suite.shellContainer(serverName, bridgeServerCommand), bridgeName, "198.18.242.11/24"))

		oldInstanceID, _ := suite.assertContainerRunning(ctx, serverName, "at its first address")

		// replaced rather than patched: a patch would merge the address lists
		suite.replaceContainer(ctx, bridgedContainer(suite.shellContainer(serverName, bridgeServerCommand), bridgeName, "198.18.242.12/24"))

		rtestutils.AssertNoResource[*containers.ContainerInstanceSpec](ctx, suite.T(), suite.Client.State(), oldInstanceID)

		newInstanceID, _ := suite.assertContainerRunning(ctx, serverName, "at its second address")
		suite.Assert().NotEqual(oldInstanceID, newInstanceID)

		suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
			assert.New(collect).Len(suite.bridgePorts(ctx, bridgeName), 1, "only the new instance should be on the bridge")
		}, time.Minute, time.Second)

		suite.applyContainers(ctx, bridgedContainer(
			suite.shellContainer(clientName, bridgeClientCommand("198.18.242.12")), bridgeName, "198.18.242.10/24"))

		suite.Assert().Contains(suite.assertContainerLogged(ctx, clientName, "REACH=ok", "REACH=fail"), "REACH=ok",
			"the container should be reachable at its new address")
	})

	// The health check of a bridged container runs in its namespace: nothing listens on the host.
	suite.Run("bridge health check", func() {
		node := suite.RandomDiscoveredNodeInternalIP()
		bridgeName := suite.setupBridge(node)

		ctx, name := suite.setupContainerOn("net-bridge-health", node)

		doc := bridgedContainer(suite.shellContainer(name, bridgeServerCommand), bridgeName, "198.18.243.11/24")
		doc.LifecycleConfig = &containercfg.ContainerLifecycle{
			HealthCheckConfig: &containercfg.ContainerHealthCheck{
				TCPCheck:      &containercfg.ContainerTCPHealthCheck{CheckPort: 8080},
				CheckInterval: 2 * time.Second,
			},
		}

		suite.applyContainers(ctx, doc)

		instanceID, _ := suite.assertContainerRunning(ctx, name, "healthy once the check passes")

		rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), instanceID,
			func(status *containers.ContainerHealthStatus, asrt *assert.Assertions) {
				asrt.True(status.TypedSpec().Healthy, "health check message %q", status.TypedSpec().Message)
			})
	})

	// Two interfaces on two bridges, with IPv6 and a route with a destination.
	suite.Run("bridge dual stack", func() {
		node := suite.RandomDiscoveredNodeInternalIP()
		firstBridge, secondBridge := suite.setupBridge(node), suite.setupBridge(node)

		ctx, name := suite.setupContainerOn("net-bridge-dual", node)

		route := func(destination, gateway string) containercfg.ContainerRoute {
			var r containercfg.ContainerRoute

			if destination != "" {
				r.RouteDestination = meta.Prefix{Prefix: netip.MustParsePrefix(destination)}
			}

			r.RouteGateway = meta.Addr{Addr: netip.MustParseAddr(gateway)}

			return r
		}

		prefixes := func(addresses ...string) []meta.Prefix {
			return xslices.Map(addresses, func(a string) meta.Prefix { return meta.Prefix{Prefix: netip.MustParsePrefix(a)} })
		}

		doc := suite.shellContainer(name, "echo IFACES=$(grep -o '^[^:]*:' /proc/net/dev | tr -d ' :' | tr '\\n' ',')END; "+
			"echo V6ADDRS=$(cat /proc/net/if_inet6 | tr '\\n' ';'); "+
			"echo V4ROUTES=$(cat /proc/net/route | tr '\\t\\n' ' ;'); "+
			"echo V6ROUTES=$(cat /proc/net/ipv6_route | tr '\\n' ';'); "+
			"echo NETDONE; sleep 3600")
		doc.NetworkConfig = &containercfg.ContainerNetwork{
			NetworkMode: configcontainer.ContainerNetworkModeBridge,
			InterfacesConfig: []containercfg.ContainerNetworkInterface{
				{
					InterfaceName: "eth0",
					InterfaceLink: firstBridge,
					AddressingConfig: containercfg.ContainerAddressing{StaticConfig: &containercfg.ContainerStaticAddressing{
						AddressesConfig: prefixes("198.18.252.10/24"),
						RoutesConfig:    []containercfg.ContainerRoute{route("", "198.18.252.1")},
					}},
				},
				{
					InterfaceName: "eth1",
					InterfaceLink: secondBridge,
					AddressingConfig: containercfg.ContainerAddressing{StaticConfig: &containercfg.ContainerStaticAddressing{
						AddressesConfig: prefixes("198.18.253.10/24", "fd00:5::10/64"),
						RoutesConfig:    []containercfg.ContainerRoute{route("198.18.254.0/24", "198.18.253.1"), route("", "fd00:5::1")},
					}},
				},
			},
		}

		suite.applyContainers(ctx, doc)

		logs := suite.assertContainerLogged(ctx, name, "NETDONE")

		suite.Assert().Contains(logs, "eth0,", "the first interface")
		suite.Assert().Contains(logs, "eth1,", "the second interface")

		// /proc/net/route prints addresses as little-endian hex
		suite.Assert().Contains(logs, "eth0 00000000 01FC12C6", "the IPv4 default route via 198.18.252.1")
		suite.Assert().Contains(logs, "eth1 00FE12C6 01FD12C6", "the route to 198.18.254.0/24 via 198.18.253.1")

		suite.Assert().Contains(logs, "fd000005000000000000000000000010", "the IPv6 address fd00:5::10")
		suite.Assert().Contains(logs, "fd000005000000000000000000000001", "the IPv6 default route via fd00:5::1")
	})

	// The host reaches a bridged container through an address on the bridge.
	suite.Run("bridge host reachability", func() {
		node := suite.RandomDiscoveredNodeInternalIP()
		bridgeName := suite.setupBridge(node, "198.18.255.1/24")

		ctx, serverName := suite.setupContainerOn("net-bridge-host-server", node)
		_, clientName := suite.setupContainerOn("net-bridge-host-client", node)

		client := suite.shellContainer(clientName, bridgeClientCommand("198.18.255.11"))
		client.NetworkConfig = &containercfg.ContainerNetwork{NetworkMode: configcontainer.ContainerNetworkModeHost}

		suite.applyContainers(ctx,
			bridgedContainer(suite.shellContainer(serverName, bridgeServerCommand), bridgeName, "198.18.255.11/24"), client)

		suite.Assert().Contains(suite.assertContainerLogged(ctx, clientName, "REACH=ok", "REACH=fail"), "REACH=ok",
			"a container on the host network should reach a bridged one through the bridge's address")
	})

	// Any host bridge can be referenced, not only one declared by a BridgeConfig.
	suite.Run("bridge not declared in config", func() {
		node := suite.RandomDiscoveredNodeInternalIP()
		bridgeName := fmt.Sprintf("brext%04x", rand.Int31n(0x10000))

		ctx, creatorName := suite.setupContainerOn("net-bridge-external-creator", node)
		_, serverName := suite.setupContainerOn("net-bridge-external-server", node)
		_, clientName := suite.setupContainerOn("net-bridge-external-client", node)

		// the bridge outlives the container unless deleted on stop
		creator := suite.shellContainer(creatorName,
			"trap 'ip link del "+bridgeName+"; exit 0' TERM; "+
				"ip link add "+bridgeName+" type bridge && ip link set "+bridgeName+" up && echo BRIDGE=created || echo BRIDGE=failed; "+
				"while true; do sleep 1; done")
		creator.NetworkConfig = &containercfg.ContainerNetwork{NetworkMode: configcontainer.ContainerNetworkModeHost}
		creator.SecurityConfig = &containercfg.ContainerSecurity{
			SecurityCapabilities: &containercfg.ContainerCapabilities{CapabilitiesAddConfig: []string{"NET_ADMIN"}},
		}

		// Declared before the bridge exists: accepted, and waits for it.
		suite.applyContainers(ctx, bridgedContainer(suite.shellContainer(serverName, bridgeServerCommand), bridgeName, "198.18.246.11/24"))

		rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), serverName,
			func(res *containers.ContainerDependencyStatus, asrt *assert.Assertions) {
				asrt.Contains(res.TypedSpec().WaitingFor, "link: "+bridgeName)
			})

		suite.applyContainers(ctx, creator)
		suite.Require().Contains(suite.assertContainerLogged(ctx, creatorName, "BRIDGE=created", "BRIDGE=failed"), "BRIDGE=created")

		suite.assertContainerRunning(ctx, serverName, "once the out-of-band bridge exists")

		suite.applyContainers(ctx, bridgedContainer(suite.shellContainer(clientName, bridgeClientCommand("198.18.246.11")+"; sleep 3600"), bridgeName, "198.18.246.10/24"))

		suite.Assert().Contains(suite.assertContainerLogged(ctx, clientName, "REACH=ok", "REACH=fail"), "REACH=ok",
			"containers on a bridge not declared in the machine config should reach each other")
		suite.Assert().EventuallyWithT(func(collect *assert.CollectT) {
			assert.New(collect).Len(suite.bridgePorts(ctx, bridgeName), 2, "both bridged containers should be ports of the out-of-band bridge")
		}, time.Minute, time.Second)
	})

	// What the kernel would refuse at start is refused when the configuration is applied.
	suite.Run("bridge rejects invalid config", func() {
		node := suite.RandomDiscoveredNodeInternalIP()
		ctx := client.WithNode(suite.ctx, node)

		for _, test := range []struct {
			name    string
			doc     func(name string) *containercfg.ContainerConfigV1Alpha1
			wantErr string
		}{
			{
				name: "reserved interface name",
				doc: func(name string) *containercfg.ContainerConfigV1Alpha1 {
					doc := bridgedContainer(suite.shellContainer(name, "true"), "br0", "198.18.244.10/24")
					doc.NetworkConfig.InterfacesConfig[0].InterfaceName = "sit0"

					return doc
				},
				wantErr: `"sit0" is reserved`,
			},
			{
				name: "gateway not on-link",
				doc: func(name string) *containercfg.ContainerConfigV1Alpha1 {
					doc := bridgedContainer(suite.shellContainer(name, "true"), "br0", "198.18.244.10/24")
					doc.NetworkConfig.InterfacesConfig[0].AddressingConfig.StaticConfig.RoutesConfig = []containercfg.ContainerRoute{
						{RouteGateway: meta.Addr{Addr: netip.MustParseAddr("198.18.245.1")}},
					}

					return doc
				},
				wantErr: "is not on-link",
			},
			{
				name: "duplicate default route",
				doc: func(name string) *containercfg.ContainerConfigV1Alpha1 {
					doc := bridgedContainer(suite.shellContainer(name, "true"), "br0", "198.18.244.10/24")
					doc.NetworkConfig.InterfacesConfig[0].AddressingConfig.StaticConfig.RoutesConfig = append(
						doc.NetworkConfig.InterfacesConfig[0].AddressingConfig.StaticConfig.RoutesConfig,
						containercfg.ContainerRoute{RouteGateway: meta.Addr{Addr: netip.MustParseAddr("198.18.244.2")}},
					)

					return doc
				},
				wantErr: "has the same destination",
			},
		} {
			suite.Run(test.name, func() {
				cfg, err := suite.ReadConfigFromNode(ctx)
				suite.Require().NoError(err)

				newCfg, err := cfgcontainer.New(append(cfg.Documents(), test.doc(fmt.Sprintf("test-net-invalid-%d", time.Now().UnixNano())))...)
				suite.Require().NoError(err)

				data, err := newCfg.Bytes()
				suite.Require().NoError(err)

				_, err = suite.Client.ApplyConfiguration(ctx, &machine.ApplyConfigurationRequest{
					Data:   data,
					Mode:   machine.ApplyConfigurationRequest_NO_REBOOT,
					DryRun: true,
				})
				suite.Require().Error(err)
				suite.Assert().Contains(err.Error(), test.wantErr)
			})
		}
	})
}

// setupBridge declares a host bridge with a random name on node, with the given host addresses,
// and removes it once the test's containers are gone.
//
// The addresses go in the bridge document: a separate LinkConfig of the same name conflicts with it.
func (suite *ContainersSuite) setupBridge(node string, addresses ...string) string {
	nodeCtx := client.WithNode(suite.ctx, node)
	name := fmt.Sprintf("brtest%04x", rand.Int31n(0x10000))

	bridge := networkcfg.NewBridgeConfigV1Alpha1(name)

	for _, address := range addresses {
		bridge.LinkAddresses = append(bridge.LinkAddresses, networkcfg.AddressConfig{AddressAddress: netip.MustParsePrefix(address)})
	}

	suite.PatchMachineConfig(nodeCtx, bridge)

	// registered before the containers', so it runs after them
	suite.T().Cleanup(func() {
		suite.RemoveMachineConfigDocumentsByName(client.WithNode(context.Background(), node), networkcfg.BridgeKind, name)
	})

	return name
}

// bridgePorts returns the names of the veth links which are ports of bridge.
func (suite *ContainersSuite) bridgePorts(ctx context.Context, bridge string) []string {
	bridgeLink, err := safe.StateGetByID[*network.LinkStatus](ctx, suite.Client.State(), bridge)
	suite.Require().NoError(err)

	links, err := safe.StateListAll[*network.LinkStatus](ctx, suite.Client.State())
	suite.Require().NoError(err)

	var ports []string

	for link := range links.All() {
		if link.TypedSpec().Kind == "veth" && link.TypedSpec().MasterIndex == bridgeLink.TypedSpec().Index {
			ports = append(ports, link.Metadata().ID())
		}
	}

	return ports
}

// netnsPinned reports whether the network namespace of the instance is pinned on the node.
func (suite *ContainersSuite) netnsPinned(ctx context.Context, instanceID string) bool {
	stream, err := suite.Client.LS(ctx, &machine.ListRequest{Root: constants.TalosContainersNetNSPath})
	if err != nil {
		return false
	}

	found := false

	// an error is the directory missing, which pins nothing either
	_ = helpers.ReadGRPCStream(stream, func(info *machine.FileInfo, _ string, _ bool) error { //nolint:errcheck
		if info.Name == filepath.Join(constants.TalosContainersNetNSPath, instanceID) {
			found = true
		}

		return nil
	})

	return found
}

// replaceContainer swaps the document of the container for doc, rather than merging doc into it.
func (suite *ContainersSuite) replaceContainer(ctx context.Context, doc *containercfg.ContainerConfigV1Alpha1) {
	suite.UpdateMachineConfig(ctx,
		func(*machine.ApplyConfigurationRequest) {},
		func(cfg config.Provider) (config.Provider, error) {
			return cfgcontainer.New(append(xslices.Filter(cfg.Documents(), func(existing configcontainer.Document) bool {
				named, ok := existing.(configcontainer.NamedDocument)

				return !ok || existing.Kind() != containercfg.ContainerConfigKind || named.Name() != doc.Name()
			}), doc)...)
		})
}

// bridgeServerCommand answers every connection to port 8080 with bridge-hello.
const bridgeServerCommand = "while true; do echo bridge-hello | nc -l -p 8080; done"

// bridgeClientCommand reports whether the bridgeServerCommand at server answers within 30 attempts.
func bridgeClientCommand(server string) string {
	return "for i in $(seq 1 30); do out=$(timeout 3 nc " + server + " 8080 </dev/null); " +
		"[ \"$out\" = bridge-hello ] && break; sleep 1; done; " +
		"[ \"$out\" = bridge-hello ] && echo REACH=ok || echo REACH=fail"
}

// bridgedContainer puts doc in network mode bridge, with eth0 on bridge at address, whose /24 has
// its gateway at .1.
func bridgedContainer(doc *containercfg.ContainerConfigV1Alpha1, bridge, address string) *containercfg.ContainerConfigV1Alpha1 {
	prefix := netip.MustParsePrefix(address)
	gateway := prefix.Masked().Addr().Next()

	doc.NetworkConfig = &containercfg.ContainerNetwork{
		NetworkMode: configcontainer.ContainerNetworkModeBridge,
		InterfacesConfig: []containercfg.ContainerNetworkInterface{{
			InterfaceName: "eth0",
			InterfaceLink: bridge,
			AddressingConfig: containercfg.ContainerAddressing{
				StaticConfig: &containercfg.ContainerStaticAddressing{
					AddressesConfig: []meta.Prefix{{Prefix: prefix}},
					RoutesConfig:    []containercfg.ContainerRoute{{RouteGateway: meta.Addr{Addr: gateway}}},
				},
			},
		}},
	}

	return doc
}

// hostOnlyInterfaces returns the node's network interfaces which would not exist in an empty
// namespace, i.e. the ones whose presence in a container proves it shares the host's namespace.
//
// Read from the node rather than hardcoded because the set depends on the platform and on what the
// cluster has brought up.
func (suite *ContainersSuite) hostOnlyInterfaces(ctx context.Context) []string {
	var hostOnly []string

	for line := range strings.SplitSeq(suite.ReadFile(ctx, "/proc/net/dev"), "\n") {
		name, _, found := strings.Cut(line, ":")
		if !found {
			// One of the two header lines, neither of which contains a colon.
			continue
		}

		name = strings.TrimSpace(name)

		// Created by the kernel in every namespace, so their presence says nothing about which one a
		// process is in.
		if name == "" || slices.Contains(nethelpers.NetNSDefaultLinkNames, name) {
			continue
		}

		hostOnly = append(hostOnly, name)
	}

	suite.Require().NotEmpty(hostOnly, "the node reports no interfaces of its own, so nothing distinguishes the namespaces")

	suite.T().Logf("host-only interfaces: %v", hostOnly)

	return hostOnly
}

// TestTmpfsMount verifies that a tmpfs mount is present and writable even under the restricted
// profile, which mounts the rootfs read-only.
func (suite *ContainersSuite) TestTmpfsMount() {
	ctx, name, _ := suite.setupContainer("tmpfs")

	const destination = "/scratch"

	doc := suite.shellContainer(name, "echo tmpfs-ok > "+destination+"/probe && cat "+destination+"/probe")
	doc.MountsConfig = []containercfg.ContainerMount{
		{
			TmpfsMount: &containercfg.TmpfsMount{
				MountDestination: destination,
				MountSize:        "1Mi",
			},
		},
	}

	suite.applyContainers(ctx, doc)

	suite.assertContainerLogged(ctx, name, "tmpfs-ok")

	instanceID, _ := suite.assertNewestInstanceID(ctx, name)

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), instanceID,
		func(instance *containers.ContainerInstanceSpec, asrt *assert.Assertions) {
			if asrt.Len(instance.TypedSpec().Mounts, 1) {
				asrt.Equal(destination, instance.TypedSpec().Mounts[0].Destination)
			}
		})
}

// TestHostPathMount verifies that a host path is bind-mounted into the container, and that it is
// read-only unless asked otherwise.
func (suite *ContainersSuite) TestHostPathMount() {
	ctx, name, _ := suite.setupContainer("hostpath")

	// /var/log is on the ephemeral partition, which is the one label the container's SELinux domain
	// is granted access to; /etc would be refused.
	const (
		source      = "/var/log"
		destination = "/host-log"
	)

	doc := suite.shellContainer(name,
		"ls "+destination+" > /dev/null && echo MOUNTED; "+
			"touch "+destination+"/probe 2>/dev/null && echo WRITABLE || echo READONLY")
	doc.MountsConfig = []containercfg.ContainerMount{
		{
			HostPathMount: &containercfg.HostPathMount{
				MountSource:      source,
				MountDestination: destination,
			},
		},
	}

	suite.applyContainers(ctx, doc)

	logs := suite.assertContainerLogged(ctx, name, "READONLY", "WRITABLE")

	suite.Assert().Contains(logs, "MOUNTED", "host path was not mounted into the container")

	// Host path mounts default to rw.
	suite.Assert().Contains(logs, "WRITABLE", "host path mount is read-only despite no ro option being given")
}

// TestDependsOnPaths verifies that a container declaring dependsOn.paths waits for the path to exist
// and starts once it does.
func (suite *ContainersSuite) TestDependsOnPaths() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	// Redeclaring the container against a path that exists, rather than making the original path
	// appear. This covers the gate being re-evaluated when the spec changes; the subtest below covers
	// an unmet path being noticed without any config change.
	suite.Run("gate-opens-on-config-change", func() {
		ctx, name, _ := suite.setupContainer("dependson-repoint")

		doc := suite.newContainer(name, containerPauseImage)
		doc.LifecycleConfig = &containercfg.ContainerLifecycle{
			DependsOnConfig: &containercfg.ContainerDependsOn{
				PathsConfig: []string{fmt.Sprintf("/var/%s-absent", name)},
			},
		}

		suite.applyContainers(ctx, doc)

		// Waiting for the image first matters: without it "no instance yet" would also be true of a
		// container held back by a pull still in flight, and the test would pass without the path
		// gate doing anything.
		suite.assertImageReady(ctx, name)
		suite.assertNoInstance(ctx, name)

		suite.T().Logf("redeclaring container %q against a path that exists", name)

		// The document has to be removed rather than patched over: strategic merge appends list
		// fields unless they are tagged merge:"replace", and none of the container config's lists
		// are, so patching a new paths list would leave the unmet path in place alongside it. Paths
		// are an AND, so the container would stay pending forever.
		suite.RemoveMachineConfigDocumentsByName(ctx, containercfg.ContainerConfigKind, name)

		// /etc/hosts is managed by EtcFileController and is present on any node serving the API.
		// Note that /etc/hostname is not: Talos does not manage one, despite what the controller's
		// doc comment says.
		doc = suite.newContainer(name, containerPauseImage)
		doc.LifecycleConfig = &containercfg.ContainerLifecycle{
			DependsOnConfig: &containercfg.ContainerDependsOn{
				PathsConfig: []string{"/etc/hosts"},
			},
		}

		suite.applyContainers(ctx, doc)

		suite.assertContainerRunning(ctx, name, "after being redeclared against a path that exists")
	})

	// The waiting container's own configuration never changes here: the path it waits for is created
	// on the host by a second container. That is the case an operator actually has -- something else
	// produces the file -- and it cannot pass by the config change alone.
	suite.Run("gate-opens-when-the-path-appears", func() {
		ctx, base, node := suite.setupContainer("dependson-appears")

		waiter, writer := base+"-waiter", base+"-writer"

		// Under /var because that is the ephemeral mount, the one tree a container's SELinux domain
		// is granted write access to. The marker outlives the test; the name is unique to this run.
		markerName := base + "-marker"
		marker := "/var/" + markerName

		suite.T().Cleanup(func() {
			suite.RemoveMachineConfigDocumentsByName(
				client.WithNode(context.Background(), node),
				containercfg.ContainerConfigKind, waiter, writer,
			)
		})

		waiterDoc := suite.newContainer(waiter, containerPauseImage)
		waiterDoc.LifecycleConfig = &containercfg.ContainerLifecycle{
			DependsOnConfig: &containercfg.ContainerDependsOn{
				PathsConfig: []string{marker},
			},
		}

		suite.applyContainers(ctx, waiterDoc)

		suite.assertImageReady(ctx, waiter)
		suite.assertNoInstance(ctx, waiter)

		suite.T().Logf("starting container %q to create %s", writer, marker)

		const writerMountPoint = "/hostvar"

		writerDoc := suite.shellContainer(writer,
			"touch "+writerMountPoint+"/"+markerName+" && echo marker-created")
		writerDoc.MountsConfig = []containercfg.ContainerMount{
			{
				HostPathMount: &containercfg.HostPathMount{
					MountSource:      "/var",
					MountDestination: writerMountPoint,
				},
			},
		}

		suite.applyContainers(ctx, writerDoc)

		suite.assertContainerLogged(ctx, writer, "marker-created")

		suite.assertContainerRunning(ctx, waiter, "after the path it waits for appeared")
	})
}

// TestDependsOnContainers verifies that a container declaring dependsOn.containers waits for the
// named container to report healthy, and starts once it does.
func (suite *ContainersSuite) TestDependsOnContainers() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	ctx, base, node := suite.setupContainer("dependson-containers")

	dependency, waiter, writer := base+"-dep", base+"-waiter", base+"-writer"

	// The dependency has to be configured from the start. A dependsOn.containers entry naming a
	// container that is not in the configuration is rejected by config validation.
	markerName := base + "-marker"
	marker := "/var/" + markerName

	suite.T().Cleanup(func() {
		suite.RemoveMachineConfigDocumentsByName(
			client.WithNode(context.Background(), node),
			containercfg.ContainerConfigKind, dependency, waiter, writer,
		)
	})

	dependencyDoc := suite.newContainer(dependency, containerPauseImage)
	dependencyDoc.LifecycleConfig = &containercfg.ContainerLifecycle{
		DependsOnConfig: &containercfg.ContainerDependsOn{
			PathsConfig: []string{marker},
		},
	}

	waiterDoc := suite.newContainer(waiter, containerPauseImage)
	waiterDoc.LifecycleConfig = &containercfg.ContainerLifecycle{
		DependsOnConfig: &containercfg.ContainerDependsOn{
			ContainersConfig: []containercfg.ContainerDependency{{DependencyName: dependency}},
		},
	}

	suite.applyContainers(ctx, dependencyDoc, waiterDoc)

	// Wait for the image. We want the instance to be blocked by dependsOn.containers, not by an unfinished image pull.
	suite.assertImageReady(ctx, waiter)
	suite.assertNoInstance(ctx, dependency)
	suite.assertNoInstance(ctx, waiter)

	suite.T().Logf("starting container %q to create %s, which unblocks %q", writer, marker, dependency)

	const writerMountPoint = "/hostvar"

	writerDoc := suite.shellContainer(writer,
		"touch "+writerMountPoint+"/"+markerName+" && echo marker-created")
	writerDoc.MountsConfig = []containercfg.ContainerMount{
		{
			HostPathMount: &containercfg.HostPathMount{
				MountSource:      "/var",
				MountDestination: writerMountPoint,
			},
		},
	}

	suite.applyContainers(ctx, writerDoc)

	suite.assertContainerLogged(ctx, writer, "marker-created")

	suite.assertContainerRunning(ctx, dependency, "the dependency, after the path it waits for appeared")

	suite.assertContainerRunning(ctx, waiter, "after its dependency became healthy")
}

// TestDependsOnFailingContainer verifies that a container declaring dependsOn.containers stays
// blocked while the named dependency keeps failing to start, rather than racing into Running the
// instant the dependency's process is forked and before its exit is observed.
func (suite *ContainersSuite) TestDependsOnFailingContainer() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	ctx, base, node := suite.setupContainer("dependson-failing")

	dependency, waiter := base+"-dep", base+"-waiter"

	suite.T().Cleanup(func() {
		suite.RemoveMachineConfigDocumentsByName(
			client.WithNode(context.Background(), node),
			containercfg.ContainerConfigKind, dependency, waiter,
		)
	})

	// Fails immediately every run: mirrors a misconfigured entrypoint (bad CLI flag, missing
	// capability) rather than a slow-starting one. shellContainer restarts it in a crash loop.
	dependencyDoc := suite.shellContainer(dependency, "exit 1")

	waiterDoc := suite.newContainer(waiter, containerPauseImage)
	waiterDoc.LifecycleConfig = &containercfg.ContainerLifecycle{
		DependsOnConfig: &containercfg.ContainerDependsOn{
			ContainersConfig: []containercfg.ContainerDependency{{DependencyName: dependency}},
		},
	}

	suite.applyContainers(ctx, dependencyDoc, waiterDoc)

	// Wait for the image first: without it "no instance yet" would also be true of a pull still in
	// flight, and the test would pass without the dependsOn gate doing anything.
	suite.assertImageReady(ctx, waiter)

	// The dependency never reports sustained health -- it restarts in a crash loop. Held long enough
	// to span several restart/backoff cycles, so a start that only wins the race after one particular
	// restart is still caught, not just the first one.
	suite.assertNoInstanceFor(ctx, waiter, 30*time.Second)

	// And the reason is legible: the waiter names the dependency it is held on rather than just
	// sitting in pending with nothing to explain it.
	suite.assertContainerStatus(ctx, waiter, "held on its failing dependency",
		func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
			asrt.Equal(containers.ContainerStatePending, status.State,
				"state is %s (error %q)", status.State, status.Error)
			asrt.Contains(status.WaitingFor, "container: "+dependency)
		})
}

// healthCheckPort is the port the health check tests serve on, inside the container's own network
// namespace, so it cannot collide with anything on the node.
const healthCheckPort = 8080

// httpServerCommand serves an empty 200 response on healthCheckPort, after waiting delay seconds.
func httpServerCommand(delay int) string {
	return httpServerCommandOn("", healthCheckPort, delay)
}

// httpServerCommandOn serves an empty 200 response on port, bound to bindAddress if it is not empty,
// after waiting delay seconds.
//
// The printf command lives in an environment variable and socat only runs `eval $H`: socat parses
// its own address strings, stripping quotes and expanding \r and \n before the shell sees them,
// which would cut the response down to its first word.
func httpServerCommandOn(bindAddress string, port, delay int) string {
	listen := fmt.Sprintf("TCP-LISTEN:%d,fork,reuseaddr", port)
	if bindAddress != "" {
		listen += ",bind=" + bindAddress
	}

	return fmt.Sprintf(
		`H='printf "HTTP/1.0 200 OK\r\nContent-Length: 0\r\n\r\n"'; export H; sleep %d; exec socat %s SYSTEM:'eval $H'`,
		delay, listen,
	)
}

// TestHealthCheck verifies that a health check decides the health of a running container: a passing
// check makes it healthy, and a failing one degrades it without stopping it.
//
// Both containers run in the default network mode, so the probe has to reach into the container's
// own network namespace.
func (suite *ContainersSuite) TestHealthCheck() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	suite.Run("passing", func() {
		ctx, name, _ := suite.setupContainer("health-passing")

		doc := suite.socatContainer(name, httpServerCommand(0))
		doc.LifecycleConfig = &containercfg.ContainerLifecycle{
			HealthCheckConfig: &containercfg.ContainerHealthCheck{
				HTTPCheck:     &containercfg.ContainerHTTPHealthCheck{CheckPort: healthCheckPort, CheckPath: "/healthz"},
				CheckInterval: 2 * time.Second,
			},
		}

		suite.applyContainers(ctx, doc)

		instanceID, _ := suite.assertContainerRunning(ctx, name, "healthy once the check passes")

		rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), instanceID,
			func(status *containers.ContainerHealthStatus, asrt *assert.Assertions) {
				asrt.True(status.TypedSpec().Healthy, "health check message %q", status.TypedSpec().Message)
			})
	})

	suite.Run("failing", func() {
		ctx, name, _ := suite.setupContainer("health-failing")

		// Never listens on anything.
		doc := suite.newContainer(name, containerPauseImage)
		doc.LifecycleConfig = &containercfg.ContainerLifecycle{
			HealthCheckConfig: &containercfg.ContainerHealthCheck{
				TCPCheck:              &containercfg.ContainerTCPHealthCheck{CheckPort: healthCheckPort},
				CheckInterval:         time.Second,
				CheckFailureThreshold: 2,
			},
		}

		suite.applyContainers(ctx, doc)

		suite.assertContainerStatus(ctx, name, "degraded by its failing check",
			func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
				asrt.Equal(containers.ContainerStateRunning, status.State,
					"state is %s (error %q)", status.State, status.Error)
				asrt.Equal(containers.ContainerHealthDegraded, status.Health)
				asrt.True(strings.HasPrefix(status.Error, "health check: "), "error is %q", status.Error)
				asrt.Zero(status.RestartCount, "a failing health check restarted the container")
			})
	})

	suite.Run("host-network", func() {
		ctx, name, _ := suite.setupContainer("health-host")

		// The host's loopback is shared with everything else on the node, so the port is picked at
		// random from a range nothing in Talos listens on, and bound to loopback only.
		port := 40000 + rand.Intn(10000)

		doc := suite.socatContainer(name, httpServerCommandOn("127.0.0.1", port, 0))
		doc.NetworkConfig = &containercfg.ContainerNetwork{
			NetworkMode: configcontainer.ContainerNetworkModeHost,
		}
		doc.LifecycleConfig = &containercfg.ContainerLifecycle{
			HealthCheckConfig: &containercfg.ContainerHealthCheck{
				HTTPCheck:     &containercfg.ContainerHTTPHealthCheck{CheckPort: uint16(port), CheckPath: "/healthz"}, //nolint:gosec // Below 50000.
				CheckInterval: 2 * time.Second,
			},
		}

		suite.applyContainers(ctx, doc)

		instanceID, _ := suite.assertContainerRunning(ctx, name, "healthy once the check passes")

		rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), instanceID,
			func(status *containers.ContainerHealthStatus, asrt *assert.Assertions) {
				asrt.True(status.TypedSpec().Healthy, "health check message %q", status.TypedSpec().Message)
			})
	})

	suite.Run("recovering", func() {
		ctx, name, _ := suite.setupContainer("health-recovering")

		// Fails its check for long enough to be degraded, then starts serving.
		doc := suite.socatContainer(name, httpServerCommand(20))
		doc.LifecycleConfig = &containercfg.ContainerLifecycle{
			HealthCheckConfig: &containercfg.ContainerHealthCheck{
				TCPCheck:              &containercfg.ContainerTCPHealthCheck{CheckPort: healthCheckPort},
				CheckInterval:         time.Second,
				CheckFailureThreshold: 2,
			},
		}

		suite.applyContainers(ctx, doc)

		degraded := suite.assertContainerStatus(ctx, name, "degraded before it serves",
			func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
				asrt.Equal(containers.ContainerStateRunning, status.State,
					"state is %s (error %q)", status.State, status.Error)
				asrt.Equal(containers.ContainerHealthDegraded, status.Health)
			})

		suite.assertContainerStatus(ctx, name, "healthy once it serves",
			func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
				asrt.Equal(containers.ContainerHealthHealthy, status.Health)
				asrt.Empty(status.Error)
				asrt.Equal(degraded.PID, status.PID, "the container was restarted on its way back to healthy")
				asrt.Zero(status.RestartCount, "the container was restarted on its way back to healthy")
			})
	})

	suite.Run("retargeted", func() {
		ctx, name, _ := suite.setupContainer("health-retargeted")

		withCheckPort := func(port uint16) *containercfg.ContainerConfigV1Alpha1 {
			doc := suite.socatContainer(name, httpServerCommand(0))
			doc.LifecycleConfig = &containercfg.ContainerLifecycle{
				HealthCheckConfig: &containercfg.ContainerHealthCheck{
					TCPCheck:              &containercfg.ContainerTCPHealthCheck{CheckPort: port},
					CheckInterval:         time.Second,
					CheckFailureThreshold: 2,
				},
			}

			return doc
		}

		// Checks a port the container does not serve on.
		suite.applyContainers(ctx, withCheckPort(healthCheckPort+1))

		suite.assertContainerStatus(ctx, name, "degraded by checking the wrong port",
			func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
				asrt.Equal(containers.ContainerStateRunning, status.State,
					"state is %s (error %q)", status.State, status.Error)
				asrt.Equal(containers.ContainerHealthDegraded, status.Health)
			})

		beforeID, before := suite.assertNewestInstance(ctx, name, "before the check is corrected",
			func(status *containers.ContainerInstanceStatusSpec, asrt *assert.Assertions) bool {
				return asrt.Equal(containers.ContainerInstancePhaseRunning, status.Phase,
					"phase is %s (error %q)", status.Phase, status.Error) &&
					asrt.NotZero(status.PID, "no PID reported")
			})

		suite.T().Logf("pointing the health check of container %q at the port it serves on", name)

		suite.applyContainers(ctx, withCheckPort(healthCheckPort))

		// The health check is not part of the instance: correcting it re-targets the probe of the
		// running execution instead of replacing it.
		afterID, after := suite.assertContainerRunning(ctx, name, "healthy after the check is corrected")

		suite.Assert().Equal(beforeID, afterID, "the instance was replaced when only its health check changed")
		suite.Assert().Equal(before.PID, after.PID, "the container was restarted when only its health check changed")
	})

	suite.Run("grpc-serving", func() {
		ctx, name, _ := suite.setupContainer("health-grpc")

		doc := suite.grpcHealthContainer(name)
		doc.LifecycleConfig = &containercfg.ContainerLifecycle{
			HealthCheckConfig: &containercfg.ContainerHealthCheck{
				GRPCCheck:     &containercfg.ContainerGRPCHealthCheck{CheckPort: healthCheckPort},
				CheckInterval: 2 * time.Second,
			},
		}

		suite.applyContainers(ctx, doc)

		instanceID, _ := suite.assertContainerRunning(ctx, name, "healthy once the gRPC check passes")

		rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), instanceID,
			func(status *containers.ContainerHealthStatus, asrt *assert.Assertions) {
				asrt.True(status.TypedSpec().Healthy, "health check message %q", status.TypedSpec().Message)
			})
	})

	suite.Run("grpc-not-serving", func() {
		ctx, name, _ := suite.setupContainer("health-grpc-not-serving")

		// Answers every check, with NOT_SERVING from the start: unlike a closed port, this fails on
		// the status the server reports rather than on the connection.
		doc := suite.grpcHealthContainer(name, "--delay-unhealthy-sec", "0")
		doc.LifecycleConfig = &containercfg.ContainerLifecycle{
			HealthCheckConfig: &containercfg.ContainerHealthCheck{
				GRPCCheck:             &containercfg.ContainerGRPCHealthCheck{CheckPort: healthCheckPort},
				CheckInterval:         time.Second,
				CheckFailureThreshold: 2,
			},
		}

		suite.applyContainers(ctx, doc)

		suite.assertContainerStatus(ctx, name, "degraded by the status its server reports",
			func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
				asrt.Equal(containers.ContainerStateRunning, status.State,
					"state is %s (error %q)", status.State, status.Error)
				asrt.Equal(containers.ContainerHealthDegraded, status.Health)
				asrt.Contains(status.Error, "NOT_SERVING")
			})
	})

	suite.Run("exited-while-degraded", func() {
		ctx, name, _ := suite.setupContainer("health-exited")

		// Never serves, and exits after long enough to have been degraded by its check.
		doc := suite.shellContainer(name, "sleep 15; exit 4")
		doc.LifecycleConfig = &containercfg.ContainerLifecycle{
			HealthCheckConfig: &containercfg.ContainerHealthCheck{
				TCPCheck:              &containercfg.ContainerTCPHealthCheck{CheckPort: healthCheckPort},
				CheckInterval:         time.Second,
				CheckFailureThreshold: 2,
			},
		}

		suite.applyContainers(ctx, doc)

		suite.assertContainerStatus(ctx, name, "degraded by its failing check",
			func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
				asrt.Equal(containers.ContainerStateRunning, status.State,
					"state is %s (error %q)", status.State, status.Error)
				asrt.True(strings.HasPrefix(status.Error, "health check: "), "error is %q", status.Error)
			})

		// The check describes a probe that stopped with the execution: what is reported once it has
		// exited is why it exited.
		suite.assertContainerStatus(ctx, name, "exited",
			func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
				asrt.Equal(containers.ContainerStateExited, status.State,
					"state is %s (error %q)", status.State, status.Error)
				asrt.Equal(int32(4), status.ExitCode)
				asrt.False(strings.HasPrefix(status.Error, "health check: "),
					"an exited container still reports its health check failure: %q", status.Error)
			})
	})
}

// TestDependsOnHealthCheck verifies that a container listing another in lifecycle.dependsOn.containers waits
// for the dependency's health check to pass, not just for its process to be running.
func (suite *ContainersSuite) TestDependsOnHealthCheck() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	ctx, base, node := suite.setupContainer("dependson-health")

	dependency, waiter := base+"-dep", base+"-waiter"

	suite.T().Cleanup(func() {
		suite.RemoveMachineConfigDocumentsByName(
			client.WithNode(context.Background(), node),
			containercfg.ContainerConfigKind, dependency, waiter,
		)
	})

	// Running for a while before it serves anything: long enough to see the waiter held back by the
	// check rather than by the dependency's process.
	dependencyDoc := suite.socatContainer(dependency, httpServerCommand(30))
	dependencyDoc.LifecycleConfig = &containercfg.ContainerLifecycle{
		HealthCheckConfig: &containercfg.ContainerHealthCheck{
			TCPCheck:      &containercfg.ContainerTCPHealthCheck{CheckPort: healthCheckPort},
			CheckInterval: time.Second,
			// Well past the 30 seconds before it serves: the dependency has to stay pending rather than
			// turn degraded, or the pending state asserted below is only there for a few seconds.
			CheckFailureThreshold: 100,
		},
	}

	waiterDoc := suite.newContainer(waiter, containerPauseImage)
	waiterDoc.LifecycleConfig = &containercfg.ContainerLifecycle{
		DependsOnConfig: &containercfg.ContainerDependsOn{
			ContainersConfig: []containercfg.ContainerDependency{{DependencyName: dependency}},
		},
	}

	suite.applyContainers(ctx, dependencyDoc, waiterDoc)

	suite.assertContainerStatus(ctx, dependency, "running, not yet passing its check",
		func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
			asrt.Equal(containers.ContainerStateRunning, status.State,
				"state is %s (error %q)", status.State, status.Error)
			asrt.Equal(containers.ContainerHealthPending, status.Health)
		})

	suite.assertContainerStatus(ctx, waiter, "held on its dependency's health check",
		func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
			asrt.Equal(containers.ContainerStatePending, status.State,
				"state is %s (error %q)", status.State, status.Error)
			asrt.Contains(status.WaitingFor, "container: "+dependency)
		})

	// Held for longer than the stability window a dependency without a check is trusted after, and
	// still well inside the 30 seconds before the dependency serves: a gate that fell back to the
	// window would let the waiter start here.
	suite.assertNoInstanceFor(ctx, waiter, 10*time.Second)

	suite.assertContainerRunning(ctx, dependency, "healthy once it serves")

	suite.assertContainerRunning(ctx, waiter, "after its dependency's check passed")
}

// TestDependsOnDegradedContainer verifies that a dependency which is running but failing its health
// check keeps the containers depending on it waiting, however long it has been running.
func (suite *ContainersSuite) TestDependsOnDegradedContainer() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	ctx, base, node := suite.setupContainer("dependson-degraded")

	dependency, waiter := base+"-dep", base+"-waiter"

	suite.T().Cleanup(func() {
		suite.RemoveMachineConfigDocumentsByName(
			client.WithNode(context.Background(), node),
			containercfg.ContainerConfigKind, dependency, waiter,
		)
	})

	// Never listens on anything, so its check fails for as long as it runs.
	dependencyDoc := suite.newContainer(dependency, containerPauseImage)
	dependencyDoc.LifecycleConfig = &containercfg.ContainerLifecycle{
		HealthCheckConfig: &containercfg.ContainerHealthCheck{
			TCPCheck:              &containercfg.ContainerTCPHealthCheck{CheckPort: healthCheckPort},
			CheckInterval:         time.Second,
			CheckFailureThreshold: 2,
		},
	}

	waiterDoc := suite.newContainer(waiter, containerPauseImage)
	waiterDoc.LifecycleConfig = &containercfg.ContainerLifecycle{
		DependsOnConfig: &containercfg.ContainerDependsOn{
			ContainersConfig: []containercfg.ContainerDependency{{DependencyName: dependency}},
		},
	}

	suite.applyContainers(ctx, dependencyDoc, waiterDoc)

	suite.assertContainerStatus(ctx, dependency, "running, degraded by its check",
		func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
			asrt.Equal(containers.ContainerStateRunning, status.State,
				"state is %s (error %q)", status.State, status.Error)
			asrt.Equal(containers.ContainerHealthDegraded, status.Health)
		})

	// Unlike a crash-looping dependency, this one stays up the whole time, so it is well past the
	// stability window for most of it: only its failing check holds the waiter back.
	suite.assertNoInstanceFor(ctx, waiter, 20*time.Second)

	suite.assertContainerStatus(ctx, waiter, "held on its degraded dependency",
		func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
			asrt.Equal(containers.ContainerStatePending, status.State,
				"state is %s (error %q)", status.State, status.Error)
			asrt.Contains(status.WaitingFor, "container: "+dependency)
		})
}

// TestMultipleContainers verifies that containers declared side by side are independent of each other.
func (suite *ContainersSuite) TestMultipleContainers() {
	ctx, base, node := suite.setupContainer("multi")

	first, second := base+"-a", base+"-b"

	suite.applyContainers(ctx,
		suite.newContainer(first, containerPauseImage),
		suite.newContainer(second, containerPauseImage),
	)

	suite.T().Cleanup(func() {
		suite.RemoveMachineConfigDocumentsByName(
			client.WithNode(context.Background(), node),
			containercfg.ContainerConfigKind, first, second,
		)
	})

	suite.assertContainerRunning(ctx, first, "first of two")
	secondID, secondInstance := suite.assertContainerRunning(ctx, second, "second of two")

	suite.T().Logf("removing container config %q, leaving %q alone", first, second)

	suite.RemoveMachineConfigDocumentsByName(ctx, containercfg.ContainerConfigKind, first)

	rtestutils.AssertNoResource[*containers.ContainerSpec](ctx, suite.T(), suite.Client.State(), first)
	suite.assertNoContainerdContainer(ctx, first)

	// The surviving container is not merely still declared: it is the same running instance, so
	// removing its neighbor did not restart it.
	survivingID, survivingInstance := suite.assertContainerRunning(ctx, second, "after its neighbor was removed")

	suite.Assert().Equal(secondID, survivingID, "container %q was replaced when %q was removed", second, first)
	suite.Assert().Equal(secondInstance.PID, survivingInstance.PID,
		"container %q was restarted when %q was removed", second, first)
}

// TestLogs verifies that a container's output is readable through the logs API under the name the
// container runtime registers it as.
func (suite *ContainersSuite) TestLogs() {
	ctx, name, _ := suite.setupContainer("logs")

	const marker = "log-line-marker"

	suite.applyContainers(ctx, suite.shellContainer(name, "echo "+marker))

	suite.assertContainerLogged(ctx, name, marker)

	// The log is registered under a prefixed ID so it cannot collide with a service of the same name.
	stream, err := suite.Client.Logs(ctx, constants.SystemContainerdNamespace, common.ContainerDriver_CONTAINERD,
		name, false, -1)
	suite.Require().NoError(err)

	reader, err := client.ReadStream(stream)
	if err == nil {
		//nolint:errcheck
		defer reader.Close()

		body, readErr := io.ReadAll(reader)
		if readErr == nil {
			suite.Assert().NotContains(string(body), marker,
				"container logs are reachable under the unprefixed name %q", name)
		}
	}
}

// TestContainerUserVolumeMount covers a container mounting a user volume: the volume is requested and
// held while the container runs, the resolved host path is a working mount inside the container, and
// the hold is given back once the container is gone.
func (suite *ContainersSuite) TestContainerUserVolumeMount() {
	ctx, name, node := suite.setupContainer("uservolume")
	volumeName := suite.setupUserVolume(ctx, node, name, "uservol")

	const destination = "/mnt/data"

	// The write is what proves the resolved host path is really mounted here: the resource assertions
	// below only show what the controllers agreed on, not what the container can reach. Parked
	// afterwards because a container that exits is restarted, which would race the assertion that it
	// is running.
	doc := suite.shellContainer(name,
		"echo volume-ok > "+destination+"/probe && cat "+destination+"/probe && { "+parkCommand+"; }")
	doc.MountsConfig = []containercfg.ContainerMount{
		{
			VolumeMount: &containercfg.VolumeMount{
				VolumeName:       volumeName,
				MountDestination: destination,
			},
		},
	}

	suite.applyContainers(ctx, doc)

	// The host path is only knowable once the volume is actually mounted, which is what the mount
	// status reports.
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), name,
		func(status *containers.ContainerMountStatus, asrt *assert.Assertions) {
			asrt.True(status.TypedSpec().Ready, "error: %q", status.TypedSpec().Error)

			if !asrt.Len(status.TypedSpec().Mounts, 1) {
				return
			}

			asrt.Equal(filepath.Join(constants.UserVolumeMountPoint, volumeName), status.TypedSpec().Mounts[0].Source)
			asrt.Equal(destination, status.TypedSpec().Mounts[0].Destination)
		})

	suite.assertContainerLogged(ctx, name, "volume-ok")

	// The mount gate is what was blocking this before the controller existed.
	suite.assertContainerRunning(ctx, name, "with the user volume mounted")

	requestID := containerMountRequestID(name, volumeName)

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), requestID,
		func(request *block.VolumeMountRequest, asrt *assert.Assertions) {
			asrt.False(request.TypedSpec().ReadOnly, "volume was requested read-only despite the rw default")
		})

	// The hold: the finalizer on the mount status is what stops the volume being unmounted from under
	// the running container.
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), requestID,
		func(status *block.VolumeMountStatus, asrt *assert.Assertions) {
			asrt.Equal(filepath.Join(constants.UserVolumeMountPoint, volumeName), status.TypedSpec().Target)
			asrt.True(status.Metadata().Finalizers().Has(containerMountControllerName),
				"the mount is not held for the container, finalizers: %v", status.Metadata().Finalizers())
		})

	suite.T().Logf("removing container config %q", name)

	suite.RemoveMachineConfigDocumentsByName(ctx, containercfg.ContainerConfigKind, name)

	// The hold has to be given back, or tearing the volume down would block on our finalizer.
	rtestutils.AssertNoResource[*containers.ContainerMountStatus](ctx, suite.T(), suite.Client.State(), name)
	rtestutils.AssertNoResource[*block.VolumeMountRequest](ctx, suite.T(), suite.Client.State(), requestID)

	suite.T().Logf("removing user volume %q", volumeName)

	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, volumeName)

	// And the volume itself is then really unmounted, which is only possible because the hold was
	// released above.
	rtestutils.AssertNoResource[*block.MountStatus](ctx, suite.T(), suite.Client.State(),
		constants.UserVolumePrefix+volumeName)
}

func (suite *ContainersSuite) TestContainerInlineDataVolumeMount() {
	ctx, name, node := suite.setupContainer("inlinedata")
	otherCtx, otherName := suite.setupContainerOn("inlinedata2", node)

	volumeName := fmt.Sprintf("idt-%04x", rand.Int31())
	suite.ownVolume(name, volumeName)

	const destination = "/etc/app"

	inlineDataVolume := func(app string) *blockcfg.InlineDataVolumeConfigV1Alpha1 {
		doc := blockcfg.NewInlineDataVolumeConfigV1Alpha1()
		doc.MetaName = volumeName
		doc.FilesConfig = map[string]blockcfg.InlineDataVolumeFileV1Alpha1{
			"app.conf":        {FileContents: app},
			"sub/nested.conf": {FileMode: new(blockcfg.InlineDataVolumeFileMode(0o600)), FileContents: "nested"},
		}

		return doc
	}

	readingContainer := func(containerName string) *containercfg.ContainerConfigV1Alpha1 {
		doc := suite.shellContainer(containerName,
			"touch "+destination+"/probe 2>/dev/null && echo WRITABLE || echo READONLY; "+
				"trap 'exit 0' TERM; "+
				"while true; do echo \"app=$(cat "+destination+"/app.conf) nested=$(cat "+destination+"/sub/nested.conf)\"; sleep 1 & wait; done")
		doc.MountsConfig = []containercfg.ContainerMount{
			{
				VolumeMount: &containercfg.VolumeMount{
					VolumeName:       volumeName,
					MountDestination: destination,
					MountOpts:        []string{"ro"},
				},
			},
		}

		return doc
	}

	suite.T().Logf("declaring inline data volume %q", volumeName)

	suite.PatchMachineConfig(ctx, inlineDataVolume("v1"))

	volumeID := constants.InlineDataVolumePrefix + volumeName
	hash := suite.assertInlineDataVolumeRendered(ctx, volumeName, "")

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), volumeID,
		func(status *block.MountStatus, asrt *assert.Assertions) {
			asrt.True(status.TypedSpec().Spec.Detached, "the writable mount of the volume is attached")
		})

	suite.applyContainers(ctx, readingContainer(name), readingContainer(otherName))

	mountID := configcontainer.InlineDataVolumeMountID(name, volumeName)
	otherMountID := configcontainer.InlineDataVolumeMountID(otherName, volumeName)
	target := filepath.Join(constants.InlineDataVolumeMountPoint, mountID)
	otherTarget := filepath.Join(constants.InlineDataVolumeMountPoint, otherMountID)

	suite.assertInlineDataVolumeBound(ctx, mountID, volumeName, target)
	suite.assertInlineDataVolumeBound(ctx, otherMountID, volumeName, otherTarget)

	for _, containerName := range []string{name, otherName} {
		logs := suite.assertContainerLogged(ctx, containerName, "app=v1 nested=nested")
		suite.Assert().Contains(logs, "READONLY", "inline data volume is writable in container %q", containerName)
	}

	mounts := suite.readNodeMountInfo(ctx)

	bindMount, ok := findMount(mounts, target)
	suite.Require().Truef(ok, "expected a mount at %s", target)

	otherBindMount, ok := findMount(mounts, otherTarget)
	suite.Require().Truef(ok, "expected a mount at %s", otherTarget)

	for _, mount := range []mountInfo{bindMount, otherBindMount} {
		suite.Assert().Equal("tmpfs", mount.fsType)
		suite.Assert().NotEmpty(mount.superOpts["size"], "the tmpfs is unbounded")
		suite.assertMountOptions(ctx, mount.mountPoint, "ro", "nosuid", "nodev", "noexec")
	}

	suite.Assert().Equal(bindMount.majorMinor, otherBindMount.majorMinor, "the binds are of different filesystems")

	_, mounted := findMount(mounts, filepath.Join(constants.UserVolumeMountPoint, volumeName))
	suite.Assert().False(mounted, "inline data volumes have no mount under %s", constants.UserVolumeMountPoint)

	entries := suite.listInlineDataVolume(ctx, suite.Client, target)
	dataDir := "..data-" + hash

	// The files may be secret, so only admins see them, at the bind or anywhere else.
	reader := newRoleClient(suite.ctx, &suite.APISuite, role.Reader)
	suite.Assert().Empty(suite.listInlineDataVolume(ctx, reader, target), "an os:reader lists the files of %s", target)
	suite.Assert().Equal([]string{"."}, slices.Collect(maps.Keys(suite.listInlineDataVolume(ctx, reader, constants.InlineDataVolumeMountPoint))),
		"an os:reader lists the binds under %s", constants.InlineDataVolumeMountPoint)

	suite.Assert().Equal(dataDir, entries["..data"].Link)
	suite.Assert().Equal("..data/app.conf", entries["app.conf"].Link)
	suite.Assert().Equal("..data/sub", entries["sub"].Link)

	if suite.Assert().Contains(entries, dataDir+"/app.conf") && suite.Assert().Contains(entries, dataDir+"/sub/nested.conf") {
		suite.Assert().Equal(fs.FileMode(0o644), fs.FileMode(entries[dataDir+"/app.conf"].Mode).Perm())
		suite.Assert().Equal(fs.FileMode(0o600), fs.FileMode(entries[dataDir+"/sub/nested.conf"].Mode).Perm())
	}

	instanceID, _ := suite.assertContainerRunning(ctx, name, "with the inline data volume mounted")
	otherInstanceID, _ := suite.assertContainerRunning(ctx, otherName, "with the inline data volume mounted")

	suite.T().Logf("updating inline data volume %q", volumeName)

	suite.PatchMachineConfig(ctx, inlineDataVolume("v2"))

	updatedHash := suite.assertInlineDataVolumeRendered(ctx, volumeName, hash)
	suite.Require().NotEqual(hash, updatedHash)

	for _, containerName := range []string{name, otherName} {
		suite.assertContainerLogged(ctx, containerName, "app=v2 nested=nested")
	}

	for _, bindTarget := range []string{target, otherTarget} {
		entries = suite.listInlineDataVolume(ctx, suite.Client, bindTarget)
		suite.Assert().Equal("..data-"+updatedHash, entries["..data"].Link)
		suite.Assert().NotContains(entries, dataDir, "the previous set of files is left behind")
	}

	updatedInstanceID, _ := suite.assertContainerRunning(ctx, name, "after the inline data volume update")
	suite.Assert().Equal(instanceID, updatedInstanceID, "the container was restarted by the inline data volume update")

	updatedOtherInstanceID, _ := suite.assertContainerRunning(ctx, otherName, "after the inline data volume update")
	suite.Assert().Equal(otherInstanceID, updatedOtherInstanceID, "the container was restarted by the inline data volume update")

	suite.T().Logf("removing container config %q", otherName)

	suite.RemoveMachineConfigDocumentsByName(otherCtx, containercfg.ContainerConfigKind, otherName)

	rtestutils.AssertNoResource[*files.InlineDataVolumeMountStatus](ctx, suite.T(), suite.Client.State(), otherMountID)

	suite.Eventually(func() bool {
		_, mounted := findMount(suite.readNodeMountInfo(ctx), otherTarget)

		return !mounted
	}, time.Minute, time.Second, "expected %s to be unmounted", otherTarget)

	suite.assertInlineDataVolumeBound(ctx, mountID, volumeName, target)
	suite.assertContainerLogged(ctx, name, "app=v2 nested=nested")

	suite.T().Logf("removing container config %q", name)

	suite.RemoveMachineConfigDocumentsByName(ctx, containercfg.ContainerConfigKind, name)

	rtestutils.AssertNoResource[*containers.ContainerMountStatus](ctx, suite.T(), suite.Client.State(), name)
	rtestutils.AssertNoResource[*files.InlineDataVolumeMountStatus](ctx, suite.T(), suite.Client.State(), mountID)

	suite.T().Logf("removing inline data volume %q", volumeName)

	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.InlineDataVolumeConfigKind, volumeName)

	rtestutils.AssertNoResource[*files.InlineDataVolumeStatus](ctx, suite.T(), suite.Client.State(), volumeName)
	rtestutils.AssertNoResource[*block.MountStatus](ctx, suite.T(), suite.Client.State(), volumeID)
}

// assertInlineDataVolumeRendered waits for the volume files to be rendered (with a hash other than previousHash, if set)
// and returns their hash.
func (suite *ContainersSuite) assertInlineDataVolumeRendered(ctx context.Context, volumeName, previousHash string) string {
	var hash string

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), volumeName,
		func(status *files.InlineDataVolumeStatus, asrt *assert.Assertions) {
			asrt.Equal(constants.InlineDataVolumePrefix+volumeName, status.TypedSpec().VolumeID)
			asrt.Equal(2, status.TypedSpec().Files)
			asrt.NotEmpty(status.TypedSpec().ContentsHash)

			if previousHash != "" {
				asrt.NotEqual(previousHash, status.TypedSpec().ContentsHash, "the inline data volume is not re-rendered")
			}

			hash = status.TypedSpec().ContentsHash
		})

	return hash
}

// assertInlineDataVolumeBound waits for the read-only bind of the inline data volume at target.
func (suite *ContainersSuite) assertInlineDataVolumeBound(ctx context.Context, mountID, volumeName, target string) {
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), mountID,
		func(status *files.InlineDataVolumeMountStatus, asrt *assert.Assertions) {
			asrt.Equal(volumeName, status.TypedSpec().VolumeName)
			asrt.Equal(target, status.TypedSpec().Target)
		})
}

// listInlineDataVolume lists the bind of an inline data volume at root, keyed by the path relative to it.
func (suite *ContainersSuite) listInlineDataVolume(ctx context.Context, cli *client.Client, root string) map[string]*machine.FileInfo {
	stream, err := cli.LS(ctx, &machine.ListRequest{
		Root:           root,
		Recurse:        true,
		RecursionDepth: 4,
	})
	suite.Require().NoError(err)

	entries := map[string]*machine.FileInfo{}

	suite.Require().NoError(helpers.ReadGRPCStream(stream, func(info *machine.FileInfo, _ string, _ bool) error {
		suite.Require().Empty(info.Error, "listing %s", info.Name)

		entries[info.RelativeName] = info

		return nil
	}))

	return entries
}

func (suite *ContainersSuite) readNodeMountInfo(ctx context.Context) []mountInfo {
	r, err := suite.Client.Read(ctx, "/proc/self/mountinfo")
	suite.Require().NoError(err)

	defer r.Close() //nolint:errcheck

	mounts, err := parseMountInfo(r)
	suite.Require().NoError(err)

	return mounts
}

// TestUserVolumeMountWritableByDefault verifies that a user volume mounted without options is
// writable, both as requested of the block subsystem and as the container finds it.
func (suite *ContainersSuite) TestUserVolumeMountWritableByDefault() {
	ctx, name, node := suite.setupContainer("volume-rw")
	volumeName := suite.setupUserVolume(ctx, node, name, "volrw")

	const destination = "/mnt/data"

	// The destination is checked first: the image does not ship it, so a mount that never happened
	// would make the write fail and read as READONLY, passing this test for the wrong reason.
	doc := suite.shellContainer(name,
		"[ -d "+destination+" ] || { echo NOTMOUNTED; exit 0; }; "+
			"touch "+destination+"/probe 2>/dev/null && echo WRITABLE || echo READONLY")
	doc.MountsConfig = []containercfg.ContainerMount{
		{
			VolumeMount: &containercfg.VolumeMount{
				VolumeName:       volumeName,
				MountDestination: destination,
			},
		},
	}

	suite.applyContainers(ctx, doc)

	logs := suite.assertContainerLogged(ctx, name, "READONLY", "WRITABLE", "NOTMOUNTED")

	suite.Assert().NotContains(logs, "NOTMOUNTED", "the user volume was not mounted into the container")
	suite.Assert().Contains(logs, "WRITABLE", "user volume mount is read-only despite no ro option being given")

	// The other half of the contract: writable has to reach the block subsystem as well, so that this
	// container counts as a writable holder of the volume.
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), containerMountRequestID(name, volumeName),
		func(request *block.VolumeMountRequest, asrt *assert.Assertions) {
			asrt.False(request.TypedSpec().ReadOnly, "volume %q was requested read-only", volumeName)
		})
}

// TestSharedUserVolumeOwnership verifies that containers running as different non-root users write to
// a user volume they share through its group: the ownership comes from the volume, not the containers.
func (suite *ContainersSuite) TestSharedUserVolumeOwnership() {
	ctx, name, node := suite.setupContainer("volume-shared")

	otherName := name + "-other"

	// the other container isn't owned by the setup, so it is removed here, before the volume
	suite.T().Cleanup(func() {
		suite.RemoveMachineConfigDocumentsByName(client.WithNode(context.Background(), node), containercfg.ContainerConfigKind, name, otherName)
	})

	const (
		destination = "/mnt/data"
		sharedGID   = 2000
	)

	volumeName := fmt.Sprintf("itv-shared-%04x", rand.Int31())
	suite.ownVolume(name, volumeName)

	volume := newDirectoryUserVolume(volumeName)
	volume.MountSpec.MountGroup = new(uint32(sharedGID))
	volume.MountSpec.MountMode = new(blockcfg.UserVolumeMountMode(0o2770))

	suite.PatchMachineConfig(ctx, volume)

	// the wait for the other file lists the directory: with SELinux categories, the file of the other
	// container can't even be stat'ed, so `[ -e ]` would never succeed
	newSharingContainer := func(self, other string, uid uint32) *containercfg.ContainerConfigV1Alpha1 {
		gid := uint32(sharedGID)

		doc := suite.shellContainer(self,
			"echo from-"+self+" > "+destination+"/"+self+" || { echo WRITE-DENIED; exit 0; }; "+
				"echo \"wrote gid=$(stat -c %g "+destination+"/"+self+")\"; "+
				"echo \"self=$(cat "+destination+"/"+self+" 2>/dev/null || echo denied)\"; "+
				"until case \" $(echo "+destination+"/*) \" in *\" "+destination+"/"+other+" \"*) true;; *) false;; esac; do sleep 1; done; "+
				"echo \"read=$(cat "+destination+"/"+other+" 2>/dev/null || echo denied)\"; "+
				"{ "+parkCommand+"; }")
		doc.RunAsConfig = &containercfg.ContainerRunAs{
			RunAsUID: &uid,
			RunAsGID: &gid,
		}
		doc.MountsConfig = []containercfg.ContainerMount{
			{
				VolumeMount: &containercfg.VolumeMount{
					VolumeName:       volumeName,
					MountDestination: destination,
				},
			},
		}

		return doc
	}

	suite.applyContainers(ctx,
		newSharingContainer(name, otherName, 1000),
		newSharingContainer(otherName, name, 1100),
	)

	securityState, err := safe.StateGetByID[*runtimeres.SecurityState](ctx, suite.Client.State(), runtimeres.SecurityStateID)
	suite.Require().NoError(err)

	for self, other := range map[string]string{name: otherName, otherName: name} {
		logs := suite.assertContainerLogged(ctx, self, "read=", "WRITE-DENIED")

		suite.Assert().NotContains(logs, "WRITE-DENIED", "container %q can't write to the shared volume", self)
		suite.Assert().Contains(logs, fmt.Sprintf("wrote gid=%d", sharedGID), "the file of container %q did not inherit the group of the volume", self)
		suite.Assert().Contains(logs, "self=from-"+self, "container %q can't read its own file in the shared volume", self)

		// with SELinux categories, the file of the other container carries categories this one lacks
		if !securityState.TypedSpec().SELinuxCategories {
			suite.Assert().Contains(logs, "read=from-"+other, "container %q can't read the file of %q", self, other)
		}
	}
}

// TestRawVolumeDevice verifies that a restricted container can do direct IO on an encrypted raw volume
// handed to it as a device, and can't open another block device, and that the raw volume is held while
// the container runs.
func (suite *ContainersSuite) TestRawVolumeDevice() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machinetype.TypeWorker)

	userDisks := suite.UserDisks(suite.ctx, node)
	if len(userDisks) < 1 {
		suite.T().Skipf("not enough user disks on %s: %q", node, userDisks)
	}

	var (
		rawVolumeName string
		partition     string
	)

	// Registered before setupContainerOn, so it runs after the container is removed: a raw volume
	// handed to a container can't be removed on its own.
	suite.T().Cleanup(func() {
		if rawVolumeName == "" {
			return
		}

		cleanupCtx := client.WithNode(context.Background(), node)

		suite.RemoveMachineConfigDocumentsByName(cleanupCtx, blockcfg.RawVolumeConfigKind, rawVolumeName)

		if partition == "" {
			return
		}

		suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
			assert.NoError(collect, suite.Client.BlockDeviceWipe(cleanupCtx, &storage.BlockDeviceWipeRequest{
				Devices: []*storage.BlockDeviceWipeDescriptor{
					{
						Device:        filepath.Base(partition),
						Method:        storage.BlockDeviceWipeDescriptor_FAST,
						DropPartition: true,
					},
				},
			}))
		}, time.Minute, time.Second)
	})

	ctx, name := suite.setupContainerOn("rawdevice", node)

	disk, err := safe.StateGetByID[*block.Disk](ctx, suite.Client.State(), filepath.Base(userDisks[0]))
	suite.Require().NoError(err)
	suite.Require().NotEmpty(disk.TypedSpec().Symlinks)

	rawVolumeName = fmt.Sprintf("itv-raw-%04x", rand.Int31())
	rawVolumeID := constants.RawVolumePrefix + rawVolumeName

	rawVolume := blockcfg.NewRawVolumeConfigV1Alpha1()
	rawVolume.MetaName = rawVolumeName
	rawVolume.ProvisioningSpec.DiskSelectorSpec.Match = cel.MustExpression(
		cel.ParseBooleanExpression(fmt.Sprintf("'%s' in disk.symlinks", disk.TypedSpec().Symlinks[0]), celenv.DiskLocator()),
	)
	rawVolume.ProvisioningSpec.ProvisioningMinSize = blockcfg.MustByteSize("100MiB")
	rawVolume.ProvisioningSpec.ProvisioningMaxSize = blockcfg.MustSize("1GiB")
	rawVolume.EncryptionSpec = blockcfg.EncryptionSpec{
		EncryptionProvider: block.EncryptionProviderLUKS2,
		EncryptionKeys: []blockcfg.EncryptionKey{
			{
				KeySlot:   0,
				KeyStatic: &blockcfg.EncryptionKeyStatic{KeyData: "topsecretpassphrase"},
			},
		},
	}

	// The disk holding the raw volume is mounted in as well: its node is there, but the device cgroup
	// must refuse to open it.
	doc := suite.shellContainer(name, strings.Join([]string{
		"dd if=/dev/zero of=/dev/data bs=4096 count=1 oflag=direct",
		"dd if=/dev/data of=/dev/null bs=4096 count=1 iflag=direct",
		"echo device-ok",
		"dd if=/dev/other of=/dev/null bs=4096 count=1 || echo other-refused",
		"sleep 3600",
	}, " && "))
	doc.DevicesConfig = []containercfg.ContainerDevice{
		{
			RawVolumeDevice: &containercfg.RawVolumeDevice{
				VolumeName:        rawVolumeName,
				DeviceDestination: "/dev/data",
			},
		},
	}
	doc.MountsConfig = []containercfg.ContainerMount{
		{
			HostPathMount: &containercfg.HostPathMount{
				MountSource:      userDisks[0],
				MountDestination: "/dev/other",
			},
		},
	}

	suite.PatchMachineConfig(ctx, rawVolume, doc)

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), rawVolumeID,
		func(status *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equal(block.VolumePhaseReady, status.TypedSpec().Phase)
		}, rtestutils.WithReportInterval(30*time.Second))

	volumeStatus, err := safe.StateGetByID[*block.VolumeStatus](ctx, suite.Client.State(), rawVolumeID)
	suite.Require().NoError(err)

	partition = volumeStatus.TypedSpec().Location

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), name,
		func(status *containers.ContainerMountStatus, asrt *assert.Assertions) {
			asrt.True(status.TypedSpec().Ready, "error: %q", status.TypedSpec().Error)

			if !asrt.Len(status.TypedSpec().Devices, 1) {
				return
			}

			// The unlocked device, not the encrypted partition.
			asrt.Equal(volumeStatus.TypedSpec().MountLocation, status.TypedSpec().Devices[0].Source)
			asrt.NotEqual(partition, status.TypedSpec().Devices[0].Source)
		})

	suite.assertContainerLogged(ctx, name, "device-ok", "Operation not permitted", "other-refused")
	suite.assertContainerRunning(ctx, name, "with the raw volume device")

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), rawVolumeID,
		func(status *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.True(status.Metadata().Finalizers().Has(containerMountControllerName+"/"+name),
				"the raw volume is not held for the container, finalizers: %v", status.Metadata().Finalizers())
		})
}

// TestVolumeMountGate verifies that a container mounting a volume nothing declares is rejected when
// the configuration is applied, that a container whose volume is declared but not mounted is
// withheld, and that it starts once the name resolves to a volume which mounts.
//
// The pause image is used because it is already on every node, so nothing here waits on a pull; what
// is being timed is the gate, not the registry.
func (suite *ContainersSuite) TestVolumeMountGate() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	ctx, name, node := suite.setupContainer("volume-gate")

	volumeName := fmt.Sprintf("itv-gate-%04x", rand.Int31())

	doc := suite.newContainer(name, containerPauseImage)
	doc.MountsConfig = []containercfg.ContainerMount{
		{
			VolumeMount: &containercfg.VolumeMount{
				VolumeName:       volumeName,
				MountDestination: "/mnt/data",
			},
		},
	}

	suite.T().Logf("verifying container %q naming the undeclared volume %q is rejected", name, volumeName)

	cfg, err := suite.ReadConfigFromNode(ctx)
	suite.Require().NoError(err)

	marshaled, err := yaml.Marshal(doc)
	suite.Require().NoError(err)

	patch, err := configpatcher.LoadPatch(marshaled)
	suite.Require().NoError(err)

	patched, err := configpatcher.Apply(configpatcher.WithConfig(cfg), []configpatcher.Patch{patch})
	suite.Require().NoError(err)

	patchedBytes, err := patched.Bytes()
	suite.Require().NoError(err)

	_, err = suite.Client.ApplyConfiguration(ctx, &machine.ApplyConfigurationRequest{
		Data: patchedBytes,
		Mode: machine.ApplyConfigurationRequest_AUTO,
	})
	suite.Require().ErrorContains(err, fmt.Sprintf("declares volume %q", volumeName))

	suite.T().Logf("verifying container %q waits for the volume %q which is never mounted", name, volumeName)

	suite.declareUnmountableVolume(ctx, node, name, volumeName, doc)

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), name,
		func(status *containers.ContainerMountStatus, asrt *assert.Assertions) {
			asrt.False(status.TypedSpec().Ready, "mounts are ready without the volume being mounted")
			asrt.Contains(status.TypedSpec().Error, volumeName)
		})

	// The user-visible half of the gate: an unmounted volume withholds the container itself.
	suite.assertNoInstance(ctx, name)

	suite.replaceWithUserVolume(ctx, node, volumeName)

	suite.T().Logf("verifying container %q starts once the volume %q is mounted", name, volumeName)

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), name,
		func(status *containers.ContainerMountStatus, asrt *assert.Assertions) {
			asrt.True(status.TypedSpec().Ready, "error: %q", status.TypedSpec().Error)

			if asrt.Len(status.TypedSpec().Mounts, 1) {
				asrt.Equal(constants.UserVolumePrefix+volumeName, status.TypedSpec().Mounts[0].VolumeID)
			}
		})

	suite.assertContainerRunning(ctx, name, "once the volume was mounted")
}

// TestVolumeRemovalRejectedWhileMounted verifies that a volume a container mounts cannot be removed
// from the configuration, and that the rejected apply leaves the running container and its volume
// alone.
func (suite *ContainersSuite) TestVolumeRemovalRejectedWhileMounted() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	ctx, name, node := suite.setupContainer("volume-reject")
	volumeName := suite.setupUserVolume(ctx, node, name, "volrej")

	instanceID := suite.startWithUserVolume(ctx, name, volumeName)

	suite.T().Logf("verifying user volume %q mounted by container %q cannot be removed", volumeName, name)

	cfg, err := suite.ReadConfigFromNode(ctx)
	suite.Require().NoError(err)

	withoutVolume, err := cfgcontainer.New(xslices.Filter(cfg.Documents(), func(doc configcontainer.Document) bool {
		named, ok := doc.(configcontainer.NamedDocument)

		return !ok || doc.Kind() != blockcfg.UserVolumeConfigKind || named.Name() != volumeName
	})...)
	suite.Require().NoError(err)

	withoutVolumeBytes, err := withoutVolume.Bytes()
	suite.Require().NoError(err)

	_, err = suite.Client.ApplyConfiguration(ctx, &machine.ApplyConfigurationRequest{
		Data: withoutVolumeBytes,
		Mode: machine.ApplyConfigurationRequest_AUTO,
	})
	suite.Require().ErrorContains(err, fmt.Sprintf("declares volume %q", volumeName))

	// Nothing was applied, so the same instance keeps running with the volume still mounted.
	stillRunningID, _ := suite.assertContainerRunning(ctx, name, "after the rejected volume removal")
	suite.Assert().Equal(instanceID, stillRunningID, "the container was restarted by a rejected apply")

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), constants.UserVolumePrefix+volumeName,
		func(*block.MountStatus, *assert.Assertions) {})
}

// TestVolumeHeldAcrossKindChange verifies that a volume a running container mounts stays mounted
// when the configuration stops pointing the volume name at it, and is unmounted once the container
// goes away.
//
// Swapping the user volume for an existing volume of the same name is the one way to take the volume
// away from the container which validation allows: the name stays declared, but resolves to a
// different volume ID. The existing volume matches no partition, so the swap cannot be mistaken for
// the container moving onto a new volume.
func (suite *ContainersSuite) TestVolumeHeldAcrossKindChange() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	ctx, name, node := suite.setupContainer("volume-held")
	volumeName := suite.setupUserVolume(ctx, node, name, "volheld")

	instanceID := suite.startWithUserVolume(ctx, name, volumeName)

	requestID := containerMountRequestID(name, volumeName)

	suite.replaceWithUnmountableVolume(ctx, node, volumeName)

	// The container now waits on a volume which is never mounted, which is how the swap is known to
	// have been seen by the mount controller.
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), name,
		func(status *containers.ContainerMountStatus, asrt *assert.Assertions) {
			asrt.False(status.TypedSpec().Ready, "mounts are ready without the volume being mounted")
			asrt.Contains(status.TypedSpec().Error, volumeName)
		})

	suite.T().Logf("verifying user volume %q stays mounted while container %q runs", volumeName, name)

	stillRunningID, _ := suite.assertContainerRunning(ctx, name, "after its volume was swapped")
	suite.Assert().Equal(instanceID, stillRunningID, "the container was restarted by the volume swap")

	// The hold: still on the old mount, which keeps the user volume mounted although nothing declares
	// it any more.
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), requestID,
		func(status *block.VolumeMountStatus, asrt *assert.Assertions) {
			asrt.True(status.Metadata().Finalizers().Has(containerMountControllerName),
				"the mount is not held for the container, finalizers: %v", status.Metadata().Finalizers())
		})

	// With the volume's own request gone along with its config, the block subsystem starts tearing the
	// mount down, which only completes once the container lets go. The mount attributes are final from
	// then on, and must not have been weakened on the way to the container's request being the last
	// one: a weakened mount would stay that way for as long as the container runs.
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), constants.UserVolumePrefix+volumeName,
		func(status *block.MountStatus, asrt *assert.Assertions) {
			asrt.Equal(resource.PhaseTearingDown, status.Metadata().Phase())
		})

	suite.assertMountOptions(ctx, filepath.Join(constants.UserVolumeMountPoint, volumeName), "nosuid", "nodev", "noexec")

	suite.T().Logf("removing container config %q", name)

	suite.RemoveMachineConfigDocumentsByName(ctx, containercfg.ContainerConfigKind, name)

	// With the container gone the hold is given back, and the user volume is really unmounted.
	rtestutils.AssertNoResource[*block.VolumeMountRequest](ctx, suite.T(), suite.Client.State(), requestID)
	rtestutils.AssertNoResource[*block.MountStatus](ctx, suite.T(), suite.Client.State(),
		constants.UserVolumePrefix+volumeName)
}

// startWithUserVolume applies a container mounting the user volume, waits for it to run with the
// mount held, and returns the ID of its running instance.
func (suite *ContainersSuite) startWithUserVolume(ctx context.Context, name, volumeName string) resource.ID {
	doc := suite.shellContainer(name, parkCommand)
	doc.MountsConfig = []containercfg.ContainerMount{
		{
			VolumeMount: &containercfg.VolumeMount{
				VolumeName:       volumeName,
				MountDestination: "/mnt/data",
			},
		},
	}

	suite.applyContainers(ctx, doc)

	instanceID, _ := suite.assertContainerRunning(ctx, name, "with the user volume mounted")

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), containerMountRequestID(name, volumeName),
		func(status *block.VolumeMountStatus, asrt *assert.Assertions) {
			asrt.True(status.Metadata().Finalizers().Has(containerMountControllerName),
				"the mount is not held for the container, finalizers: %v", status.Metadata().Finalizers())
		})

	return instanceID
}

// TestAllowMachinedAccess verifies that security.machinedAccess publishes the container's PID as a
// ServicePID resource and mounts the machined API socket into the container, and that neither
// happens when it is left unset.
func (suite *ContainersSuite) TestAllowMachinedAccess() {
	suite.Run("enabled", func() {
		if testing.Short() {
			suite.T().Skip("skipping the test in short mode")
		}

		ctx, name, _ := suite.setupContainer("allow-machined-enabled")
		script := fmt.Sprintf(
			`if [ -S %s ]; then echo SOCKET_OK; else echo SOCKET_MISSING; fi
sleep 3600`,
			constants.MachineSocketPath,
		)

		doc := suite.shellContainer(name, script)
		doc.SecurityConfig = &containercfg.ContainerSecurity{
			SecurityProfile:        configcontainer.ContainerSecurityProfilePrivileged,
			SecurityMachinedAccess: true,
		}

		suite.applyContainers(ctx, doc)

		_, instance := suite.assertContainerRunning(ctx, name, "with security.machinedAccess")

		logs := suite.assertContainerLogged(ctx, name, "SOCKET_OK", "SOCKET_MISSING")

		suite.Assert().Contains(logs, "SOCKET_OK",
			"the machined socket is not mounted into the container: %s", logs)

		rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), constants.ContainerServicePIDPrefix+name,
			func(servicePID *runtimeres.ServicePID, asrt *assert.Assertions) {
				asrt.EqualValues(instance.PID, servicePID.TypedSpec().PID)
			})

		suite.T().Logf("removing container config %q", name)

		suite.RemoveMachineConfigDocumentsByName(ctx, containercfg.ContainerConfigKind, name)

		rtestutils.AssertNoResource[*runtimeres.ServicePID](ctx, suite.T(), suite.Client.State(), constants.ContainerServicePIDPrefix+name)
	})

	suite.Run("disabled", func() {
		ctx, name, _ := suite.setupContainer("allow-machined-disabled")

		script := fmt.Sprintf(
			`ls %s >/dev/null 2>&1 && echo SOCKET_FOUND || echo SOCKET_ABSENT
sleep 3600`,
			constants.MachineSocketPath,
		)

		suite.applyContainers(ctx, suite.shellContainer(name, script))

		suite.assertContainerRunning(ctx, name, "without security.machinedAccess")

		logs := suite.assertContainerLogged(ctx, name, "SOCKET_ABSENT", "SOCKET_FOUND")

		suite.Assert().Contains(logs, "SOCKET_ABSENT",
			"the machined socket must not be mounted without security.machinedAccess")

		rtestutils.AssertNoResource[*runtimeres.ServicePID](ctx, suite.T(), suite.Client.State(), constants.ContainerServicePIDPrefix+name)
	})
}

// TestAllowMachinedAPICall verifies that a container granted security.machinedAccess can call the
// machined API over the socket, not merely connect() to it.
//
// The PID authorizer only gets involved once a request comes in, and admits the caller by matching
// it against the ServicePID recorded for the container: a wrong PID there (e.g. one as seen by a CRI
// containerd running in the sandbox PID namespace) lets connect() succeed while every call is denied.
// The call is made from a child of the container init, so the mount namespace match is what admits
// it, the same as for any tool a container would run.
func (suite *ContainersSuite) TestAllowMachinedAPICall() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	ctx, name, _ := suite.setupContainer("allow-machined-api")

	version, err := suite.Client.Version(ctx)
	suite.Require().NoError(err)

	tag := version.Messages[0].GetVersion().GetTag()
	suite.Require().NotEmpty(tag)

	request, err := grpcUnaryRequest("/machine.MachineService/Version", role.Reader)
	suite.Require().NoError(err)

	// The image has no gRPC client, so the request is pre-rendered and replayed with socat. Keeping
	// the write side open past the response (a denial comes after unix.PIDTimeout) stops the server
	// from seeing a half-closed connection and dropping the call; the response is binary, so it is
	// made printable for the log, where the version tag shows up as is in a successful one.
	//
	// How long the response takes is not known up front, and nothing in the shell can tell a complete
	// one from the frames which precede it, so the call is repeated with a longer wait each time
	// until the tag shows up: a loaded node costs time rather than the test.
	script := fmt.Sprintf(
		`for wait in 10 30 60; do
  out=$( (echo '%s' | base64 -d; sleep $wait) | timeout $((wait + 5)) socat - UNIX-CONNECT:%s | tr -c ' -~' '.')
  echo "CALL wait=$wait out=$out"
  case "$out" in *'%s'*) break ;; esac
done
echo CALL_DONE
sleep 3600`,
		base64.StdEncoding.EncodeToString(request),
		constants.MachineSocketPath,
		tag,
	)

	doc := suite.socatContainer(name, script)
	doc.SecurityConfig = &containercfg.ContainerSecurity{
		SecurityProfile:        configcontainer.ContainerSecurityProfilePrivileged,
		SecurityMachinedAccess: true,
	}

	suite.applyContainers(ctx, doc)

	suite.assertContainerRunning(ctx, name, "with security.machinedAccess")

	logs := suite.assertContainerLogged(ctx, name, "CALL_DONE")

	suite.Assert().Contains(logs, tag,
		"the container could not call the machined API (expected version %q in the response): %s", tag, logs)
}

// grpcUnaryRequest renders a complete HTTP/2 client stream for a single unary gRPC call to method
// with an empty request message: the connection preface, the settings, the headers (carrying the
// requested roles) and the message.
//
// The stream is replayed blindly, so the acknowledgment of the server settings is rendered up front
// as well, right behind the client's own: the server sends its settings before it reads anything.
func grpcUnaryRequest(method string, roles ...role.Role) ([]byte, error) {
	fields := make([]hpack.HeaderField, 0, 6+len(roles))

	fields = append(fields,
		hpack.HeaderField{Name: ":method", Value: "POST"},
		hpack.HeaderField{Name: ":scheme", Value: "http"},
		hpack.HeaderField{Name: ":path", Value: method},
		hpack.HeaderField{Name: ":authority", Value: "localhost"},
		hpack.HeaderField{Name: "content-type", Value: "application/grpc"},
		hpack.HeaderField{Name: "te", Value: "trailers"},
	)

	for _, r := range roles {
		fields = append(fields, hpack.HeaderField{Name: constants.APIAuthzRoleMetadataKey, Value: string(r)})
	}

	var headers bytes.Buffer

	encoder := hpack.NewEncoder(&headers)

	for _, field := range fields {
		if err := encoder.WriteField(field); err != nil {
			return nil, err
		}
	}

	var buf bytes.Buffer

	buf.WriteString(http2.ClientPreface)

	framer := http2.NewFramer(&buf, nil)

	if err := framer.WriteSettings(); err != nil {
		return nil, err
	}

	if err := framer.WriteSettingsAck(); err != nil {
		return nil, err
	}

	if err := framer.WriteHeaders(http2.HeadersFrameParam{StreamID: 1, BlockFragment: headers.Bytes(), EndHeaders: true}); err != nil {
		return nil, err
	}

	// an empty message: not compressed, zero length
	if err := framer.WriteData(1, true, []byte{0, 0, 0, 0, 0}); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// setupContainer returns a node-scoped context and a container name unique to this test, and registers
// removal of that container's config. Registering the cleanup here rather than after the container is
// applied means a failure part-way through does not leave the container running for the rest of the
// run.
//
// The volumes declared for the container are removed in the same apply: a container may not name a
// volume which is not declared, so neither can be removed on its own while the other is still there.
func (suite *ContainersSuite) setupContainer(purpose string) (context.Context, string, string) {
	node := suite.RandomDiscoveredNodeInternalIP()
	ctx, name := suite.setupContainerOn(purpose, node)

	return ctx, name, node
}

// setupContainerOn is setupContainer on the given node.
func (suite *ContainersSuite) setupContainerOn(purpose, node string) (context.Context, string) {
	ctx := client.WithNode(suite.ctx, node)

	name := fmt.Sprintf("test-%s-%d", purpose, time.Now().UnixNano())

	suite.T().Logf("using container config %q on node %s", name, node)

	suite.T().Cleanup(func() {
		// suite.ctx is likely canceled by the time this runs.
		cleanupCtx := client.WithNode(context.Background(), node)

		volumes := suite.ownedVolumes[name]
		delete(suite.ownedVolumes, name)

		seccompProfiles := suite.ownedSeccompProfiles[name]
		delete(suite.ownedSeccompProfiles, name)

		suite.UpdateMachineConfig(cleanupCtx,
			func(*machine.ApplyConfigurationRequest) {},
			func(cfg config.Provider) (config.Provider, error) {
				return cfgcontainer.New(xslices.Filter(cfg.Documents(), func(doc configcontainer.Document) bool {
					named, ok := doc.(configcontainer.NamedDocument)
					if !ok {
						return true
					}

					switch doc.Kind() {
					case containercfg.ContainerConfigKind:
						return named.Name() != name
					case blockcfg.UserVolumeConfigKind, blockcfg.ExistingVolumeConfigKind, blockcfg.ExternalVolumeConfigKind, blockcfg.InlineDataVolumeConfigKind:
						// Matched by name across the volume kinds, as a test may swap one kind for another.
						return !slices.Contains(volumes, named.Name())
					case cricfg.SeccompProfileConfigKind:
						return !slices.Contains(seccompProfiles, named.Name())
					default:
						return true
					}
				})...)
			})

		// Removing the documents only starts the teardown: a volume stays mounted until the container
		// holding it has stopped, and whatever runs next on the node would find it still there.
		waitCtx, waitCancel := context.WithTimeout(cleanupCtx, time.Minute)
		defer waitCancel()

		for _, volume := range volumes {
			// Every volume kind, as a test may swap one kind for another under the same name.
			for _, volumeID := range []string{
				constants.UserVolumePrefix + volume,
				constants.ExistingVolumePrefix + volume,
				constants.ExternalVolumePrefix + volume,
				constants.InlineDataVolumePrefix + volume,
			} {
				rtestutils.AssertNoResource[*block.MountStatus](waitCtx, suite.T(), suite.Client.State(), volumeID)
			}

			rtestutils.AssertNoResource[*files.InlineDataVolumeMountStatus](waitCtx, suite.T(), suite.Client.State(),
				configcontainer.InlineDataVolumeMountID(name, volume))
		}
	})

	return ctx, name
}

// ownVolume records that the volume is removed together with the owning container.
func (suite *ContainersSuite) ownVolume(owner, name string) {
	if suite.ownedVolumes == nil {
		suite.ownedVolumes = map[string][]string{}
	}

	suite.ownedVolumes[owner] = append(suite.ownedVolumes[owner], name)
}

// newSeccompProfile builds a seccomp profile document unique to this test, owned by the given
// container, which is removed together with it.
func (suite *ContainersSuite) newSeccompProfile(owner, purpose string, profile map[string]any) *cricfg.SeccompProfileConfigV1Alpha1 {
	name := fmt.Sprintf("itsp-%s-%04x.json", purpose, rand.Int31())

	if suite.ownedSeccompProfiles == nil {
		suite.ownedSeccompProfiles = map[string][]string{}
	}

	suite.ownedSeccompProfiles[owner] = append(suite.ownedSeccompProfiles[owner], name)

	doc := cricfg.NewSeccompProfileConfigV1Alpha1(name)
	doc.ProfileConfig.Object = profile

	return doc
}

// setupUserVolume declares a user volume unique to this test, owned by the given container, and
// returns its name.
//
// Directory-backed, so it needs no spare disk and these tests run on any cluster, unlike the
// disk-provisioned volumes in the volumes suite.
func (suite *ContainersSuite) setupUserVolume(ctx context.Context, node, owner, purpose string) string {
	// Kept short deliberately: a user volume name becomes a partition label, so it is bounded, unlike
	// the container config names the other tests derive from a timestamp.
	name := fmt.Sprintf("itv-%s-%04x", purpose, rand.Int31())

	suite.T().Logf("declaring user volume %q on node %s", name, node)

	suite.ownVolume(owner, name)

	suite.PatchMachineConfig(ctx, newDirectoryUserVolume(name))

	return name
}

// assertMountOptions checks that the mount at mountPoint on the node carries each of the per-mount
// options, as the kernel reports them.
func (suite *ContainersSuite) assertMountOptions(ctx context.Context, mountPoint string, options ...string) {
	mounts := suite.readNodeMountInfo(ctx)

	idx := slices.IndexFunc(mounts, func(m mountInfo) bool { return m.mountPoint == mountPoint })
	suite.Require().NotEqual(-1, idx, "nothing is mounted at %q", mountPoint)

	for _, option := range options {
		suite.Assert().True(mounts[idx].has(option), "mount %q is missing %s, has %v", mountPoint, option, slices.Sorted(maps.Keys(mounts[idx].options)))
	}
}

// newDirectoryUserVolume builds a directory-backed user volume document.
func newDirectoryUserVolume(name string) *blockcfg.UserVolumeConfigV1Alpha1 {
	doc := blockcfg.NewUserVolumeConfigV1Alpha1()
	doc.MetaName = name
	doc.VolumeType = new(block.VolumeTypeDirectory)

	return doc
}

// declareUnmountableVolume applies an existing volume which no volume on the node matches, owned by
// the given container, together with the given container documents.
//
// The volume is declared, so the configuration validates, but it is never found and so never
// mounted, which is what covers a container waiting on its volume. The container documents are
// applied in the same patch, as a container may not name a volume which is not declared.
func (suite *ContainersSuite) declareUnmountableVolume(
	ctx context.Context, node, owner, name string, docs ...*containercfg.ContainerConfigV1Alpha1,
) {
	suite.T().Logf("declaring unmountable existing volume %q on node %s", name, node)

	suite.ownVolume(owner, name)

	patches := make([]any, 0, 1+len(docs))
	patches = append(patches, newUnmountableExistingVolume(name))

	for _, containerDoc := range docs {
		patches = append(patches, containerDoc)
	}

	suite.PatchMachineConfig(ctx, patches...)
}

// replaceWithUserVolume swaps the unmountable existing volume declared by declareUnmountableVolume
// for a directory-backed user volume of the same name.
//
// Both documents are swapped in a single apply, so the name stays declared throughout and the
// containers mounting it remain valid. The name now resolves to a different volume ID, so what this
// covers is a configuration change alone waking the mount controller up and releasing the gate.
//
// The user volume keeps the name, so it is removed along with the owning container, like the
// existing volume it replaces.
func (suite *ContainersSuite) replaceWithUserVolume(ctx context.Context, node, name string) {
	suite.T().Logf("replacing existing volume %q with a user volume on node %s", name, node)

	suite.swapVolume(ctx, blockcfg.ExistingVolumeConfigKind, name, newDirectoryUserVolume(name))
}

// replaceWithUnmountableVolume is the reverse of replaceWithUserVolume: it swaps the user volume for
// an existing volume of the same name which no volume on the node matches.
//
// Both documents are swapped in a single apply, so the name stays declared throughout and the
// containers mounting it remain valid, while the user volume itself is no longer declared.
func (suite *ContainersSuite) replaceWithUnmountableVolume(ctx context.Context, node, name string) {
	suite.T().Logf("replacing user volume %q with an unmountable existing volume on node %s", name, node)

	suite.swapVolume(ctx, blockcfg.UserVolumeConfigKind, name, newUnmountableExistingVolume(name))
}

// swapVolume replaces the volume document of the given kind and name with replacement in a single
// apply, so the name stays declared throughout.
func (suite *ContainersSuite) swapVolume(ctx context.Context, kind, name string, replacement configcontainer.Document) {
	suite.UpdateMachineConfig(ctx,
		func(*machine.ApplyConfigurationRequest) {},
		func(cfg config.Provider) (config.Provider, error) {
			documents := xslices.Filter(cfg.Documents(), func(doc configcontainer.Document) bool {
				named, ok := doc.(configcontainer.NamedDocument)

				return !ok || doc.Kind() != kind || named.Name() != name
			})

			return cfgcontainer.New(append(documents, replacement)...)
		})
}

// newUnmountableExistingVolume builds an existing volume document which no volume on the node
// matches, as its selector wants a partition labeled with the volume's own name.
func newUnmountableExistingVolume(name string) *blockcfg.ExistingVolumeConfigV1Alpha1 {
	doc := blockcfg.NewExistingVolumeConfigV1Alpha1()
	doc.MetaName = name
	doc.VolumeDiscoverySpec.VolumeSelectorConfig.Match = cel.MustExpression(
		cel.ParseBooleanExpression(fmt.Sprintf("volume.partition_label == %q", name), celenv.VolumeLocator()),
	)

	return doc
}

// newContainer builds a ContainerConfig document.
func (suite *ContainersSuite) newContainer(name, image string) *containercfg.ContainerConfigV1Alpha1 {
	doc := containercfg.NewContainerConfigV1Alpha1()
	doc.MetaName = name
	doc.ContainerImage = image

	return doc
}

// shellContainer builds a ContainerConfig document that runs command in a shell. The container exits
// when the command does, and is then restarted, so its log accumulates one run's output per restart.
func (suite *ContainersSuite) shellContainer(name, command string) *containercfg.ContainerConfigV1Alpha1 {
	doc := suite.newContainer(name, containerShellImage)
	doc.ContainerEntrypoint = []string{"/bin/sh", "-c"}
	doc.ContainerArgs = []string{command}

	return doc
}

// socatContainer is shellContainer against an image that also carries socat, for the tests that have
// to talk to a unix socket rather than just look at one. The image's own entrypoint is socat, so the
// shell has to be named explicitly here as well.
func (suite *ContainersSuite) socatContainer(name, command string) *containercfg.ContainerConfigV1Alpha1 {
	doc := suite.newContainer(name, containerSocatImage)
	doc.ContainerEntrypoint = []string{"/bin/sh", "-c"}
	doc.ContainerArgs = []string{command}

	return doc
}

// grpcHealthContainer builds a ContainerConfig document serving the gRPC health checking protocol on
// healthCheckPort, with extraArgs passed on to agnhost's grpc-health-checking command.
//
// The image's entrypoint is agnhost itself, so only the arguments are set. Its HTTP control server
// is moved off healthCheckPort, where it listens by default.
func (suite *ContainersSuite) grpcHealthContainer(name string, extraArgs ...string) *containercfg.ContainerConfigV1Alpha1 {
	doc := suite.newContainer(name, containerGRPCHealthImage)

	doc.ContainerArgs = append([]string{
		"grpc-health-checking",
		"--port", strconv.Itoa(healthCheckPort),
		"--http-port", strconv.Itoa(healthCheckPort + 1),
	}, extraArgs...)

	return doc
}

// applyContainers applies the given container documents to the node.
func (suite *ContainersSuite) applyContainers(ctx context.Context, docs ...*containercfg.ContainerConfigV1Alpha1) {
	patches := make([]any, 0, len(docs))

	for _, doc := range docs {
		patches = append(patches, doc)
	}

	suite.PatchMachineConfig(ctx, patches...)
}

// assertContainerRunning waits for the newest instance of containerName to report running.
func (suite *ContainersSuite) assertContainerRunning(
	ctx context.Context, containerName, stage string,
) (resource.ID, containers.ContainerInstanceStatusSpec) {
	instanceID, instanceStatus := suite.assertNewestInstance(ctx, containerName, stage,
		func(status *containers.ContainerInstanceStatusSpec, asrt *assert.Assertions) bool {
			return asrt.Equal(containers.ContainerInstancePhaseRunning, status.Phase,
				"phase is %s (error %q)", status.Phase, status.Error) &&
				asrt.NotZero(status.PID, "no PID reported")
		})

	// The aggregate is folded from the instance status by another controller, so it trails it by a
	// pass and needs a wait of its own rather than a bare read here. Asserting it from the one helper
	// every test starting a container goes through is what keeps the user-facing resource covered
	// wherever the instance-level one already is.
	suite.assertContainerStatus(ctx, containerName, stage+", aggregated status",
		func(status *containers.ContainerStatusSpec, asrt *assert.Assertions) {
			asrt.Equal(containers.ContainerStateRunning, status.State,
				"state is %s (error %q)", status.State, status.Error)
			asrt.Equal(containers.ContainerHealthHealthy, status.Health)
			asrt.NotZero(status.PID, "no PID reported")
		})

	return instanceID, instanceStatus
}

// assertNewestInstanceID waits for any instance of containerName to be reported and returns the newest.
func (suite *ContainersSuite) assertNewestInstanceID(
	ctx context.Context, containerName string,
) (resource.ID, containers.ContainerInstanceStatusSpec) {
	return suite.assertNewestInstance(ctx, containerName, "any instance",
		func(*containers.ContainerInstanceStatusSpec, *assert.Assertions) bool { return true })
}

// assertNewestInstance waits until the newest instance status of containerName satisfies check, and
// returns it.
//
// The newest generation is picked rather than a predicted ID because generations are spent on restarts
// as well as on configuration changes, so which one is current cannot be computed up front.
func (suite *ContainersSuite) assertNewestInstance(
	ctx context.Context,
	containerName, stage string,
	check func(*containers.ContainerInstanceStatusSpec, *assert.Assertions) bool,
) (resource.ID, containers.ContainerInstanceStatusSpec) {
	suite.T().Logf("waiting for container %q: %s", containerName, stage)

	var (
		instanceID   resource.ID
		instanceSpec containers.ContainerInstanceStatusSpec
	)

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		asrt := assert.New(collect)

		newest, ok := suite.newestInstance(ctx, containerName, asrt)
		if !ok {
			return
		}

		if !asrt.NotNil(newest, "no instance status for container %q", containerName) {
			return
		}

		if !check(newest.TypedSpec(), asrt) {
			return
		}

		instanceID, instanceSpec = newest.Metadata().ID(), *newest.TypedSpec()
	}, containerStartTimeout, time.Second)

	return instanceID, instanceSpec
}

// newestInstance returns the highest-generation instance status for containerName, if any.
func (suite *ContainersSuite) newestInstance(
	ctx context.Context, containerName string, asrt *assert.Assertions,
) (*containers.ContainerInstanceStatus, bool) {
	statuses, err := safe.StateListAll[*containers.ContainerInstanceStatus](ctx, suite.Client.State())
	if !asrt.NoError(err) {
		return nil, false
	}

	var newest *containers.ContainerInstanceStatus

	for status := range statuses.All() {
		if status.TypedSpec().ContainerID != containerName {
			continue
		}

		if newest == nil || status.TypedSpec().Generation > newest.TypedSpec().Generation {
			newest = status
		}
	}

	return newest, true
}

// assertImageReady waits for containerName's image pull to resolve.
func (suite *ContainersSuite) assertImageReady(ctx context.Context, containerName string) {
	suite.T().Logf("waiting for the image of container %q to be pulled", containerName)

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), containerName,
		func(status *containers.ContainerImageStatus, asrt *assert.Assertions) {
			asrt.Equal(containers.ContainerImagePhaseReady, status.TypedSpec().Phase,
				"image is in phase %s (error %q)", status.TypedSpec().Phase, status.TypedSpec().Error)
			asrt.NotEmpty(status.TypedSpec().Digest)
		})
}

// assertContainerStatus waits until the aggregated ContainerStatus of containerName satisfies check,
// and returns it.
//
// Unlike the instance statuses there is exactly one of these per container and it is named after the
// container, so this needs none of the newest-generation bookkeeping assertNewestInstance does.
func (suite *ContainersSuite) assertContainerStatus(
	ctx context.Context,
	containerName, stage string,
	check func(*containers.ContainerStatusSpec, *assert.Assertions),
) containers.ContainerStatusSpec {
	suite.T().Logf("waiting for the status of container %q: %s", containerName, stage)

	var status containers.ContainerStatusSpec

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), containerName,
		func(res *containers.ContainerStatus, asrt *assert.Assertions) {
			check(res.TypedSpec(), asrt)

			// Only the last, satisfied iteration is what the caller gets: rtestutils stops retrying
			// once check records no failures.
			status = *res.TypedSpec()
		})

	return status
}

// assertNoInstance verifies that no instance is created for containerName, and keeps checking for long
// enough that a merely slow creation would be caught.
func (suite *ContainersSuite) assertNoInstance(ctx context.Context, containerName string) {
	suite.assertNoInstanceFor(ctx, containerName, 30*time.Second)
}

// assertNoInstanceFor is assertNoInstance with an explicit observation window, for callers that need to
// span more restart/backoff cycles of a crash-looping dependency than the default window would catch.
func (suite *ContainersSuite) assertNoInstanceFor(ctx context.Context, containerName string, duration time.Duration) {
	suite.T().Logf("verifying container %q stays pending", containerName)

	suite.Require().Never(func() bool {
		specs, err := safe.StateListAll[*containers.ContainerInstanceSpec](ctx, suite.Client.State())
		if err != nil {
			return false
		}

		for spec := range specs.All() {
			if spec.TypedSpec().ContainerID == containerName {
				suite.T().Logf("unexpected instance %q for container %q", spec.Metadata().ID(), containerName)

				return true
			}
		}

		return false
	}, duration, time.Second)
}

// assertContainerLogged waits until the container's log contains any of wants, and returns the log.
//
// A container that runs a command to completion is restarted, so the log grows one run at a time and
// the wait covers the image pull, the first run and any restart in between.
//
// Where the container prints one of several mutually exclusive outcomes, pass all of them and assert
// which one it was afterwards: waiting on the expected one alone turns a wrong outcome into a wait
// that burns its whole deadline and reports only that the log did not contain what was wanted.
func (suite *ContainersSuite) assertContainerLogged(ctx context.Context, containerName string, wants ...string) string {
	suite.T().Logf("waiting for the log of container %q to contain one of %q", containerName, wants)

	var logs string

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		asrt := assert.New(collect)

		// A container that failed to start will never write anything, so without this the wait would
		// burn its whole deadline and report only that the log did not contain what was wanted.
		suite.requireInstanceNotFailed(ctx, containerName)

		read, err := suite.readContainerLog(ctx, containerName)
		if !asrt.NoError(err) {
			return
		}

		matched := false

		for _, want := range wants {
			if strings.Contains(read, want) {
				matched = true

				break
			}
		}

		if !asrt.True(matched, "none of %q in the log of %q so far (%s); log is:\n%s",
			wants, containerName, suite.describeNewestInstance(ctx, containerName), read) {
			return
		}

		logs = read
	}, containerStartTimeout, 500*time.Millisecond)

	return logs
}

// requireInstanceNotFailed fails the test immediately if containerName's newest instance could not be
// started, rather than letting the caller wait for output that will never come.
func (suite *ContainersSuite) requireInstanceNotFailed(ctx context.Context, containerName string) {
	newest := suite.lookupNewestInstance(ctx, containerName)
	if newest == nil {
		return
	}

	suite.Require().NotEqual(containers.ContainerInstancePhaseFailed, newest.TypedSpec().Phase,
		"container %q failed to start: %s", containerName, newest.TypedSpec().Error)
}

// describeNewestInstance summarizes what the container's newest instance is doing, for failure
// messages: a log that never gets what it waits for is usually explained by the instance's state.
func (suite *ContainersSuite) describeNewestInstance(ctx context.Context, containerName string) string {
	newest := suite.lookupNewestInstance(ctx, containerName)
	if newest == nil {
		return "no instance yet"
	}

	spec := newest.TypedSpec()

	return fmt.Sprintf("instance %s: phase %s, exit code %d, error %q, last log %q",
		newest.Metadata().ID(), spec.Phase, spec.ExitCode, spec.Error, spec.ErrorLastLog)
}

// lookupNewestInstance returns the highest-generation instance status for containerName, or nil.
//
// Unlike newestInstance this swallows the read error: the callers are building diagnostics, where a
// failure to read is not itself worth reporting.
func (suite *ContainersSuite) lookupNewestInstance(
	ctx context.Context, containerName string,
) *containers.ContainerInstanceStatus {
	statuses, err := safe.StateListAll[*containers.ContainerInstanceStatus](ctx, suite.Client.State())
	if err != nil {
		return nil
	}

	var newest *containers.ContainerInstanceStatus

	for status := range statuses.All() {
		if status.TypedSpec().ContainerID != containerName {
			continue
		}

		if newest == nil || status.TypedSpec().Generation > newest.TypedSpec().Generation {
			newest = status
		}
	}

	return newest
}

// readContainerLog reads the whole log of a declared container.
//
// The container runtime registers the log with the logging manager under a prefixed ID, which makes it
// a service log as far as the API is concerned, hence the system namespace here.
func (suite *ContainersSuite) readContainerLog(ctx context.Context, containerName string) (string, error) {
	stream, err := suite.Client.Logs(
		ctx,
		constants.SystemContainerdNamespace,
		common.ContainerDriver_CONTAINERD,
		constants.TalosContainersLogPrefix+containerName,
		false,
		-1,
	)
	if err != nil {
		return "", err
	}

	reader, err := client.ReadStream(stream)
	if err != nil {
		return "", err
	}

	//nolint:errcheck
	defer reader.Close()

	body, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}

	return string(body), nil
}

// containerdImages lists the names of the images stored in a containerd namespace.
func (suite *ContainersSuite) containerdImages(ctx context.Context, namespace common.ContainerdNamespace) ([]string, error) {
	driver := common.ContainerDriver_CONTAINERD
	if namespace == common.ContainerdNamespace_NS_SYSTEM || namespace == common.ContainerdNamespace_NS_CRI {
		driver = common.ContainerDriver_CRI
	}

	rcv, err := suite.Client.ImageService().List(ctx, &machine.ImageServiceListRequest{
		Containerd: &common.ContainerdInstance{
			Driver:    driver,
			Namespace: namespace,
		},
	})
	if err != nil {
		return nil, err
	}

	var imageNames []string

	for {
		msg, err := rcv.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return imageNames, nil
			}

			return nil, err
		}

		imageNames = append(imageNames, msg.GetName())
	}
}

// assertContainerdImages returns the image names in a containerd namespace, failing the test if
// they cannot be read.
func (suite *ContainersSuite) assertContainerdImages(ctx context.Context, namespace common.ContainerdNamespace) []string {
	imageNames, err := suite.containerdImages(ctx, namespace)
	suite.Require().NoError(err)

	return imageNames
}

// TestImageNotGarbageCollectedWhileReferenced covers the image GC instance which collects the
// taloscontainers namespace: a declared container's image lands there and not in the system
// namespace, and is not collected out from under a container that is still using it.
//
// The deletion half cannot be covered here: an unreferenced image only becomes eligible after
// cri.ImageGCGracePeriod, an hour, which is far longer than any node can be held for. That path is
// covered by TestImageGCTalosContainers in the controller's own tests, on synthetic time. This is
// the same kind of blind spot as the one assertNoContainerdContainer documents.
func (suite *ContainersSuite) TestImageNotGarbageCollectedWhileReferenced() {
	if testing.Short() {
		suite.T().Skip("skipping the test in short mode")
	}

	ctx, name, _ := suite.setupContainer("image-gc")

	suite.applyContainers(ctx, suite.shellContainer(name, "sleep 3600"))

	suite.assertContainerRunning(ctx, name, "before inspecting the image store")

	suite.Assert().Contains(suite.assertContainerdImages(ctx, common.ContainerdNamespace_NS_TALOSCONTAINERS), containerShellImage,
		"the container's image must be pulled into the taloscontainers namespace")

	suite.Assert().NotContains(suite.assertContainerdImages(ctx, common.ContainerdNamespace_NS_SYSTEM), containerShellImage,
		"the container's image must not leak into the system namespace, which is collected against a different expected set")

	suite.T().Logf("removing container config %q", name)

	suite.RemoveMachineConfigDocumentsByName(ctx, containercfg.ContainerConfigKind, name)

	suite.assertNoContainerdContainer(ctx, name)

	// The image is unreferenced from here on, and must survive until the grace period elapses.
	suite.Require().Never(func() bool {
		imageNames, err := suite.containerdImages(ctx, common.ContainerdNamespace_NS_TALOSCONTAINERS)
		if err != nil {
			// A failed read is not the image having been collected.
			return false
		}

		return !slices.Contains(imageNames, containerShellImage)
	}, 30*time.Second, 5*time.Second, "image was collected before the grace period elapsed")
}

// assertNoContainerdContainer verifies that containerd is running no task for containerName.
//
// This cannot detect an orphaned containerd record: the inspector behind the Containers API skips
// containers with no live task, so a record whose task is gone is invisible here. What it does cover
// is a task that outlived its configuration.
func (suite *ContainersSuite) assertNoContainerdContainer(ctx context.Context, containerName string) {
	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		asrt := assert.New(collect)

		resp, err := suite.Client.Containers(ctx, constants.TalosContainersContainerdNamespace, common.ContainerDriver_CONTAINERD)
		if !asrt.NoError(err) {
			return
		}

		for _, msg := range resp.GetMessages() {
			for _, container := range msg.GetContainers() {
				asrt.NotContains(container.GetId(), containerName,
					"containerd still holds container %q for %q", container.GetId(), containerName)
			}
		}
	}, time.Minute, time.Second)
}

// TestWorkloadMemoryLimitEnforced verifies that the kernel enforces the aggregate taloscontainers
// limit on a container which has no memory limit of its own: it is OOM-killed by the root's memcg,
// and only there.
//
// The victim fills a tmpfs it mounts: tmpfs pages are charged to the writer's cgroup. It is kept out
// of swap, as tmpfs pages are swappable: on a node with swap (the e2e workers carry a swap volume),
// the root limit would otherwise be met by swapping the victim out rather than by killing it.
func (suite *ContainersSuite) TestWorkloadMemoryLimitEnforced() {
	if testing.Short() {
		suite.T().Skip("skipping machine configuration changes in short mode")
	}

	if !suite.Capabilities().RunsTalosKernel {
		suite.T().Skip("cgroups are nested in container mode, so the workload roots are not managed")
	}

	// The ordered cleanup below runs before setupContainer's idempotent config removal.
	ctx, name, node := suite.setupContainer("memcap")

	originalBytes, restored := suite.SnapshotWorkloadMemory(ctx)

	idle := suite.RequireWorkloadRootIdle(ctx, constants.CgroupTalosContainersRoot)

	// About 256MiB, which fits the smallest (2 GiB) e2e workers.
	onePercent := suite.WorkloadMemoryOnePercent(ctx)
	percent := max(uint64(256<<20)/onePercent, 1)

	suite.Require().Less(idle, percent*onePercent/4, "root %s retains %d bytes without a container", constants.CgroupTalosContainersRoot, idle)

	suite.T().Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cleanupCancel()

		cleanupCtx = client.WithNode(cleanupCtx, node)

		// Keep removal and restoration in one callback: a fatal removal/wait failure must not lift the cap.
		suite.RemoveMachineConfigDocumentsByName(cleanupCtx, containercfg.ContainerConfigKind, name)
		suite.assertNoContainerdContainer(cleanupCtx, name)

		_, applyErr := suite.Client.ApplyConfiguration(cleanupCtx, &machine.ApplyConfigurationRequest{
			Data: originalBytes,
			Mode: machine.ApplyConfigurationRequest_NO_REBOOT,
		})
		suite.Require().NoError(applyErr, "restore original configuration on node %s", node)
		restored(cleanupCtx)
	})

	doc := runtimecfg.NewWorkloadResourceConfigV1Alpha1()
	doc.TalosContainersConfig = workloadMemoryRoot(percent)

	suite.PatchMachineConfig(ctx, doc)

	limit := suite.AssertWorkloadRootLimit(ctx, constants.CgroupTalosContainersRoot, configcontainer.MemoryLimit{Percent: percent})
	victimBytes := 2 * limit

	unrelated := []string{constants.CgroupVirtualMachines, constants.CgroupSystem, constants.CgroupPodRuntimeRoot}
	before := suite.MemoryEventsSnapshot(ctx, append([]string{constants.CgroupTalosContainersRoot}, unrelated...)...)
	started := time.Now()

	// No per-container memory limit, only a swap ceiling of zero. The tmpfs holds the whole write,
	// so ENOSPC cannot end the run before the memcg does; the completion marker must never be logged.
	victim := suite.shellContainer(name, "dd if=/dev/zero of=/scratch/fill bs=1M count="+strconv.FormatUint(victimBytes>>20, 10)+" && echo FILL_COMPLETED")
	victim.ResourcesConfig = &containercfg.ContainerResources{
		Limits: &containercfg.ContainerResourceLimits{Swap: "0"},
	}
	victim.MountsConfig = []containercfg.ContainerMount{
		{
			TmpfsMount: &containercfg.TmpfsMount{
				MountDestination: "/scratch",
				MountSize:        strconv.FormatUint(victimBytes>>20+1, 10) + "MiB",
			},
		},
	}

	suite.applyContainers(ctx, victim)

	_, first := suite.assertNewestInstanceID(ctx, name)

	// The victim carries no memory limit of its own, so only the root can stop it, and no swap, so
	// the root cannot swap it out instead. This is checked on the resolved spec rather than on the
	// victim's cgroup: the kill comes within milliseconds of each start and takes the cgroup with
	// it, so the files exist for a sliver of every restart interval. TestResourceLimits covers the
	// spec reaching the cgroup.
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), name,
		func(spec *containers.ContainerSpec, asrt *assert.Assertions) {
			asrt.Zero(spec.TypedSpec().Resources.MemoryLimit, "victim carries its own memory limit")

			if asrt.NotNil(spec.TypedSpec().Resources.SwapLimit, "victim may swap") {
				asrt.Zero(*spec.TypedSpec().Resources.SwapLimit, "victim may swap")
			}
		})

	after := suite.AssertMemcgOOMKill(ctx, constants.CgroupTalosContainersRoot, before[constants.CgroupTalosContainersRoot], 2*time.Minute)

	suite.assertNewestInstance(ctx, name, "victim terminated by the root limit",
		func(status *containers.ContainerInstanceStatusSpec, asrt *assert.Assertions) bool {
			return asrt.NotEqual(containers.ContainerInstancePhaseRunning, status.Phase, "victim still running") &&
				(status.Generation > first.Generation || asrt.NotZero(status.ExitCode, "victim exited cleanly"))
		})

	logs, err := suite.readContainerLog(ctx, name)
	suite.Require().NoError(err)
	suite.Assert().NotContains(logs, "FILL_COMPLETED", "victim completed its write despite the root limit")

	// Stop the restart/kill loop before checking the blast radius.
	suite.RemoveMachineConfigDocumentsByName(ctx, containercfg.ContainerConfigKind, name)
	suite.assertNoContainerdContainer(ctx, name)

	suite.AssertNoNewOOMKills(ctx, before, unrelated...)
	suite.AssertNoUserspaceOOMSince(ctx, started)

	current, err := suite.ReadCgroupUint(ctx, constants.CgroupTalosContainersRoot, "memory.current")
	suite.Require().NoError(err)
	suite.Assert().LessOrEqual(current, limit, "root %s charge %d still above the limit after the victim was removed", constants.CgroupTalosContainersRoot, current)

	suite.T().Logf("root %s OOM-killed the victim %d time(s)", constants.CgroupTalosContainersRoot,
		after.Hierarchical["oom_kill"]-before[constants.CgroupTalosContainersRoot].Hierarchical["oom_kill"])
}

func init() {
	allSuites = append(allSuites, new(ContainersSuite))
}
