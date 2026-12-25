// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package storage_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/siderolabs/go-retry/retry"
	"github.com/stretchr/testify/suite"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	storagectrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/storage"
	machineruntime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/pkg/lvm"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/v1alpha1"
)

// fakeActivator models a PV on multipath map dm-0 whose path device sdi was
// scanned before the map existed: scanning dm-0 fails until sdi's online
// record is dropped.
type fakeActivator struct {
	mu sync.Mutex

	staleRecord        bool
	autoScans          []string
	forgotten          []string
	activated          []string
	available          map[string]bool
	lostAfterScan      bool
	vgPVCount          string
	preflightLoss      bool
	preflightChecks    int
	reportDevice       string
	duplicatePV        bool
	missingPV          bool
	vgReports          int
	availabilityChecks int
}

func (f *fakeActivator) PVScanAutoActivation(_ context.Context, devicePath string, _ []string) (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.autoScans = append(f.autoScans, devicePath)

	if devicePath != "/dev/dm-0" && f.reportDevice == "" {
		return nil, nil
	}

	if f.staleRecord {
		return nil, errors.New("duplicate PVID")
	}

	if f.lostAfterScan {
		f.available[devicePath] = false
		f.lostAfterScan = false
	}

	return map[string]string{lvm.UdevKeyVGNameComplete: "vg0"}, nil
}

func (f *fakeActivator) ForgetOnlinePV(devicePath string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.forgotten = append(f.forgotten, devicePath)

	if devicePath == "/dev/sdi" {
		f.staleRecord = false
	}

	return nil
}

func (f *fakeActivator) VGChangeActivate(_ context.Context, vgName string, _ []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.activated = append(f.activated, vgName)

	return nil
}

func (f *fakeActivator) VGS(_ context.Context, _ lvm.VGSOptions) ([]lvm.VG, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.vgReports++

	return []lvm.VG{{Name: "vg0", PVCount: f.vgPVCount}}, nil
}

func (f *fakeActivator) PVS(_ context.Context, opts lvm.PVSOptions) ([]lvm.PV, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var result []lvm.PV

	for _, device := range opts.Devices {
		if f.available[device] {
			path := device
			if f.reportDevice != "" {
				path = f.reportDevice
			}

			pv := lvm.PV{Device: path, VGName: "vg0", UUID: device}
			if f.missingPV {
				pv.Missing = "missing"
			}

			result = append(result, pv)
			if f.duplicatePV {
				result = append(result, lvm.PV{Device: device, VGName: "vg0", UUID: device})
			}
		}
	}

	return result, nil
}

type LVMActivationSuite struct {
	ctest.DefaultSuite

	lvm *fakeActivator
}

func (suite *LVMActivationSuite) SetupTest() {
	suite.lvm.mu.Lock()
	suite.lvm.staleRecord = true
	suite.lvm.available = map[string]bool{}
	suite.lvm.vgPVCount = "1"
	suite.lvm.lostAfterScan = false
	suite.lvm.preflightLoss = false
	suite.lvm.preflightChecks = 0
	suite.lvm.reportDevice = ""
	suite.lvm.duplicatePV = false
	suite.lvm.missingPV = false
	suite.lvm.vgReports = 0
	suite.lvm.availabilityChecks = 0
	suite.lvm.autoScans, suite.lvm.forgotten, suite.lvm.activated = nil, nil, nil
	suite.lvm.mu.Unlock()

	suite.DefaultSuite.SetupTest()
}

func (suite *LVMActivationSuite) createPV(id string) {
	dv := block.NewDiscoveredVolume(block.NamespaceName, id)
	dv.TypedSpec().Name = "lvm2-pv"
	dv.TypedSpec().DevPath = "/dev/" + id

	suite.Create(dv)
	suite.lvm.mu.Lock()
	suite.lvm.available[dv.TypedSpec().DevPath] = true
	suite.lvm.mu.Unlock()
}

func (suite *LVMActivationSuite) createPathDisk(id string) {
	disk := block.NewDisk(block.NamespaceName, id)
	disk.TypedSpec().Transport = "fc"
	disk.TypedSpec().WWID = "naa.600a098038314b"

	suite.Create(disk)
}

