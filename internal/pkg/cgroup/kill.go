// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cgroup

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/internal/pkg/miniprocfs"
	"github.com/siderolabs/talos/pkg/machinery/constants"
)

// Process is a process found in a cgroup.
type Process struct {
	// Cgroup is the cgroup directory the process is a member of.
	Cgroup  string
	Comm    string
	Cmdline string
	PID     int
}

// String implements fmt.Stringer.
func (p Process) String() string {
	return fmt.Sprintf("pid %d (%s) in %s cmdline=[%s]", p.PID, p.Comm, p.Cgroup, p.Cmdline)
}

// killPollInterval is how often KillProcesses checks whether the killed processes are gone.
const killPollInterval = 50 * time.Millisecond

// KillProcesses kills all processes in the cgroup v2 directory dir and its descendants, and waits
// for them to exit.
//
// The processes are killed with cgroup.kill, which also catches processes forked while the kill is
// in progress. It returns the processes found in the cgroup just before the kill, so that the caller
// can report what was left running.
//
// A missing cgroup has no processes. If the processes don't exit before ctx is done, an error is
// returned along with the processes found.
func KillProcesses(ctx context.Context, dir string) ([]Process, error) {
	processes, err := ListProcesses(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}

		return nil, err
	}

	if len(processes) == 0 {
		return nil, nil
	}

	if err = os.WriteFile(filepath.Join(dir, "cgroup.kill"), []byte("1"), 0o644); err != nil {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			// the cgroup was removed after the processes were listed, so they are gone
			return processes, nil
		case errors.Is(err, unix.EOPNOTSUPP):
			// a threaded cgroup can't be killed as a whole, so its processes are killed one by one
			return processes, killEach(ctx, dir)
		default:
			return processes, fmt.Errorf("error killing processes in cgroup %s: %w", dir, err)
		}
	}

	return processes, WaitUnpopulated(ctx, dir)
}

// killEach sends SIGKILL to the processes of the cgroup until none is left.
//
// Unlike cgroup.kill, a process forked after the processes are listed is not signaled, so the
// processes are listed and signaled again until the cgroup is empty.
func killEach(ctx context.Context, dir string) error {
	return waitUnpopulatedFunc(ctx, dir, func() error {
		_, err := SignalProcesses(dir, unix.SIGKILL)

		return err
	})
}

// SignalProcesses sends the signal to every process in the cgroup v2 directory dir and its
// descendants, and returns the processes found.
//
// Processes which exit before they are signaled are skipped. A missing cgroup has no processes.
func SignalProcesses(dir string, signal unix.Signal) ([]Process, error) {
	processes, err := ListProcesses(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}

		return nil, err
	}

	for _, process := range processes {
		if err = unix.Kill(process.PID, signal); err != nil && !errors.Is(err, unix.ESRCH) {
			return processes, fmt.Errorf("error sending %s to %s: %w", unix.SignalName(signal), process, err)
		}
	}

	return processes, nil
}

// WaitUnpopulated waits for the cgroup v2 directory dir and all of its descendants to have no live
// processes.
//
// A missing cgroup has no processes. If the processes are still running when ctx is done, an error
// wrapping the ctx error is returned.
func WaitUnpopulated(ctx context.Context, dir string) error {
	return waitUnpopulatedFunc(ctx, dir, nil)
}

// waitUnpopulatedFunc waits for the cgroup to have no live processes, calling poll (if set) every
// time the cgroup is found populated.
func waitUnpopulatedFunc(ctx context.Context, dir string, poll func() error) error {
	ticker := time.NewTicker(killPollInterval)
	defer ticker.Stop()

	for {
		populated, err := isPopulated(dir)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}

			return err
		}

		if !populated {
			return nil
		}

		if poll != nil {
			if err = poll(); err != nil {
				return err
			}
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("processes in cgroup %s are still running: %w", dir, ctx.Err())
		case <-ticker.C:
		}
	}
}

// ListProcesses lists the processes in the cgroup v2 directory dir and its descendants.
//
// Processes which exit while they are being listed are skipped.
func ListProcesses(dir string) ([]Process, error) {
	var processes []Process

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// a child cgroup removed while walking the tree is not an error, but the root cgroup must exist
			if path != dir && errors.Is(err, fs.ErrNotExist) {
				return nil
			}

			return err
		}

		if !d.IsDir() {
			return nil
		}

		pids, err := readPIDs(path)
		if err != nil {
			if path != dir && errors.Is(err, fs.ErrNotExist) {
				return nil
			}

			return err
		}

		for _, pid := range pids {
			processes = append(processes, describeProcess(path, pid))
		}

		return nil
	})

	return processes, err
}

// readPIDs reads the PIDs of the processes in the cgroup directory (not including its descendants).
//
// A threaded cgroup doesn't list its processes (reading cgroup.procs fails), so they are found from
// its threads instead.
func readPIDs(dir string) ([]int, error) {
	pids, err := readIDs(dir, "cgroup.procs")
	if !errors.Is(err, unix.EOPNOTSUPP) {
		return pids, err
	}

	tids, err := readIDs(dir, "cgroup.threads")
	if err != nil {
		return nil, err
	}

	pids = make([]int, 0, len(tids))

	for _, tid := range tids {
		pid, ok := threadGroup(tid)
		if ok && !slices.Contains(pids, pid) {
			pids = append(pids, pid)
		}
	}

	return pids, nil
}

// readIDs reads the IDs listed in the cgroup file.
func readIDs(dir, file string) ([]int, error) {
	contents, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		return nil, err
	}

	var ids []int

	for field := range strings.FieldsSeq(string(contents)) {
		id, err := strconv.Atoi(field)
		if err != nil {
			return nil, fmt.Errorf("error parsing %s/%s: %w", dir, file, err)
		}

		ids = append(ids, id)
	}

	return ids, nil
}

// threadGroup returns the PID of the process the thread belongs to, if the thread still exists.
func threadGroup(tid int) (int, bool) {
	status, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(tid), "status"))
	if err != nil {
		return 0, false
	}

	for line := range strings.Lines(string(status)) {
		if value, ok := strings.CutPrefix(line, "Tgid:"); ok {
			pid, err := strconv.Atoi(strings.TrimSpace(value))

			return pid, err == nil
		}
	}

	return 0, false
}

func describeProcess(cgroupDir string, pid int) Process {
	process := Process{
		Cgroup: cgroupDir,
		PID:    pid,
		Comm:   "<unknown>",
	}

	if comm, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "comm")); err == nil {
		process.Comm = strings.TrimSpace(string(comm))
	}

	if cmdline, err := miniprocfs.ReadCmdline(int32(pid), constants.ProcessCmdlineMaxBytes); err == nil {
		process.Cmdline = cmdline
	}

	return process
}

// isPopulated reports whether the cgroup or any of its descendants has live processes.
func isPopulated(dir string) (bool, error) {
	f, err := os.Open(filepath.Join(dir, "cgroup.events"))
	if err != nil {
		return false, err
	}

	defer f.Close() //nolint:errcheck

	scanner := bufio.NewScanner(f)

	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), " ")
		if ok && key == "populated" {
			return value != "0", nil
		}
	}

	if err = scanner.Err(); err != nil {
		return false, err
	}

	return false, fmt.Errorf("no populated key in %s/cgroup.events", dir)
}
