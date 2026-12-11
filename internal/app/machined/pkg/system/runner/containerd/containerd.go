// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containerd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"path/filepath"
	"syscall"
	"time"

	"github.com/containerd/cgroups/v3"
	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/contrib/seccomp"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/containerd/errdefs"
	"golang.org/x/sys/unix"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/siderolabs/talos/internal/app/machined/pkg/system/events"
	"github.com/siderolabs/talos/internal/app/machined/pkg/system/runner"
	"github.com/siderolabs/talos/internal/app/machined/pkg/system/runner/internal/lastlog"
	"github.com/siderolabs/talos/internal/pkg/cgroup"
	"github.com/siderolabs/talos/internal/pkg/containerpid"
	"github.com/siderolabs/talos/internal/pkg/selinux"
	"github.com/siderolabs/talos/internal/pkg/selinux/selabel"
	"github.com/siderolabs/talos/pkg/machinery/constants"
)

// containerdRunner is a runner.Runner that runs container in containerd.
type containerdRunner struct {
	args         *runner.Args
	opts         *runner.Options
	logToConsole bool

	client      *containerd.Client
	ctx         context.Context //nolint:containedctx
	container   containerd.Container
	stdinCloser *StdinCloser
}

const taskWaitRetryInterval = time.Second

var errTaskWaitClosed = errors.New("task wait stream closed without an exit status")

// NewRunner creates runner.Runner that runs a container in containerd.
func NewRunner(logToConsole bool, args *runner.Args, setters ...runner.Option) runner.Runner {
	r := &containerdRunner{
		args:         args,
		opts:         runner.DefaultOptions(),
		logToConsole: logToConsole,
	}

	for _, setter := range setters {
		setter(r.opts)
	}

	return r
}

// Open implements the Runner interface.
func (c *containerdRunner) Open() error {
	// Create the containerd client.
	var err error

	c.ctx = namespaces.WithNamespace(context.Background(), c.opts.Namespace)

	c.client, err = containerd.New(c.opts.ContainerdAddress)
	if err != nil {
		return err
	}

	// Callers do not Close a runner whose Open failed, so anything that fails past this point has to
	// release the client itself or it leaks along with its gRPC connection.
	opened := false

	defer func() {
		if !opened {
			c.client.Close() //nolint:errcheck

			c.client = nil
		}
	}()

	var image containerd.Image

	if c.opts.ContainerImage != "" {
		image, err = c.client.GetImage(c.ctx, c.opts.ContainerImage)
		if err != nil {
			return err
		}
	}

	if err = c.deleteOldContainer(); err != nil {
		return err
	}

	// Create the container.
	specOpts := c.newOCISpecOpts(image)
	containerOpts := c.newContainerOpts(image, specOpts)

	c.container, err = c.client.NewContainer(
		c.ctx,
		c.args.ID,
		containerOpts...,
	)
	if err != nil {
		return fmt.Errorf("failed to create container %q: %w", c.args.ID, err)
	}

	opened = true

	return nil
}

// deleteOldContainer deletes the container (with its task and snapshot) left by a previous instance of the service.
func (c *containerdRunner) deleteOldContainer() error {
	if oldcontainer, err := c.client.LoadContainer(c.ctx, c.args.ID); err == nil {
		if err = c.deleteTask(oldcontainer); err != nil {
			return fmt.Errorf("error deleting old task instance: %w", err)
		}

		if err = oldcontainer.Delete(c.ctx, containerd.WithSnapshotCleanup); err != nil {
			return fmt.Errorf("error deleting old container instance: %w", err)
		}
	}

	if err := c.client.SnapshotService("").Remove(c.ctx, c.args.ID); err != nil && !errdefs.IsNotFound(err) {
		return fmt.Errorf("error cleaning up stale snapshot: %w", err)
	}

	return nil
}

