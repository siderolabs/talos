// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package storage_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/siderolabs/go-retry/retry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	storagectrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/storage"
	"github.com/siderolabs/talos/internal/pkg/md"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	storageres "github.com/siderolabs/talos/pkg/machinery/resources/storage"
)

// fakeMDProvisioner is an in-memory MDProvisioner. It records mutations as sets
// so the reconcile loop re-running on every event stays assertion-friendly: a
// member added twice (because the fake never mirrors the resulting on-disk
// state) still reads as a single add.
type fakeMDProvisioner struct {
	mu sync.Mutex

	// findByMember maps member device path -> md node; a missing entry yields
	// md.ErrNotFound, matching the real FindDeviceByMember contract.
	findByMember map[string]string
	// details maps md node -> Detail returned by DetailDevice.
	details      map[string]md.Detail
	detailMisses int
	// syncAction maps md node -> current sync action (default idle).
	syncAction map[string]md.SyncAction
	// syncActionErr maps md node -> error returned when reading its sync action.
	syncActionErr map[string]error
	// inSync maps md node -> in-sync members (default: every Detail member).
	inSync map[string][]string
	// arrays is returned by ListArrays, simulating every MD device present on the box.
	arrays []string

	// createNode is the node Create returns; createErr overrides success.
	createNode string
	createErr  error
	// createNodes overrides the default node for tests with independent arrays.
	createNodes map[string]string

	creates map[string]md.CreateOptions    // name -> requested array shape
	adds    map[string]map[string]struct{} // device -> added members
	grows   map[string]int                 // device -> target raid devices
}

func newFakeMDProvisioner() *fakeMDProvisioner {
	return &fakeMDProvisioner{
		findByMember:  map[string]string{},
		details:       map[string]md.Detail{},
		syncAction:    map[string]md.SyncAction{},
		syncActionErr: map[string]error{},
		inSync:        map[string][]string{},
		createNode:    "/dev/md0",
		createNodes:   map[string]string{},
		creates:       map[string]md.CreateOptions{},
		adds:          map[string]map[string]struct{}{},
		grows:         map[string]int{},
	}
}

func (f *fakeMDProvisioner) Create(_ context.Context, name string, opts md.CreateOptions) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, ok := f.creates[name]; !ok {
		recorded := opts
		recorded.Devices = append([]string(nil), opts.Devices...)
		f.creates[name] = recorded
	}

	node := f.createNode
	if override, ok := f.createNodes[name]; ok {
		node = override
	}

	if f.createErr != nil {
		return node, f.createErr
	}

	if _, ok := f.details[node]; !ok {
		f.details[node] = md.Detail{
			Level:       fmt.Sprintf("raid%d", opts.Level),
			RaidDevices: opts.RaidDevices,
			Members:     append([]string(nil), opts.Devices...),
			Name:        "talos:" + name,
			UUID:        "test-" + name,
			Metadata:    opts.Metadata,
		}
	}

	for _, member := range opts.Devices {
		f.findByMember[member] = node
	}

	return node, nil
}

func (f *fakeMDProvisioner) Add(_ context.Context, device string, members ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	set, ok := f.adds[device]
	if !ok {
		set = map[string]struct{}{}
		f.adds[device] = set
	}

	for _, m := range members {
		set[m] = struct{}{}
	}

	return nil
}

func (f *fakeMDProvisioner) Grow(_ context.Context, device string, raidDevices int) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.grows[device] = raidDevices

	return nil
}

func (f *fakeMDProvisioner) DetailDevice(_ context.Context, device string) (md.Detail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if d, ok := f.details[device]; ok {
		return d, nil
	}

	f.detailMisses++

	return md.Detail{}, md.ErrNotFound
}

func (f *fakeMDProvisioner) FindDeviceByMember(member string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if dev, ok := f.findByMember[member]; ok {
		return dev, nil
	}

	return "", md.ErrNotFound
}

func (f *fakeMDProvisioner) IsSyncing(device string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	a := f.syncAction[device]

	return a != "" && a != md.SyncActionIdle, nil
}

func (f *fakeMDProvisioner) ArrayStateForDevice(string) (string, error) {
	return "clean", nil
}

func (f *fakeMDProvisioner) ListArrays() ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.arrays...), nil
}

func (f *fakeMDProvisioner) SyncActionForDevice(device string) (md.SyncAction, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := f.syncActionErr[device]; err != nil {
		return "", err
	}

	if a, ok := f.syncAction[device]; ok {
		return a, nil
	}

	return md.SyncActionIdle, nil
}

func (f *fakeMDProvisioner) InSyncMembers(device string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if members, ok := f.inSync[device]; ok {
		return append([]string(nil), members...), nil
	}

	if d, ok := f.details[device]; ok {
		return append([]string(nil), d.Members...), nil
	}

	return nil, md.ErrNotFound
}

//nolint:unparam
func (f *fakeMDProvisioner) created(name string) ([]string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	opts, ok := f.creates[name]

	return append([]string(nil), opts.Devices...), ok
}

