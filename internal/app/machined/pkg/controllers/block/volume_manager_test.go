// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package block_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"golang.org/x/sys/unix"

	blockctrls "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/block"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	"github.com/siderolabs/talos/internal/pkg/celmatch"
	"github.com/siderolabs/talos/pkg/machinery/cel"
	"github.com/siderolabs/talos/pkg/machinery/cel/celenv"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

type VolumeManagerSuite struct {
	ctest.DefaultSuite
}

func TestVolumeManagerSuite(t *testing.T) {
	suite.Run(t, &VolumeManagerSuite{
		Timeout: 30 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.VolumeManagerController{}))
		},
	})
}

// setupFailingVolume creates a VolumeLifecycle and a volume config that references a
// non-existent disk (so it can never be provisioned), waits for the volume to end up
// in the Failed phase, and pins a finalizer on its status to simulate a consumer that
// is never cleaned up. It returns the created VolumeLifecycle.
func (suite *VolumeManagerSuite) setupFailingVolume(id string, labels ...string) *block.VolumeLifecycle {
	ctx := suite.Ctx()

	// discovered volumes are ready
	markDevicesReady(&suite.DefaultSuite)

	// volume lifecycle exists (controller ceases all ops without it)
	lifecycle := block.NewVolumeLifecycle(block.NamespaceName, block.VolumeLifecycleID)
	suite.Require().NoError(suite.State().Create(ctx, lifecycle))

	createVolumeOnMissingDisk(&suite.DefaultSuite, id, labels...)

	// the volume should end up Failed (no disk matched selector)
	ctest.AssertResource(suite, id, func(vs *block.VolumeStatus, asrt *assert.Assertions) {
		asrt.Equal(block.VolumePhaseFailed, vs.TypedSpec().Phase)
	})

	// pin a finalizer on the failing volume status to simulate a consumer that is
	// never cleaned up, so the volume cannot be closed the usual way.
	suite.AddFinalizer(block.NewVolumeStatus(block.NamespaceName, id).Metadata(), "test")
	ctest.AssertResource(suite, id, func(vs *block.VolumeStatus, asrt *assert.Assertions) {
		asrt.True(vs.Metadata().Finalizers().Has("test"))
	})

	return lifecycle
}

// createVolumeOnMissingDisk creates a partition volume config referencing a non-existent disk,
// so that it can never be provisioned.
func createVolumeOnMissingDisk(suite *ctest.DefaultSuite, id string, labels ...string) {
	vc := block.NewVolumeConfig(block.NamespaceName, id)
	for _, label := range labels {
		vc.Metadata().Labels().Set(label, "")
	}

	vc.TypedSpec().Type = block.VolumeTypePartition
	vc.TypedSpec().Provisioning = block.ProvisioningSpec{
		Wave: block.WaveUserVolumes,
		DiskSelector: block.DiskSelector{
			Match: cel.MustExpression(cel.ParseBooleanExpression(`disk.dev_path == "/dev/does-not-exist"`, celenv.DiskLocator())),
		},
		PartitionSpec: block.PartitionSpec{
			MinSize: 1024 * 1024,
		},
	}
	vc.TypedSpec().Locator = block.LocatorSpec{
		Match: cel.MustExpression(cel.ParseBooleanExpression(`volume.partition_label == "`+id+`"`, celenv.VolumeLocator())),
	}
	suite.Require().NoError(suite.State().Create(suite.Ctx(), vc))
}

// assertFailingVolumeDoesNotBlockReset sets up a failing volume with the given label,
// tears down the VolumeLifecycle (as reset does), and asserts the controller releases
// its lifecycle finalizer so the teardown can complete.
func (suite *VolumeManagerSuite) assertFailingVolumeDoesNotBlockReset(label string) {
	lifecycle := suite.setupFailingVolume("v-bad", label)

	// simulate reset: tear down the VolumeLifecycle
	_, err := suite.State().Teardown(suite.Ctx(), lifecycle.Metadata())
	suite.Require().NoError(err)

	// the controller must remove its finalizer so TeardownVolumeLifecycle can
	// proceed; otherwise reset is blocked by the failing volume.
	ctest.AssertResource(suite, block.VolumeLifecycleID, func(lc *block.VolumeLifecycle, asrt *assert.Assertions) {
		asrt.True(lc.Metadata().Finalizers().Empty(), "finalizers: %v", lc.Metadata().Finalizers())
	})
}

