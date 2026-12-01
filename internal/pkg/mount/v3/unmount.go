// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package mount

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

func trySyncMount(target string) error {
	// Try the directory path first, then fall back to a file mountpoint.
	fd, err := unix.Open(target, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, unix.ENOTDIR) {
			fd, err = unix.Open(target, unix.O_RDONLY|unix.O_CLOEXEC, 0)
			if err != nil {
				return fmt.Errorf("open %q as file: %w", target, err)
			}
		} else {
			return fmt.Errorf("open %q as directory: %w", target, err)
		}
	}
	defer unix.Close(fd) //nolint:errcheck

	// sync the filesystem backing this fd
	if err := unix.Syncfs(fd); err != nil {
		return fmt.Errorf("SYS_SYNCFS %q: %w", target, err)
	}

	return nil
}

// Unmount timeouts, variables to be overridden in tests.
var (
	// unmountTimeout bounds the regular unmount attempt, including the filesystem sync.
	unmountTimeout = 90 * time.Second
	// unmountForceTimeout bounds the unmount attempt with the force flag.
	unmountForceTimeout = 10 * time.Second
)

// unmountLoop runs a single unmount attempt in the background, waiting for it for up to timeout.
//
// If sync is set, the filesystem is synced before unmounting. The sync blocks for as long as the
// backing storage doesn't respond (e.g. an unreachable NFS server or a wedged block device), so it
// runs under the same timeout as the unmount.
//
// It returns false if the attempt timed out. A syscall stuck in the kernel can't be interrupted, so
// the attempt is abandoned: if it is still syncing, it skips the unmount once the sync returns, as
// by then the caller has moved on (and might have detached the target).
//
//nolint:gocyclo
func unmountLoop(ctx context.Context, printer func(string, ...any), target string, flags int, sync bool, timeout time.Duration, extraMessage string) (bool, error) {
	var abandoned atomic.Bool

	syncCh := make(chan error, 1)
	errCh := make(chan error, 1)

	go func() {
		if sync {
			syncCh <- trySyncMount(target)
		}

		if abandoned.Load() {
			return
		}

		errCh <- unix.Unmount(target, flags)
	}()

	defer abandoned.Store(true)

	syncing := sync
	start := time.Now()

	progressTicker := time.NewTicker(timeout / 5)
	defer progressTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return true, ctx.Err()
		case err := <-syncCh:
			syncing = false

			if err != nil {
				printer("sync failed: %s", err)
			}
		case err := <-errCh:
			return true, err
		case <-progressTicker.C:
			timeLeft := timeout - time.Since(start)

			if timeLeft <= 0 {
				return false, nil
			}

			if syncing {
				printer("syncing %s before unmounting is taking longer than expected, still waiting for %s", target, timeLeft)
			} else {
				printer("unmounting %s%s is taking longer than expected, still waiting for %s", target, extraMessage, timeLeft)
			}
		}
	}
}

// unmountWithForce unmounts target, retrying with the force flag if the regular unmount doesn't complete in time.
//
// hung reports whether the regular unmount timed out, i.e. the filesystem doesn't respond. It is false
// if the context is canceled during the forced attempt, so that the caller doesn't detach the target.
func unmountWithForce(ctx context.Context, printer func(string, ...any), target string) (hung bool, err error) {
	ok, err := unmountLoop(ctx, printer, target, 0, true, unmountTimeout, "")
	if ok {
		// the unmount syscall completed within the timeout: a hung unmount is the only case
		// the force flag can help with, otherwise the result (success or e.g. EBUSY) is final.
		return false, err
	}

	// The sync is skipped: it is likely what hangs, and an unmount with the force flag aborts
	// the pending requests of a network filesystem (e.g. NFS), which unblocks it.
	printer("unmounting %s with force", target)

	ok, err = unmountLoop(ctx, printer, target, unix.MNT_FORCE, false, unmountForceTimeout, " with force flag")

	switch {
	case !ok:
		return true, fmt.Errorf("unmounting %s with force flag timed out", target)
	case err != nil && ctx.Err() != nil:
		// the caller is aborting the operation: report the cancellation, the mount shouldn't be detached
		return false, err
	default:
		// any error (including EINVAL if the hung unmount has already removed the target from the mount tree)
		// is left for the caller to handle by detaching the target
		return true, err
	}
}

// SafeUnmount unmounts the target path, making sure that unmounting has a finite operation timeout.
//
// The filesystem is synced and unmounted first. If that doesn't complete in time (the filesystem
// doesn't respond, e.g. an unreachable NFS server or a wedged block device), it is unmounted with
// the force flag, and if that fails as well, it is detached with MNT_DETACH: it leaves the
// mount tree immediately (so that the parent mount can be unmounted), and the kernel tears it
// down once the hung operations complete, if ever.
//
// If recursive is true, it first unmounts all child mounts (and overlays whose
// backing dirs live under target).
//
// If lazy is true, it also detaches the target (and any submount it can't unmount)
// with MNT_DETACH if unmounting fails (e.g. with EBUSY). This is used to tear down
// volatile pseudo mounts (e.g. /system, /run) on shutdown, where the target may
// still be pinned by kernel references (loop devices, peer mounts in other
// namespaces, ...) that no regular unmount can release. It should not be set for
// real filesystems, where a busy mount is better left for the caller to retry and
// diagnose.
func SafeUnmount(ctx context.Context, printer func(string, ...any), target string, recursive, lazy bool) error {
	if printer == nil {
		printer = discard
	}

	if recursive {
		submounts, err := getSubmounts(target)
		if err != nil {
			printer("failed to get submounts for %s: %v", target, err)
		} else {
			for _, submount := range submounts {
				printer("recursively unmounting submount %s", submount)

				if err := safeUnmountSingle(ctx, printer, submount, lazy); err != nil {
					printer("failed to unmount submount %s: %v", submount, err)
				}
			}
		}
	}

	hung, err := unmountWithForce(ctx, printer, target)

	switch {
	case err == nil:
		return nil
	case hung, lazy:
		printer("failed to unmount %s: %v", target, err)

		return lazyDetach(printer, target)
	default:
		return err
	}
}