// Close implements runner.Runner interface.
//
// The client is closed whatever happens to the container: a task that would not die after SIGKILL is
// still holding its container, so deleting it fails, and returning there would leak the client.
func (c *containerdRunner) Close() error {
	var errs error

	if c.container != nil {
		if err := c.container.Delete(c.ctx, containerd.WithSnapshotCleanup); err != nil {
			errs = errors.Join(errs, err)
		}
	}

	if c.client != nil {
		errs = errors.Join(errs, c.client.Close())
	}

	return errs
}

// Run implements runner.Runner interface.
//
// Canceling ctx starts the graceful stop; every containerd call keeps using c.ctx, which is not
// derived from it, because the kill and delete have to run after the cancellation rather than be
// canceled by it.
//
// A non-zero exit is reported both ways: in Status.ExitCode, and as an error, because the restart
// policies decide purely on the error and a task that exits non-zero must not read as success.
//
//nolint:gocyclo,cyclop
func (c *containerdRunner) Run(ctx context.Context, eventSink events.Recorder, onStart runner.OnStart) (runner.Status, error) {
	var (
		task   containerd.Task
		logW   io.WriteCloser
		status runner.Status
		err    error
	)

	// a previous run of this runner might have left its task behind (e.g. it could not be deleted
	// while containerd was down)
	if err = c.deleteTask(c.container); err != nil {
		return status, fmt.Errorf("failed to clean up task %q: %w", c.args.ID, err)
	}

	logID := c.opts.LogID
	if logID == "" {
		logID = c.args.ID
	}

	logW, err = c.opts.LoggingManager.ServiceLog(logID).Writer()
	if err != nil {
		return status, fmt.Errorf("error creating log: %w", err)
	}

	cg, err := c.createCgroup()
	if err != nil {
		return status, fmt.Errorf("error creating cgroup: %w", err)
	}

	// If the task is not cleaned up by containerd or another error
	// happens during the lifecycle, remove the cgroup before exiting
	// if one still exists
	defer func() {
		err := cg.Delete()
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			eventSink(events.StateStopping, "Failed to remove cgroup for %s, %s", c, err)
		}
	}()

	defer logW.Close() //nolint:errcheck

	var (
		lastLog lastlog.Writer
		w       = io.MultiWriter(logW, &lastLog)
	)

	if c.logToConsole {
		w = io.MultiWriter(w, log.Writer())
	}

	// Create the task and start it.
	task, err = c.newTask(w)
	if err != nil {
		return status, err
	}

	if c.stdinCloser != nil {
		// See https://github.com/containerd/containerd/issues/4489.
		go c.stdinCloser.WaitAndClose(c.ctx, task)
	}

	// the task is killed first if it is still there: after it was stopped through its cgroup, containerd
	// might not have seen it exit yet, and refuses to delete a running task
	defer c.deleteTask(c.container) //nolint:errcheck

	if err = task.Start(c.ctx); err != nil {
		return status, fmt.Errorf("failed to start task: %q: %w", c.args.ID, err)
	}

	// The task runs whether or not its PID is known here: without one it only cannot be recorded,
	// which is not worth taking the task down for.
	pid, err := c.resolvePID(task)

	switch {
	case err == nil:
		eventSink(events.StateRunning, "Started task %s (PID %d) for container %s", task.ID(), pid, c.container.ID())
	case errors.Is(err, containerpid.ErrGone):
		eventSink(events.StateRunning, "Started task %s for container %s, its init was gone before its PID was resolved", task.ID(), c.container.ID())
	default:
		log.Printf("failed to resolve PID of task %q, it runs without a recorded PID: %v", c.args.ID, err)

		eventSink(events.StateRunning, "Started task %s (PID is not known) for container %s", task.ID(), c.container.ID())
	}

	status.Started = true

	if onStart != nil {
		onStart(pid)
	}

	recovering := false