// TestStatusPublishedDuringSlowVolume ensures that the status of a volume is published as soon as the volume
// is processed, without waiting for the slow processing of the volumes which follow it in the same pass
// (e.g. META becoming ready while EPHEMERAL is formatted).
func (suite *VolumeManagerSuite) TestStatusPublishedDuringSlowVolume() {
	ctx := suite.Ctx()

	// the slow volume is located on this "disk": formatting it waits for the disk lock held by the test
	diskPath := filepath.Join(suite.T().TempDir(), "disk")
	suite.Require().NoError(os.WriteFile(diskPath, nil, 0o600))

	disk, err := os.Open(diskPath)
	suite.Require().NoError(err)

	suite.T().Cleanup(func() { disk.Close() }) //nolint:errcheck

	suite.Require().NoError(unix.Flock(int(disk.Fd()), unix.LOCK_EX))

	dv := block.NewDiscoveredVolume(block.NamespaceName, "disk1")
	dv.TypedSpec().Type = "partition"
	dv.TypedSpec().DevPath = diskPath + "1"
	dv.TypedSpec().ParentDevPath = diskPath
	dv.TypedSpec().PartitionLabel = "SLOW"
	suite.Create(dv)

	slow := block.NewVolumeConfig(block.NamespaceName, "v-slow")
	slow.TypedSpec().Type = block.VolumeTypePartition
	slow.TypedSpec().Provisioning = block.ProvisioningSpec{
		Wave: block.WaveUserVolumes,
		PartitionSpec: block.PartitionSpec{
			MinSize: 1024 * 1024,
		},
		FilesystemSpec: block.FilesystemSpec{
			Type: block.FilesystemTypeXFS,
		},
	}
	slow.TypedSpec().Locator = block.LocatorSpec{
		Match: cel.MustExpression(cel.ParseBooleanExpression(`volume.partition_label == "SLOW"`, celenv.VolumeLocator())),
	}
	suite.Create(slow)

	// sorted before the slow volume, as it has no provisioning instructions
	fast := block.NewVolumeConfig(block.NamespaceName, "v-fast")
	fast.TypedSpec().Type = block.VolumeTypeDirectory
	fast.TypedSpec().Mount = block.MountSpec{
		TargetPath: "/var/fast",
	}
	suite.Create(fast)

	// the volume lifecycle starts the processing of both volumes in a single pass
	suite.Create(block.NewVolumeLifecycle(block.NamespaceName, block.VolumeLifecycleID))

	// the slow volume blocks the pass for the disk lock timeout (10 seconds), so wait for a shorter time
	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	rtestutils.AssertResource(waitCtx, suite.T(), suite.State(), "v-fast", func(vs *block.VolumeStatus, asrt *assert.Assertions) {
		asrt.Equal(block.VolumePhaseReady, vs.TypedSpec().Phase)
	})

	// the pass is still blocked on the slow volume
	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.State(), "v-slow")
}

// A user-configured volume whose allocation fails (references a non-existent disk) must
// not hold up a global volume lifecycle teardown (reset/reboot/upgrade), even if its
// status still has a finalizer. This applies to every user-configured volume kind.

func (suite *VolumeManagerSuite) TestReadyExternalVolumePropagatesMountSpecUpdates() {
	ctx := suite.Ctx()

	markDevicesReady(&suite.DefaultSuite)

	lifecycle := block.NewVolumeLifecycle(block.NamespaceName, block.VolumeLifecycleID)
	suite.Require().NoError(suite.State().Create(ctx, lifecycle))

	volumeConfig := block.NewVolumeConfig(block.NamespaceName, "external-nfs")
	volumeConfig.TypedSpec().Type = block.VolumeTypeExternal
	volumeConfig.TypedSpec().Provisioning.DiskSelector.External = "192.0.2.10:/export"
	volumeConfig.TypedSpec().Provisioning.FilesystemSpec.Type = block.FilesystemTypeNFS
	volumeConfig.TypedSpec().Mount.Parameters = []block.ParameterSpec{
		block.NewStringParameter("vers", "3"),
		block.NewBooleanParameter("nolock"),
	}
	suite.Require().NoError(suite.State().Create(ctx, volumeConfig))

	ctest.AssertResource(suite, "external-nfs", func(status *block.VolumeStatus, asrt *assert.Assertions) {
		asrt.Equal(block.VolumePhaseReady, status.TypedSpec().Phase)
		asrt.Equal(volumeConfig.TypedSpec().Mount, status.TypedSpec().MountSpec)
	})

	volumeConfig, err := safe.StateGetByID[*block.VolumeConfig](ctx, suite.State(), "external-nfs")
	suite.Require().NoError(err)

	volumeConfig.TypedSpec().Mount.Parameters = []block.ParameterSpec{
		block.NewStringParameter("vers", "4.1"),
	}
	suite.Update(volumeConfig)

	ctest.AssertResource(suite, "external-nfs", func(status *block.VolumeStatus, asrt *assert.Assertions) {
		asrt.Equal(block.VolumePhaseReady, status.TypedSpec().Phase)
		asrt.Equal(volumeConfig.TypedSpec().Mount, status.TypedSpec().MountSpec)
	})
}

