// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package block_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/google/uuid"
	"github.com/siderolabs/go-blockdevice/v2/blkid"
	blkdev "github.com/siderolabs/go-blockdevice/v2/block"
	"github.com/siderolabs/go-blockdevice/v2/partitioning/gpt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"go.uber.org/zap"

	blockctrls "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/block"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/block/internal/deviceprobe"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

type DiscoverySuite struct {
	ctest.DefaultSuite
}

func TestDiscoverySuite(t *testing.T) {
	suite.Run(t, new(DiscoverySuite))
}

// TestPartitionProbedAlone checks that a partition which is probed on its own, without its disk,
// keeps the offset learned from the partition table of the disk.
//
// This is what happens when a partition gets formatted: the change event is for the partition
// only, so only the partition is probed again.
func (suite *DiscoverySuite) TestPartitionProbedAlone() {
	if os.Geteuid() != 0 {
		suite.T().Skip("skipping test; must be root to use loop devices")
	}

	if hostname, _ := os.Hostname(); hostname == "buildkitsandbox" { //nolint:errcheck
		suite.T().Skip("skipping test; partition devices are not propagated to /dev under buildkit")
	}

	if _, err := exec.LookPath("mkfs.vfat"); err != nil {
		suite.T().Skip("skipping test; mkfs.vfat is not available")
	}

	loDev := attachLoopDevice(suite.T(), createRawImage(suite.T(), 16*1024*1024))
	diskID := filepath.Base(loDev.Path())

	// the partition under test is the second one, so that its offset is not the first usable sector
	prepareGPT(suite.T(), loDev.Path(), 2)

	partIDs := []string{diskID + "p1", diskID + "p2"}
	partID := partIDs[1]

	// partition devices are created by the kernel when the partition table is written
	suite.Require().EventuallyWithT(func(c *assert.CollectT) {
		_, err := os.Stat(filepath.Join("/dev", partID))
		assert.NoError(c, err)
	}, 10*time.Second, 50*time.Millisecond)

	expectedOffset := partitionOffset(suite.T(), partID)
	suite.Require().NotZero(expectedOffset)

	suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.DiscoveryController{}))

	suite.Create(newDiskDevice(diskID, 1))

	suite.Create(newPartitionDevice(partIDs[0], diskID, 1))

	partResource := newPartitionDevice(partIDs[1], diskID, 2)

	suite.Create(partResource)

	rtestutils.AssertResource(suite.Ctx(), suite.T(), suite.State(), partID, func(dv *block.DiscoveredVolume, asrt *assert.Assertions) {
		asrt.Equal(expectedOffset, dv.TypedSpec().Offset)
		asrt.Empty(dv.TypedSpec().Name)
	})

	// format the partition, and deliver the change event for the partition only
	cmd := exec.CommandContext(suite.Ctx(), "mkfs.vfat", filepath.Join("/dev", partID))
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	suite.Require().NoError(cmd.Run())

	partResource.TypedSpec().Generation++
	suite.Update(partResource)

	// the filesystem shows that the partition was probed again, while the offset stays
	rtestutils.AssertResource(suite.Ctx(), suite.T(), suite.State(), partID, func(dv *block.DiscoveredVolume, asrt *assert.Assertions) {
		asrt.Equal("vfat", dv.TypedSpec().Name)
		asrt.Equal(expectedOffset, dv.TypedSpec().Offset)
	})
}

// TestDeviceGone checks that a device which disappears before it is probed is dropped, rather than
// failing the controller.
//
// This is what happens to a partition which is removed and re-created by a partition table update:
// the device node is gone by the time the event for the device is processed.
func (suite *DiscoverySuite) TestDeviceGone() {
	suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.DiscoveryController{}))

	// no device node exists for this device
	const goneID = "talos-test-gone"

	staleVolume := block.NewDiscoveredVolume(block.NamespaceName, goneID)
	staleVolume.TypedSpec().DevPath = filepath.Join("/dev", goneID)

	suite.Create(staleVolume, state.WithCreateOwner((&blockctrls.DiscoveryController{}).Name()))

	suite.Create(newDiskDevice(goneID, 1))

	// the volume previously discovered for the device is dropped, which the controller only gets to if it
	// carries on with the device gone
	rtestutils.AssertNoResource[*block.DiscoveredVolume](suite.Ctx(), suite.T(), suite.State(), goneID)
}