func (f *fakeMDProvisioner) added(device string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	out := make([]string, 0, len(f.adds[device]))
	for m := range f.adds[device] {
		out = append(out, m)
	}

	sort.Strings(out)

	return out
}

func (f *fakeMDProvisioner) grown(device string) (int, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	n, ok := f.grows[device]

	return n, ok
}

// with runs fn under the fake's lock, for tests that seed or inspect fixture
// state while the controller runtime is running.
func (f *fakeMDProvisioner) with(fn func(f *fakeMDProvisioner)) {
	f.mu.Lock()
	defer f.mu.Unlock()

	fn(f)
}

func (f *fakeMDProvisioner) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.findByMember = map[string]string{}
	f.details = map[string]md.Detail{}
	f.detailMisses = 0
	f.syncAction = map[string]md.SyncAction{}
	f.syncActionErr = map[string]error{}
	f.inSync = map[string][]string{}
	f.arrays = nil
	f.createNode = "/dev/md0"
	f.createErr = nil
	f.createNodes = map[string]string{}
	f.creates = map[string]md.CreateOptions{}
	f.adds = map[string]map[string]struct{}{}
	f.grows = map[string]int{}
}

type MDArrayReconcileSuite struct {
	ctest.DefaultSuite

	md *fakeMDProvisioner
}

func (suite *MDArrayReconcileSuite) SetupTest() {
	suite.md.reset()
	suite.DefaultSuite.SetupTest()
}

//nolint:unparam
func (suite *MDArrayReconcileSuite) createArraySpec(name, match string) {
	spec := storageres.NewMDArraySpec(storageres.NamespaceName, name)
	spec.TypedSpec().Level = storageres.MDLevelRAID1
	suite.Require().NoError(spec.TypedSpec().VolumeSelector.UnmarshalText([]byte(match)))

	suite.Create(spec)
}

func (suite *MDArrayReconcileSuite) eventually(check func() bool) {
	suite.AssertWithin(2*time.Second, 50*time.Millisecond, func() error {
		if check() {
			return nil
		}

		return retry.ExpectedErrorf("md provisioner state not yet reached")
	})
}

func (suite *MDArrayReconcileSuite) TestWaitsForEnoughMembers() {
	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")

	suite.createArraySpec("data", `disk.transport == "nvme"`)

	ctest.AssertResource(suite, "data", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.Equal(storageres.MDArrayPhaseWaiting, status.TypedSpec().Status)
		asrt.NotEmpty(status.TypedSpec().Error)
	})

	_, created := suite.md.created("data")
	suite.Assert().False(created, "create must not run below the minimum member count")
}

func (suite *MDArrayReconcileSuite) TestCreatesArrayFromScratch() {
	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")
	createDisk(&suite.DefaultSuite, "nvme1n1", "/dev/nvme1n1", "nvme")

	suite.createArraySpec("data", `disk.transport == "nvme"`)

	suite.eventually(func() bool {
		_, created := suite.md.created("data")

		return created
	})

	members, _ := suite.md.created("data")
	suite.Assert().Equal([]string{"/dev/nvme0n1", "/dev/nvme1n1"}, members)

	ctest.AssertResource(suite, "data", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.Equal(storageres.MDArrayPhaseReady, status.TypedSpec().Status)
		asrt.Equal(md.DevicePath("data"), status.TypedSpec().Device)
	})
}

func (suite *MDArrayReconcileSuite) TestExtendsExistingArray() {
	suite.md.with(func(f *fakeMDProvisioner) {
		f.findByMember["/dev/nvme0n1"] = "/dev/md0"
		f.details["/dev/md0"] = md.Detail{
			Level:       "raid1",
			RaidDevices: 2,
			Members:     []string{"/dev/nvme0n1", "/dev/nvme1n1"},
		}
	})

	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")
	createDisk(&suite.DefaultSuite, "nvme1n1", "/dev/nvme1n1", "nvme")
	createDisk(&suite.DefaultSuite, "nvme2n1", "/dev/nvme2n1", "nvme")

	suite.createArraySpec("data", `disk.transport == "nvme"`)

	suite.eventually(func() bool {
		_, grown := suite.md.grown("/dev/md0")

		return grown
	})

	suite.Assert().Equal([]string{"/dev/nvme2n1"}, suite.md.added("/dev/md0"))

	n, _ := suite.md.grown("/dev/md0")
	suite.Assert().Equal(3, n)

	_, created := suite.md.created("data")
	suite.Assert().False(created, "must extend the existing array, not create a new one")
}

func (suite *MDArrayReconcileSuite) TestNoOpWhenObservedMatchesDesired() {
	suite.md.with(func(f *fakeMDProvisioner) {
		f.findByMember["/dev/nvme0n1"] = "/dev/md0"
		f.details["/dev/md0"] = md.Detail{
			Level:       "raid1",
			RaidDevices: 2,
			Members:     []string{"/dev/nvme0n1", "/dev/nvme1n1"},
		}
	})

	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")
	createDisk(&suite.DefaultSuite, "nvme1n1", "/dev/nvme1n1", "nvme")

	suite.createArraySpec("data", `disk.transport == "nvme"`)

	ctest.AssertResource(suite, "data", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.Equal(storageres.MDArrayPhaseReady, status.TypedSpec().Status)
		asrt.Equal(2, status.TypedSpec().RaidDevices)
	})

	suite.Assert().Empty(suite.md.added("/dev/md0"))

	_, grown := suite.md.grown("/dev/md0")
	suite.Assert().False(grown)
}