func (suite *VolumeManagerSuite) TestReadyTmpfsVolumeFreezesMountSpec() {
	ctx := suite.Ctx()

	// No DiscoveredVolumesStatus: a tmpfs needs no disk discovery to become ready.
	lifecycle := block.NewVolumeLifecycle(block.NamespaceName, block.VolumeLifecycleID)
	suite.Require().NoError(suite.State().Create(ctx, lifecycle))

	volumeConfig := block.NewVolumeConfig(block.NamespaceName, "tmpfs")
	volumeConfig.TypedSpec().Type = block.VolumeTypeTmpfs
	volumeConfig.TypedSpec().Mount.TargetPath = "/var/tmpfs"
	volumeConfig.TypedSpec().Mount.Parameters = []block.ParameterSpec{
		block.NewStringParameter(block.TmpfsSizeParameter, "1048576"),
		block.NewStringParameter("nr_inodes", "1024"),
	}
	suite.Require().NoError(suite.State().Create(ctx, volumeConfig))

	readyMount := volumeConfig.TypedSpec().Mount

	ctest.AssertResource(suite, "tmpfs", func(status *block.VolumeStatus, asrt *assert.Assertions) {
		asrt.Equal(block.VolumePhaseReady, status.TypedSpec().Phase)
		asrt.Equal(block.VolumeTypeTmpfs, status.TypedSpec().Type)
		asrt.Equal(readyMount, status.TypedSpec().MountSpec)
		asrt.EqualValues(1048576, status.TypedSpec().Size)
		asrt.Equal("1.0 MB", status.TypedSpec().PrettySize)
	})

	// the parameters are only applied on mount, so a change of a ready volume is not propagated
	volumeConfig, err := safe.StateGetByID[*block.VolumeConfig](ctx, suite.State(), "tmpfs")
	suite.Require().NoError(err)

	volumeConfig.TypedSpec().Mount.Parameters = []block.ParameterSpec{
		block.NewStringParameter(block.TmpfsSizeParameter, "2097152"),
	}
	suite.Update(volumeConfig)

	// capture the state: the condition might still run after the test returns, racing with the next test's setup
	st := suite.State()

	suite.Assert().Never(func() bool {
		status, err := safe.StateGetByID[*block.VolumeStatus](ctx, st, "tmpfs")

		return err != nil ||
			status.TypedSpec().Phase != block.VolumePhaseReady ||
			!assert.ObjectsAreEqual(readyMount, status.TypedSpec().MountSpec) ||
			status.TypedSpec().Size != 1048576
	}, time.Second, 50*time.Millisecond)
}

func (suite *VolumeManagerSuite) TestInvalidTmpfsVolumeFails() {
	ctx := suite.Ctx()

	lifecycle := block.NewVolumeLifecycle(block.NamespaceName, block.VolumeLifecycleID)
	suite.Require().NoError(suite.State().Create(ctx, lifecycle))

	volumeConfig := block.NewVolumeConfig(block.NamespaceName, "tmpfs")
	volumeConfig.TypedSpec().Type = block.VolumeTypeTmpfs
	volumeConfig.TypedSpec().Mount.TargetPath = "/var/tmpfs"
	suite.Require().NoError(suite.State().Create(ctx, volumeConfig))

	ctest.AssertResource(suite, "tmpfs", func(status *block.VolumeStatus, asrt *assert.Assertions) {
		asrt.Equal(block.VolumePhaseFailed, status.TypedSpec().Phase)
		asrt.Contains(status.TypedSpec().ErrorMessage, `tmpfs requires the "size" parameter`)
	})

	volumeConfig, err := safe.StateGetByID[*block.VolumeConfig](ctx, suite.State(), "tmpfs")
	suite.Require().NoError(err)

	volumeConfig.TypedSpec().Mount.Parameters = []block.ParameterSpec{
		block.NewStringParameter(block.TmpfsSizeParameter, "1048576"),
	}
	suite.Update(volumeConfig)

	ctest.AssertResource(suite, "tmpfs", func(status *block.VolumeStatus, asrt *assert.Assertions) {
		asrt.Equal(block.VolumePhaseReady, status.TypedSpec().Phase)
		asrt.Equal(volumeConfig.TypedSpec().Mount, status.TypedSpec().MountSpec)
		asrt.Empty(status.TypedSpec().ErrorMessage)
	})
}

