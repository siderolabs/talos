// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package storage_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	storagectrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/storage"
	"github.com/siderolabs/talos/internal/pkg/lvm"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	storageres "github.com/siderolabs/talos/pkg/machinery/resources/storage"
)

// fakeScanner returns canned vgs/pvs/lvs results for LVMScanController tests.
type fakeScanner struct {
	mu    sync.Mutex
	calls [][]string

	vgs      []lvm.VG
	pvs      []lvm.PV
	lvs      []lvm.LV
	afterVGS func()
}

func (f *fakeScanner) VGS(_ context.Context, opts lvm.VGSOptions) ([]lvm.VG, error) {
	f.mu.Lock()
	f.calls = append(f.calls, opts.Devices)
	result := append([]lvm.VG(nil), f.vgs...)
	after := f.afterVGS
	f.mu.Unlock()

	if after != nil {
		after()
	}

	return result, nil
}

func (f *fakeScanner) PVS(_ context.Context, opts lvm.PVSOptions) ([]lvm.PV, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, opts.Devices)

	return append([]lvm.PV(nil), f.pvs...), nil
}

func (f *fakeScanner) LVS(_ context.Context, opts lvm.LVSOptions) ([]lvm.LV, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, opts.Devices)

	return append([]lvm.LV(nil), f.lvs...), nil
}

func (f *fakeScanner) set(vgs []lvm.VG, pvs []lvm.PV, lvs []lvm.LV) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = nil
	f.afterVGS = nil
	f.vgs, f.pvs, f.lvs = vgs, pvs, lvs
}

type LVMScanSuite struct {
	ctest.DefaultSuite

	scanner     *fakeScanner
	unavailable sync.Map
}

func (suite *LVMScanSuite) SetupTest() {
	suite.scanner.set(nil, nil, nil)
	suite.unavailable = sync.Map{}
	suite.DefaultSuite.SetupTest()
}

func (suite *LVMScanSuite) TestUnavailablePVRetainsVGAndRecovers() {
	suite.discover("sda1", "lvm2-pv")
	suite.discover("dm-0", "lvm2-pv")
	suite.discover("vdb", "lvm2-pv")
	suite.scanner.set([]lvm.VG{{Name: "spanned", UUID: "old", PVCount: "2"}},
		[]lvm.PV{{Device: "/dev/sda1", VGName: "spanned", UUID: "a"}, {Device: "/dev/dm-0", VGName: "spanned", UUID: "b"}}, nil)
	suite.bumpRefresh(1)
	ctest.AssertResource(suite, "dm-0", func(*storageres.LVMPhysicalVolumeStatus, *assert.Assertions) {})

	suite.unavailable.Store("/dev/dm-0", true)
	suite.scanner.set([]lvm.VG{{Name: "spanned", UUID: "partial", PVCount: "1"}, {Name: "other", UUID: "fresh", PVCount: "1"}},
		[]lvm.PV{{Device: "/dev/sda1", VGName: "spanned", UUID: "a"}, {Device: "/dev/vdb", VGName: "other", UUID: "c"}}, nil)
	suite.bumpRefresh(2)
	ctest.AssertResource(suite, "spanned", func(vg *storageres.LVMVolumeGroupStatus, asrt *assert.Assertions) {
		asrt.Equal("old", vg.TypedSpec().UUID)
		asrt.Equal("partial", vg.TypedSpec().Partial)
	})
	ctest.AssertResource(suite, "other", func(vg *storageres.LVMVolumeGroupStatus, asrt *assert.Assertions) {
		asrt.Equal("fresh", vg.TypedSpec().UUID)
	})
	ctest.AssertResource(suite, "dm-0", func(*storageres.LVMPhysicalVolumeStatus, *assert.Assertions) {})
	suite.scanner.mu.Lock()
	for _, devices := range suite.scanner.calls {
		suite.NotContains(devices, "/dev/dm-0")
	}
	suite.scanner.mu.Unlock()

	suite.unavailable.Store("/dev/dm-0", false)
	suite.scanner.set([]lvm.VG{{Name: "spanned", UUID: "recovered", PVCount: "2"}},
		[]lvm.PV{{Device: "/dev/sda1", VGName: "spanned", UUID: "a"}, {Device: "/dev/dm-0", VGName: "spanned", UUID: "b"}}, nil)
	suite.bumpRefresh(3)
	ctest.AssertResource(suite, "spanned", func(vg *storageres.LVMVolumeGroupStatus, asrt *assert.Assertions) {
		asrt.Equal("recovered", vg.TypedSpec().UUID)
	})
}