func (suite *MDArrayReconcileSuite) TestRebuildingWhileSyncing() {
	suite.md.with(func(f *fakeMDProvisioner) {
		f.findByMember["/dev/nvme0n1"] = "/dev/md0"
		f.details["/dev/md0"] = md.Detail{
			Level:       "raid1",
			RaidDevices: 2,
			Members:     []string{"/dev/nvme0n1", "/dev/nvme1n1"},
		}
		f.syncAction["/dev/md0"] = md.SyncActionResync
	})

	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")
	createDisk(&suite.DefaultSuite, "nvme1n1", "/dev/nvme1n1", "nvme")
	createDisk(&suite.DefaultSuite, "nvme2n1", "/dev/nvme2n1", "nvme")

	suite.createArraySpec("data", `disk.transport == "nvme"`)

	ctest.AssertResource(suite, "data", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.Equal(storageres.MDArrayPhaseRebuilding, status.TypedSpec().Status)
	})

	suite.Assert().Empty(suite.md.added("/dev/md0"), "members must not be added while the array is syncing")
}

func (suite *MDArrayReconcileSuite) TestReportsSyncActionAsRebuilding() {
	suite.md.with(func(f *fakeMDProvisioner) {
		f.findByMember["/dev/nvme0n1"] = "/dev/md0"
		f.details["/dev/md0"] = md.Detail{
			Level:       "raid1",
			RaidDevices: 2,
			Members:     []string{"/dev/nvme0n1", "/dev/nvme1n1"},
		}
		f.syncAction["/dev/md0"] = md.SyncActionRecover
	})

	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")
	createDisk(&suite.DefaultSuite, "nvme1n1", "/dev/nvme1n1", "nvme")

	suite.createArraySpec("data", `disk.transport == "nvme"`)

	ctest.AssertResource(suite, "data", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.Equal(storageres.MDArrayPhaseRebuilding, status.TypedSpec().Status)
		asrt.Equal(string(md.SyncActionRecover), status.TypedSpec().SyncAction)
	})
}

func (suite *MDArrayReconcileSuite) seedIdleMirror() {
	suite.md.with(func(f *fakeMDProvisioner) {
		f.findByMember["/dev/nvme0n1"] = "/dev/md0"
		f.findByMember["/dev/nvme1n1"] = "/dev/md0"
		f.details["/dev/md0"] = md.Detail{
			Level:       "raid1",
			RaidDevices: 2,
			Members:     []string{"/dev/nvme0n1", "/dev/nvme1n1"},
		}
	})

	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")
	createDisk(&suite.DefaultSuite, "nvme1n1", "/dev/nvme1n1", "nvme")
}

// A failed member that stays enumerated still matches the selector, and the
// array is idle: only the member states reveal the lost redundancy.
func (suite *MDArrayReconcileSuite) TestIdleArrayWithFailedMemberIsDegraded() {
	suite.seedIdleMirror()
	suite.md.with(func(f *fakeMDProvisioner) {
		f.inSync["/dev/md0"] = []string{"/dev/nvme0n1"}
	})

	suite.createArraySpec("data", `disk.transport == "nvme"`)

	ctest.AssertResource(suite, "data", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		spec := status.TypedSpec()
		asrt.Equal(storageres.MDArrayPhaseDegraded, spec.Status)
		asrt.Equal(string(md.SyncActionIdle), spec.SyncAction)
		asrt.Equal([]string{"/dev/nvme0n1", "/dev/nvme1n1"}, spec.Members)
		asrt.Equal([]string{"/dev/nvme0n1"}, spec.InSyncMembers)
		asrt.Empty(spec.Error)
	})

	suite.Assert().Empty(suite.md.added("/dev/md0"), "an attached member must not be re-added")

	suite.md.with(func(f *fakeMDProvisioner) {
		delete(f.inSync, "/dev/md0")
	})
	suite.Create(storageres.NewMDRefreshRequest(storageres.NamespaceName, storageres.RefreshID))

	ctest.AssertResource(suite, "data", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.Equal(storageres.MDArrayPhaseReady, status.TypedSpec().Status)
		asrt.Equal([]string{"/dev/nvme0n1", "/dev/nvme1n1"}, status.TypedSpec().InSyncMembers)
	})
}

func (suite *MDArrayReconcileSuite) TestFailedHealthReadIsUnknown() {
	suite.seedIdleMirror()
	suite.md.with(func(f *fakeMDProvisioner) {
		f.syncActionErr["/dev/md0"] = errors.New("sysfs unavailable")
	})

	suite.createArraySpec("data", `disk.transport == "nvme"`)

	ctest.AssertResource(suite, "data", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		spec := status.TypedSpec()
		asrt.Equal(storageres.MDArrayPhaseUnknown, spec.Status)
		asrt.Contains(spec.Error, "read sync_action: sysfs unavailable")
		asrt.Empty(spec.SyncAction)
	})
}