// TestLockedDevice checks that a locked device neither blocks the discovery of other devices, nor is
// reported as refreshed until it is unlocked and probed.
func (suite *DiscoverySuite) TestLockedDevice() {
	// use images instead of the block devices, so that the test doesn't need root: locking and probing
	// work the same way, and the IDs are relative to /dev
	lockedPath := createRawImage(suite.T(), 16*1024*1024)

	lockedID, err := filepath.Rel("/dev", lockedPath)
	suite.Require().NoError(err)

	unlockedID, err := filepath.Rel("/dev", createRawImage(suite.T(), 16*1024*1024))
	suite.Require().NoError(err)

	dev, err := blkdev.NewFromPath(lockedPath)
	suite.Require().NoError(err)

	defer dev.Close() //nolint:errcheck

	suite.Require().NoError(dev.TryLock(true))

	suite.requestRefresh()
	suite.Create(newDiskDevice(lockedID, 1))
	suite.Create(newDiskDevice(unlockedID, 1))

	suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.DiscoveryController{
		// the images are not block devices, so they never pass the live check
		CheckAvailability: func(string) error { return nil },
	}))

	rtestutils.AssertResource(suite.Ctx(), suite.T(), suite.State(), unlockedID, func(*block.DiscoveredVolume, *assert.Assertions) {})

	// give the controller time to retry the locked device a few times
	suite.assertNotRefreshed()

	rtestutils.AssertNoResource[*block.DiscoveredVolume](suite.Ctx(), suite.T(), suite.State(), lockedID)

	suite.Require().NoError(dev.Unlock())

	rtestutils.AssertResource(suite.Ctx(), suite.T(), suite.State(), lockedID, func(*block.DiscoveredVolume, *assert.Assertions) {})
	suite.assertRefreshed()
}

// fakeDeviceProber reports the probed devices, and blocks the probes of the devices which don't respond.
type fakeDeviceProber struct {
	mu      sync.Mutex
	blocked map[string]chan struct{}
	errs    map[string]error
	probes  map[string]int
}

func newFakeDeviceProber(t *testing.T, blockedIDs ...string) *fakeDeviceProber {
	p := &fakeDeviceProber{
		blocked: map[string]chan struct{}{},
		errs:    map[string]error{},
		probes:  map[string]int{},
	}

	for _, id := range blockedIDs {
		p.block(t, id)
	}

	return p
}

// block new probes of the device, the probes which are already blocked have to be released separately.
func (p *fakeDeviceProber) block(t *testing.T, id string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	ch := make(chan struct{})
	p.blocked[id] = ch

	t.Cleanup(func() { p.release(id, ch) })
}

// release the probes blocked on the channel, new probes of the device are not blocked anymore.
func (p *fakeDeviceProber) release(id string, ch chan struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.blocked[id] == ch {
		delete(p.blocked, id)
		close(ch)
	}
}

func (p *fakeDeviceProber) unblock(id string) {
	p.mu.Lock()
	ch := p.blocked[id]
	p.mu.Unlock()

	p.release(id, ch)
}

func (p *fakeDeviceProber) setError(id string, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.errs[id] = err
}

func (p *fakeDeviceProber) count(id string) int {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.probes[id]
}

func (p *fakeDeviceProber) Probe(_ *zap.Logger, id string) (*deviceprobe.Result, error) {
	p.mu.Lock()
	p.probes[id]++
	probe, ch, err := p.probes[id], p.blocked[id], p.errs[id]
	p.mu.Unlock()

	if ch != nil {
		<-ch
	}

	if err != nil {
		return nil, err
	}

	// the size tells which probe the volume comes from
	return &deviceprobe.Result{Info: &blkid.Info{Size: uint64(probe)}}, nil
}