taskWaitLoop:
	for {
		statusC, waitErr := task.Wait(c.ctx)
		if waitErr != nil {
			return status, fmt.Errorf("failed waiting for task %q: %w", c.args.ID, waitErr)
		}

		select {
		case taskStatus, ok := <-statusC:
			retry, statusErr := retryTaskWait(taskStatus, ok)
			if statusErr != nil {
				return status, fmt.Errorf("failed waiting for task %q: %w", c.args.ID, statusErr)
			}

			if !retry {
				code := taskStatus.ExitCode()
				status.ExitCode = int(code) //nolint:gosec

				if code != 0 {
					return status, &runner.LastLogError{
						Err:     fmt.Errorf("task %q failed: exit code %d", c.args.ID, code),
						LastLog: lastLog.GetLastLog(),
					}
				}

				return status, nil
			}

			if !recovering {
				log.Printf("task wait stream interrupted, waiting for containerd: %v", taskStatus.Error())
			}

			recovering = true

			select {
			case <-ctx.Done():
				break taskWaitLoop
			case <-time.After(taskWaitRetryInterval):
			}
		case <-ctx.Done():
			break taskWaitLoop
		}
	}

	if err = c.stop(task, pid, eventSink); err != nil {
		return status, err
	}

	return status, logW.Close()
}

// newTask creates the task of the container with its output going to w, trying once more if that fails.
//
// containerd can lose track of the task of a previous run while leaving its runc state behind: when
// containerd starts while the shim of the stopped task is still handling the exit, it fails to clean up
// the shim, and drops it along with its bundle, which the runc state can't be deleted without. Creating
// the task then fails with "container with given ID already exists", and that failure cleans up the runc
// state, so the second attempt succeeds rather than leaving the service to wait for a restart.
func (c *containerdRunner) newTask(w io.Writer) (containerd.Task, error) {
	var err error

	for attempt := range 2 {
		if attempt > 0 {
			log.Printf("failed to create task %q, trying once more: %v", c.args.ID, err)

			if err = c.deleteTask(c.container); err != nil {
				return nil, fmt.Errorf("failed to clean up task %q: %w", c.args.ID, err)
			}
		}

		// stdin is read again for every attempt, as a failed attempt might have consumed some of it
		var r io.Reader

		r, err = c.StdinReader()
		if err != nil {
			return nil, fmt.Errorf("failed to create stdin reader: %w", err)
		}

		var task containerd.Task

		task, err = c.container.NewTask(c.ctx, cio.NewCreator(cio.WithStreams(r, w, w)))
		if err == nil {
			return task, nil
		}
	}

	return nil, fmt.Errorf("failed to create task: %q: %w", c.args.ID, err)
}

// resolvePID translates the PID of the task, as containerd reports it, into the PID namespace of
// machined: the CRI containerd runs in the sandbox PID namespace when workload isolation is on.
//
// The PID is 0 on error, which is [containerpid.ErrGone] if the task init has already exited.
func (c *containerdRunner) resolvePID(task containerd.Task) (int32, error) {
	// The system containerd always shares the PID namespace of machined, so there is nothing to
	// translate, and nothing which could fail on the way: apid, trustd and the extension services
	// would otherwise depend on one more containerd call to get their PID recorded.
	if c.opts.ContainerdAddress == constants.SystemContainerdAddress {
		return int32(task.Pid()), nil //nolint:gosec
	}

	var cgroupPath string

	if c.opts.CgroupPath != "" {
		cgroupPath = cgroup.Path(c.opts.CgroupPath)
	}

	return containerpid.ResolveTask(c.ctx, c.client, cgroupPath, task)
}

