// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_api

package hypervisor

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/google/uuid"
	"github.com/opencontainers/go-digest"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"

	machineapi "github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/client"
	hypervisorcfg "github.com/siderolabs/talos/pkg/machinery/config/types/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/hypervisorhelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
)

// CDROMSuite verifies CD-ROMs provisioned from content libraries.
type CDROMSuite struct{ LibvirtSuite }

// SuiteName implements base.NamedSuite.
func (suite *CDROMSuite) SuiteName() string { return "hypervisor.CDROMSuite" }

// isoName is the library file the cdrom tests attach. Its contents are not a real ISO: nothing
// boots it, and the domain only has to name it.
const isoName = "install.iso"

// contentLibraryControllerName mirrors the controller whose mount requests are keyed by its name.
const contentLibraryControllerName = "hypervisor.ContentLibraryController"

// TestCDROMFromContentLibrary attaches an independent pool copy of a library object.
func (suite *CDROMSuite) TestCDROMFromContentLibrary() {
	suite.requireContentLibrarySupport()

	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(suite.ctx, node)

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})

	library, libraryPath := provisionContentLibrary(&suite.APISuite, nodeCtx, node)
	pool, poolPath := suite.provisionContentLibraryPool(nodeCtx, node, library)

	contents := []byte("talos integration cdrom")
	_, err := suite.Client.ContentLibraryUpload(nodeCtx, library, isoName, "", bytes.NewReader(contents))
	suite.Require().NoError(err)

	name := "vm-cdrom-" + uuid.NewString()

	doc := hypervisorcfg.NewVirtualMachineConfigV1Alpha1()
	doc.MetaName = name
	doc.PowerStateConfig = hypervisorhelpers.PowerStateRunning
	doc.FirmwareConfig.FirmwareType = suite.guestArch(node).firmware
	doc.CPUConfig.CPUCount = 1
	doc.MemoryConfig.MemorySize = meta.MustByteSize("128MiB")
	installDisk := hypervisorcfg.VirtualMachineDisk{
		DiskName:      "install",
		DiskPool:      pool,
		DiskType:      hypervisorhelpers.VirtualMachineDiskTypeCDROM,
		DiskBootOrder: 1,
		ProvisionConfig: hypervisorcfg.VirtualMachineDiskProvision{
			FromImageConfig: &hypervisorcfg.VirtualMachineDiskFromImage{
				ImageLibrary: library,
				ImageFile:    isoName,
				// Pinned, so the node is made to hash the file rather than take it on trust.
				ImageDigest: digest.FromBytes(contents).String(),
			},
		},
	}
	doc.DisksConfig = []hypervisorcfg.VirtualMachineDisk{installDisk}

	// Register cleanup before applying configuration: a failed apply can still leave a guest
	// behind. Do not reuse the test's expiring context.
	suite.T().Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		suite.RemoveMachineConfigDocumentsByName(client.WithNode(ctx, node), hypervisorcfg.VirtualMachineConfigKind, name)
	})

	suite.PatchMachineConfig(nodeCtx, doc)

	var source string

	rtestutils.AssertResources(nodeCtx, suite.T(), suite.Client.State(), []string{diskStatusID(name, installDisk)},
		func(status *hypervisor.VirtualMachineDiskStatus, asrt *assert.Assertions) {
			asrt.True(status.TypedSpec().Phase == hypervisor.VirtualMachineDiskPhaseReady, "error: %q", status.TypedSpec().Error)
			source = status.TypedSpec().SourcePath
			asrt.Equal(filepath.Join(poolPath, status.TypedSpec().Volume), source)
			asrt.NotContains(source, libraryPath+"/objects/")
			asrt.Equal("raw", status.TypedSpec().Format)
			asrt.True(status.TypedSpec().ReadOnly)
		},
	)

	rtestutils.AssertResource(nodeCtx, suite.T(), suite.Client.State(), name,
		func(spec *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
			asrt.Contains(spec.TypedSpec().DomainXML, `device="cdrom"`)
			asrt.Contains(spec.TypedSpec().DomainXML, `<source file="`+source+`">`)
			asrt.Contains(spec.TypedSpec().DomainXML, `<readonly>`)
		},
	)

	suite.assertRunningTransientDomainWithDevices(node, name, 1, 1, 0)

	// Removing the disk takes its status with it, and leaves the guest running without it.
	//
	// Deleted with a selector rather than by reapplying the document without it: disks merge by
	// name, and an empty list is omitted from a patch altogether, so neither expresses a removal.
	doc.DisksConfig = nil

	suite.PatchMachineConfig(nodeCtx, map[string]any{
		"apiVersion": "v1alpha1",
		"kind":       hypervisorcfg.VirtualMachineConfigKind,
		"name":       name,
		"disks": []any{
			map[string]any{"name": "install", "$patch": "delete"},
		},
	})

	rtestutils.AssertNoResource[*hypervisor.VirtualMachineDiskStatus](nodeCtx, suite.T(), suite.Client.State(),
		diskStatusID(name, installDisk))
	suite.assertRunningTransientDomain(node, name, 1)

	suite.RemoveMachineConfigDocumentsByName(nodeCtx, hypervisorcfg.VirtualMachineConfigKind, name)
	suite.assertNoDomain(node, name)
}