func (suite *VolumeManagerSuite) TestFailingUserVolumeDoesNotBlockReset() {
	suite.assertFailingVolumeDoesNotBlockReset(block.UserVolumeLabel)
}

func (suite *VolumeManagerSuite) TestFailingRawVolumeDoesNotBlockReset() {
	suite.assertFailingVolumeDoesNotBlockReset(block.RawVolumeLabel)
}

func (suite *VolumeManagerSuite) TestFailingExistingVolumeDoesNotBlockReset() {
	suite.assertFailingVolumeDoesNotBlockReset(block.ExistingVolumeLabel)
}

func (suite *VolumeManagerSuite) TestFailingSwapVolumeDoesNotBlockReset() {
	suite.assertFailingVolumeDoesNotBlockReset(block.SwapVolumeLabel)
}

// TestFailingSystemVolumeStillBlocks verifies the fix is scoped to user-configured
// volumes: a failing system volume with a lingering finalizer must still hold the
// lifecycle teardown (it may need a real close/unmount), so the finalizer stays.
func (suite *VolumeManagerSuite) TestFailingSystemVolumeStillBlocks() {
	lifecycle := suite.setupFailingVolume("s-bad", block.SystemVolumeLabel)

	_, err := suite.State().Teardown(suite.Ctx(), lifecycle.Metadata())
	suite.Require().NoError(err)

	// Capture ctx/state in locals: Never leaks its last condition goroutine past
	// return, and reading suite.Ctx()/suite.State() there races the next test's
	// SetupTest overwriting those fields.
	ctx, st := suite.Ctx(), suite.State()

	// lifecycle finalizer must NOT be removed while the system volume is not closed
	suite.Assert().Never(func() bool {
		lc, err := safe.StateGetByID[*block.VolumeLifecycle](ctx, st, block.VolumeLifecycleID)
		if err != nil {
			return false
		}

		return lc.Metadata().Phase() == resource.PhaseTearingDown && lc.Metadata().Finalizers().Empty()
	}, 2*time.Second, 200*time.Millisecond)
}

// markDevicesReady marks the devices ready, and the boot disk detected (as not known).
func markDevicesReady(suite *ctest.DefaultSuite) {
	discoveredVolumesStatus := block.NewDiscoveredVolumesStatus(block.NamespaceName, block.DiscoveredVolumesStatusID)
	discoveredVolumesStatus.TypedSpec().Ready = true
	suite.Require().NoError(suite.State().Create(suite.Ctx(), discoveredVolumesStatus))

	suite.Require().NoError(suite.State().Create(suite.Ctx(), block.NewBootDisk(block.NamespaceName, block.BootDiskID)))
}

// The volumes are kept waiting until the boot disk is detected, so that a slow boot disk
// doesn't get its volumes declared missing.
func (suite *VolumeManagerSuite) TestWaitsForBootDisk() {
	ctx := suite.Ctx()

	discoveredVolumesStatus := block.NewDiscoveredVolumesStatus(block.NamespaceName, block.DiscoveredVolumesStatusID)
	discoveredVolumesStatus.TypedSpec().Ready = true
	suite.Require().NoError(suite.State().Create(ctx, discoveredVolumesStatus))

	suite.Require().NoError(suite.State().Create(ctx, block.NewVolumeLifecycle(block.NamespaceName, block.VolumeLifecycleID)))

	// a volume which can never be provisioned: without the wait it would immediately fail
	// (which is what happens to META/STATE being declared missing on a real machine)
	createVolumeOnMissingDisk(&suite.DefaultSuite, "v-boot")

	ctest.AssertResource(suite, "v-boot", func(vs *block.VolumeStatus, asrt *assert.Assertions) {
		asrt.Equal(block.VolumePhaseWaiting, vs.TypedSpec().Phase)
	})

	// still waiting a bit later
	time.Sleep(time.Second)

	ctest.AssertResource(suite, "v-boot", func(vs *block.VolumeStatus, asrt *assert.Assertions) {
		asrt.Equal(block.VolumePhaseWaiting, vs.TypedSpec().Phase)
	})

	// the boot disk is detected: the volume proceeds, and fails as its disk doesn't exist
	suite.Require().NoError(suite.State().Create(ctx, block.NewBootDisk(block.NamespaceName, block.BootDiskID)))

	ctest.AssertResource(suite, "v-boot", func(vs *block.VolumeStatus, asrt *assert.Assertions) {
		asrt.Equal(block.VolumePhaseFailed, vs.TypedSpec().Phase)
	})
}