func (suite *DiscoverySuite) assertProbe(id string, probe int) {
	rtestutils.AssertResource(suite.Ctx(), suite.T(), suite.State(), id, func(dv *block.DiscoveredVolume, asrt *assert.Assertions) {
		asrt.EqualValues(probe, dv.TypedSpec().Size)
	})
}

func (suite *DiscoverySuite) requestRefresh() {
	refreshRequest := block.NewDiscoveryRefreshRequest(block.NamespaceName, block.RefreshID)
	refreshRequest.TypedSpec().Request = 1

	suite.Create(refreshRequest)
}

func (suite *DiscoverySuite) assertRefreshed() {
	rtestutils.AssertResource(suite.Ctx(), suite.T(), suite.State(), block.RefreshID, func(status *block.DiscoveryRefreshStatus, asrt *assert.Assertions) {
		asrt.Equal(1, status.TypedSpec().Request)
	})
}

func (suite *DiscoverySuite) assertNotRefreshed() {
	suite.Require().Never(func() bool {
		_, err := suite.State().Get(suite.Ctx(), block.NewDiscoveryRefreshStatus(block.NamespaceName, block.RefreshID).Metadata())

		return err == nil
	}, 500*time.Millisecond, 50*time.Millisecond)
}

// TestUnresponsiveDevice checks that a device which never responds doesn't affect the other devices, and that
// it is not probed over and over again.
func (suite *DiscoverySuite) TestUnresponsiveDevice() {
	prober := newFakeDeviceProber(suite.T(), "stuck")

	stuck, healthy := newDiskDevice("stuck", 1), newDiskDevice("healthy", 1)

	suite.requestRefresh()
	suite.Create(stuck)
	suite.Create(healthy)

	suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.DiscoveryController{
		Probe:        prober.Probe,
		ProbeTimeout: time.Second,
	}))

	// the healthy device is published right away, while the refresh waits for the timeout
	suite.assertProbe("healthy", 1)
	suite.assertNotRefreshed()
	suite.assertRefreshed()

	// the changes to both devices: the healthy one is probed again, the stuck one is not
	stuck.TypedSpec().Generation++
	suite.Update(stuck)

	healthy.TypedSpec().Generation++
	suite.Update(healthy)

	suite.assertProbe("healthy", 2)
	suite.Assert().Equal(1, prober.count("stuck"))
	rtestutils.AssertNoResource[*block.DiscoveredVolume](suite.Ctx(), suite.T(), suite.State(), "stuck")

	// the device responds, so it is probed again to pick up the change, and the outdated result is dropped
	prober.mu.Lock()
	first := prober.blocked["stuck"]
	prober.mu.Unlock()

	prober.block(suite.T(), "stuck")
	close(first)

	suite.Require().Eventually(func() bool { return prober.count("stuck") == 2 }, 5*time.Second, 10*time.Millisecond)
	rtestutils.AssertNoResource[*block.DiscoveredVolume](suite.Ctx(), suite.T(), suite.State(), "stuck")

	prober.unblock("stuck")
	suite.assertProbe("stuck", 2)
}