// TestLargeCDROMFromContentLibrary starts a guest whose cdrom is a pinned library file larger than 2 GiB.
func (suite *CDROMSuite) TestLargeCDROMFromContentLibrary() {
	suite.requireContentLibrarySupport()

	if testing.Short() {
		suite.T().Skip("skipping the multi-gigabyte upload in short mode")
	}

	const size = 2<<30 + 1<<20

	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(suite.ctx, node)

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})

	library, _ := provisionContentLibrary(&suite.APISuite, nodeCtx, node)
	pool, _ := suite.provisionContentLibraryPool(nodeCtx, node, library)

	response, err := suite.Client.ContentLibraryUpload(nodeCtx, library, isoName, "", io.LimitReader(zeros{}, size))
	suite.Require().NoError(err)

	name := "vm-large-cdrom-" + uuid.NewString()

	doc := hypervisorcfg.NewVirtualMachineConfigV1Alpha1()
	doc.MetaName = name
	doc.PowerStateConfig = hypervisorhelpers.PowerStateRunning
	doc.FirmwareConfig.FirmwareType = suite.guestArch(node).firmware
	doc.CPUConfig.CPUCount = 1
	doc.MemoryConfig.MemorySize = meta.MustByteSize("128MiB")
	doc.DisksConfig = []hypervisorcfg.VirtualMachineDisk{{
		DiskName: "install",
		DiskPool: pool,
		DiskType: hypervisorhelpers.VirtualMachineDiskTypeCDROM,
		ProvisionConfig: hypervisorcfg.VirtualMachineDiskProvision{
			FromImageConfig: &hypervisorcfg.VirtualMachineDiskFromImage{
				ImageLibrary: library,
				ImageFile:    isoName,
				// Pinned: the hash of the whole file is what made the start slow.
				ImageDigest: response.GetDigests().GetSha256(),
			},
		},
	}}

	suite.T().Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		suite.RemoveMachineConfigDocumentsByName(client.WithNode(ctx, node), hypervisorcfg.VirtualMachineConfigKind, name)
	})

	suite.PatchMachineConfig(nodeCtx, doc)
	suite.assertRunningTransientDomainWithDevices(node, name, 1, 1, 0)
}

// zeros is an endless reader of zero bytes.
type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)

	return len(p), nil
}

// TestEmptyCDROM runs a guest with an empty cdrom: no pool, no library, no source.
func (suite *CDROMSuite) TestEmptyCDROM() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(suite.ctx, node)

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})

	name := "vm-empty-cdrom-" + uuid.NewString()
	emptyDisk := emptyCDROMDisk("spare")

	doc := suite.cdromVirtualMachine(node, name, emptyDisk)

	suite.T().Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		suite.RemoveMachineConfigDocumentsByName(client.WithNode(ctx, node), hypervisorcfg.VirtualMachineConfigKind, name)
	})

	suite.PatchMachineConfig(nodeCtx, doc)

	suite.assertEmptyCDROMReady(nodeCtx, name, emptyDisk)
	suite.assertRunningTransientDomainWithDevices(node, name, 1, 1, 0)

	suite.RemoveMachineConfigDocumentsByName(nodeCtx, hypervisorcfg.VirtualMachineConfigKind, name)
	rtestutils.AssertNoResource[*hypervisor.VirtualMachineDiskStatus](nodeCtx, suite.T(), suite.Client.State(),
		diskStatusID(name, emptyDisk))
	suite.assertNoDomain(node, name)
}