func (suite *MDArrayReconcileSuite) TestWaitsForEncryptedMemberToBeOpened() {
	// mdadm must never write a superblock onto a volume's ciphertext: the member
	// is withheld until the volume reports the device it was opened as.
	createDisk(&suite.DefaultSuite, "vdb", "/dev/vdb", "virtio")
	createRawVolumePartition(&suite.DefaultSuite, "vdb1", "/dev/vdb1", "/dev/vdb", "r-mirror0")
	createPartition(&suite.DefaultSuite, "vdb2", "/dev/vdb2", "/dev/vdb", "r-mirror1")
	createVolumeStatus(
		&suite.DefaultSuite, "r-mirror1",
		block.VolumePhaseWaiting, block.EncryptionProviderNone,
		"/dev/vdb2", "",
	)

	suite.createArraySpec("data", `volume.partition_label.startsWith("r-mirror")`)

	ctest.AssertResource(suite, "data", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.Equal(storageres.MDArrayPhaseWaiting, status.TypedSpec().Status)
	})

	_, created := suite.md.created("data")
	suite.Assert().False(created, "create must not run while a member is still locked")

	// Once the volume is opened, the array is built on the opened device.
	ctest.UpdateWithConflicts(suite, block.NewVolumeStatus(block.NamespaceName, "r-mirror1"), func(vs *block.VolumeStatus) error {
		vs.TypedSpec().Phase = block.VolumePhaseReady
		vs.TypedSpec().EncryptionProvider = block.EncryptionProviderLUKS2
		vs.TypedSpec().MountLocation = "/dev/dm-0"

		return nil
	})

	suite.eventually(func() bool {
		_, created := suite.md.created("data")

		return created
	})

	members, _ := suite.md.created("data")
	suite.Assert().Equal([]string{"/dev/dm-0", "/dev/vdb1"}, members)
}

const (
	bootSerialSelector = `disk.serial == "BOOT-A" || disk.serial == "BOOT-B"`
	dataSerialSelector = `disk.serial == "DATA-A" || disk.serial == "DATA-B"`
	// Use nonexistent device names so even a privileged test run cannot trigger
	// a change event on an actual host MD array.
	bootTestDevice = "/dev/md-test-boot"
	dataTestDevice = "/dev/md-test-data"
)

type serialDiskFixture struct {
	device string
	serial string
}

func (suite *MDArrayReconcileSuite) createSerialDisks(disks ...serialDiskFixture) {
	for _, disk := range disks {
		createDiskWithSerial(&suite.DefaultSuite, filepath.Base(disk.device), disk.device, "virtio", disk.serial)
	}
}

func (suite *MDArrayReconcileSuite) createSerialMirrorSpecs() {
	for _, array := range []struct {
		name     string
		selector string
		metadata storageres.MDMetadata
	}{
		{"boot", bootSerialSelector, storageres.MDMetadata10},
		{"data", dataSerialSelector, storageres.MDMetadata12},
	} {
		spec := storageres.NewMDArraySpec(storageres.NamespaceName, array.name)
		spec.TypedSpec().Level = storageres.MDLevelRAID1
		spec.TypedSpec().Metadata = array.metadata
		suite.Require().NoError(spec.TypedSpec().VolumeSelector.UnmarshalText([]byte(array.selector)))
		suite.Create(spec)
	}
}

// observeSerialMirror changes only the simulated mdadm/sysfs observation. The
// production controller still decides whether to create, add, or grow an array.
func (suite *MDArrayReconcileSuite) observeSerialMirror(name, device string, members []string, action md.SyncAction) {
	suite.md.with(func(f *fakeMDProvisioner) {
		metadata := "1.0"
		if name == "data" {
			metadata = "1.2"
		}

		f.details[device] = md.Detail{
			Level:       "raid1",
			RaidDevices: 2,
			Members:     append([]string(nil), members...),
			Name:        "talos:" + name,
			UUID:        "test-" + name,
			Metadata:    metadata,
		}
		f.syncAction[device] = action

		for member, arrayDevice := range f.findByMember {
			if arrayDevice == device {
				delete(f.findByMember, member)
			}
		}

		for _, member := range members {
			f.findByMember[member] = device
		}
	})
}

func (suite *MDArrayReconcileSuite) assertSerialMirror(name string, members []string, phase storageres.MDArrayPhase, action md.SyncAction) {
	ctest.AssertResource(suite, name, func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		spec := status.TypedSpec()
		asrt.Equal(storageres.MDLevelRAID1, spec.Level)
		asrt.Equal(phase, spec.Status)
		asrt.ElementsMatch(members, spec.Members)
		asrt.Equal(2, spec.RaidDevices)
		asrt.Equal(md.DevicePath(name), spec.Device)
		asrt.Equal("talos:"+name, spec.Name)
		asrt.Equal("test-"+name, spec.UUID)
		asrt.Equal(string(action), spec.SyncAction)
		asrt.Empty(spec.Error)

		if name == "boot" {
			asrt.Equal("1.0", spec.Metadata)
		} else {
			asrt.Equal("1.2", spec.Metadata)
		}
	})
}