// stop stops the task: SIGTERM first, then SIGKILL once the graceful shutdown timeout expires.
//
// The task is stopped through containerd, but containerd doesn't have the last word: it might be
// restarting at the same time (a configuration change restarts both CRI and kubelet), and then a
// signal is not delivered, or the wait for the exit is cut short, while the task keeps running
// under its shim. So the task is only stopped once its cgroup has no processes left, and whatever
// containerd couldn't stop is signaled directly through the cgroup.
func (c *containerdRunner) stop(task containerd.Task, pid int32, eventSink events.Recorder) error {
	gracefulDeadline := time.Now().Add(c.opts.GracefulShutdownTimeout)

	terminated, err := c.stopTask(task, pid, eventSink, gracefulDeadline)

	cgroupDir, ok := c.cgroupDir()
	if !ok || errors.Is(err, errTaskNotKilled) {
		// nothing more to do: either there is no cgroup to check, or SIGKILL was delivered and
		// waited for, and signaling the processes again would not make them exit any sooner
		return err
	}

	if err != nil {
		eventSink(events.StateStopping, "Failed to stop task %s through containerd, stopping it through its cgroup: %s", task.ID(), err)
	}

	return c.stopCgroup(cgroupDir, !terminated, gracefulDeadline, eventSink)
}

// errTaskNotKilled is returned when the task does not exit after SIGKILL.
var errTaskNotKilled = errors.New("task did not exit after SIGKILL")

// stopTask stops the task through containerd, and reports whether SIGTERM was delivered.
func (c *containerdRunner) stopTask(task containerd.Task, pid int32, eventSink events.Recorder, gracefulDeadline time.Time) (bool, error) {
	eventSink(
		events.StateStopping,
		"Sending SIGTERM to task %s (PID %d, container %s)",
		task.ID(),
		pid,
		c.container.ID(),
	)

	statusC, err := task.Wait(c.ctx)
	if err != nil {
		return false, fmt.Errorf("failed waiting for task: %w", err)
	}

	// While containerd is down, its client keeps on dialing it rather than failing right away, which must
	// not hold the task past the graceful shutdown timeout.
	if err = killTask(c.ctx, task, syscall.SIGTERM, gracefulDeadline); err != nil {
		return false, fmt.Errorf("error sending SIGTERM: %w", err)
	}

	gracefulTimer := time.NewTimer(time.Until(gracefulDeadline))
	defer gracefulTimer.Stop()

	exited, err := waitExit(statusC, gracefulTimer.C)
	if err != nil {
		return true, fmt.Errorf("failed waiting for task after SIGTERM: %w", err)
	}

	if exited {
		return true, nil
	}

	eventSink(
		events.StateStopping,
		"Sending SIGKILL to task %s (PID %d, container %s)",
		task.ID(),
		pid,
		c.container.ID(),
	)

	// Bounded, because SIGKILL is not the end of every story: a task stuck in uninterruptible sleep
	// never reaps, and waiting for it forever would hold up whatever is driving the stop.
	killDeadline := time.Now().Add(constants.TaskKillWaitTimeout)

	if err = killTask(c.ctx, task, syscall.SIGKILL, killDeadline); err != nil {
		return true, fmt.Errorf("error sending SIGKILL: %w", err)
	}

	killTimer := time.NewTimer(time.Until(killDeadline))
	defer killTimer.Stop()

	exited, err = waitExit(statusC, killTimer.C)
	if err != nil {
		return true, fmt.Errorf("failed waiting for task after SIGKILL: %w", err)
	}

	if !exited {
		return true, fmt.Errorf("%w: %q", errTaskNotKilled, c.args.ID)
	}

	return true, nil
}

// killTask sends the signal to all processes of the task, giving up at the deadline.
func killTask(ctx context.Context, task containerd.Task, signal syscall.Signal, deadline time.Time) error {
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()

	return task.Kill(ctx, signal, containerd.WithKillAll)
}