// TestCDROMSwapsBetweenEmptyAndLoaded loads media into an empty drive and ejects it again. Each
// swap replaces the disk status. The guest is stopped around each swap: it runs firmware only, which
// keeps the tray locked, so an in-place change would never apply. The Alpine hotplug tests cover that.
func (suite *CDROMSuite) TestCDROMSwapsBetweenEmptyAndLoaded() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	suite.requireContentLibrarySupport()

	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(suite.ctx, node)

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})

	library, _ := provisionContentLibrary(&suite.APISuite, nodeCtx, node)
	pool, poolPath := suite.provisionContentLibraryPool(nodeCtx, node, library)

	_, err := suite.Client.ContentLibraryUpload(nodeCtx, library, isoName, "", bytes.NewReader([]byte("talos swapped cdrom")))
	suite.Require().NoError(err)

	name := "vm-cdrom-swap-" + uuid.NewString()
	emptyDisk := emptyCDROMDisk("install")
	loadedDisk := emptyDisk
	loadedDisk.DiskPool = pool
	loadedDisk.ProvisionConfig = hypervisorcfg.VirtualMachineDiskProvision{
		FromImageConfig: &hypervisorcfg.VirtualMachineDiskFromImage{
			ImageLibrary: library,
			ImageFile:    isoName,
		},
	}

	suite.T().Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		suite.RemoveMachineConfigDocumentsByName(client.WithNode(ctx, node), hypervisorcfg.VirtualMachineConfigKind, name)
	})

	suite.PatchMachineConfig(nodeCtx, suite.cdromVirtualMachine(node, name, emptyDisk))
	suite.assertEmptyCDROMReady(nodeCtx, name, emptyDisk)
	suite.assertRunningTransientDomainWithDevices(node, name, 1, 1, 0)

	suite.swapCDROM(nodeCtx, node, name, loadedDisk)

	rtestutils.AssertResources(nodeCtx, suite.T(), suite.Client.State(), []string{diskStatusID(name, loadedDisk)},
		func(status *hypervisor.VirtualMachineDiskStatus, asrt *assert.Assertions) {
			asrt.True(status.TypedSpec().Phase == hypervisor.VirtualMachineDiskPhaseReady, "error: %q", status.TypedSpec().Error)
			asrt.Equal(filepath.Join(poolPath, status.TypedSpec().Volume), status.TypedSpec().SourcePath)
		},
	)
	rtestutils.AssertNoResource[*hypervisor.VirtualMachineDiskStatus](nodeCtx, suite.T(), suite.Client.State(),
		diskStatusID(name, emptyDisk))
	suite.assertRunningTransientDomainWithDevices(node, name, 1, 1, 0)
	suite.Require().Contains(suite.runVirsh(node, "domblklist", name), poolPath)

	suite.swapCDROM(nodeCtx, node, name, emptyDisk)

	suite.assertEmptyCDROMReady(nodeCtx, name, emptyDisk)
	rtestutils.AssertNoResource[*hypervisor.VirtualMachineDiskStatus](nodeCtx, suite.T(), suite.Client.State(),
		diskStatusID(name, loadedDisk))
	suite.assertRunningTransientDomainWithDevices(node, name, 1, 1, 0)
	suite.Require().NotContains(suite.runVirsh(node, "domblklist", name), poolPath)

	suite.RemoveMachineConfigDocumentsByName(nodeCtx, hypervisorcfg.VirtualMachineConfigKind, name)
	suite.assertNoDomain(node, name)
}

// emptyCDROMDisk is a cdrom drive with no medium.
func emptyCDROMDisk(name string) hypervisorcfg.VirtualMachineDisk {
	return hypervisorcfg.VirtualMachineDisk{
		DiskName: name,
		DiskType: hypervisorhelpers.VirtualMachineDiskTypeCDROM,
		ProvisionConfig: hypervisorcfg.VirtualMachineDiskProvision{
			BlankConfig: &hypervisorcfg.VirtualMachineDiskBlank{},
		},
	}
}

// cdromVirtualMachine is a minimal running guest with the given disks.
func (suite *CDROMSuite) cdromVirtualMachine(node, name string, disks ...hypervisorcfg.VirtualMachineDisk) *hypervisorcfg.VirtualMachineConfigV1Alpha1 {
	doc := hypervisorcfg.NewVirtualMachineConfigV1Alpha1()
	doc.MetaName = name
	doc.PowerStateConfig = hypervisorhelpers.PowerStateRunning
	doc.FirmwareConfig.FirmwareType = suite.guestArch(node).firmware
	doc.CPUConfig.CPUCount = 1
	doc.MemoryConfig.MemorySize = meta.MustByteSize("128MiB")
	doc.DisksConfig = disks

	return doc
}

