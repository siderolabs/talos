// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package storage_test

import (
	"context"
	"errors"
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

	staleRecord bool
	autoScans   []string
	forgotten   []string
	activated   []string
}

func (f *fakeActivator) PVScanAutoActivation(_ context.Context, devicePath string) (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.autoScans = append(f.autoScans, devicePath)

	if devicePath != "/dev/dm-0" {
		return nil, nil
	}

	if f.staleRecord {
		return nil, errors.New("duplicate PVID")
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

func (f *fakeActivator) VGChangeActivate(_ context.Context, vgName string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.activated = append(f.activated, vgName)

	return nil
}

type LVMActivationSuite struct {
	ctest.DefaultSuite

	lvm *fakeActivator
}

func (suite *LVMActivationSuite) SetupTest() {
	suite.lvm.mu.Lock()
	suite.lvm.staleRecord = true
	suite.lvm.autoScans, suite.lvm.forgotten, suite.lvm.activated = nil, nil, nil
	suite.lvm.mu.Unlock()

	suite.DefaultSuite.SetupTest()
}

func (suite *LVMActivationSuite) createPV(id string) {
	dv := block.NewDiscoveredVolume(block.NamespaceName, id)
	dv.TypedSpec().Name = "lvm2-pv"
	dv.TypedSpec().DevPath = "/dev/" + id

	suite.Create(dv)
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

func TestLVMActivationSuite(t *testing.T) {
	t.Parallel()

	activator := &fakeActivator{staleRecord: true}

	s := &LVMActivationSuite{lvm: activator}

	s.DefaultSuite = ctest.DefaultSuite{
		Timeout: 5 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			suite.Require().NoError(suite.Runtime().RegisterController(&storagectrl.LVMActivationController{
				V1Alpha1Mode: machineruntime.ModeMetal,
				LVM:          activator,
			}))
		},
	}

	suite.Run(t, s)
}