// assertNoSerialMirrorMutations checks every array, not just the expected name,
// so an unintended mutation of the other mirror or a decoy cannot pass.
func (suite *MDArrayReconcileSuite) assertNoSerialMirrorMutations() {
	suite.md.with(func(f *fakeMDProvisioner) {
		suite.Assert().Empty(f.creates)
		suite.Assert().Empty(f.adds)
		suite.Assert().Empty(f.grows)
	})
}

func (suite *MDArrayReconcileSuite) TestCreatesIndependentMirrorsByExactSerial() {
	suite.md.with(func(f *fakeMDProvisioner) {
		f.createNodes["boot"] = bootTestDevice
		f.createNodes["data"] = dataTestDevice
	})

	// All disks have the same transport. Discovery order, device order, serial
	// prefixes, and an absent serial must not broaden either exact selector.
	suite.createSerialDisks(
		serialDiskFixture{"/dev/vdf", "DATA-A"},
		serialDiskFixture{"/dev/vdb", "BOOT-B"},
		serialDiskFixture{"/dev/vdg", ""},
		serialDiskFixture{"/dev/vda", "BOOT-A-extra"},
		serialDiskFixture{"/dev/vdd", "BOOT-A"},
		serialDiskFixture{"/dev/vde", "data-a"},
		serialDiskFixture{"/dev/vdc", "DATA-B"},
	)
	suite.createSerialMirrorSpecs()

	suite.assertSerialMirror("boot", []string{"/dev/vdb", "/dev/vdd"}, storageres.MDArrayPhaseReady, md.SyncActionIdle)
	suite.assertSerialMirror("data", []string{"/dev/vdc", "/dev/vdf"}, storageres.MDArrayPhaseReady, md.SyncActionIdle)

	suite.md.with(func(f *fakeMDProvisioner) {
		suite.Assert().Equal(map[string]md.CreateOptions{
			"boot": {Level: 1, Metadata: "1.0", RaidDevices: 2, Devices: []string{"/dev/vdb", "/dev/vdd"}},
			"data": {Level: 1, Metadata: "1.2", RaidDevices: 2, Devices: []string{"/dev/vdc", "/dev/vdf"}},
		}, f.creates)
		suite.Assert().Empty(f.adds)
		suite.Assert().Empty(f.grows)
	})
}

func (suite *MDArrayReconcileSuite) TestSerialMirrorsIgnoreRenamedReorderedDevices() {
	// Model rediscovery after a cold boot: serials and MD identities persist,
	// but member paths and discovery order differ from the initial-create test.
	// This controller test does not boot a VM or simulate firmware behavior.
	suite.observeSerialMirror("boot", bootTestDevice, []string{"/dev/vdh", "/dev/vdc"}, md.SyncActionIdle)
	suite.observeSerialMirror("data", dataTestDevice, []string{"/dev/vdg", "/dev/vdb"}, md.SyncActionIdle)
	suite.createSerialDisks(
		serialDiskFixture{"/dev/vdh", "BOOT-B"},
		serialDiskFixture{"/dev/vdg", "DATA-B"},
		serialDiskFixture{"/dev/vdf", ""},
		serialDiskFixture{"/dev/vde", "DATA-A-extra"},
		serialDiskFixture{"/dev/vdc", "BOOT-A"},
		serialDiskFixture{"/dev/vdb", "DATA-A"},
		serialDiskFixture{"/dev/vda", "boot-a"},
	)
	suite.createSerialMirrorSpecs()

	suite.assertSerialMirror("boot", []string{"/dev/vdc", "/dev/vdh"}, storageres.MDArrayPhaseReady, md.SyncActionIdle)
	suite.assertSerialMirror("data", []string{"/dev/vdb", "/dev/vdg"}, storageres.MDArrayPhaseReady, md.SyncActionIdle)
	suite.assertNoSerialMirrorMutations()
}

func (suite *MDArrayReconcileSuite) assertIncompleteBootSerialSelection(secondSerial string, absent, existing bool) {
	// A healthy data mirror and prefix-matching decoy must never satisfy the
	// incomplete system selector, even when a system array already exists.
	suite.observeSerialMirror("data", dataTestDevice, []string{"/dev/vdc", "/dev/vdd"}, md.SyncActionIdle)

	if existing {
		suite.observeSerialMirror("boot", bootTestDevice, []string{"/dev/vda"}, md.SyncActionIdle)
	}

	suite.createSerialDisks(
		serialDiskFixture{"/dev/vda", "BOOT-A"},
		serialDiskFixture{"/dev/vdc", "DATA-A"},
		serialDiskFixture{"/dev/vdd", "DATA-B"},
		serialDiskFixture{"/dev/vde", "BOOT-B-extra"},
	)

	if !absent {
		suite.createSerialDisks(serialDiskFixture{"/dev/vdb", secondSerial})
	}

	suite.createSerialMirrorSpecs()

	ctest.AssertResource(suite, "boot", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.Equal(storageres.MDArrayPhaseWaiting, status.TypedSpec().Status)
		asrt.Equal([]string{"/dev/vda"}, status.TypedSpec().Members)
		asrt.Equal("waiting for enough member disks: matched 1, required 2", status.TypedSpec().Error)
	})
	suite.assertSerialMirror("data", []string{"/dev/vdc", "/dev/vdd"}, storageres.MDArrayPhaseReady, md.SyncActionIdle)
	suite.assertNoSerialMirrorMutations()
}