// stopCgroup stops the processes left in the cgroup of the task: SIGTERM first (if terminate is
// set), then SIGKILL to whatever is still running at the graceful deadline.
//
// It is a no-op when the cgroup is already empty, which is the case when containerd stopped the task.
func (c *containerdRunner) stopCgroup(cgroupDir string, terminate bool, gracefulDeadline time.Time, eventSink events.Recorder) error {
	if terminate {
		signaled, err := cgroup.SignalProcesses(cgroupDir, unix.SIGTERM)
		if err != nil {
			return fmt.Errorf("error sending SIGTERM to the processes of task %q: %w", c.args.ID, err)
		}

		if len(signaled) > 0 {
			eventSink(events.StateStopping, "Sent SIGTERM to %d process(es) in cgroup %s", len(signaled), cgroupDir)
		}
	}

	gracefulCtx, gracefulCancel := context.WithDeadline(c.ctx, gracefulDeadline)
	defer gracefulCancel()

	err := cgroup.WaitUnpopulated(gracefulCtx, cgroupDir)
	if err == nil {
		return nil
	}

	if gracefulCtx.Err() == nil {
		return fmt.Errorf("error waiting for the processes of task %q: %w", c.args.ID, err)
	}

	killCtx, killCancel := context.WithTimeout(c.ctx, constants.TaskKillWaitTimeout)
	defer killCancel()

	killed, err := cgroup.KillProcesses(killCtx, cgroupDir)
	if len(killed) > 0 {
		eventSink(events.StateStopping, "Sent SIGKILL to %d process(es) in cgroup %s", len(killed), cgroupDir)
	}

	if err != nil {
		return fmt.Errorf("error killing the processes of task %q: %w", c.args.ID, err)
	}

	return nil
}

// cgroupDir returns the cgroup directory of the task, if the task has a cgroup of its own.
//
// Only cgroup v2 is supported, as cgroup v1 is legacy and only in container mode.
func (c *containerdRunner) cgroupDir() (string, bool) {
	if c.opts.CgroupPath == "" || cgroups.Mode() != cgroups.Unified {
		return "", false
	}

	return filepath.Join(constants.CgroupMountPath, cgroup.Path(c.opts.CgroupPath)), true
}

// waitExit waits for the task to exit until timeout fires, and reports whether it did.
//
// An interrupted wait stream (containerd restarting) is an error, not an exit: the task keeps
// running under its shim, and containerd just can't tell.
func waitExit(statusC <-chan containerd.ExitStatus, timeout <-chan time.Time) (bool, error) {
	select {
	case taskStatus, ok := <-statusC:
		if !ok {
			return false, errTaskWaitClosed
		}

		if err := taskStatus.Error(); err != nil {
			return false, err
		}

		return true, nil
	case <-timeout:
		return false, nil
	}
}

// deleteTask kills and deletes the task of the container, if there is one.
//
// A task can be left behind by a previous run which lost track of it, e.g. when containerd was
// restarting while the task was being stopped. The container can't be deleted, nor a new task
// created, while the old task exists, so the service could never start again.
func (c *containerdRunner) deleteTask(container containerd.Container) error {
	ctx, cancel := context.WithTimeout(c.ctx, constants.TaskKillWaitTimeout)
	defer cancel()

	task, err := container.Task(ctx, nil)
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil
		}

		return err
	}

	if _, err = task.Delete(ctx, containerd.WithProcessKill); err != nil && !errdefs.IsNotFound(err) {
		return err
	}

	return nil
}

func retryTaskWait(status containerd.ExitStatus, ok bool) (bool, error) {
	if !ok {
		return false, errTaskWaitClosed
	}

	if err := status.Error(); err != nil {
		if isContainerdUnavailable(err) {
			return true, nil
		}

		return false, err
	}

	return false, nil
}

func isContainerdUnavailable(err error) bool {
	return errdefs.IsUnavailable(err) || status.Code(err) == codes.Unavailable
}

// createCgroup creates the cgroup for the task, with caller-supplied limits when there are any.
func (c *containerdRunner) createCgroup() (cgroup.CommonCgroup, error) {
	if c.opts.CgroupResources != nil {
		return cgroup.CreateCgroupWithResources(c.opts.CgroupPath, c.opts.CgroupResources)
	}

	return cgroup.CreateCgroup(c.opts.CgroupPath)
}