func (suite *LVMScanSuite) TestAliasOfEligiblePVDoesNotProtectUnrelatedVG() {
	root := suite.T().TempDir()
	device := filepath.Join(root, "device")
	suite.Require().NoError(os.WriteFile(device, nil, 0o600))

	alias := filepath.Join(root, "alias")
	suite.Require().NoError(os.Symlink(device, alias))

	dv := suite.discover("alias-pv", "lvm2-pv")
	ctest.UpdateWithConflicts(suite, dv, func(volume *block.DiscoveredVolume) error {
		volume.TypedSpec().DevPath = device

		return nil
	})
	suite.discover("dm-0", "lvm2-pv")
	suite.unavailable.Store("/dev/dm-0", true)
	suite.scanner.set(
		[]lvm.VG{{Name: "local", UUID: "fresh", PVCount: "1"}},
		[]lvm.PV{{Device: alias, VGName: "local", UUID: "same-pv"}}, nil,
	)
	suite.bumpRefresh(1)
	ctest.AssertResource(suite, "local", func(vg *storageres.LVMVolumeGroupStatus, asrt *assert.Assertions) {
		asrt.Equal("fresh", vg.TypedSpec().UUID)
	})

	suite.scanner.set(
		[]lvm.VG{{Name: "local", UUID: "updated", PVCount: "1"}},
		[]lvm.PV{{Device: alias, VGName: "local", UUID: "same-pv"}}, nil,
	)
	suite.bumpRefresh(2)
	ctest.AssertResource(suite, "local", func(vg *storageres.LVMVolumeGroupStatus, asrt *assert.Assertions) {
		asrt.Equal("updated", vg.TypedSpec().UUID)
		asrt.Empty(vg.TypedSpec().Partial)
	})
}

func (suite *LVMScanSuite) TestOldAliasDoesNotMarkCurrentVGPartial() {
	root := suite.T().TempDir()
	device := filepath.Join(root, "device")
	suite.Require().NoError(os.WriteFile(device, nil, 0o600))

	alias := filepath.Join(root, "alias")
	suite.Require().NoError(os.Symlink(device, alias))

	volume := suite.discover("alias-pv", "lvm2-pv")
	ctest.UpdateWithConflicts(suite, volume, func(v *block.DiscoveredVolume) error {
		v.TypedSpec().DevPath = device

		return nil
	})
	suite.scanner.set(
		[]lvm.VG{{Name: "local", UUID: "old", PVCount: "1"}},
		[]lvm.PV{{Device: alias, VGName: "local", UUID: "pv"}}, nil,
	)
	suite.bumpRefresh(1)
	ctest.AssertResource(suite, "local", func(vg *storageres.LVMVolumeGroupStatus, asrt *assert.Assertions) {
		asrt.Equal("old", vg.TypedSpec().UUID)
	})
	suite.discover("dm-0", "lvm2-pv")
	suite.unavailable.Store("/dev/dm-0", true)
	suite.scanner.set(
		[]lvm.VG{{Name: "local", UUID: "new", PVCount: "1"}},
		[]lvm.PV{{Device: device, VGName: "local", UUID: "pv"}}, nil,
	)
	suite.bumpRefresh(2)
	ctest.AssertResource(suite, "local", func(vg *storageres.LVMVolumeGroupStatus, asrt *assert.Assertions) {
		asrt.Equal("new", vg.TypedSpec().UUID)
		asrt.Empty(vg.TypedSpec().Partial)
	})
}