// swapCDROM stops the guest, replaces a disk in one apply and starts the guest again. Disks merge by
// name, so the old one is deleted first: merging would keep its pool and provisioning source.
func (suite *CDROMSuite) swapCDROM(nodeCtx context.Context, node, name string, disk hypervisorcfg.VirtualMachineDisk) {
	stopped := suite.cdromVirtualMachine(node, name, disk)
	stopped.PowerStateConfig = hypervisorhelpers.PowerStateStopped

	suite.PatchMachineConfig(nodeCtx,
		map[string]any{
			"apiVersion": "v1alpha1",
			"kind":       hypervisorcfg.VirtualMachineConfigKind,
			"name":       name,
			"disks": []any{
				map[string]any{"name": disk.DiskName, "$patch": "delete"},
			},
		},
		stopped,
	)
	suite.assertStoppedDomain(nodeCtx, node, name)

	suite.PatchMachineConfig(nodeCtx, suite.cdromVirtualMachine(node, name, disk))
}

// assertEmptyCDROMReady waits for an empty drive's status and its sourceless domain definition.
func (suite *CDROMSuite) assertEmptyCDROMReady(nodeCtx context.Context, name string, disk hypervisorcfg.VirtualMachineDisk) {
	rtestutils.AssertResources(nodeCtx, suite.T(), suite.Client.State(), []string{diskStatusID(name, disk)},
		func(status *hypervisor.VirtualMachineDiskStatus, asrt *assert.Assertions) {
			asrt.True(status.TypedSpec().Phase == hypervisor.VirtualMachineDiskPhaseReady, "error: %q", status.TypedSpec().Error)
			asrt.Empty(status.TypedSpec().SourcePath)
			asrt.Empty(status.TypedSpec().Pool)
			asrt.Equal("raw", status.TypedSpec().Format)
			asrt.True(status.TypedSpec().ReadOnly)
		},
	)

	rtestutils.AssertResource(nodeCtx, suite.T(), suite.Client.State(), name,
		func(spec *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
			asrt.Contains(spec.TypedSpec().DomainXML, `device="cdrom"`)
			asrt.NotContains(spec.TypedSpec().DomainXML, `<source file=`)
		},
	)
}

// TestCDROMWaitsForItsImage covers a cdrom naming a file the library does not hold: the disk says
// why, and no domain is defined until the image shows up.
func (suite *CDROMSuite) TestCDROMWaitsForItsImage() {
	suite.requireContentLibrarySupport()

	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(suite.ctx, node)

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})

	library, _ := provisionContentLibrary(&suite.APISuite, nodeCtx, node)
	pool, _ := suite.provisionContentLibraryPool(nodeCtx, node, library)

	name := "vm-absent-" + uuid.NewString()

	doc := hypervisorcfg.NewVirtualMachineConfigV1Alpha1()
	doc.MetaName = name
	doc.PowerStateConfig = hypervisorhelpers.PowerStateRunning
	doc.FirmwareConfig.FirmwareType = suite.guestArch(node).firmware
	doc.CPUConfig.CPUCount = 1
	doc.MemoryConfig.MemorySize = meta.MustByteSize("128MiB")
	doc.DisksConfig = []hypervisorcfg.VirtualMachineDisk{
		{
			DiskName: "install",
			DiskPool: pool,
			DiskType: hypervisorhelpers.VirtualMachineDiskTypeCDROM,
			ProvisionConfig: hypervisorcfg.VirtualMachineDiskProvision{
				FromImageConfig: &hypervisorcfg.VirtualMachineDiskFromImage{
					ImageLibrary: library,
					ImageFile:    isoName,
				},
			},
		},
	}

	suite.T().Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		suite.RemoveMachineConfigDocumentsByName(client.WithNode(ctx, node), hypervisorcfg.VirtualMachineConfigKind, name)
	})

	suite.PatchMachineConfig(nodeCtx, doc)

	rtestutils.AssertResources(nodeCtx, suite.T(), suite.Client.State(), []string{diskStatusID(name, doc.DisksConfig[0])},
		func(status *hypervisor.VirtualMachineDiskStatus, asrt *assert.Assertions) {
			asrt.False(status.TypedSpec().Phase == hypervisor.VirtualMachineDiskPhaseReady)
			asrt.Contains(status.TypedSpec().Error, isoName)
		},
	)

	rtestutils.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](nodeCtx, suite.T(), suite.Client.State(), name)
	suite.assertNoDomain(node, name)

	_, err := suite.Client.ContentLibraryUpload(nodeCtx, library, isoName, "", bytes.NewReader([]byte("late arrival")))
	suite.Require().NoError(err)

	suite.assertRunningTransientDomainWithDevices(node, name, 1, 1, 0)
}

