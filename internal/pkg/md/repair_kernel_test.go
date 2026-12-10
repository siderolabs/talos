// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package md_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/freddierice/go-losetup/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/internal/pkg/md"
)

// attachLoopIn returns the loop device and its backing file. It ties the backing file and detach to scope, which may outlive t.
func attachLoop(t, scope *testing.T, size int64) (device, image string) {
	t.Helper()

	image = filepath.Join(scope.TempDir(), "member.raw")
	require.NoError(t, os.WriteFile(image, nil, 0o644))
	require.NoError(t, os.Truncate(image, size))

	var (
		loDev losetup.Device
		err   error
	)

	for range 10 {
		loDev, err = losetup.Attach(image, 0, false)
		if errors.Is(err, unix.EBUSY) {
			time.Sleep(100 * time.Millisecond)

			continue
		}

		break
	}

	require.NoError(t, err)

	scope.Cleanup(func() {
		if err := loDev.Detach(); err != nil && !errors.Is(err, unix.ENXIO) {
			assert.NoError(scope, err)
		}
	})

	return loDev.Path(), image
}

func writeAt(t *testing.T, path string, offset int64, data []byte) {
	t.Helper()

	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	require.NoError(t, err)

	defer f.Close() //nolint:errcheck

	_, err = f.WriteAt(data, offset)
	require.NoError(t, err)

	require.NoError(t, f.Sync())
}

func readAt(t *testing.T, path string, offset int64, length int) []byte {
	t.Helper()

	f, err := os.Open(path)
	require.NoError(t, err)

	defer f.Close() //nolint:errcheck

	data := make([]byte, length)

	_, err = f.ReadAt(data, offset)
	require.NoError(t, err)

	return data
}

// kernelArray creates a real RAID1 array of two 64MiB loop devices with the metadata at the end (as used for
// the boot disk), and returns it with the backing files of the members.
func kernelArray(t *testing.T) (m *md.MD, device, image0, image1 string) {
	t.Helper()

	if os.Geteuid() != 0 {
		t.Skip("skipping test; must be root to use loop devices")
	}

	if hostname, _ := os.Hostname(); hostname == "buildkitsandbox" { //nolint:errcheck
		t.Skip("skipping test; md device nodes are not propagated to /dev under buildkit")
	}

	mdadm, err := exec.LookPath("mdadm")
	if err != nil {
		t.Skip("skipping test; mdadm is not available")
	}

	member0, image0 := attachLoop(t, t, 64*mib)
	member1, image1 := attachLoop(t, t, 64*mib)

	m, err = md.New(md.WithMdadmPath(mdadm))
	require.NoError(t, err)

	device, err = m.Create(t.Context(), fmt.Sprintf("repair-test-%d", os.Getpid()), md.CreateOptions{
		Level:       1,
		Metadata:    "1.0",
		RaidDevices: 2,
		Devices:     []string{member0, member1},
	})
	require.NoError(t, err)

	t.Cleanup(func() {
		// t.Context() is canceled before the cleanup runs
		assert.NoError(t, m.Stop(context.Background(), device)) //nolint:usetesting
	})

	return m, device, image0, image1
}

const mib = 1024 * 1024