func (suite *LVMScanSuite) TestAliasCandidatesAndReportRowsCountOnce() {
	root := suite.T().TempDir()
	device := filepath.Join(root, "device")
	suite.Require().NoError(os.WriteFile(device, nil, 0o600))

	alias := filepath.Join(root, "alias")
	suite.Require().NoError(os.Symlink(device, alias))

	for _, entry := range []struct{ id, path string }{{"primary", device}, {"alias", alias}} {
		volume := suite.discover(entry.id, "lvm2-pv")
		ctest.UpdateWithConflicts(suite, volume, func(v *block.DiscoveredVolume) error {
			v.TypedSpec().DevPath = entry.path

			return nil
		})
	}

	suite.discover("dm-0", "lvm2-pv")
	suite.unavailable.Store("/dev/dm-0", true)
	suite.scanner.set(
		[]lvm.VG{{Name: "local", UUID: "unique", PVCount: "1"}},
		[]lvm.PV{
			{Device: device, VGName: "local", UUID: "same-pv"},
			{Device: alias, VGName: "local", UUID: "same-pv"},
		}, nil,
	)
	suite.bumpRefresh(1)
	ctest.AssertResource(suite, "local", func(vg *storageres.LVMVolumeGroupStatus, asrt *assert.Assertions) {
		asrt.Equal("unique", vg.TypedSpec().UUID)
	})
	suite.Require().Eventually(func() bool {
		suite.scanner.mu.Lock()
		defer suite.scanner.mu.Unlock()

		return len(suite.scanner.calls) >= 3
	}, 2*time.Second, 10*time.Millisecond)
	suite.scanner.mu.Lock()
	defer suite.scanner.mu.Unlock()

	suite.Require().NotEmpty(suite.scanner.calls)

	for _, devices := range suite.scanner.calls {
		suite.Len(devices, 1, "aliases must not duplicate --devices entries")
	}
}

func (suite *LVMScanSuite) TestColdUnavailablePVDoesNotPublishIncompleteVG() {
	suite.discover("sda1", "lvm2-pv")
	suite.discover("dm-0", "lvm2-pv")
	suite.unavailable.Store("/dev/dm-0", true)
	suite.scanner.set([]lvm.VG{{Name: "spanned", PVCount: "2"}},
		[]lvm.PV{{Device: "/dev/sda1", VGName: "spanned", UUID: "a"}}, nil)
	suite.bumpRefresh(1)
	ctest.AssertNoResource[*storageres.LVMVolumeGroupStatus](suite, "spanned")
}

func (suite *LVMScanSuite) TestUnavailablePVRecoversWithoutNewRefreshRequest() {
	suite.discover("dm-0", "lvm2-pv")
	suite.unavailable.Store("/dev/dm-0", true)
	suite.scanner.set([]lvm.VG{{Name: "vg0", UUID: "recovered"}}, nil, nil)
	suite.bumpRefresh(1)
	suite.Require().Eventually(func() bool {
		suite.scanner.mu.Lock()
		defer suite.scanner.mu.Unlock()

		return len(suite.scanner.calls) == 0
	}, 100*time.Millisecond, 10*time.Millisecond)
	suite.unavailable.Store("/dev/dm-0", false)
	ctest.AssertResource(suite, "vg0", func(vg *storageres.LVMVolumeGroupStatus, asrt *assert.Assertions) {
		asrt.Equal("recovered", vg.TypedSpec().UUID)
	})
}

