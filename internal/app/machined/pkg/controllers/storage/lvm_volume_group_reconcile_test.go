// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package storage_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/siderolabs/go-retry/retry"
	"github.com/stretchr/testify/suite"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	storagectrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/storage"
	blockres "github.com/siderolabs/talos/pkg/machinery/resources/block"
	storageres "github.com/siderolabs/talos/pkg/machinery/resources/storage"
)

const testVGName = "vg-pool"

// fakeProvisioner records unique LVM mutations. The reconcile loop re-runs on
// every state-change event until on-disk state catches up; deduplicating by
// resource identity keeps tests assertion-friendly without forcing the fake
// to mirror the LVM scanner's behavior.
type fakeProvisioner struct {
	mu sync.Mutex

	pvCreates map[string]struct{}
	vgCreates map[string][]string
	vgExtends map[string]map[string]struct{}

	pvCreateErr   error
	vgCreateErr   error
	vgExtendErr   error
	pvCreateCalls int
}

func newFakeProvisioner() *fakeProvisioner {
	return &fakeProvisioner{
		pvCreates: map[string]struct{}{},
		vgCreates: map[string][]string{},
		vgExtends: map[string]map[string]struct{}{},
	}
}

func (f *fakeProvisioner) PVCreate(_ context.Context, device string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.pvCreates[device] = struct{}{}
	f.pvCreateCalls++

	return f.pvCreateErr
}

func (f *fakeProvisioner) VGCreate(_ context.Context, vg string, pvs ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, ok := f.vgCreates[vg]; !ok {
		f.vgCreates[vg] = append([]string(nil), pvs...)
	}

	return f.vgCreateErr
}

func (f *fakeProvisioner) VGExtend(_ context.Context, vg string, _ []string, pvs ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	set, ok := f.vgExtends[vg]
	if !ok {
		set = map[string]struct{}{}
		f.vgExtends[vg] = set
	}

	for _, pv := range pvs {
		set[pv] = struct{}{}
	}

	return f.vgExtendErr
}

func (f *fakeProvisioner) pvCreated() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	out := make([]string, 0, len(f.pvCreates))
	for d := range f.pvCreates {
		out = append(out, d)
	}

	sort.Strings(out)

	return out
}

func (f *fakeProvisioner) vgCreated() ([]string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	pvs, ok := f.vgCreates[testVGName]

	return append([]string(nil), pvs...), ok
}

func (f *fakeProvisioner) vgExtended() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	set := f.vgExtends[testVGName]
	out := make([]string, 0, len(set))

	for d := range set {
		out = append(out, d)
	}

	sort.Strings(out)

	return out
}

func (f *fakeProvisioner) setPVCreateError(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.pvCreateErr = err
}

func (f *fakeProvisioner) pvCreateCallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.pvCreateCalls
}

type LVMVolumeGroupReconcileSuite struct {
	ctest.DefaultSuite

	provisioner *fakeProvisioner
}

func (f *fakeProvisioner) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.pvCreates = map[string]struct{}{}
	f.vgCreates = map[string][]string{}
	f.vgExtends = map[string]map[string]struct{}{}
	f.pvCreateCalls = 0
	f.pvCreateErr = nil
	f.vgCreateErr = nil
	f.vgExtendErr = nil
}

func (suite *LVMVolumeGroupReconcileSuite) SetupTest() {
	suite.provisioner.reset()
	suite.DefaultSuite.SetupTest()
}

func (suite *LVMVolumeGroupReconcileSuite) createDiscovered(device, name string) {
	volume := blockres.NewDiscoveredVolume(blockres.NamespaceName, device)
	volume.TypedSpec().DevPath = device
	volume.TypedSpec().Name = name

	suite.Create(volume)
}

func (suite *LVMVolumeGroupReconcileSuite) createVGSpec(pvs ...string) {
	for _, device := range pvs {
		if device != "" {
			suite.createDiscovered(device, "")
		}
	}

	vg := storageres.NewLVMVolumeGroupSpec(storageres.NamespaceName, testVGName)
	vg.TypedSpec().Name = testVGName
	vg.TypedSpec().PhysicalVolumes = pvs

	suite.Create(vg)
}

func (suite *LVMVolumeGroupReconcileSuite) createPVStatus(id, device, vgName string) {
	pv := storageres.NewLVMPhysicalVolumeStatus(storageres.NamespaceName, id)
	pv.TypedSpec().Device = device
	pv.TypedSpec().VGName = vgName

	suite.Create(pv)
}

func (suite *LVMVolumeGroupReconcileSuite) createVGStatus() {
	vg := storageres.NewLVMVolumeGroupStatus(storageres.NamespaceName, testVGName)
	vg.TypedSpec().Name = testVGName

	suite.Create(vg)
}

func (suite *LVMVolumeGroupReconcileSuite) eventually(check func() bool) {
	suite.AssertWithin(2*time.Second, 50*time.Millisecond, func() error {
		if check() {
			return nil
		}

		return retry.ExpectedErrorf("provisioner state not yet reached")
	})
}