// createSystemVolumes creates the discovered volumes of two disks with a Talos layout:
// dm-0 (e.g. a Talos guest of this machine, sorted first) and sda.
func createSystemVolumes(suite *ctest.DefaultSuite) {
	for _, disk := range []string{"dm-0", "sda"} {
		for _, partition := range []struct {
			label string
			index uint
			size  uint64
			name  string
		}{
			{label: "META", index: 4, size: 1048576},
			{label: "STATE", index: 5, size: 100 * 1048576, name: "xfs"},
		} {
			id := fmt.Sprintf("%sp%d", disk, partition.index)

			dv := block.NewDiscoveredVolume(block.NamespaceName, id)
			dv.TypedSpec().Type = "partition"
			dv.TypedSpec().DevPath = "/dev/" + id
			dv.TypedSpec().Parent = disk
			dv.TypedSpec().ParentDevPath = "/dev/" + disk
			dv.TypedSpec().PartitionIndex = partition.index
			dv.TypedSpec().PartitionLabel = partition.label
			dv.TypedSpec().Size = partition.size
			dv.TypedSpec().Name = partition.name
			suite.Create(dv)
		}
	}
}

// createSystemVolumeConfigs creates META and STATE volume configs, as in maintenance mode (no provisioning).
func createSystemVolumeConfigs(suite *ctest.DefaultSuite) {
	meta := block.NewVolumeConfig(block.NamespaceName, constants.MetaPartitionLabel)
	meta.TypedSpec().Type = block.VolumeTypePartition
	meta.TypedSpec().Locator = block.LocatorSpec{Match: celmatch.Meta()}
	suite.Create(meta)

	state := block.NewVolumeConfig(block.NamespaceName, constants.StatePartitionLabel)
	state.TypedSpec().Type = block.VolumeTypePartition
	state.TypedSpec().Locator = block.LocatorSpec{Match: celmatch.VolumePartitionLabelNonEmptyOnSystemDisk(constants.StatePartitionLabel)}
	suite.Create(state)
}

// META is located on the boot disk, even if another disk with META is sorted first, and STATE follows META.
func (suite *VolumeManagerSuite) TestSystemVolumesOnBootDisk() {
	ctx := suite.Ctx()

	discoveredVolumesStatus := block.NewDiscoveredVolumesStatus(block.NamespaceName, block.DiscoveredVolumesStatusID)
	discoveredVolumesStatus.TypedSpec().Ready = true
	suite.Require().NoError(suite.State().Create(ctx, discoveredVolumesStatus))

	suite.Require().NoError(suite.State().Create(ctx, block.NewVolumeLifecycle(block.NamespaceName, block.VolumeLifecycleID)))

	createSystemVolumes(&suite.DefaultSuite)
	createSystemVolumeConfigs(&suite.DefaultSuite)

	// the boot disk is not detected yet: META and STATE wait
	for _, id := range []string{constants.MetaPartitionLabel, constants.StatePartitionLabel} {
		ctest.AssertResource(suite, id, func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equal(block.VolumePhaseWaiting, vs.TypedSpec().Phase)
			asrt.Empty(vs.TypedSpec().Location)
		})
	}

	bootDisk := block.NewBootDisk(block.NamespaceName, block.BootDiskID)
	bootDisk.TypedSpec().DiskID = "sda"
	bootDisk.TypedSpec().DevPath = "/dev/sda"
	suite.Require().NoError(suite.State().Create(ctx, bootDisk))

	for _, id := range []string{constants.MetaPartitionLabel, constants.StatePartitionLabel} {
		ctest.AssertResource(suite, id, func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equal("/dev/sda", vs.TypedSpec().ParentLocation)
		})
	}
}