func (suite *LVMScanSuite) TestPartialReportPublishesIndependentVG() {
	suite.discover("dm-0", "lvm2-pv")
	suite.discover("vdb", "lvm2-pv")
	suite.unavailable.Store("/dev/dm-0", true)
	suite.scanner.set(
		[]lvm.VG{{Name: "local", UUID: "independent", PVCount: "1"}},
		[]lvm.PV{{Device: "/dev/vdb", VGName: "local", UUID: "pv-local"}}, nil,
	)
	suite.bumpRefresh(1)
	ctest.AssertResource(suite, "local", func(vg *storageres.LVMVolumeGroupStatus, asrt *assert.Assertions) {
		asrt.Equal("independent", vg.TypedSpec().UUID)
	})
	suite.scanner.mu.Lock()
	defer suite.scanner.mu.Unlock()

	for _, devices := range suite.scanner.calls {
		suite.ElementsMatch([]string{"/dev/vdb"}, devices)
	}
}

func (suite *LVMScanSuite) TestLossDuringReportDoesNotPublishStaleResult() {
	suite.discover("dm-0", "lvm2-pv")
	suite.scanner.set([]lvm.VG{{Name: "vg0", UUID: "old"}}, nil, nil)
	suite.bumpRefresh(1)
	ctest.AssertResource(suite, "vg0", func(*storageres.LVMVolumeGroupStatus, *assert.Assertions) {})
	suite.scanner.set([]lvm.VG{{Name: "vg0", UUID: "stale"}}, nil, nil)
	suite.scanner.mu.Lock()
	suite.scanner.afterVGS = func() { suite.unavailable.Store("/dev/dm-0", true) }
	suite.scanner.mu.Unlock()
	suite.bumpRefresh(2)
	ctest.AssertResource(suite, "vg0", func(vg *storageres.LVMVolumeGroupStatus, asrt *assert.Assertions) {
		asrt.Equal("old", vg.TypedSpec().UUID)
		asrt.Equal("partial", vg.TypedSpec().Partial)
	})
}

func (suite *LVMScanSuite) discover(id, name string) *block.DiscoveredVolume {
	volume := block.NewDiscoveredVolume(block.NamespaceName, id)
	volume.TypedSpec().DevPath = "/dev/" + id
	volume.TypedSpec().Name = name
	suite.Create(volume)

	return volume
}

func (suite *LVMScanSuite) bumpRefresh(req int) {
	r := storageres.NewLVMRefreshRequest(storageres.NamespaceName, storageres.RefreshID)
	r.TypedSpec().Request = req

	if existing, err := ctest.Get[*storageres.LVMRefreshRequest](suite, r.Metadata()); err == nil {
		ctest.UpdateWithConflicts(suite, existing, func(rr *storageres.LVMRefreshRequest) error {
			rr.TypedSpec().Request = req

			return nil
		})

		return
	}

	suite.Create(r)
}