// TestCDROMFromTalosISO covers the same path as TestCDROMFromContentLibrary, but with a real Talos
// ISO rather than a few bytes standing in for one: a hundreds-of-megabytes image uploaded through
// the streaming API, hashed on the way in, hashed again when the disk resolves, and opened by QEMU.
//
// It asserts provisioning only. Nothing here waits for the guest to boot: observing that needs a
// serial console history or guest networking, neither of which exists yet.
func (suite *CDROMSuite) TestCDROMFromTalosISO() {
	suite.requireContentLibrarySupport()

	if suite.HypervisorTalosISOPath == "" {
		suite.T().Skip("skipping as -talos.hypervisor.talos-iso is not set")
	}

	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(suite.ctx, node)

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})

	library, libraryPath := provisionContentLibrary(&suite.APISuite, nodeCtx, node)
	pool, poolPath := suite.provisionContentLibraryPool(nodeCtx, node, library)

	info, err := os.Stat(suite.HypervisorTalosISOPath)
	suite.Require().NoError(err)

	dgst := suite.digestOfISO()

	suite.T().Logf("uploading %s (%d bytes, %s) into content library %q", suite.HypervisorTalosISOPath, info.Size(), dgst, library)

	iso, err := os.Open(suite.HypervisorTalosISOPath)
	suite.Require().NoError(err)

	defer iso.Close() //nolint:errcheck

	started := time.Now()

	// The digest is declared, so the node verifies what it received before committing it.
	_, err = suite.Client.ContentLibraryUpload(nodeCtx, library, isoName, dgst.String(), iso)
	suite.Require().NoError(err)

	suite.T().Logf("upload took %s", time.Since(started).Round(time.Millisecond))

	name := "vm-talos-iso-" + uuid.NewString()

	doc := hypervisorcfg.NewVirtualMachineConfigV1Alpha1()
	doc.MetaName = name
	doc.PowerStateConfig = hypervisorhelpers.PowerStateRunning
	doc.FirmwareConfig.FirmwareType = suite.guestArch(node).firmware
	doc.CPUConfig.CPUCount = 1
	doc.MemoryConfig.MemorySize = meta.MustByteSize("512MiB")
	doc.DisksConfig = []hypervisorcfg.VirtualMachineDisk{
		{
			DiskName:      "install",
			DiskPool:      pool,
			DiskType:      hypervisorhelpers.VirtualMachineDiskTypeCDROM,
			DiskBootOrder: 1,
			ProvisionConfig: hypervisorcfg.VirtualMachineDiskProvision{
				FromImageConfig: &hypervisorcfg.VirtualMachineDiskFromImage{
					ImageLibrary: library,
					ImageFile:    isoName,
					// Pinned on a real image: this is the hash the disk controller re-runs over
					// hundreds of megabytes on every resolution.
					ImageDigest: dgst.String(),
				},
			},
		},
	}

	suite.T().Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		suite.RemoveMachineConfigDocumentsByName(client.WithNode(ctx, node), hypervisorcfg.VirtualMachineConfigKind, name)
	})

	suite.PatchMachineConfig(nodeCtx, doc)

	rtestutils.AssertResources(nodeCtx, suite.T(), suite.Client.State(), []string{diskStatusID(name, doc.DisksConfig[0])},
		func(status *hypervisor.VirtualMachineDiskStatus, asrt *assert.Assertions) {
			asrt.True(status.TypedSpec().Phase == hypervisor.VirtualMachineDiskPhaseReady, "error: %q", status.TypedSpec().Error)
			asrt.Equal(filepath.Join(poolPath, status.TypedSpec().Volume), status.TypedSpec().SourcePath)
			asrt.NotEqual(contentLibraryObjectPath(libraryPath, dgst), status.TypedSpec().SourcePath)
		},
	)

	// libvirt refuses to start a domain whose backing file it cannot open, so a running domain is
	// what proves QEMU reached the pool copy and its labels.
	suite.assertRunningTransientDomainWithDevices(node, name, 1, 1, 0)

	// QEMU opens only the independent pool copy.
	blocks := suite.runVirsh(node, "domblklist", name, "--details")
	suite.Require().Contains(blocks, poolPath)
	suite.Require().NotContains(blocks, contentLibraryObjectPath(libraryPath, dgst))

	suite.RemoveMachineConfigDocumentsByName(nodeCtx, hypervisorcfg.VirtualMachineConfigKind, name)
	suite.assertNoDomain(node, name)
}