// If the boot disk can't be determined, META is located on any disk, and STATE follows META.
func (suite *VolumeManagerSuite) TestSystemVolumesBootDiskUnknown() {
	ctx := suite.Ctx()

	markDevicesReady(&suite.DefaultSuite)

	suite.Require().NoError(suite.State().Create(ctx, block.NewVolumeLifecycle(block.NamespaceName, block.VolumeLifecycleID)))

	createSystemVolumes(&suite.DefaultSuite)
	createSystemVolumeConfigs(&suite.DefaultSuite)

	for _, id := range []string{constants.MetaPartitionLabel, constants.StatePartitionLabel} {
		ctest.AssertResource(suite, id, func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equal("/dev/dm-0", vs.TypedSpec().ParentLocation)
		})
	}
}

// Without the boot disk (and without META), STATE is still located by its label, on any disk.
func (suite *VolumeManagerSuite) TestStateLocatedWithoutMeta() {
	ctx := suite.Ctx()

	markDevicesReady(&suite.DefaultSuite)

	suite.Require().NoError(suite.State().Create(ctx, block.NewVolumeLifecycle(block.NamespaceName, block.VolumeLifecycleID)))

	dv := block.NewDiscoveredVolume(block.NamespaceName, "sda5")
	dv.TypedSpec().Type = "partition"
	dv.TypedSpec().DevPath = "/dev/sda5"
	dv.TypedSpec().Parent = "sda"
	dv.TypedSpec().ParentDevPath = "/dev/sda"
	dv.TypedSpec().PartitionLabel = constants.StatePartitionLabel
	dv.TypedSpec().Name = "xfs"
	suite.Create(dv)

	createSystemVolumeConfigs(&suite.DefaultSuite)

	ctest.AssertResource(suite, constants.MetaPartitionLabel, func(vs *block.VolumeStatus, asrt *assert.Assertions) {
		asrt.Equal(block.VolumePhaseMissing, vs.TypedSpec().Phase)
	})

	ctest.AssertResource(suite, constants.StatePartitionLabel, func(vs *block.VolumeStatus, asrt *assert.Assertions) {
		asrt.Equal("/dev/sda", vs.TypedSpec().ParentLocation)
	})
}

// Without the boot disk, META is located on the first disk, but STATE is still found on another disk.
func (suite *VolumeManagerSuite) TestStateOnAnotherDiskBootDiskUnknown() {
	ctx := suite.Ctx()

	markDevicesReady(&suite.DefaultSuite)

	suite.Require().NoError(suite.State().Create(ctx, block.NewVolumeLifecycle(block.NamespaceName, block.VolumeLifecycleID)))

	// a leftover META partition on sda, Talos is installed on sdb
	for _, partition := range []struct {
		disk  string
		label string
		index uint
		size  uint64
		name  string
	}{
		{disk: "sda", label: "META", index: 4, size: 1048576},
		{disk: "sdb", label: "META", index: 4, size: 1048576},
		{disk: "sdb", label: "STATE", index: 5, size: 100 * 1048576, name: "xfs"},
	} {
		id := fmt.Sprintf("%s%d", partition.disk, partition.index)

		dv := block.NewDiscoveredVolume(block.NamespaceName, id)
		dv.TypedSpec().Type = "partition"
		dv.TypedSpec().DevPath = "/dev/" + id
		dv.TypedSpec().Parent = partition.disk
		dv.TypedSpec().ParentDevPath = "/dev/" + partition.disk
		dv.TypedSpec().PartitionIndex = partition.index
		dv.TypedSpec().PartitionLabel = partition.label
		dv.TypedSpec().Size = partition.size
		dv.TypedSpec().Name = partition.name
		suite.Create(dv)
	}

	createSystemVolumeConfigs(&suite.DefaultSuite)

	ctest.AssertResource(suite, constants.MetaPartitionLabel, func(vs *block.VolumeStatus, asrt *assert.Assertions) {
		asrt.Equal("/dev/sda", vs.TypedSpec().ParentLocation)
	})

	ctest.AssertResource(suite, constants.StatePartitionLabel, func(vs *block.VolumeStatus, asrt *assert.Assertions) {
		asrt.Equal("/dev/sdb", vs.TypedSpec().ParentLocation)
	})
}