func (suite *LVMActivationSuite) createMap() {
	mpath := block.NewDisk(block.NamespaceName, "dm-0")
	mpath.TypedSpec().DeviceMapperKind = "mpath"
	mpath.TypedSpec().DeviceMapperName = "mpatha"
	mpath.TypedSpec().SecondaryDisks = []string{"sdi", "sdj"}

	suite.Create(mpath)
	suite.createPV("dm-0")
}

func (suite *LVMActivationSuite) startController() {
	meta := block.NewVolumeStatus(block.NamespaceName, constants.MetaPartitionLabel)
	meta.TypedSpec().Phase = block.VolumePhaseReady
	suite.Create(meta)

	udevd := v1alpha1.NewService("udevd")
	udevd.TypedSpec().Running = true
	udevd.TypedSpec().Healthy = true
	suite.Create(udevd)
}

func (suite *LVMActivationSuite) assertActivatedThroughMap() {
	suite.AssertWithin(2*time.Second, 50*time.Millisecond, func() error {
		suite.lvm.mu.Lock()
		defer suite.lvm.mu.Unlock()

		if !slices.Equal(suite.lvm.activated, []string{"vg0"}) {
			return retry.ExpectedErrorf("vg0 not activated yet: %v", suite.lvm.activated)
		}

		return nil
	})

	suite.lvm.mu.Lock()
	defer suite.lvm.mu.Unlock()

	suite.Assert().NotContains(suite.lvm.autoScans, "/dev/sdi")
	suite.Assert().NotContains(suite.lvm.autoScans, "/dev/sdj")
	suite.Assert().ElementsMatch([]string{"/dev/sdi", "/dev/sdj"}, suite.lvm.forgotten)
}

func (suite *LVMActivationSuite) TestExcludedPVs() {
	for _, id := range []string{"drbd1000", "nbd0p1", "rbd0", "zd16p2", "vda1"} {
		suite.createPV(id)
	}

	suite.startController()
	suite.Require().Eventually(func() bool {
		suite.lvm.mu.Lock()
		defer suite.lvm.mu.Unlock()

		return slices.Contains(suite.lvm.autoScans, "/dev/vda1")
	}, 2*time.Second, 50*time.Millisecond)

	suite.lvm.mu.Lock()
	defer suite.lvm.mu.Unlock()

	for _, path := range suite.lvm.autoScans {
		suite.Equal("/dev/vda1", path)
	}
}

func (suite *LVMActivationSuite) TestMultipathActivatesThroughMap() {
	suite.createPathDisk("sdi")
	suite.createPathDisk("sdj")
	suite.createPV("sdi")
	suite.createPV("sdj")
	suite.createMap()
	suite.startController()

	suite.assertActivatedThroughMap()
}

func (suite *LVMActivationSuite) TestMultipathWaitsForMap() {
	suite.createPathDisk("sdi")
	suite.createPathDisk("sdj")
	suite.createPV("sdi")
	suite.createPV("sdj")
	suite.startController()

	// Let the controller see the paths, then check it left them alone.
	time.Sleep(200 * time.Millisecond)

	suite.lvm.mu.Lock()
	suite.Assert().Empty(suite.lvm.autoScans)
	suite.lvm.mu.Unlock()

	suite.createMap()

	suite.assertActivatedThroughMap()
}

func (suite *LVMActivationSuite) TestLostAfterOnlineClaimRetriesWithoutNewClaim() {
	suite.lvm.mu.Lock()
	suite.lvm.staleRecord = false
	suite.lvm.lostAfterScan = true
	suite.lvm.mu.Unlock()
	suite.createPV("dm-0")
	suite.startController()
	suite.Require().Eventually(func() bool {
		suite.lvm.mu.Lock()
		defer suite.lvm.mu.Unlock()

		return !suite.lvm.available["/dev/dm-0"]
	}, 2*time.Second, 20*time.Millisecond)
	suite.lvm.mu.Lock()
	suite.Empty(suite.lvm.activated)
	suite.lvm.available["/dev/dm-0"] = true
	suite.lvm.mu.Unlock()

	wake := block.NewDiscoveredVolume(block.NamespaceName, "vdb")
	wake.TypedSpec().DevPath = "/dev/vdb"
	wake.TypedSpec().Name = "xfs"
	suite.Create(wake)
	suite.Require().Eventually(func() bool {
		suite.lvm.mu.Lock()
		defer suite.lvm.mu.Unlock()

		return len(suite.lvm.activated) == 1
	}, 2*time.Second, 20*time.Millisecond)
}