// TestCDROMImageIsHeldWhileAttached checks pool-copy lifetime, alias independence and identity changes.
func (suite *CDROMSuite) TestCDROMImageIsHeldWhileAttached() {
	suite.requireContentLibrarySupport()

	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(suite.ctx, node)

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})

	library, libraryPath := provisionContentLibrary(&suite.APISuite, nodeCtx, node)
	pool, poolPath := suite.provisionContentLibraryPool(nodeCtx, node, library)

	const replacementISO = "replacement.iso"

	_, err := suite.Client.ContentLibraryUpload(nodeCtx, library, isoName, "", bytes.NewReader([]byte("talos first cdrom")))
	suite.Require().NoError(err)

	_, err = suite.Client.ContentLibraryUpload(nodeCtx, library, replacementISO, "", bytes.NewReader([]byte("talos second cdrom")))
	suite.Require().NoError(err)

	name := "vm-swap-" + uuid.NewString()

	installDisk := hypervisorcfg.VirtualMachineDisk{
		DiskName:      "install",
		DiskPool:      pool,
		DiskType:      hypervisorhelpers.VirtualMachineDiskTypeCDROM,
		DiskBootOrder: 1,
		ProvisionConfig: hypervisorcfg.VirtualMachineDiskProvision{
			FromImageConfig: &hypervisorcfg.VirtualMachineDiskFromImage{
				ImageLibrary: library,
				ImageFile:    isoName,
			},
		},
	}

	doc := hypervisorcfg.NewVirtualMachineConfigV1Alpha1()
	doc.MetaName = name
	doc.PowerStateConfig = hypervisorhelpers.PowerStateRunning
	doc.FirmwareConfig.FirmwareType = suite.guestArch(node).firmware
	doc.CPUConfig.CPUCount = 1
	doc.MemoryConfig.MemorySize = meta.MustByteSize("128MiB")
	doc.DisksConfig = []hypervisorcfg.VirtualMachineDisk{installDisk}

	suite.T().Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		suite.RemoveMachineConfigDocumentsByName(client.WithNode(ctx, node), hypervisorcfg.VirtualMachineConfigKind, name)
	})

	suite.PatchMachineConfig(nodeCtx, doc)

	rtestutils.AssertResources(nodeCtx, suite.T(), suite.Client.State(), []string{diskStatusID(name, installDisk)},
		func(status *hypervisor.VirtualMachineDiskStatus, asrt *assert.Assertions) {
			asrt.True(status.TypedSpec().Phase == hypervisor.VirtualMachineDiskPhaseReady, "error: %q", status.TypedSpec().Error)
			asrt.Equal(filepath.Join(poolPath, status.TypedSpec().Volume), status.TypedSpec().SourcePath)
			asrt.NotContains(status.TypedSpec().SourcePath, libraryPath+"/objects/")
		},
	)

	suite.assertRunningTransientDomainWithDevices(node, name, 1, 1, 0)

	// Existing aliases remain create-only, but deleting one cannot invalidate a pool copy.
	_, err = suite.Client.ContentLibraryUpload(nodeCtx, library, isoName, "", bytes.NewReader([]byte("talos overwritten")))
	suite.Require().Equal(codes.AlreadyExists, grpcstatus.Code(err))
	_, err = suite.Client.ContentLibraryService().Delete(nodeCtx, &machineapi.ContentLibraryServiceDeleteRequest{
		LibraryId: library,
		Target:    &machineapi.ContentLibraryServiceDeleteRequest_Name{Name: isoName},
	})
	suite.Require().NoError(err)
	suite.assertRunningTransientDomainWithDevices(node, name, 1, 1, 0)
	_, err = suite.Client.ContentLibraryUpload(nodeCtx, library, isoName, "", bytes.NewReader([]byte("talos overwritten")))
	suite.Require().NoError(err)
	suite.assertRunningTransientDomainWithDevices(node, name, 1, 1, 0)

	swappedDisk := installDisk
	swappedDisk.ProvisionConfig.FromImageConfig = &hypervisorcfg.VirtualMachineDiskFromImage{
		ImageLibrary: library,
		ImageFile:    replacementISO,
	}

	doc.DisksConfig = []hypervisorcfg.VirtualMachineDisk{swappedDisk}
	suite.PatchMachineConfig(nodeCtx, doc)

	rtestutils.AssertResources(nodeCtx, suite.T(), suite.Client.State(), []string{diskStatusID(name, swappedDisk)},
		func(status *hypervisor.VirtualMachineDiskStatus, asrt *assert.Assertions) {
			asrt.True(status.TypedSpec().Phase == hypervisor.VirtualMachineDiskPhaseReady, "error: %q", status.TypedSpec().Error)
			asrt.Equal(filepath.Join(poolPath, status.TypedSpec().Volume), status.TypedSpec().SourcePath)
			asrt.NotContains(status.TypedSpec().SourcePath, libraryPath+"/objects/")
		},
	)

	// The status of the previous image is a resource of its own, and it goes once the domain has
	// been redefined without it.
	rtestutils.AssertNoResource[*hypervisor.VirtualMachineDiskStatus](nodeCtx, suite.T(), suite.Client.State(),
		diskStatusID(name, installDisk))

	suite.assertRunningTransientDomainWithDevices(node, name, 1, 1, 0)

	blocks := suite.runVirsh(node, "domblklist", name, "--details")
	suite.Require().Contains(blocks, poolPath)
	suite.Require().NotContains(blocks, libraryPath+"/objects/")

	// Nothing reads the first image any more, so it may go.
	_, err = suite.Client.ContentLibraryService().Delete(nodeCtx, &machineapi.ContentLibraryServiceDeleteRequest{
		LibraryId: library,
		Target:    &machineapi.ContentLibraryServiceDeleteRequest_Name{Name: isoName},
	})
	suite.Require().NoError(err)

	// Stopping releases the name hold, but does not permit overwrite. Reuse requires an explicit delete.
	doc.PowerStateConfig = hypervisorhelpers.PowerStateStopped
	suite.PatchMachineConfig(nodeCtx, doc)
	suite.assertNoDomain(node, name)

	_, err = suite.Client.ContentLibraryUpload(nodeCtx, library, replacementISO, "", bytes.NewReader([]byte("talos replaced")))
	suite.Require().Equal(codes.AlreadyExists, grpcstatus.Code(err))
	_, err = suite.Client.ContentLibraryService().Delete(nodeCtx, &machineapi.ContentLibraryServiceDeleteRequest{
		LibraryId: library,
		Target:    &machineapi.ContentLibraryServiceDeleteRequest_Name{Name: replacementISO},
	})
	suite.Require().NoError(err)
	_, err = suite.Client.ContentLibraryUpload(nodeCtx, library, replacementISO, "", bytes.NewReader([]byte("talos replaced")))
	suite.Require().NoError(err)

	// Which is the other half of the bargain: an image the operator may replace is one a guest must
	// not be handed on the strength of what it hashed to before. Pinning what the file used to be
	// now names contents the library no longer holds.
	pinnedDisk := swappedDisk
	pinnedDisk.ProvisionConfig.FromImageConfig = &hypervisorcfg.VirtualMachineDiskFromImage{
		ImageLibrary: library,
		ImageFile:    replacementISO,
		ImageDigest:  digest.FromBytes([]byte("talos second cdrom")).String(),
	}

	doc.DisksConfig = []hypervisorcfg.VirtualMachineDisk{pinnedDisk}
	doc.PowerStateConfig = hypervisorhelpers.PowerStateRunning
	suite.PatchMachineConfig(nodeCtx, doc)

	rtestutils.AssertResources(nodeCtx, suite.T(), suite.Client.State(), []string{diskStatusID(name, pinnedDisk)},
		func(status *hypervisor.VirtualMachineDiskStatus, asrt *assert.Assertions) {
			asrt.False(status.TypedSpec().Phase == hypervisor.VirtualMachineDiskPhaseReady)
			asrt.Contains(status.TypedSpec().Error, "digest mismatch")
		},
	)

	// No guest comes up on bytes nothing vouches for.
	suite.assertNoDomain(node, name)

	doc.DisksConfig = []hypervisorcfg.VirtualMachineDisk{swappedDisk}
	doc.PowerStateConfig = hypervisorhelpers.PowerStateStopped
	suite.PatchMachineConfig(nodeCtx, doc)

	_, err = suite.Client.ContentLibraryService().Delete(nodeCtx, &machineapi.ContentLibraryServiceDeleteRequest{
		LibraryId: library,
		Target:    &machineapi.ContentLibraryServiceDeleteRequest_Name{Name: replacementISO},
	})
	suite.Require().NoError(err)

	suite.RemoveMachineConfigDocumentsByName(nodeCtx, hypervisorcfg.VirtualMachineConfigKind, name)
	suite.assertNoDomain(node, name)
}