func (suite *MDArrayReconcileSuite) TestWrongSerialDoesNotCreate() {
	suite.assertIncompleteBootSerialSelection("WRONG", false, false)
}

func (suite *MDArrayReconcileSuite) TestMissingSerialDoesNotCreate() {
	suite.assertIncompleteBootSerialSelection("", false, false)
}

func (suite *MDArrayReconcileSuite) TestAbsentSerialMemberDoesNotCreate() {
	suite.assertIncompleteBootSerialSelection("", true, false)
}

func (suite *MDArrayReconcileSuite) TestWrongSerialDoesNotGrowExistingArray() {
	suite.assertIncompleteBootSerialSelection("WRONG", false, true)
}

func (suite *MDArrayReconcileSuite) TestMissingSerialDoesNotGrowExistingArray() {
	suite.assertIncompleteBootSerialSelection("", false, true)
}

func (suite *MDArrayReconcileSuite) TestAbsentSerialMemberDoesNotGrowExistingArray() {
	suite.assertIncompleteBootSerialSelection("", true, true)
}

func (suite *MDArrayReconcileSuite) TestTwoMemberSerialMirrorRejoinsWithoutGrowing() {
	suite.observeSerialMirror("boot", bootTestDevice, []string{"/dev/vda"}, md.SyncActionIdle)
	suite.observeSerialMirror("data", dataTestDevice, []string{"/dev/vdc", "/dev/vdd"}, md.SyncActionIdle)
	suite.createSerialDisks(
		serialDiskFixture{"/dev/vda", "BOOT-A"},
		serialDiskFixture{"/dev/vdb", "BOOT-B-extra"},
		serialDiskFixture{"/dev/vdc", "DATA-A"},
		serialDiskFixture{"/dev/vdd", "DATA-B"},
	)
	suite.createSerialMirrorSpecs()

	ctest.AssertResource(suite, "boot", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.Equal(storageres.MDArrayPhaseWaiting, status.TypedSpec().Status)
		asrt.Equal([]string{"/dev/vda"}, status.TypedSpec().Members)
	})
	suite.assertSerialMirror("data", []string{"/dev/vdc", "/dev/vdd"}, storageres.MDArrayPhaseReady, md.SyncActionIdle)
	suite.assertNoSerialMirrorMutations()

	// The returning member has a different device name; the old pathname now
	// belongs to a decoy. Only its exact serial may authorize the add operation.
	suite.createSerialDisks(serialDiskFixture{"/dev/vdf", "BOOT-B"})
	suite.eventually(func() bool {
		return len(suite.md.added(bootTestDevice)) > 0
	})

	// These are explicit fixture observations, not evidence of real resync.
	members := []string{"/dev/vda", "/dev/vdf"}
	suite.observeSerialMirror("boot", bootTestDevice, members, md.SyncActionRecover)

	refresh := storageres.NewMDRefreshRequest(storageres.NamespaceName, storageres.RefreshID)
	refresh.TypedSpec().Request = 1
	suite.Create(refresh)
	suite.assertSerialMirror("boot", members, storageres.MDArrayPhaseRebuilding, md.SyncActionRecover)

	suite.observeSerialMirror("boot", bootTestDevice, members, md.SyncActionIdle)
	ctest.UpdateWithConflicts(suite, refresh, func(request *storageres.MDRefreshRequest) error {
		request.TypedSpec().Request++

		return nil
	})
	suite.assertSerialMirror("boot", members, storageres.MDArrayPhaseReady, md.SyncActionIdle)
	suite.assertSerialMirror("data", []string{"/dev/vdc", "/dev/vdd"}, storageres.MDArrayPhaseReady, md.SyncActionIdle)

	suite.md.with(func(f *fakeMDProvisioner) {
		suite.Assert().Empty(f.creates, "rejoin must retain the original arrays")
		suite.Assert().Equal(map[string]map[string]struct{}{
			bootTestDevice: {"/dev/vdf": {}},
		}, f.adds)
		suite.Assert().Empty(f.grows, "rejoining a missing slot must retain two configured RAID devices")
	})
}