func (suite *LVMActivationSuite) TestUnavailableMapIsNotScannedAndDoesNotForgetOnlinePV() {
	suite.createPathDisk("sdi")
	suite.createPathDisk("sdj")
	suite.createPV("sdi")
	suite.createPV("sdj")
	suite.createMap()
	suite.lvm.mu.Lock()
	suite.lvm.available["/dev/dm-0"] = false
	suite.lvm.mu.Unlock()
	suite.startController()
	suite.createPV("vda1")
	suite.Require().Eventually(func() bool {
		suite.lvm.mu.Lock()
		defer suite.lvm.mu.Unlock()

		return slices.Contains(suite.lvm.autoScans, "/dev/vda1")
	}, 2*time.Second, 20*time.Millisecond)
	suite.lvm.mu.Lock()
	suite.NotContains(suite.lvm.autoScans, "/dev/dm-0")
	suite.Empty(suite.lvm.forgotten)
	suite.lvm.mu.Unlock()
}

func (suite *LVMActivationSuite) TestLossBeforePVScanDoesNotRunOrForgetOnlinePV() {
	suite.createPathDisk("sdi")
	suite.createPathDisk("sdj")
	suite.createPV("sdi")
	suite.createPV("sdj")
	suite.createMap()
	suite.lvm.mu.Lock()
	suite.lvm.preflightLoss = true
	suite.lvm.mu.Unlock()
	suite.startController()
	suite.Require().Eventually(func() bool {
		suite.lvm.mu.Lock()
		defer suite.lvm.mu.Unlock()

		return suite.lvm.preflightChecks >= 2
	}, 2*time.Second, 20*time.Millisecond)
	suite.lvm.mu.Lock()
	suite.NotContains(suite.lvm.autoScans, "/dev/dm-0")
	suite.Empty(suite.lvm.forgotten)
	suite.lvm.mu.Unlock()
}

func (suite *LVMActivationSuite) TestAliasReportActivatesOnlyWhenPresentAndNotMissing() {
	root := suite.T().TempDir()
	device := filepath.Join(root, "device")
	suite.Require().NoError(os.WriteFile(device, nil, 0o600))

	alias := filepath.Join(root, "alias")
	suite.Require().NoError(os.Symlink(device, alias))

	dv := block.NewDiscoveredVolume(block.NamespaceName, "alias-pv")
	dv.TypedSpec().Name = "lvm2-pv"
	dv.TypedSpec().DevPath = device
	suite.Create(dv)
	suite.lvm.mu.Lock()
	suite.lvm.available[device] = true
	suite.lvm.reportDevice = alias
	suite.lvm.staleRecord = false
	suite.lvm.mu.Unlock()
	suite.startController()
	suite.Require().Eventually(func() bool {
		suite.lvm.mu.Lock()
		defer suite.lvm.mu.Unlock()

		return len(suite.lvm.activated) == 1
	}, 2*time.Second, 20*time.Millisecond)
}

func (suite *LVMActivationSuite) TestDuplicateAliasReportIsNotFullMembership() {
	root := suite.T().TempDir()
	device := filepath.Join(root, "device")
	suite.Require().NoError(os.WriteFile(device, nil, 0o600))

	alias := filepath.Join(root, "alias")
	suite.Require().NoError(os.Symlink(device, alias))

	dv := block.NewDiscoveredVolume(block.NamespaceName, "alias-pv")
	dv.TypedSpec().Name = "lvm2-pv"
	dv.TypedSpec().DevPath = device
	suite.Create(dv)
	suite.lvm.mu.Lock()
	suite.lvm.available[device] = true
	suite.lvm.reportDevice = alias
	suite.lvm.duplicatePV = true
	suite.lvm.vgPVCount = "2"
	suite.lvm.staleRecord = false
	suite.lvm.mu.Unlock()
	suite.startController()
	suite.Require().Eventually(func() bool {
		suite.lvm.mu.Lock()
		defer suite.lvm.mu.Unlock()

		return suite.lvm.vgReports > 0
	}, 2*time.Second, 20*time.Millisecond)
	suite.lvm.mu.Lock()
	suite.Empty(suite.lvm.activated)
	suite.lvm.mu.Unlock()
}