// TestUnresponsiveDeviceReplaced checks that a removed device doesn't affect a new one with the same name.
func (suite *DiscoverySuite) TestUnresponsiveDeviceReplaced() {
	prober := newFakeDeviceProber(suite.T(), "stuck")

	suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.DiscoveryController{Probe: prober.Probe}))

	stale := block.NewDiscoveredVolume(block.NamespaceName, "stuck")
	suite.Create(stale, state.WithCreateOwner((&blockctrls.DiscoveryController{}).Name()))

	device := newDiskDevice("stuck", 1)
	suite.Create(device)

	suite.Require().Eventually(func() bool { return prober.count("stuck") == 1 }, 5*time.Second, 10*time.Millisecond)

	suite.Destroy(device)

	// the volume is removed even though the probe is still blocked
	rtestutils.AssertNoResource[*block.DiscoveredVolume](suite.Ctx(), suite.T(), suite.State(), "stuck")

	// only the first probe is blocked
	prober.mu.Lock()
	blocked := prober.blocked["stuck"]
	delete(prober.blocked, "stuck")
	prober.mu.Unlock()

	suite.Create(newDiskDevice("stuck", 1))
	suite.assertProbe("stuck", 2)

	// the result for the old device is ignored
	close(blocked)

	suite.Require().Never(func() bool {
		dv, err := suite.State().Get(suite.Ctx(), stale.Metadata())

		return err != nil || dv.(*block.DiscoveredVolume).TypedSpec().Size != 2 //nolint:forcetypeassert
	}, 300*time.Millisecond, 50*time.Millisecond)
}

// TestPartitionWaitsForDisk checks that a partition is not probed while its disk is.
func (suite *DiscoverySuite) TestPartitionWaitsForDisk() {
	prober := newFakeDeviceProber(suite.T(), "disk")

	suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.DiscoveryController{Probe: prober.Probe}))

	suite.Create(newDiskDevice("disk", 1))
	suite.Require().Eventually(func() bool { return prober.count("disk") == 1 }, 5*time.Second, 10*time.Millisecond)

	suite.Create(newPartitionDevice("disk1", "disk", 1))
	suite.Require().Never(func() bool { return prober.count("disk1") > 0 }, 300*time.Millisecond, 50*time.Millisecond)

	prober.unblock("disk")
	suite.assertProbe("disk1", 1)
}

// TestUnexpectedFailure checks that a device which fails to be probed affects neither the other devices, nor
// what is already known about it.
func (suite *DiscoverySuite) TestUnexpectedFailure() {
	prober := newFakeDeviceProber(suite.T())

	suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.DiscoveryController{Probe: prober.Probe}))

	failing := newDiskDevice("failing", 1)
	suite.Create(failing)
	suite.assertProbe("failing", 1)

	prober.setError("failing", errors.New("I/O error"))

	failing.TypedSpec().Generation++
	suite.Update(failing)

	suite.Require().Eventually(func() bool { return prober.count("failing") == 2 }, 5*time.Second, 10*time.Millisecond)

	suite.requestRefresh()
	suite.Create(newDiskDevice("healthy", 1))

	suite.assertProbe("healthy", 1)
	suite.assertRefreshed()
	suite.assertProbe("failing", 1)
}

// TestRefreshWaitsForDevices checks that the refresh is not complete until there are devices.
func (suite *DiscoverySuite) TestRefreshWaitsForDevices() {
	prober := newFakeDeviceProber(suite.T())

	suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.DiscoveryController{Probe: prober.Probe}))

	suite.requestRefresh()
	suite.assertNotRefreshed()

	suite.Create(newDiskDevice("disk", 1))
	suite.assertRefreshed()
}

func (suite *DiscoverySuite) TestOrdinaryMajorStillOpensDevice() {
	checked := make(chan string, 1)
	device := newDiskDevice("talos-test-ordinary", 1)
	device.TypedSpec().Major = 7 // loop-device major; ordinary disk admission

	suite.Create(device)
	suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.DiscoveryController{
		CheckAvailability: func(path string) error {
			select {
			case checked <- path:
			default:
			}

			return blkdev.ErrDeviceUnavailable
		},
	}))

	suite.Require().Eventually(func() bool { return len(checked) != 0 }, 5*time.Second, 10*time.Millisecond)
	suite.Equal("/dev/talos-test-ordinary", <-checked)
}