func (suite *MDArrayReconcileSuite) TestReportsUnmanagedDiscoveredArray() {
	suite.md.with(func(f *fakeMDProvisioner) {
		f.details["/dev/md127"] = md.Detail{
			Level:       "raid1",
			RaidDevices: 2,
			Members:     []string{"/dev/nvme0n1", "/dev/nvme1n1"},
			UUID:        "1234-uuid",
			Name:        "talos:boot",
		}
		f.arrays = []string{"/dev/md127"}
	})

	// no MDArraySpec exists for this array; creating an unrelated disk just gives the
	// controller an input event to react to.
	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")

	ctest.AssertResource(suite, "md-name-talos:boot", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.True(status.TypedSpec().Unmanaged)
		asrt.Equal("/dev/disk/by-id/md-name-talos:boot", status.TypedSpec().Device)
		asrt.Equal([]string{"/dev/nvme0n1", "/dev/nvme1n1"}, status.TypedSpec().Members)
		asrt.Equal(storageres.MDArrayPhaseReady, status.TypedSpec().Status)
	})

	_, created := suite.md.created("md127")
	suite.Assert().False(created, "an unmanaged array must never be provisioned")
	suite.Assert().Empty(suite.md.added("/dev/md127"), "an unmanaged array must never be reconciled")

	_, grown := suite.md.grown("/dev/md127")
	suite.Assert().False(grown, "an unmanaged array must never be grown")
}

func (suite *MDArrayReconcileSuite) TestSkipsUnmanagedArrayWithUnsupportedLevel() {
	suite.md.with(func(f *fakeMDProvisioner) {
		f.details["/dev/md127"] = md.Detail{
			Level:       "raid5",
			RaidDevices: 3,
			Members:     []string{"/dev/nvme0n1", "/dev/nvme1n1", "/dev/nvme2n1"},
		}
		f.arrays = []string{"/dev/md127"}
	})

	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")

	ctest.AssertNoResource[*storageres.MDArrayStatus](suite, "md127")
}

func (suite *MDArrayReconcileSuite) TestSkipsUnmanagedArrayWithUnknownLevel() {
	suite.md.with(func(f *fakeMDProvisioner) {
		f.details["/dev/md127"] = md.Detail{Name: "talos:boot", UUID: "1234-uuid"}
		f.arrays = []string{"/dev/md127"}
	})

	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")

	ctest.AssertNoResource[*storageres.MDArrayStatus](suite, "md-name-talos:boot")
}

func (suite *MDArrayReconcileSuite) TestUnmanagedArrayFallsBackToUUID() {
	suite.md.with(func(f *fakeMDProvisioner) {
		f.details["/dev/md127"] = md.Detail{Level: "raid1", UUID: "aaaa:bbbb:cccc:dddd", Members: []string{"/dev/nvme0n1"}}
		f.arrays = []string{"/dev/md127"}
	})

	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")

	ctest.AssertResource(suite, "md-uuid-aaaa:bbbb:cccc:dddd", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.Equal("/dev/disk/by-id/md-uuid-aaaa:bbbb:cccc:dddd", status.TypedSpec().Device)
	})
}

func (suite *MDArrayReconcileSuite) TestDegradedManagedArrayWaitingForMembersIsNotUnmanaged() {
	// only one member disk is present: the spec waits, but the kernel already assembled the degraded array.
	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")

	suite.md.with(func(f *fakeMDProvisioner) {
		f.details["/dev/md127"] = md.Detail{Level: "raid1", Name: "talos:data", UUID: "1234-uuid", Members: []string{"/dev/nvme0n1"}}
		f.arrays = []string{"/dev/md127"}
	})

	suite.createArraySpec("data", `disk.transport == "nvme"`)

	ctest.AssertResource(suite, "data", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.False(status.TypedSpec().Unmanaged)
		asrt.Equal(storageres.MDArrayPhaseWaiting, status.TypedSpec().Status)
	})

	ctest.AssertNoResource[*storageres.MDArrayStatus](suite, "md-name-talos:data")
}

func (suite *MDArrayReconcileSuite) TestDegradedForeignNamedArrayWaitingForMembersIsNotUnmanaged() {
	// the array was stamped by another tool (different homehost), so only its member disk ties it to the spec.
	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")

	suite.md.with(func(f *fakeMDProvisioner) {
		f.details["/dev/md127"] = md.Detail{Level: "raid1", Name: "installer:boot", UUID: "1234-uuid", Members: []string{"/dev/nvme0n1"}}
		f.findByMember["/dev/nvme0n1"] = "/dev/md127"
		f.arrays = []string{"/dev/md127"}
	})

	suite.createArraySpec("data", `disk.transport == "nvme"`)

	ctest.AssertResource(suite, "data", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.Equal(storageres.MDArrayPhaseWaiting, status.TypedSpec().Status)
	})

	ctest.AssertNoResource[*storageres.MDArrayStatus](suite, "md-name-installer:boot")
}

func (suite *MDArrayReconcileSuite) TestUnmanagedArrayNotSuppressedBySpecNameCollision() {
	// spec "md127" resolves to /dev/md0; the unrelated pre-existing /dev/md127 must still be reported.
	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")
	createDisk(&suite.DefaultSuite, "nvme1n1", "/dev/nvme1n1", "nvme")

	suite.md.with(func(f *fakeMDProvisioner) {
		f.details["/dev/md127"] = md.Detail{Level: "raid1", Name: "other:boot", UUID: "1234-uuid"}
		f.arrays = []string{"/dev/md0", "/dev/md127"}
	})

	suite.createArraySpec("md127", `disk.transport == "nvme"`)

	ctest.AssertResource(suite, "md-name-other:boot", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.True(status.TypedSpec().Unmanaged)
	})

	ctest.AssertResource(suite, "md127", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.False(status.TypedSpec().Unmanaged)
	})
}

