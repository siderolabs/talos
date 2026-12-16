// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package block_test

import (
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	blockctrls "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/block"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

type SystemDiskSuite struct {
	ctest.DefaultSuite
}

func TestSystemDiskSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &SystemDiskSuite{
		Timeout: 3 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			suite.Require().NoError(suite.Runtime().RegisterController(&blockctrls.SystemDiskController{}))
		},
	})
}

func (suite *SystemDiskSuite) assertSystemDisk(diskID, devPath string) {
	ctest.AssertResource(suite, block.SystemDiskID, func(r *block.SystemDisk, asrt *assert.Assertions) {
		asrt.Equal(diskID, r.TypedSpec().DiskID)
		asrt.Equal(devPath, r.TypedSpec().DevPath)
	})
}

func (suite *SystemDiskSuite) TestReconcile() {
	ctest.AssertNoResource[*block.SystemDisk](suite, block.SystemDiskID)

	// META is not located yet
	metaStatus := block.NewVolumeStatus(block.NamespaceName, constants.MetaPartitionLabel)
	metaStatus.TypedSpec().Phase = block.VolumePhaseWaiting
	suite.Create(metaStatus)

	ctest.AssertNoResource[*block.SystemDisk](suite, block.SystemDiskID)

	// another disk with a META partition shows up: it doesn't matter, only the META volume does
	discoveredVolume := block.NewDiscoveredVolume(block.NamespaceName, "dm-0p4")
	discoveredVolume.TypedSpec().PartitionLabel = constants.MetaPartitionLabel
	discoveredVolume.TypedSpec().Parent = "dm-0"
	discoveredVolume.TypedSpec().ParentDevPath = "/dev/dm-0"
	suite.Create(discoveredVolume)

	ctest.AssertNoResource[*block.SystemDisk](suite, block.SystemDiskID)

	metaStatus.TypedSpec().Phase = block.VolumePhaseReady
	metaStatus.TypedSpec().Location = "/dev/vda4"
	metaStatus.TypedSpec().ParentLocation = "/dev/vda"
	suite.Update(metaStatus)

	suite.assertSystemDisk("vda", "/dev/vda")

	suite.Destroy(metaStatus)

	ctest.AssertNoResource[*block.SystemDisk](suite, block.SystemDiskID)
}

func (suite *SystemDiskSuite) TestMetaMissing() {
	metaStatus := block.NewVolumeStatus(block.NamespaceName, constants.MetaPartitionLabel)
	metaStatus.TypedSpec().Phase = block.VolumePhaseMissing
	suite.Create(metaStatus)

	ctest.AssertNoResource[*block.SystemDisk](suite, block.SystemDiskID)
}

func (suite *SystemDiskSuite) TestTearingDown() {
	metaStatus := block.NewVolumeStatus(block.NamespaceName, constants.MetaPartitionLabel)
	metaStatus.TypedSpec().Phase = block.VolumePhaseReady
	metaStatus.TypedSpec().Location = "/dev/vda4"
	metaStatus.TypedSpec().ParentLocation = "/dev/vda"
	suite.Create(metaStatus)

	suite.assertSystemDisk("vda", "/dev/vda")

	// machined holds the META volume, so it is torn down with the other volumes, but it is not destroyed
	suite.AddFinalizer(metaStatus.Metadata(), constants.MetaPartitionLabel)

	ready, err := suite.State().Teardown(suite.Ctx(), metaStatus.Metadata())
	suite.Require().NoError(err)
	suite.Assert().False(ready)

	metaStatus, err = safe.StateGetByID[*block.VolumeStatus](suite.Ctx(), suite.State(), constants.MetaPartitionLabel)
	suite.Require().NoError(err)

	metaStatus.TypedSpec().Phase = block.VolumePhaseClosed
	suite.Update(metaStatus, state.WithExpectedPhaseAny())

	// the system disk is still known late in the upgrade and reboot sequences
	suite.assertSystemDisk("vda", "/dev/vda")
}

func (suite *SystemDiskSuite) TestLoopDevice() {
	metaStatus := block.NewVolumeStatus(block.NamespaceName, constants.MetaPartitionLabel)
	metaStatus.TypedSpec().Phase = block.VolumePhaseReady
	metaStatus.TypedSpec().Location = "/dev/loop11p4"
	metaStatus.TypedSpec().ParentLocation = "/dev/loop11"
	suite.Create(metaStatus)

	// loop devices are ignored
	ctest.AssertNoResource[*block.SystemDisk](suite, block.SystemDiskID)
}