func (c *containerdRunner) newContainerOpts(
	image containerd.Image,
	specOpts []oci.SpecOpts,
) []containerd.NewContainerOpts {
	var containerOpts []containerd.NewContainerOpts

	if image != nil {
		containerOpts = append(
			containerOpts,
			containerd.WithImage(image),
			containerd.WithNewSnapshot(c.args.ID, image),
		)
	}

	containerOpts = append(
		containerOpts,
		containerd.WithNewSpec(specOpts...),
	)

	containerOpts = append(
		containerOpts,
		c.opts.ContainerOpts...,
	)

	return containerOpts
}

func (c *containerdRunner) newOCISpecOpts(image oci.Image) []oci.SpecOpts {
	var specOpts []oci.SpecOpts

	if image != nil {
		specOpts = append(
			specOpts,
			WithImageConfigStripped(image),
		)
	}

	specOpts = append(
		specOpts,
		oci.WithProcessArgs(c.args.ProcessArgs...),
		oci.WithEnv(c.opts.Env),
		oci.WithNoNewPrivileges,
	)

	if c.opts.HostNetworkFiles {
		specOpts = append(specOpts,
			oci.WithHostHostsFile,
			oci.WithHostResolvconf,
		)
	}

	if c.opts.OOMScoreAdj != 0 {
		specOpts = append(
			specOpts,
			WithOOMScoreAdj(c.opts.OOMScoreAdj),
		)
	}

	if c.opts.CgroupPath != "" {
		specOpts = append(
			specOpts,
			oci.WithCgroup(cgroup.Path(c.opts.CgroupPath)),
		)
	}

	specOpts = append(
		specOpts,
		c.opts.OCISpecOpts...,
	)

	// Applied after every caller option, so that it sees the final process user and capability
	// sets. Ahead of seccomp is fine: the default profile only looks at the bounding and effective
	// sets, which this leaves alone.
	if c.opts.AmbientCapabilitiesForNonRoot {
		specOpts = append(specOpts, WithAmbientFromPermittedForNonRoot)
	}

	specOpts = append(specOpts, c.seccompSpecOpt())

	if selinux.IsEnabled() && !c.opts.SkipSelinuxLabel {
		if c.opts.SelinuxLabel != "" {
			specOpts = append(
				specOpts,
				oci.WithSelinuxLabel(c.opts.SelinuxLabel),
			)
		} else {
			specOpts = append(
				specOpts,
				oci.WithSelinuxLabel(selabel.UnconfinedContainer()),
			)
		}
	}

	return specOpts
}

// seccompSpecOpt returns the seccomp option for the container.
//
// It must be applied after every other process option: the default profile depends on the
// process capabilities, and an explicit profile (or unconfined) must not be replaced by anything.
func (c *containerdRunner) seccompSpecOpt() oci.SpecOpts {
	switch {
	case c.opts.SeccompUnconfined:
		return oci.WithSeccompUnconfined
	case c.opts.SeccompProfile != nil:
		return WithSeccompProfile(c.opts.SeccompProfile)
	case c.opts.OverrideSeccompProfile != nil:
		return WithCustomSeccompProfile(c.opts.OverrideSeccompProfile)
	default:
		return seccomp.WithDefaultProfile()
	}
}

func (c *containerdRunner) String() string {
	return fmt.Sprintf("Containerd(%v)", c.args.ID)
}

func (c *containerdRunner) StdinReader() (io.Reader, error) {
	if c.opts.Stdin == nil {
		return nil, nil
	}

	if _, err := c.opts.Stdin.Seek(0, 0); err != nil {
		return nil, err
	}

	// copy the input buffer as containerd API seems to be buggy:
	//  * if the task fails to start, IO loop is not stopped properly, so after a restart there are two goroutines concurrently reading from stdin
	contents, err := io.ReadAll(c.opts.Stdin)
	if err != nil {
		return nil, err
	}

	c.stdinCloser = &StdinCloser{
		Stdin:  bytes.NewReader(contents),
		Closer: make(chan struct{}),
	}

	return c.stdinCloser, nil
}