func (suite *MDArrayReconcileSuite) TestUnmanagedDetailFailureDoesNotStarveHealthyOrKeepRemoved() {
	suite.md.with(func(f *fakeMDProvisioner) {
		f.arrays = []string{"/dev/md120", "/dev/md121", "/dev/md122"}
		for i, dev := range f.arrays {
			member := fmt.Sprintf("/dev/test-member-%d", i)
			f.details[dev] = md.Detail{Level: "raid1", Name: fmt.Sprintf("talos:test%d", i), UUID: fmt.Sprintf("test-uuid-%d", i), Members: []string{member}}
			f.findByMember[member] = dev
		}
	})

	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")

	for _, id := range []string{"md-name-talos:test0", "md-name-talos:test1", "md-name-talos:test2"} {
		ctest.AssertResource(suite, id, func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
			asrt.True(status.TypedSpec().Unmanaged)
		})
	}

	suite.md.with(func(f *fakeMDProvisioner) {
		delete(f.details, "/dev/md120")
		f.arrays = []string{"/dev/md120", "/dev/md121", "/dev/md123"}
		f.details["/dev/md123"] = md.Detail{Level: "raid1", Name: "talos:new", UUID: "new-uuid", Members: []string{"/dev/test-member-new"}}
	})

	refresh := storageres.NewMDRefreshRequest(storageres.NamespaceName, storageres.RefreshID)
	suite.Create(refresh)
	ctest.AssertResource(suite, "md-name-talos:new", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.True(status.TypedSpec().Unmanaged)
	})
	ctest.AssertResource(suite, "md-name-talos:test0", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.True(status.TypedSpec().Unmanaged)
	})
	ctest.AssertNoResource[*storageres.MDArrayStatus](suite, "md-name-talos:test2")
}

func (suite *MDArrayReconcileSuite) TestUnmanagedDetailFailurePreservesStatus() {
	suite.md.with(func(f *fakeMDProvisioner) {
		f.details["/dev/md127"] = md.Detail{
			Level: "raid1", Name: "talos:boot", UUID: "1234-uuid", Members: []string{"/dev/nvme0n1"},
		}
		f.arrays = []string{"/dev/md127"}
	})
	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")
	ctest.AssertResource(suite, "md-name-talos:boot", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.True(status.TypedSpec().Unmanaged)
	})

	suite.md.with(func(f *fakeMDProvisioner) {
		delete(f.details, "/dev/md127")
		f.findByMember["/dev/nvme0n1"] = "/dev/md127"
	})

	refresh := storageres.NewMDRefreshRequest(storageres.NamespaceName, storageres.RefreshID)
	suite.Create(refresh)
	suite.eventually(func() bool {
		misses := 0

		suite.md.with(func(f *fakeMDProvisioner) { misses = f.detailMisses })

		return misses > 0
	})
	ctest.AssertResource(suite, "md-name-talos:boot", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.True(status.TypedSpec().Unmanaged)
	})
}

func (suite *MDArrayReconcileSuite) TestSkipsUnmanagedArrayNotYetQueryable() {
	// "/dev/md127" is present per ListArrays but has no matching entry in details, so
	// DetailDevice fails, e.g. an array udev hasn't run yet.
	suite.md.with(func(f *fakeMDProvisioner) {
		f.arrays = []string{"/dev/md127"}
	})

	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")

	ctest.AssertNoResource[*storageres.MDArrayStatus](suite, "md127")
}

func (suite *MDArrayReconcileSuite) TestManagedArrayIsNotReportedUnmanaged() {
	createDisk(&suite.DefaultSuite, "nvme0n1", "/dev/nvme0n1", "nvme")
	createDisk(&suite.DefaultSuite, "nvme1n1", "/dev/nvme1n1", "nvme")

	suite.md.with(func(f *fakeMDProvisioner) {
		f.arrays = []string{f.createNode}
	})

	suite.createArraySpec("data", `disk.transport == "nvme"`)

	ctest.AssertResource(suite, "data", func(status *storageres.MDArrayStatus, asrt *assert.Assertions) {
		asrt.False(status.TypedSpec().Unmanaged)
		asrt.Equal(storageres.MDArrayPhaseReady, status.TypedSpec().Status)
	})

	ctest.AssertNoResource[*storageres.MDArrayStatus](suite, "md0")
}

func TestMDArrayReconcileSuite(t *testing.T) {
	t.Parallel()

	provisioner := newFakeMDProvisioner()

	s := &MDArrayReconcileSuite{md: provisioner}

	s.DefaultSuite = ctest.DefaultSuite{
		Timeout: 5 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			suite.Require().NoError(suite.Runtime().RegisterController(&storagectrl.MDArrayReconcileController{
				State: suite.State(),
				MD:    provisioner,
			}))
		},
	}

	suite.Run(t, s)
}