// TestRepairRangeKernel runs a range repair on a real array where the members diverged behind the back of MD.
func TestRepairRangeKernel(t *testing.T) {
	const (
		rangeOffset = 1 * mib
		rangeLength = 1 * mib
	)

	m, device, image0, image1 := kernelArray(t)

	// the same data on both members, written through the array
	data := bytes.Repeat([]byte{0xaa}, 8*mib)
	writeAt(t, device, 0, data)

	// Wait for the initial full-array resync before changing either member behind MD's back.
	mdDir := filepath.Join("/sys/block", filepath.Base(device), "md")

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.Equal(c, "none", readAttr(c, mdDir, "resync_start"))
		assert.Equal(c, "idle", readAttr(c, mdDir, "sync_action"))
	}, time.Minute, 100*time.Millisecond)

	// with metadata 1.0 the array data starts at sector 0 of the members, so write to the second member
	// behind the back of MD (via the backing file of the loop device, as writes to a block device claimed by
	// MD might be refused): once inside the range, and once outside of it
	diverged := bytes.Repeat([]byte{0x55}, 4096)
	writeAt(t, image1, rangeOffset+4096, diverged)
	writeAt(t, image1, 4*mib, diverged)

	require.NotEqual(t, readAt(t, image0, rangeOffset, rangeLength), readAt(t, image1, rangeOffset, rangeLength))

	mismatches, err := m.RepairRange(t.Context(), device, rangeOffset, rangeLength)
	require.NoError(t, err)
	assert.NotZero(t, mismatches)

	checkCleanup := func() {
		t.Helper()

		assert.Equal(t, "max", readAttr(t, mdDir, "sync_max"))
		assert.Contains(t, readAttr(t, mdDir, "sync_speed_min"), "(system)")

		// Stopping the paused repair can start a bitmap resync. The kernel owns sync_min
		// while it runs; wait for it to finish before checking either member.
		if action := readAttr(t, mdDir, "sync_action"); action == "resync" {
			require.EventuallyWithT(t, func(c *assert.CollectT) {
				assert.Equal(c, "none", readAttr(c, mdDir, "resync_start"))
				assert.Equal(c, "idle", readAttr(c, mdDir, "sync_action"))
			}, time.Minute, 100*time.Millisecond)
		} else {
			require.Equal(t, "idle", action)
			assert.Equal(t, "0", readAttr(t, mdDir, "sync_min"))
		}

		assert.Equal(t, data[:rangeLength], readAt(t, image0, rangeOffset, rangeLength))
		assert.Equal(t, data[:rangeLength], readAt(t, image1, rangeOffset, rangeLength))
		assert.Equal(t, data[:len(diverged)], readAt(t, image0, 4*mib, len(diverged)))
		assert.Equal(t, diverged, readAt(t, image1, 4*mib, len(diverged)))
	}

	checkCleanup()

	// nothing to repair anymore
	mismatches, err = m.RepairRange(t.Context(), device, rangeOffset, rangeLength)
	require.NoError(t, err)
	assert.Zero(t, mismatches)
	checkCleanup()
}

// TestRepairRangeKernelResync requests a range repair on an array which reads as idle, but has a resync
// pending: read-auto, as an array which wasn't written to since it was assembled. The request switches it to
// read-write, and the kernel runs the resync instead, which restarts whenever it is stopped: it must not be
// left paused at the end of the repair window.
func TestRepairRangeKernelResync(t *testing.T) {
	m, device, _, _ := kernelArray(t)

	mdDir := filepath.Join("/sys/block", filepath.Base(device), "md")

	waitAttr := func(attr, expected string, timeout time.Duration) {
		t.Helper()

		require.EventuallyWithT(t, func(c *assert.CollectT) {
			assert.Equal(c, expected, readAttr(c, mdDir, attr))
		}, timeout, 100*time.Millisecond, attr)
	}

	setAttr := func(attr, value string) {
		t.Helper()

		require.EventuallyWithT(t, func(c *assert.CollectT) {
			// EBUSY while e.g. udev still has the array open after it was created
			assert.NoError(c, os.WriteFile(filepath.Join(mdDir, attr), []byte(value), 0))
		}, 10*time.Second, 100*time.Millisecond, "%s = %s", attr, value)
	}

	// let the initial resync finish, then mark the whole array as out of sync (only allowed while frozen)
	waitAttr("sync_action", "idle", time.Minute)
	setAttr("sync_action", "frozen")
	setAttr("resync_start", "0")
	setAttr("array_state", "read-auto")

	// the resync doesn't start on a read-auto array, so it reads as idle, and the repair is attempted
	waitAttr("sync_action", "idle", 10*time.Second)
	require.Equal(t, "0", readAttr(t, mdDir, "resync_start"))

	_, err := m.RepairRange(t.Context(), device, 1*mib, 1*mib)
	t.Logf("repair: %v", err)

	assert.Equal(t, "max", readAttr(t, mdDir, "sync_max"))
	assert.Contains(t, readAttr(t, mdDir, "sync_speed_min"), "(system)")

	// the resync runs to the end, instead of being stuck at the end of the repair window
	waitAttr("resync_start", "none", time.Minute)
	waitAttr("sync_action", "idle", 10*time.Second)
}