func (suite *DiscoverySuite) TestDRBDMajorDoesNotOpenDevice() {
	checked := make(chan string, 1)

	staleVolume := block.NewDiscoveredVolume(block.NamespaceName, "talos-test-drbd")
	suite.Create(staleVolume, state.WithCreateOwner((&blockctrls.DiscoveryController{}).Name()))

	device := newDiskDevice("talos-test-drbd", 1)
	device.TypedSpec().Major = blkdev.DRBDMajor
	suite.Create(device)
	suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.DiscoveryController{
		CheckAvailability: func(path string) error {
			checked <- path

			return blkdev.ErrDeviceUnavailable
		},
	}))

	rtestutils.AssertNoResource[*block.DiscoveredVolume](suite.Ctx(), suite.T(), suite.State(), "talos-test-drbd")
	suite.Empty(checked)
}

func (suite *DiscoverySuite) TestUnavailableRetainsVolumeAndRetries() {
	const id = "talos-test-unavailable"

	volume := block.NewDiscoveredVolume(block.NamespaceName, id)
	volume.TypedSpec().DevPath = "/dev/" + id
	suite.Create(volume, state.WithCreateOwner((&blockctrls.DiscoveryController{}).Name()))

	child := block.NewDiscoveredVolume(block.NamespaceName, id+"p1")
	child.TypedSpec().Parent = id
	suite.Create(child, state.WithCreateOwner((&blockctrls.DiscoveryController{}).Name()))

	checks := make(chan struct{}, 10)

	suite.Create(newDiskDevice(id, 1))
	suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.DiscoveryController{
		CheckAvailability: func(path string) error {
			select {
			case checks <- struct{}{}:
			default:
			}

			return errors.New("temporarily unavailable")
		},
	}))

	suite.Require().Eventually(func() bool { return len(checks) >= 2 }, 5*time.Second, 10*time.Millisecond)
	rtestutils.AssertResource(suite.Ctx(), suite.T(), suite.State(), id, func(got *block.DiscoveredVolume, asrt *assert.Assertions) {
		asrt.Equal(volume.TypedSpec().DevPath, got.TypedSpec().DevPath)
	})
	rtestutils.AssertResource(suite.Ctx(), suite.T(), suite.State(), id+"p1", func(got *block.DiscoveredVolume, asrt *assert.Assertions) {
		asrt.Equal(id, got.TypedSpec().Parent)
	})
}

func (suite *DiscoverySuite) TestUnavailableDoesNotBlockOtherDevices() {
	const (
		blockedID  = "talos-test-blocked"
		excludedID = "talos-test-excluded"
	)

	stale := block.NewDiscoveredVolume(block.NamespaceName, excludedID)
	suite.Create(stale, state.WithCreateOwner((&blockctrls.DiscoveryController{}).Name()))
	suite.Create(newDiskDevice(blockedID, 1))
	excluded := newDiskDevice(excludedID, 1)
	excluded.TypedSpec().Major = blkdev.DRBDMajor
	suite.Create(excluded)

	suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.DiscoveryController{
		CheckAvailability: func(path string) error {
			return blkdev.ErrDeviceUnavailable
		},
	}))

	rtestutils.AssertNoResource[*block.DiscoveredVolume](suite.Ctx(), suite.T(), suite.State(), excludedID)
}