func (suite *LVMScanSuite) TestEmitsStatusesFromScanResults() {
	const (
		vgUUID = "00000000-1111-2222-3333-df43c2bf3a03"
		pvUUID = "00000000-1111-2222-3333-6d201dd0c475"
		lvUUID = "00000000-1111-2222-3333-61a88916eddf"
	)

	suite.discover("sda1", "lvm2-pv")
	suite.discover("dm-0", "lvm2-pv")
	suite.discover("sda", "gpt")
	suite.discover("sdb", "xfs")
	suite.discover("sdc", "")
	suite.discover("drbd1000", "lvm2-pv")
	suite.discover("nbd0", "lvm2-pv")
	suite.discover("rbd0", "lvm2-pv")
	suite.discover("zd0", "lvm2-pv")

	suite.scanner.set(
		[]lvm.VG{{Name: "vg0", UUID: vgUUID, Size: "1000"}},
		[]lvm.PV{{Device: "/dev/sda1", VGName: "vg0", UUID: pvUUID, Size: "500"}},
		[]lvm.LV{{Path: "/dev/vg0/data", FullName: "vg0/data", Name: "data", VGName: "vg0", UUID: lvUUID, Size: "200"}},
	)

	suite.bumpRefresh(1)

	ctest.AssertResource(suite, "vg0", func(vg *storageres.LVMVolumeGroupStatus, asrt *assert.Assertions) {
		asrt.Equal(vgUUID, vg.TypedSpec().UUID)
	})

	ctest.AssertResource(suite, "sda1", func(pv *storageres.LVMPhysicalVolumeStatus, asrt *assert.Assertions) {
		asrt.Equal("/dev/sda1", pv.TypedSpec().Device)
		asrt.Equal("vg0", pv.TypedSpec().VGName)
		asrt.Equal(pvUUID, pv.TypedSpec().UUID)
	})

	ctest.AssertResource(suite, "vg0-data", func(lv *storageres.LVMLogicalVolumeStatus, asrt *assert.Assertions) {
		asrt.Equal("vg0/data", lv.TypedSpec().FullName)
		asrt.Equal("vg0", lv.TypedSpec().VGName)
		asrt.Equal(lvUUID, lv.TypedSpec().UUID)
	})

	suite.scanner.mu.Lock()
	defer suite.scanner.mu.Unlock()

	suite.Require().Len(suite.scanner.calls, 3)

	for _, devices := range suite.scanner.calls {
		suite.ElementsMatch([]string{"/dev/sda1", "/dev/dm-0"}, devices)
	}
}

func (suite *LVMScanSuite) TestFiltersOrphanPVsWithEmptyUUID() {
	// `pvs -a` reports every block device; non-PV rows come back with an
	// empty UUID and must not produce resources.
	const orphanPVUUID = "00000000-1111-2222-3333-dbad2ea86b86"

	suite.discover("sdb1", "lvm2-pv")
	suite.scanner.set(
		nil,
		[]lvm.PV{
			{Device: "/dev/sda", VGName: "", UUID: ""},
			{Device: "/dev/sdb1", VGName: "", UUID: orphanPVUUID},
		},
		nil,
	)

	suite.bumpRefresh(1)

	ctest.AssertResource(suite, "sdb1", func(pv *storageres.LVMPhysicalVolumeStatus, asrt *assert.Assertions) {
		asrt.Equal(orphanPVUUID, pv.TypedSpec().UUID)
	})

	ctest.AssertNoResource[*storageres.LVMPhysicalVolumeStatus](suite, "sda")
}

func (suite *LVMScanSuite) TestStaleResourcesAreCleanedUp() {
	pv := suite.discover("sda1", "lvm2-pv")
	suite.scanner.set(
		[]lvm.VG{{Name: "vg0", UUID: "00000000-1111-2222-3333-a9a231487d2c"}},
		nil,
		nil,
	)

	suite.bumpRefresh(1)

	ctest.AssertResource(suite, "vg0", func(*storageres.LVMVolumeGroupStatus, *assert.Assertions) {})

	suite.discover("nbd0p1", "lvm2-pv")
	suite.Destroy(pv)

	suite.bumpRefresh(2)

	ctest.AssertNoResource[*storageres.LVMVolumeGroupStatus](suite, "vg0")

	suite.scanner.mu.Lock()
	defer suite.scanner.mu.Unlock()

	suite.Len(suite.scanner.calls, 3)
}

func TestLVMScanSuite(t *testing.T) {
	t.Parallel()

	scanner := &fakeScanner{}

	s := &LVMScanSuite{scanner: scanner}

	s.DefaultSuite = ctest.DefaultSuite{
		Timeout: 5 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			suite.Require().NoError(suite.Runtime().RegisterController(&storagectrl.LVMScanController{
				LVM:           scanner,
				RetryInterval: 20 * time.Millisecond,
				CheckAvailability: func(path string) error {
					unavailable, _ := s.unavailable.Load(path)
					if unavailable == true {
						return errors.New("unavailable")
					}

					return nil
				},
			}))
		},
	}

	suite.Run(t, s)
}