func (suite *LVMVolumeGroupReconcileSuite) TestCreatesPVsAndVGFromScratch() {
	suite.createVGSpec("/dev/nvme0n1", "/dev/nvme1n1")

	suite.eventually(func() bool {
		_, vgCreated := suite.provisioner.vgCreated()

		return vgCreated && len(suite.provisioner.pvCreated()) == 2
	})

	suite.Assert().Equal([]string{"/dev/nvme0n1", "/dev/nvme1n1"}, suite.provisioner.pvCreated())

	pvs, _ := suite.provisioner.vgCreated()
	suite.Assert().Equal([]string{"/dev/nvme0n1", "/dev/nvme1n1"}, pvs)
}

func (suite *LVMVolumeGroupReconcileSuite) TestSkipsPVCreateWhenAlreadyPV() {
	suite.createPVStatus("nvme0n1", "/dev/nvme0n1", "")
	suite.createVGSpec("/dev/nvme0n1", "/dev/nvme1n1")

	suite.eventually(func() bool {
		_, ok := suite.provisioner.vgCreated()

		return ok
	})

	suite.Assert().Equal([]string{"/dev/nvme1n1"}, suite.provisioner.pvCreated())
}

func (suite *LVMVolumeGroupReconcileSuite) TestExtendsExistingVG() {
	suite.createPVStatus("nvme0n1", "/dev/nvme0n1", testVGName)
	suite.createVGStatus()
	suite.createVGSpec("/dev/nvme0n1", "/dev/nvme1n1")

	suite.eventually(func() bool {
		return len(suite.provisioner.vgExtended()) > 0
	})

	suite.Assert().Equal([]string{"/dev/nvme1n1"}, suite.provisioner.vgExtended())
	suite.Assert().Equal([]string{"/dev/nvme1n1"}, suite.provisioner.pvCreated())

	_, vgCreated := suite.provisioner.vgCreated()
	suite.Assert().False(vgCreated, "vgcreate must not be called when VG already exists")
}

func (suite *LVMVolumeGroupReconcileSuite) TestNoOpWhenObservedMatchesDesired() {
	suite.createPVStatus("nvme0n1", "/dev/nvme0n1", testVGName)
	suite.createPVStatus("nvme1n1", "/dev/nvme1n1", testVGName)
	suite.createVGStatus()
	suite.createVGSpec("/dev/nvme0n1", "/dev/nvme1n1")

	// Give the controller a chance to react; expect zero mutations.
	time.Sleep(250 * time.Millisecond)

	suite.Assert().Empty(suite.provisioner.pvCreated())
	suite.Assert().Empty(suite.provisioner.vgExtended())

	_, vgCreated := suite.provisioner.vgCreated()
	suite.Assert().False(vgCreated)
}

// aliasedDevices returns n device paths and a symlink alias for each, mimicking
// /dev/dm-N (spec) vs /dev/mapper/<name> (LVM-reported status).
func (suite *LVMVolumeGroupReconcileSuite) aliasedDevices(n int) (devices, aliases []string) {
	dir := suite.T().TempDir()

	for i := range n {
		device := filepath.Join(dir, fmt.Sprintf("dm-%d", i))
		alias := filepath.Join(dir, fmt.Sprintf("luks2-%d", i))

		suite.Require().NoError(os.WriteFile(device, nil, 0o600))
		suite.Require().NoError(os.Symlink(device, alias))

		devices = append(devices, device)
		aliases = append(aliases, alias)
	}

	return devices, aliases
}

func (suite *LVMVolumeGroupReconcileSuite) TestNoOpWhenObservedUsesAliasPath() {
	devices, aliases := suite.aliasedDevices(1)

	suite.createPVStatus("luks2-0", aliases[0], testVGName)
	suite.createVGStatus()
	suite.createVGSpec(devices...)

	time.Sleep(250 * time.Millisecond)

	suite.Assert().Empty(suite.provisioner.pvCreated())
	suite.Assert().Empty(suite.provisioner.vgExtended())
}

func (suite *LVMVolumeGroupReconcileSuite) TestExtendsOnlyOrphansWhenObservedUsesAliasPath() {
	devices, aliases := suite.aliasedDevices(3)

	suite.createPVStatus("luks2-0", aliases[0], testVGName)
	suite.createPVStatus("luks2-1", aliases[1], "")
	suite.createPVStatus("luks2-2", aliases[2], "")
	suite.createVGStatus()
	suite.createVGSpec(devices...)

	suite.eventually(func() bool {
		return len(suite.provisioner.vgExtended()) > 0
	})

	suite.Assert().Equal(devices[1:], suite.provisioner.vgExtended())
	suite.Assert().Empty(suite.provisioner.pvCreated())
}

