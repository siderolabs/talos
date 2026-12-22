// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package block_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	blockctrls "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/block"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	runtimeres "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

const testBootPartitionUUID = "6f5a6e8a-9c79-4c0f-8f35-0c2a1f1a0001"

type BootDiskSuite struct {
	ctest.DefaultSuite
}

func TestBootDiskSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &BootDiskSuite{
		Timeout: 10 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.BootDiskController{
				BootPartitionWaitTimeout: 2 * time.Second,
				SettleTimeout:            2 * time.Second,
			}))
		},
	})
}

// BootDiskNoWaitSuite uses timeouts which never expire, so that a test hitting one of the waits fails.
type BootDiskNoWaitSuite struct {
	ctest.DefaultSuite
}

func TestBootDiskNoWaitSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &BootDiskNoWaitSuite{
		Timeout: 10 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.BootDiskController{
				BootPartitionWaitTimeout: time.Hour,
				SettleTimeout:            time.Hour,
			}))
		},
	})
}

func (suite *BootDiskNoWaitSuite) TestCDROM() {
	bootPartition := runtimeres.NewBootPartitionStatus(runtimeres.NamespaceName, runtimeres.BootPartitionStatusID)
	bootPartition.TypedSpec().PartitionUUID = testBootPartitionUUID
	suite.Create(bootPartition)

	// booted from an ISO image on a CD-ROM: the kernel doesn't create devices for its partitions
	dv := block.NewDiscoveredVolume(block.NamespaceName, "sr0p2")
	dv.TypedSpec().Type = "partition"
	dv.TypedSpec().Parent = "sr0"
	dv.TypedSpec().ParentDevPath = "/dev/sr0"
	dv.TypedSpec().PartitionUUID = testBootPartitionUUID
	suite.Create(dv)

	discoveredVolumesStatus := block.NewDiscoveredVolumesStatus(block.NamespaceName, block.DiscoveredVolumesStatusID)
	discoveredVolumesStatus.TypedSpec().Ready = true
	suite.Create(discoveredVolumesStatus)

	ctest.AssertResource(suite, block.BootDiskID, func(r *block.BootDisk, asrt *assert.Assertions) {
		asrt.Empty(r.TypedSpec().DiskID)
		asrt.Empty(r.TypedSpec().DevPath)
	})
}

func (suite *BootDiskSuite) createBootPartitionStatus() {
	suite.createBootPartitionStatusWithUUID(testBootPartitionUUID)
}

func (suite *BootDiskSuite) createBootPartitionStatusWithUUID(partitionUUID string) {
	bootPartition := runtimeres.NewBootPartitionStatus(runtimeres.NamespaceName, runtimeres.BootPartitionStatusID)
	bootPartition.TypedSpec().PartitionUUID = partitionUUID
	suite.Create(bootPartition)
}

func (suite *BootDiskSuite) markDevicesReady() {
	discoveredVolumesStatus := block.NewDiscoveredVolumesStatus(block.NamespaceName, block.DiscoveredVolumesStatusID)
	discoveredVolumesStatus.TypedSpec().Ready = true
	suite.Create(discoveredVolumesStatus)
}

func (suite *BootDiskSuite) createPartition(disk, id, label, partitionUUID string) {
	dv := block.NewDiscoveredVolume(block.NamespaceName, id)
	dv.TypedSpec().Type = "partition"
	dv.TypedSpec().DevPath = "/dev/" + id
	dv.TypedSpec().Parent = disk
	dv.TypedSpec().ParentDevPath = "/dev/" + disk
	dv.TypedSpec().PartitionLabel = label
	dv.TypedSpec().PartitionUUID = partitionUUID
	suite.Create(dv)
}

func (suite *BootDiskSuite) assertBootDisk(diskID string) {
	ctest.AssertResource(suite, block.BootDiskID, func(r *block.BootDisk, asrt *assert.Assertions) {
		asrt.Equal(diskID, r.TypedSpec().DiskID)

		if diskID != "" {
			asrt.Equal("/dev/"+diskID, r.TypedSpec().DevPath)
		} else {
			asrt.Empty(r.TypedSpec().DevPath)
		}
	})
}

func (suite *BootDiskSuite) TestDetected() {
	suite.createBootPartitionStatus()

	// a guest disk with a Talos layout, sorted first
	suite.createPartition("dm-0", "dm-0p1", "EFI", "aaaaaaaa-0000-0000-0000-000000000000")
	suite.createPartition("dm-0", "dm-0p4", constants.MetaPartitionLabel, "")

	suite.createPartition("sda", "sda1", "EFI", testBootPartitionUUID)
	suite.createPartition("sda", "sda4", constants.MetaPartitionLabel, "")

	// the devices are not ready yet
	ctest.AssertNoResource[*block.BootDisk](suite, block.BootDiskID)

	suite.markDevicesReady()

	suite.assertBootDisk("sda")
}