// safeUnmountSingle unmounts a single submount that keeps a parent mount busy.
//
// It detaches the submount with MNT_DETACH if the unmount hangs, or if it fails and lazy is set:
// detaching the submount from the tree is enough to let the parent be unmounted, and the kernel
// reaps it once it's no longer in use. Otherwise it reports the unmount result for the caller to log.
func safeUnmountSingle(ctx context.Context, printer func(string, ...any), target string, lazy bool) error {
	hung, err := unmountWithForce(ctx, printer, target)

	switch {
	case err == nil, errors.Is(err, unix.EINVAL):
		// unmounted, or already unmounted
		return nil
	case hung, lazy:
		printer("failed to unmount %s: %v", target, err)

		return lazyDetach(printer, target)
	default:
		return err
	}
}

// lazyDetach detaches target with MNT_DETACH, ignoring an EINVAL (not mounted).
func lazyDetach(printer func(string, ...any), target string) error {
	printer("lazily detaching %s", target)

	if err := unix.Unmount(target, unix.MNT_DETACH); err != nil && !errors.Is(err, unix.EINVAL) {
		return err
	}

	return nil
}

func logSubmounts(printer func(string, ...any), target string) {
	submounts, err := getSubmounts(target)
	if err != nil {
		printer("failed to get submounts for %s: %v", target, err)

		return
	}

	if len(submounts) > 0 {
		printer("submounts on %s: %v", target, submounts)
	}
}

// logMountUsers scans /proc to find processes that have open file descriptors,
// working directories, or memory-mapped files under the given mount target.
// This helps diagnose "device or resource busy" errors during unmount.
//
//nolint:gocyclo,cyclop
func logMountUsers(printer func(string, ...any), target string) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		printer("failed to read /proc: %v", err)

		return
	}

	targetWithSlash := target + "/"

	found := false

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue // not a PID directory
		}

		procPath := filepath.Join("/proc", entry.Name())

		var offendingPaths []string

		// Check cwd.
		if cwd, err := os.Readlink(filepath.Join(procPath, "cwd")); err == nil {
			if cwd == target || strings.HasPrefix(cwd, targetWithSlash) {
				offendingPaths = append(offendingPaths, "cwd="+cwd)
			}
		}

		// Check root.
		if root, err := os.Readlink(filepath.Join(procPath, "root")); err == nil {
			if root == target || strings.HasPrefix(root, targetWithSlash) {
				offendingPaths = append(offendingPaths, "root="+root)
			}
		}

		// Check open file descriptors.
		if fds, err := os.ReadDir(filepath.Join(procPath, "fd")); err == nil {
			for _, fd := range fds {
				if link, err := os.Readlink(filepath.Join(procPath, "fd", fd.Name())); err == nil {
					if link == target || strings.HasPrefix(link, targetWithSlash) {
						offendingPaths = append(offendingPaths, "fd/"+fd.Name()+"="+link)
					}
				}
			}
		}

		// Check memory-mapped files.
		if f, err := os.Open(filepath.Join(procPath, "maps")); err == nil {
			scanner := bufio.NewScanner(f)
			for scanner.Scan() {
				line := scanner.Text()
				// maps format: address perms offset dev inode pathname
				// pathname starts after the 5th field
				fields := strings.Fields(line)
				if len(fields) >= 6 {
					mappedPath := fields[len(fields)-1]
					if mappedPath == target || strings.HasPrefix(mappedPath, targetWithSlash) {
						offendingPaths = append(offendingPaths, "mmap="+mappedPath)
					}
				}
			}

			f.Close() //nolint:errcheck
		}

		if len(offendingPaths) == 0 {
			continue
		}

		found = true

		// Read process identity.
		comm := "<unknown>"

		if data, err := os.ReadFile(filepath.Join(procPath, "comm")); err == nil {
			comm = strings.TrimSpace(string(data))
		}

		cmdline := ""

		if data, err := os.ReadFile(filepath.Join(procPath, "cmdline")); err == nil {
			// cmdline uses null bytes as separators
			cmdline = strings.ReplaceAll(strings.TrimRight(string(data), "\x00"), "\x00", " ")
		}

		printer("mount %s held by pid %d (%s) cmdline=[%s]: %s",
			target, pid, comm, cmdline, strings.Join(offendingPaths, ", "))
	}

	if !found {
		printer("mount %s is busy but no processes found holding it (may be held by kernel references)", target)
	} else {
		printer("if you see this message, report a bug with the above information to help us identify and fix the issue")
	}
}