func (suite *LVMVolumeGroupReconcileSuite) TestRetriesTransientFailureWithoutNewEvent() {
	suite.provisioner.setPVCreateError(context.DeadlineExceeded)
	suite.createVGSpec("/dev/nvme0n1")

	suite.eventually(func() bool { return suite.provisioner.pvCreateCallCount() >= 1 })
	suite.provisioner.setPVCreateError(nil)

	// No resource event is emitted after backend recovery.
	suite.eventually(func() bool {
		_, ok := suite.provisioner.vgCreated()

		return ok
	})

	suite.Assert().GreaterOrEqual(suite.provisioner.pvCreateCallCount(), 2)
}

func (suite *LVMVolumeGroupReconcileSuite) TestPersistentFailureKeepsRetrying() {
	suite.provisioner.setPVCreateError(context.DeadlineExceeded)
	defer suite.provisioner.setPVCreateError(nil)

	suite.createVGSpec("/dev/nvme0n1")

	// A persistent operational error continues to retry without event input.
	suite.eventually(func() bool { return suite.provisioner.pvCreateCallCount() >= 3 })
}

func (suite *LVMVolumeGroupReconcileSuite) TestConfiguredMemberUnavailableWhileOtherVGProgresses() {
	// The blocked group has no current discovery; its old desired path alone is insufficient.
	vg := storageres.NewLVMVolumeGroupSpec(storageres.NamespaceName, testVGName)
	vg.TypedSpec().Name = testVGName
	vg.TypedSpec().PhysicalVolumes = []string{"/dev/blocked"}
	suite.Create(vg)

	other := storageres.NewLVMVolumeGroupSpec(storageres.NamespaceName, "vg-healthy")
	other.TypedSpec().Name = "vg-healthy"
	other.TypedSpec().PhysicalVolumes = []string{"/dev/healthy"}

	suite.createDiscovered("/dev/healthy", "")
	suite.Create(other)

	suite.eventually(func() bool {
		suite.provisioner.mu.Lock()
		defer suite.provisioner.mu.Unlock()

		_, ok := suite.provisioner.vgCreates["vg-healthy"]

		return ok
	})
	suite.Assert().NotContains(suite.provisioner.pvCreated(), "/dev/blocked")
	_, blocked := suite.provisioner.vgCreated()
	suite.Assert().False(blocked)
}

func (suite *LVMVolumeGroupReconcileSuite) TestUnavailableMemberBlocksWholeGroupAndRecovers() {
	suite.createDiscovered("/dev/first", "")

	vg := storageres.NewLVMVolumeGroupSpec(storageres.NamespaceName, testVGName)
	vg.TypedSpec().Name = testVGName
	vg.TypedSpec().PhysicalVolumes = []string{"/dev/first", "/dev/second"}
	suite.Create(vg)

	// A missing configured member must not initialize the healthy first PV.
	time.Sleep(150 * time.Millisecond)
	suite.Assert().Empty(suite.provisioner.pvCreated())
	_, premature := suite.provisioner.vgCreated()
	suite.Assert().False(premature)

	suite.createDiscovered("/dev/second", "")
	suite.eventually(func() bool {
		_, ok := suite.provisioner.vgCreated()

		return ok
	})
}

func (suite *LVMVolumeGroupReconcileSuite) TestExistingPVWithoutStatusIsNotReformatted() {
	suite.createDiscovered("/dev/pv", "lvm2-pv")

	vg := storageres.NewLVMVolumeGroupSpec(storageres.NamespaceName, testVGName)
	vg.TypedSpec().Name = testVGName
	vg.TypedSpec().PhysicalVolumes = []string{"/dev/pv"}
	suite.Create(vg)

	time.Sleep(150 * time.Millisecond)
	suite.Assert().Empty(suite.provisioner.pvCreated())
	_, created := suite.provisioner.vgCreated()
	suite.Assert().False(created)
}

func (suite *LVMVolumeGroupReconcileSuite) TestPartialVGBlocksExtension() {
	suite.createPVStatus("first", "/dev/first", testVGName)

	vg := storageres.NewLVMVolumeGroupStatus(storageres.NamespaceName, testVGName)
	vg.TypedSpec().Name = testVGName
	vg.TypedSpec().Partial = "partial"
	suite.Create(vg)
	suite.createVGSpec("/dev/first", "/dev/second")

	time.Sleep(150 * time.Millisecond)
	suite.Assert().Empty(suite.provisioner.pvCreated())
	suite.Assert().Empty(suite.provisioner.vgExtended())
}

func TestLVMVolumeGroupReconcileSuite(t *testing.T) {
	t.Parallel()

	provisioner := newFakeProvisioner()

	s := &LVMVolumeGroupReconcileSuite{provisioner: provisioner}

	s.DefaultSuite = ctest.DefaultSuite{
		Timeout: 5 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			suite.Require().NoError(suite.Runtime().RegisterController(&storagectrl.LVMVolumeGroupReconcileController{
				LVM:               provisioner,
				CheckAvailability: func(string) error { return nil },
			}))
		},
	}

	suite.Run(t, s)
}