func (suite *LVMActivationSuite) TestMissingPVReportCannotActivate() {
	suite.createPV("dm-0")
	suite.lvm.mu.Lock()
	suite.lvm.staleRecord = false
	suite.lvm.missingPV = true
	suite.lvm.mu.Unlock()
	suite.startController()
	suite.Require().Eventually(func() bool {
		suite.lvm.mu.Lock()
		defer suite.lvm.mu.Unlock()

		return suite.lvm.vgReports > 0
	}, 2*time.Second, 20*time.Millisecond)
	suite.lvm.mu.Lock()
	suite.Empty(suite.lvm.activated)
	suite.lvm.mu.Unlock()
}

func (suite *LVMActivationSuite) TestUnavailablePVRecoversWithoutNewEvent() {
	suite.createPV("dm-0")
	suite.lvm.mu.Lock()
	suite.lvm.staleRecord = false
	suite.lvm.available["/dev/dm-0"] = false
	suite.lvm.mu.Unlock()
	suite.startController()
	suite.Require().Eventually(func() bool {
		suite.lvm.mu.Lock()
		defer suite.lvm.mu.Unlock()

		return suite.lvm.availabilityChecks > 0
	}, 2*time.Second, 20*time.Millisecond)
	suite.lvm.mu.Lock()
	suite.Empty(suite.lvm.autoScans)
	suite.lvm.available["/dev/dm-0"] = true
	suite.lvm.mu.Unlock()
	suite.Require().Eventually(func() bool {
		suite.lvm.mu.Lock()
		defer suite.lvm.mu.Unlock()

		return len(suite.lvm.activated) == 1
	}, 2*time.Second, 20*time.Millisecond)
}

func (suite *LVMActivationSuite) TestFormattedPVIsNotActivatedAfterEmptySelection() {
	volume := block.NewDiscoveredVolume(block.NamespaceName, "dm-0")
	volume.TypedSpec().DevPath = "/dev/dm-0"
	volume.TypedSpec().Name = ""
	suite.Create(volume)
	suite.startController()
	// Allow the first pass with no PVs to complete before the format transition.
	time.Sleep(50 * time.Millisecond)
	suite.lvm.mu.Lock()
	suite.Empty(suite.lvm.autoScans)
	suite.lvm.mu.Unlock()
	ctest.UpdateWithConflicts(suite, volume, func(v *block.DiscoveredVolume) error {
		v.TypedSpec().Name = "lvm2-pv"

		return nil
	})
	// The formatted device remains available but must not be sent to pvscan.
	wake := block.NewDiscoveredVolume(block.NamespaceName, "wake")
	wake.TypedSpec().Name = "xfs"
	wake.TypedSpec().DevPath = "/dev/wake"
	suite.Create(wake)
	suite.Require().Eventually(func() bool {
		suite.lvm.mu.Lock()
		defer suite.lvm.mu.Unlock()

		return suite.lvm.availabilityChecks > 2
	}, 2*time.Second, 20*time.Millisecond)
	suite.lvm.mu.Lock()
	suite.NotContains(suite.lvm.autoScans, "/dev/dm-0")
	suite.lvm.mu.Unlock()
}

func TestLVMActivationSuite(t *testing.T) {
	t.Parallel()

	activator := &fakeActivator{staleRecord: true}

	s := &LVMActivationSuite{lvm: activator}

	s.DefaultSuite = ctest.DefaultSuite{
		Timeout: 5 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			suite.Require().NoError(suite.Runtime().RegisterController(&storagectrl.LVMActivationController{
				V1Alpha1Mode:  machineruntime.ModeMetal,
				LVM:           activator,
				RetryInterval: 20 * time.Millisecond,
				CheckAvailability: func(path string) error {
					activator.mu.Lock()
					defer activator.mu.Unlock()

					activator.availabilityChecks++

					if path == "/dev/dm-0" && activator.preflightLoss {
						activator.preflightChecks++
						if activator.preflightChecks == 2 {
							activator.available[path] = false
						}
					}

					if !activator.available[path] {
						return errors.New("unavailable")
					}

					return nil
				},
			}))
		},
	}

	suite.Run(t, s)
}