func (suite *BootDiskSuite) TestDiscoveredLater() {
	suite.createBootPartitionStatus()
	suite.markDevicesReady()

	suite.createPartition("dm-0", "dm-0p4", constants.MetaPartitionLabel, "")

	// waiting for the boot partition to show up
	time.Sleep(500 * time.Millisecond)
	ctest.AssertNoResource[*block.BootDisk](suite, block.BootDiskID)

	suite.createPartition("sda", "sda4", constants.MetaPartitionLabel, "")
	suite.createPartition("sda", "sda1", "EFI", testBootPartitionUUID)

	suite.assertBootDisk("sda")
}

func (suite *BootDiskSuite) TestDiscoveredPartially() {
	suite.createBootPartitionStatus()
	suite.markDevicesReady()

	// a guest disk with a Talos layout, sorted first
	suite.createPartition("dm-0", "dm-0p4", constants.MetaPartitionLabel, "")

	// the boot partition is published before the META partition of the same disk
	suite.createPartition("sda", "sda1", "EFI", testBootPartitionUUID)

	time.Sleep(500 * time.Millisecond)
	ctest.AssertNoResource[*block.BootDisk](suite, block.BootDiskID)

	suite.createPartition("sda", "sda4", constants.MetaPartitionLabel, "")

	suite.assertBootDisk("sda")
}

func (suite *BootDiskSuite) TestNoMeta() {
	suite.createBootPartitionStatus()
	suite.markDevicesReady()

	// booted off the installation media: the disk of the boot partition has no META
	suite.createPartition("sdb", "sdb1", "EFI", testBootPartitionUUID)
	suite.createPartition("sda", "sda4", constants.MetaPartitionLabel, "")

	// the settle wait times out
	suite.assertBootDisk("")
}

func (suite *BootDiskSuite) TestNotDiscovered() {
	suite.createBootPartitionStatus()
	suite.markDevicesReady()

	suite.createPartition("sda", "sda4", constants.MetaPartitionLabel, "")

	// the wait times out
	suite.assertBootDisk("")
}

func (suite *BootDiskSuite) TestBootPartitionUnknown() {
	// the boot partition detection is done, but the boot partition is not known (e.g. PXE boot)
	suite.createBootPartitionStatusWithUUID("")

	suite.createPartition("sda", "sda1", "EFI", testBootPartitionUUID)
	suite.createPartition("sda", "sda4", constants.MetaPartitionLabel, "")

	suite.markDevicesReady()

	suite.assertBootDisk("")
}

func (suite *BootDiskSuite) TestBootPartitionPending() {
	suite.createPartition("sda", "sda1", "EFI", testBootPartitionUUID)
	suite.createPartition("sda", "sda4", constants.MetaPartitionLabel, "")

	suite.markDevicesReady()

	// the devices are ready, but the boot partition detection is not done yet: it is not "unknown"
	time.Sleep(500 * time.Millisecond)
	ctest.AssertNoResource[*block.BootDisk](suite, block.BootDiskID)

	suite.createBootPartitionStatus()

	suite.assertBootDisk("sda")
}

func (suite *BootDiskSuite) TestLoopDevice() {
	suite.createBootPartitionStatus()
	suite.markDevicesReady()

	// a Talos disk image attached to a loop device carries the boot partition UUID, but it's never the boot disk,
	// so it doesn't end the wait for the boot partition
	suite.createPartition("loop0", "loop0p1", "EFI", testBootPartitionUUID)
	suite.createPartition("loop0", "loop0p4", constants.MetaPartitionLabel, "")

	time.Sleep(500 * time.Millisecond)
	ctest.AssertNoResource[*block.BootDisk](suite, block.BootDiskID)

	suite.createPartition("sda", "sda4", constants.MetaPartitionLabel, "")
	suite.createPartition("sda", "sda1", "EFI", testBootPartitionUUID)

	suite.assertBootDisk("sda")
}

func (suite *BootDiskSuite) TestAmbiguous() {
	suite.createBootPartitionStatus()

	// disks created from the same Talos disk image
	suite.createPartition("dm-0", "dm-0p1", "EFI", testBootPartitionUUID)
	suite.createPartition("dm-0", "dm-0p4", constants.MetaPartitionLabel, "")

	suite.createPartition("sda", "sda1", "EFI", testBootPartitionUUID)
	suite.createPartition("sda", "sda4", constants.MetaPartitionLabel, "")

	suite.markDevicesReady()

	suite.assertBootDisk("")
}

func (suite *BootDiskSuite) TestStable() {
	suite.createBootPartitionStatus()

	suite.createPartition("sda", "sda1", "EFI", testBootPartitionUUID)
	suite.createPartition("sda", "sda4", constants.MetaPartitionLabel, "")

	suite.markDevicesReady()

	suite.assertBootDisk("sda")

	// a disk with the same boot partition UUID shows up later: the boot disk doesn't change
	suite.createPartition("dm-0", "dm-0p1", "EFI", testBootPartitionUUID)
	suite.createPartition("dm-0", "dm-0p4", constants.MetaPartitionLabel, "")

	time.Sleep(500 * time.Millisecond)

	suite.assertBootDisk("sda")
}