func (suite *DiscoverySuite) TestUnavailableDoesNotBlockBootRefresh() {
	const id = "talos-test-refresh-blocked"

	checked := make(chan struct{}, 10)

	suite.Create(newDiskDevice(id, 1))
	stale := block.NewDiscoveredVolume(block.NamespaceName, id)
	stale.TypedSpec().DevPath = "/dev/" + id
	suite.Create(stale, state.WithCreateOwner((&blockctrls.DiscoveryController{}).Name()))

	suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.DiscoveryController{
		CheckAvailability: func(path string) error {
			select {
			case checked <- struct{}{}:
			default:
			}

			return blkdev.ErrDeviceUnavailable
		},
	}))

	// The first probe has finished and left only a slow availability retry.
	suite.Require().Eventually(func() bool { return len(checked) != 0 }, 5*time.Second, 10*time.Millisecond)

	suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.DiscoveredVolumesStatusController{
		WaitForDevices:   func(context.Context, *zap.Logger) error { return nil },
		InactiveMDArrays: func() ([]string, error) { return nil, nil },
	}))

	devices := runtime.NewDevicesStatus(runtime.NamespaceName, runtime.DevicesID)
	devices.TypedSpec().Ready = true
	suite.Create(devices)

	rtestutils.AssertResource(suite.Ctx(), suite.T(), suite.State(), block.RefreshID, func(status *block.DiscoveryRefreshStatus, asrt *assert.Assertions) {
		asrt.Equal(1, status.TypedSpec().Request)
	})
	rtestutils.AssertResource(suite.Ctx(), suite.T(), suite.State(), block.DiscoveredVolumesStatusID, func(status *block.DiscoveredVolumesStatus, asrt *assert.Assertions) {
		asrt.True(status.TypedSpec().Ready)
	})
	rtestutils.AssertResource(suite.Ctx(), suite.T(), suite.State(), id, func(volume *block.DiscoveredVolume, asrt *assert.Assertions) {
		asrt.Equal(stale.TypedSpec().DevPath, volume.TypedSpec().DevPath)
	})
	suite.Require().Eventually(func() bool { return len(checked) >= 2 }, 5*time.Second, 10*time.Millisecond)
}

func (suite *DiscoverySuite) TestDRBDTransitionRemovesStaleVolume() {
	const id = "talos-test-transition"

	checked := make(chan struct{}, 1)
	device := newDiskDevice(id, 1)
	device.TypedSpec().Major = 7
	suite.Create(device)
	suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.DiscoveryController{
		CheckAvailability: func(path string) error {
			select {
			case checked <- struct{}{}:
			default:
			}

			return blkdev.ErrDeviceUnavailable
		},
	}))

	suite.Require().Eventually(func() bool { return len(checked) != 0 }, 5*time.Second, 10*time.Millisecond)

	stale := block.NewDiscoveredVolume(block.NamespaceName, id)
	suite.Create(stale, state.WithCreateOwner((&blockctrls.DiscoveryController{}).Name()))

	device.TypedSpec().Major = blkdev.DRBDMajor
	suite.Update(device)
	rtestutils.AssertNoResource[*block.DiscoveredVolume](suite.Ctx(), suite.T(), suite.State(), id)
}

func newPartitionDevice(id, parent string, generation int) *block.Device {
	dev := block.NewDevice(block.NamespaceName, id)
	dev.TypedSpec().Type = block.DeviceTypePartition
	dev.TypedSpec().DevicePath = filepath.Join("/sys/class/block", id)
	dev.TypedSpec().Parent = parent
	dev.TypedSpec().Generation = generation

	return dev
}

// prepareGPT writes a GPT partition table with the specified number of 1 MiB partitions.
func prepareGPT(t *testing.T, path string, partitions int) {
	t.Helper()

	dev, err := blkdev.NewFromPath(path, blkdev.OpenForWrite())
	require.NoError(t, err)

	defer dev.Close() //nolint:errcheck

	gptdev, err := gpt.DeviceFromBlockDevice(dev)
	require.NoError(t, err)

	pt, err := gpt.New(gptdev)
	require.NoError(t, err)

	for i := range partitions {
		_, _, err = pt.AllocatePartition(1024*1024, fmt.Sprintf("PART%d", i+1), uuid.MustParse("0fc63daf-8483-4772-8e79-3d69d8477de4"))
		require.NoError(t, err)
	}

	require.NoError(t, pt.Write())
}

// partitionOffset returns the offset of the partition in bytes, as reported by the kernel.
func partitionOffset(t *testing.T, id string) uint64 {
	t.Helper()

	contents, err := os.ReadFile(filepath.Join("/sys/class/block", id, "start"))
	require.NoError(t, err)

	// sysfs reports the start in 512-byte sectors regardless of the sector size of the device
	start, err := strconv.ParseUint(strings.TrimSpace(string(contents)), 10, 64)
	require.NoError(t, err)

	return start * 512
}