// TestContentLibraryIsReleasedWithItsGuest covers the far end of the same chain: a guest reading an
// image out of a library's mount holds the disk status, the library status and the mount underneath
// both, and every one of those has to come back when the guest goes. A hold left behind pins the
// mount until the node reboots.
//
// The library cannot be dropped from the configuration while a virtual machine names it — validation
// refuses that apply — so the guest goes first, and the library after it. Nothing here needs a
// bootable image, so it runs in the short pipeline too.
func (suite *CDROMSuite) TestContentLibraryIsReleasedWithItsGuest() {
	suite.requireContentLibrary()

	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(suite.ctx, node)

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})

	library, libraryPath := provisionContentLibrary(&suite.APISuite, nodeCtx, node)
	pool, poolPath := suite.provisionContentLibraryPool(nodeCtx, node, library)

	_, err := suite.Client.ContentLibraryUpload(nodeCtx, library, isoName, "", bytes.NewReader([]byte("talos held cdrom")))
	suite.Require().NoError(err)

	name := "vm-release-" + uuid.NewString()

	installDisk := hypervisorcfg.VirtualMachineDisk{
		DiskName:      "install",
		DiskPool:      pool,
		DiskType:      hypervisorhelpers.VirtualMachineDiskTypeCDROM,
		DiskBootOrder: 1,
		ProvisionConfig: hypervisorcfg.VirtualMachineDiskProvision{
			FromImageConfig: &hypervisorcfg.VirtualMachineDiskFromImage{
				ImageLibrary: library,
				ImageFile:    isoName,
			},
		},
	}

	doc := hypervisorcfg.NewVirtualMachineConfigV1Alpha1()
	doc.MetaName = name
	doc.PowerStateConfig = hypervisorhelpers.PowerStateRunning
	doc.FirmwareConfig.FirmwareType = suite.guestArch(node).firmware
	doc.CPUConfig.CPUCount = 1
	doc.MemoryConfig.MemorySize = meta.MustByteSize("128MiB")
	doc.DisksConfig = []hypervisorcfg.VirtualMachineDisk{installDisk}

	suite.T().Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		suite.RemoveMachineConfigDocumentsByName(client.WithNode(ctx, node), hypervisorcfg.VirtualMachineConfigKind, name)
	})

	suite.PatchMachineConfig(nodeCtx, doc)

	var source string

	rtestutils.AssertResources(nodeCtx, suite.T(), suite.Client.State(), []string{diskStatusID(name, installDisk)},
		func(status *hypervisor.VirtualMachineDiskStatus, asrt *assert.Assertions) {
			asrt.True(status.TypedSpec().Phase == hypervisor.VirtualMachineDiskPhaseReady, "error: %q", status.TypedSpec().Error)
			source = status.TypedSpec().SourcePath
			asrt.Equal(filepath.Join(poolPath, status.TypedSpec().Volume), source)
			asrt.NotContains(source, libraryPath+"/objects/")
		},
	)

	suite.assertRunningTransientDomainWithDevices(node, name, 1, 1, 0)
	suite.Require().Contains(suite.runVirsh(node, "domblklist", name, "--details"), source)

	// Only the pool copy remains attached. The source library has no consumer holds.
	rtestutils.AssertResources(nodeCtx, suite.T(), suite.Client.State(), []string{library},
		func(status *hypervisor.ContentLibraryStatus, asrt *assert.Assertions) {
			asrt.True(status.Metadata().Finalizers().Empty(), "a completed copy must release its library")
		},
	)

	mountRequestID := contentLibraryControllerName + "/" + library + "/" + constants.UserVolumePrefix + library

	rtestutils.AssertResources(nodeCtx, suite.T(), suite.Client.State(), []string{mountRequestID},
		func(*block.VolumeMountStatus, *assert.Assertions) {},
	)

	// The guest goes, and every hold comes back with it. The library is only removable once no
	// virtual machine names it any more.
	suite.RemoveMachineConfigDocumentsByName(nodeCtx, hypervisorcfg.VirtualMachineConfigKind, name)
	suite.assertNoDomain(node, name)

	rtestutils.AssertNoResource[*hypervisor.VirtualMachineDiskStatus](nodeCtx, suite.T(), suite.Client.State(),
		diskStatusID(name, installDisk))

	suite.RemoveMachineConfigDocumentsByName(nodeCtx, hypervisorcfg.ContentLibraryConfigKind, library)

	rtestutils.AssertNoResource[*hypervisor.ContentLibraryStatus](nodeCtx, suite.T(), suite.Client.State(), library)
	rtestutils.AssertNoResource[*block.VolumeMountRequest](nodeCtx, suite.T(), suite.Client.State(), mountRequestID)
	rtestutils.AssertNoResource[*block.VolumeMountStatus](nodeCtx, suite.T(), suite.Client.State(), mountRequestID)
}

func init() {
	allSuites = append(allSuites, new(CDROMSuite))
}
