// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package runtime_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/siderolabs/gen/xerrors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	runtimectrls "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/runtime"
	"github.com/siderolabs/talos/internal/pkg/install"
	"github.com/siderolabs/talos/pkg/images"
	"github.com/siderolabs/talos/pkg/machinery/cel"
	"github.com/siderolabs/talos/pkg/machinery/cel/celenv"
	"github.com/siderolabs/talos/pkg/machinery/config/container"
	runtimecfg "github.com/siderolabs/talos/pkg/machinery/config/types/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

type UnattendedInstallSuite struct {
	ctest.DefaultSuite
}

func TestUnattendedInstallSuite(t *testing.T) {
	suite.Run(t, &UnattendedInstallSuite{
		DefaultSuite: ctest.DefaultSuite{
			Timeout: 30 * time.Second,
		},
	})
}

const testInstallImage = "factory.talos.dev/metal-installer/test:v1.0.0"

const (
	testPlatform      = "metal"
	testFactoryAPIURL = "https://factory.talos.dev"
	testFactoryHost   = "factory.talos.dev"
	testSchematicID   = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

// testDiskPath must be a real path so filepath.EvalSymlinks succeeds in the controller.
const testDiskPath = "/dev/null"

func (suite *UnattendedInstallSuite) createConfig() {
	suite.createConfigWithImage(testInstallImage)
}

func (suite *UnattendedInstallSuite) createConfigWithImage(image string) {
	doc := runtimecfg.NewUnattendedInstallConfigV1Alpha1()
	doc.Installer.Image = image
	doc.ProvisioningSpec.DiskSelector.Match = cel.MustExpression(cel.ParseBooleanExpression(`disk.dev_path == "`+testDiskPath+`"`, celenv.DiskLocator()))
	doc.ProvisioningSpec.Wipe = new(true)

	cfg, err := container.New(doc)
	suite.Require().NoError(err)

	suite.Require().NoError(suite.State().Create(suite.Ctx(), config.NewMachineConfig(cfg)))
}

func (suite *UnattendedInstallSuite) createSchematic() {
	schematic := runtime.NewImageFactorySchematic(runtime.NamespaceName, runtime.ImageFactorySchematicID)
	schematic.TypedSpec().SchematicID = testSchematicID
	schematic.TypedSpec().APIURL = testFactoryAPIURL

	suite.Require().NoError(suite.State().Create(suite.Ctx(), schematic))
}

func (suite *UnattendedInstallSuite) createDisk(id string) {
	disk := block.NewDisk(block.NamespaceName, id)
	disk.TypedSpec().DevPath = testDiskPath

	suite.Require().NoError(suite.State().Create(suite.Ctx(), disk))
}

// register the controller with stubbed install/installed seams.
func (suite *UnattendedInstallSuite) register(installed *atomic.Bool, installCalls *atomic.Int64) {
	suite.registerCapturing(installed, installCalls, nil)
}

// registerCapturing is like register but records the image passed to the install seam.
func (suite *UnattendedInstallSuite) registerCapturing(installed *atomic.Bool, installCalls *atomic.Int64, installImage *atomic.Pointer[string]) {
	suite.Require().NoError(suite.Runtime().RegisterController(&runtimectrls.UnattendedInstallController{
		State:         suite.State(),
		InstalledFunc: installed.Load,
		PlatformFunc:  func() string { return testPlatform },
		InstallFunc: func(_ context.Context, _, image string, _ bool) error {
			installCalls.Add(1)

			if installImage != nil {
				img := image
				installImage.Store(&img)
			}

			return nil
		},
	}))
}

func (suite *UnattendedInstallSuite) TestNoConfig() {
	var (
		installed    atomic.Bool
		installCalls atomic.Int64
	)

	suite.register(&installed, &installCalls)

	rtestutils.AssertNoResource[*runtime.UnattendedInstallStatus](suite.Ctx(), suite.T(), suite.State(), runtime.UnattendedInstallStatusID)
}

func (suite *UnattendedInstallSuite) TestPendingNoDisk() {
	var (
		installed    atomic.Bool
		installCalls atomic.Int64
	)

	suite.register(&installed, &installCalls)
	suite.createConfig()

	rtestutils.AssertResource[*runtime.UnattendedInstallStatus](suite.Ctx(), suite.T(), suite.State(), runtime.UnattendedInstallStatusID,
		func(status *runtime.UnattendedInstallStatus, asrt *assert.Assertions) {
			asrt.Equal(runtime.UnattendedInstallPhasePending, status.TypedSpec().Phase)
		})

	suite.Assert().EqualValues(0, installCalls.Load())
}

func (suite *UnattendedInstallSuite) TestInstall() {
	var (
		installed    atomic.Bool
		installCalls atomic.Int64
	)

	suite.register(&installed, &installCalls)
	suite.createConfig()
	suite.createDisk("sda")

	rtestutils.AssertResource[*runtime.UnattendedInstallStatus](suite.Ctx(), suite.T(), suite.State(), runtime.UnattendedInstallStatusID,
		func(status *runtime.UnattendedInstallStatus, asrt *assert.Assertions) {
			asrt.Equal(runtime.UnattendedInstallPhaseWaitingForReboot, status.TypedSpec().Phase)
			asrt.Equal(testInstallImage, status.TypedSpec().Image)
		})

	suite.Assert().EqualValues(1, installCalls.Load())

	rtestutils.AssertResource[*runtime.RebootRequest](suite.Ctx(), suite.T(), suite.State(), runtime.RebootRequestID,
		func(_ *runtime.RebootRequest, asrt *assert.Assertions) {
			asrt.True(true, "reboot request should exist")
		})
}

// TestAlreadyInstalled mirrors the post-reboot case: the node reports installed and the controller
// records the resolved disk without performing an install.
func (suite *UnattendedInstallSuite) TestAlreadyInstalled() {
	var (
		installed    atomic.Bool
		installCalls atomic.Int64
	)

	installed.Store(true)

	suite.register(&installed, &installCalls)
	suite.createConfig()
	suite.createDisk("sda")

	rtestutils.AssertResource[*runtime.UnattendedInstallStatus](suite.Ctx(), suite.T(), suite.State(), runtime.UnattendedInstallStatusID,
		func(status *runtime.UnattendedInstallStatus, asrt *assert.Assertions) {
			asrt.Equal(runtime.UnattendedInstallPhaseInstalled, status.TypedSpec().Phase)
		})

	suite.Assert().EqualValues(0, installCalls.Load())
	rtestutils.AssertNoResource[*runtime.RebootRequest](suite.Ctx(), suite.T(), suite.State(), runtime.RebootRequestID)
}

func (suite *UnattendedInstallSuite) TestAlreadyInstalledNoDisk() {
	var (
		installed    atomic.Bool
		installCalls atomic.Int64
	)

	installed.Store(true)

	suite.register(&installed, &installCalls)
	suite.createConfig()

	rtestutils.AssertResource[*runtime.UnattendedInstallStatus](suite.Ctx(), suite.T(), suite.State(), runtime.UnattendedInstallStatusID,
		func(status *runtime.UnattendedInstallStatus, asrt *assert.Assertions) {
			asrt.Equal(runtime.UnattendedInstallPhaseInstalled, status.TypedSpec().Phase)
		})

	suite.Assert().EqualValues(0, installCalls.Load())
	rtestutils.AssertNoResource[*runtime.RebootRequest](suite.Ctx(), suite.T(), suite.State(), runtime.RebootRequestID)
}

// TestNoDowngradeToInstalled ensures the phase stays `waiting-for-reboot` once the install is done and
// a reboot was requested, even though the node now reports itself as installed (the installer wrote META).
//
// The phase gates the bootstrap API: reporting `installed` in the pre-reboot window would allow a
// bootstrap which is then silently lost on the reboot.
func (suite *UnattendedInstallSuite) TestNoDowngradeToInstalled() {
	var (
		installed    atomic.Bool
		installCalls atomic.Int64
	)

	suite.register(&installed, &installCalls)
	suite.createConfig()
	suite.createDisk("sda")

	rtestutils.AssertResource[*runtime.UnattendedInstallStatus](suite.Ctx(), suite.T(), suite.State(), runtime.UnattendedInstallStatusID,
		func(status *runtime.UnattendedInstallStatus, asrt *assert.Assertions) {
			asrt.Equal(runtime.UnattendedInstallPhaseWaitingForReboot, status.TypedSpec().Phase)
		})

	// the installer wrote META, so the node now reports itself as installed, and the disk it partitioned
	// triggers another reconcile before the reboot happens.
	installed.Store(true)
	suite.createDisk("sdb")

	// Capture ctx/state in locals: Never leaks its last condition goroutine past
	// return, and reading suite.Ctx()/suite.State() there races the next test's
	// SetupTest overwriting those fields.
	ctx, st := suite.Ctx(), suite.State()

	suite.Assert().Never(func() bool {
		status, err := safe.StateGetByID[*runtime.UnattendedInstallStatus](ctx, st, runtime.UnattendedInstallStatusID)
		if err != nil {
			return false
		}

		return status.TypedSpec().Phase != runtime.UnattendedInstallPhaseWaitingForReboot
	}, time.Second, 100*time.Millisecond)

	suite.Assert().EqualValues(1, installCalls.Load())
}

// TestNoReinstallOnNewDisk ensures a new disk matching the selector after a completed install does not
// trigger a second install nor flip the recorded disk.
func (suite *UnattendedInstallSuite) TestNoReinstallOnNewDisk() {
	var (
		installed    atomic.Bool
		installCalls atomic.Int64
	)

	suite.register(&installed, &installCalls)
	suite.createConfig()
	suite.createDisk("sda")

	rtestutils.AssertResource[*runtime.UnattendedInstallStatus](suite.Ctx(), suite.T(), suite.State(), runtime.UnattendedInstallStatusID,
		func(status *runtime.UnattendedInstallStatus, asrt *assert.Assertions) {
			asrt.Equal(runtime.UnattendedInstallPhaseWaitingForReboot, status.TypedSpec().Phase)
		})

	// a new disk matching the selector appears.
	suite.createDisk("sdb")

	// the recorded disk is unchanged and no second install happens.
	rtestutils.AssertResource[*runtime.UnattendedInstallStatus](suite.Ctx(), suite.T(), suite.State(), runtime.UnattendedInstallStatusID,
		func(status *runtime.UnattendedInstallStatus, asrt *assert.Assertions) {
			asrt.Equal(runtime.UnattendedInstallPhaseWaitingForReboot, status.TypedSpec().Phase)
		})

	suite.Assert().EqualValues(1, installCalls.Load())
	rtestutils.AssertResource[*runtime.RebootRequest](suite.Ctx(), suite.T(), suite.State(), runtime.RebootRequestID,
		func(_ *runtime.RebootRequest, asrt *assert.Assertions) {
			asrt.True(true, "reboot request should exist")
		})
}

// TestInstallImageFromBootEntry covers the case where the config does not specify an installer image:
// the image is derived from the ImageFactorySchematic boot entry and the node platform.
func (suite *UnattendedInstallSuite) TestInstallImageFromBootEntry() {
	var (
		installed    atomic.Bool
		installCalls atomic.Int64
		installImage atomic.Pointer[string]
	)

	suite.registerCapturing(&installed, &installCalls, &installImage)
	suite.createConfigWithImage("")
	suite.createSchematic()
	suite.createDisk("sda")

	expected := images.NewInstallerImage(testFactoryHost, testPlatform, testSchematicID, "")

	rtestutils.AssertResource[*runtime.UnattendedInstallStatus](suite.Ctx(), suite.T(), suite.State(), runtime.UnattendedInstallStatusID,
		func(status *runtime.UnattendedInstallStatus, asrt *assert.Assertions) {
			asrt.Equal(runtime.UnattendedInstallPhaseInstalled, status.TypedSpec().Phase)
		})

	suite.Assert().EqualValues(1, installCalls.Load())
	rtestutils.AssertNoResource[*runtime.RebootRequest](suite.Ctx(), suite.T(), suite.State(), runtime.RebootRequestID)

	if ptr := installImage.Load(); suite.Assert().NotNil(ptr) {
		suite.Assert().Equal(expected, *ptr)
	}
}

// TestInstallImageNoBootEntry covers the case where the config does not specify an installer image and
// no ImageFactorySchematic boot entry is available: the install fails.
func (suite *UnattendedInstallSuite) TestInstallImageNoBootEntry() {
	var (
		installed    atomic.Bool
		installCalls atomic.Int64
	)

	suite.register(&installed, &installCalls)
	suite.createConfigWithImage("")
	suite.createDisk("sda")

	rtestutils.AssertResource[*runtime.UnattendedInstallStatus](suite.Ctx(), suite.T(), suite.State(), runtime.UnattendedInstallStatusID,
		func(status *runtime.UnattendedInstallStatus, asrt *assert.Assertions) {
			asrt.Equal(runtime.UnattendedInstallPhaseFailed, status.TypedSpec().Phase)
			asrt.NotEmpty(status.TypedSpec().Error)
		})

	suite.Assert().EqualValues(0, installCalls.Load())
}

// assertPhaseStays asserts that the status phase doesn't change from the given one for a while.
func (suite *UnattendedInstallSuite) assertPhaseStays(phase runtime.UnattendedInstallPhase) {
	// Capture ctx/state in locals: Never leaks its last condition goroutine past
	// return, and reading suite.Ctx()/suite.State() there races the next test's
	// SetupTest overwriting those fields.
	ctx, st := suite.Ctx(), suite.State()

	suite.Assert().Never(func() bool {
		status, err := safe.StateGetByID[*runtime.UnattendedInstallStatus](ctx, st, runtime.UnattendedInstallStatusID)
		if err != nil {
			return false
		}

		return status.TypedSpec().Phase != phase
	}, time.Second, 100*time.Millisecond)
}

// TestInstallFailureNotRetried ensures the installer is not run again in the same boot after it failed
// once started: it might have rewritten the partition table, and the volumes provisioned from it would be
// wiped while in use.
//
// The install must not be reported as complete either, even though the node looks installed (the failed
// installer has written META).
func (suite *UnattendedInstallSuite) TestInstallFailureNotRetried() {
	var (
		installed    atomic.Bool
		installCalls atomic.Int64
	)

	suite.Require().NoError(suite.Runtime().RegisterController(&runtimectrls.UnattendedInstallController{
		State:         suite.State(),
		InstalledFunc: installed.Load,
		PlatformFunc:  func() string { return testPlatform },
		InstallFunc: func(context.Context, string, string, bool) error {
			installCalls.Add(1)

			// the installer has written META before failing
			installed.Store(true)

			return errors.New("failed to install bootloader")
		},
	}))

	suite.createConfig()
	suite.createDisk("sda")

	rtestutils.AssertResource[*runtime.UnattendedInstallStatus](suite.Ctx(), suite.T(), suite.State(), runtime.UnattendedInstallStatusID,
		func(status *runtime.UnattendedInstallStatus, asrt *assert.Assertions) {
			asrt.Equal(runtime.UnattendedInstallPhaseFailed, status.TypedSpec().Phase)
			asrt.Contains(status.TypedSpec().Error, "failed to install bootloader")
		})

	// the partitions created on the install disk trigger another reconcile.
	suite.createDisk("sdb")

	suite.assertPhaseStays(runtime.UnattendedInstallPhaseFailed)

	suite.Assert().EqualValues(1, installCalls.Load())
	rtestutils.AssertNoResource[*runtime.RebootRequest](suite.Ctx(), suite.T(), suite.State(), runtime.RebootRequestID)
}

// TestInstallNotStartedRetried ensures a failure before the installer has started (e.g. an image pull
// failure) is retried, as the disk is untouched.
func (suite *UnattendedInstallSuite) TestInstallNotStartedRetried() {
	var (
		installed    atomic.Bool
		installCalls atomic.Int64
	)

	suite.Require().NoError(suite.Runtime().RegisterController(&runtimectrls.UnattendedInstallController{
		State:         suite.State(),
		InstalledFunc: installed.Load,
		PlatformFunc:  func() string { return testPlatform },
		InstallFunc: func(context.Context, string, string, bool) error {
			if installCalls.Add(1) == 1 {
				return xerrors.NewTagged[install.InstallerNotStarted](errors.New("failed to pull the image"))
			}

			return nil
		},
	}))

	suite.createConfig()
	suite.createDisk("sda")

	rtestutils.AssertResource[*runtime.UnattendedInstallStatus](suite.Ctx(), suite.T(), suite.State(), runtime.UnattendedInstallStatusID,
		func(status *runtime.UnattendedInstallStatus, asrt *assert.Assertions) {
			asrt.Equal(runtime.UnattendedInstallPhaseWaitingForReboot, status.TypedSpec().Phase)
			asrt.Empty(status.TypedSpec().Error)
		})

	suite.Assert().EqualValues(2, installCalls.Load())
}

// TestPostInstallRetried ensures a failure after the installer has succeeded (e.g. waiting for META) is
// retried without running the installer again.
func (suite *UnattendedInstallSuite) TestPostInstallRetried() {
	var (
		installed        atomic.Bool
		installCalls     atomic.Int64
		postInstallCalls atomic.Int64
	)

	suite.Require().NoError(suite.Runtime().RegisterController(&runtimectrls.UnattendedInstallController{
		State:         suite.State(),
		InstalledFunc: installed.Load,
		PlatformFunc:  func() string { return testPlatform },
		InstallFunc: func(context.Context, string, string, bool) error {
			installCalls.Add(1)

			// the installer has written META
			installed.Store(true)

			return nil
		},
		PostInstallFunc: func(context.Context) error {
			if postInstallCalls.Add(1) == 1 {
				return errors.New("failed to wait for the META volume")
			}

			return nil
		},
	}))

	suite.createConfig()
	suite.createDisk("sda")

	rtestutils.AssertResource[*runtime.UnattendedInstallStatus](suite.Ctx(), suite.T(), suite.State(), runtime.UnattendedInstallStatusID,
		func(status *runtime.UnattendedInstallStatus, asrt *assert.Assertions) {
			asrt.Equal(runtime.UnattendedInstallPhaseWaitingForReboot, status.TypedSpec().Phase)
			asrt.Empty(status.TypedSpec().Error)
		})

	suite.Assert().EqualValues(1, installCalls.Load())
	suite.Assert().EqualValues(2, postInstallCalls.Load())

	rtestutils.AssertResource[*runtime.RebootRequest](suite.Ctx(), suite.T(), suite.State(), runtime.RebootRequestID,
		func(_ *runtime.RebootRequest, asrt *assert.Assertions) {
			asrt.True(true, "reboot request should exist")
		})
}

// TestRebootRequestRetried ensures a failure to request the reboot after a successful install is retried, so
// the node doesn't get stuck waiting for a reboot which is never requested.
func (suite *UnattendedInstallSuite) TestRebootRequestRetried() {
	var (
		installed    atomic.Bool
		installCalls atomic.Int64
	)

	// a reboot request being torn down makes the controller fail to create its own
	conflicting := runtime.NewRebootRequest()
	suite.Require().NoError(suite.State().Create(suite.Ctx(), conflicting))
	suite.Require().NoError(suite.State().AddFinalizer(suite.Ctx(), conflicting.Metadata(), "test"))

	_, err := suite.State().Teardown(suite.Ctx(), conflicting.Metadata())
	suite.Require().NoError(err)

	suite.register(&installed, &installCalls)
	suite.createConfig()
	suite.createDisk("sda")

	rtestutils.AssertResource[*runtime.UnattendedInstallStatus](suite.Ctx(), suite.T(), suite.State(), runtime.UnattendedInstallStatusID,
		func(status *runtime.UnattendedInstallStatus, asrt *assert.Assertions) {
			asrt.Equal(runtime.UnattendedInstallPhaseInstalling, status.TypedSpec().Phase)
			asrt.Contains(status.TypedSpec().Error, "failed to create reboot request")
		})

	// still not requested, as the controller keeps retrying
	suite.assertPhaseStays(runtime.UnattendedInstallPhaseInstalling)

	suite.Require().NoError(suite.State().RemoveFinalizer(suite.Ctx(), conflicting.Metadata(), "test"))
	suite.Require().NoError(suite.State().Destroy(suite.Ctx(), conflicting.Metadata()))

	rtestutils.AssertResource[*runtime.UnattendedInstallStatus](suite.Ctx(), suite.T(), suite.State(), runtime.UnattendedInstallStatusID,
		func(status *runtime.UnattendedInstallStatus, asrt *assert.Assertions) {
			asrt.Equal(runtime.UnattendedInstallPhaseWaitingForReboot, status.TypedSpec().Phase)
		})

	rtestutils.AssertResource[*runtime.RebootRequest](suite.Ctx(), suite.T(), suite.State(), runtime.RebootRequestID,
		func(rr *runtime.RebootRequest, asrt *assert.Assertions) {
			asrt.Equal("runtime.UnattendedInstallController", rr.Metadata().Owner())
		})

	suite.Assert().EqualValues(1, installCalls.Load())
}
