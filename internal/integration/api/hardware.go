// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_api

package api

import (
	"context"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/internal/integration/base"
	"github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/config/machine"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/hardware"
)

// HardwareSuite ...
type HardwareSuite struct {
	base.APISuite

	ctx       context.Context //nolint:containedctx
	ctxCancel context.CancelFunc
}

// SuiteName ...
func (suite *HardwareSuite) SuiteName() string {
	return "api.HardwareSuite"
}

// SetupTest ...
func (suite *HardwareSuite) SetupTest() {
	if !suite.Capabilities().RunsTalosKernel {
		suite.T().Skipf("doesn't run Talos kernel, skipping")
	}

	suite.ctx, suite.ctxCancel = context.WithTimeout(context.Background(), 15*time.Second)
}

// TearDownTest ...
func (suite *HardwareSuite) TearDownTest() {
	if suite.ctxCancel != nil {
		suite.ctxCancel()
	}
}

// TestSystemInformation tests that SystemInformation is populated.
func (suite *HardwareSuite) TestSystemInformation() {
	node := suite.RandomDiscoveredNodeInternalIP()

	sysInfo, err := safe.StateGetByID[*hardware.SystemInformation](client.WithNode(suite.ctx, node), suite.Client.COSI, hardware.SystemInformationID)
	suite.Require().NoError(err)

	suite.Assert().NotEmpty(sysInfo.TypedSpec().UUID)
	suite.Assert().NotEqual((uuid.UUID{}).String(), sysInfo.TypedSpec().UUID)
}

// TestHardwareInfo tests that hardware info is populated.
func (suite *HardwareSuite) TestHardwareInfo() {
	node := suite.RandomDiscoveredNodeInternalIP()

	resourceList := []resource.Type{
		hardware.MemoryModuleType,
		hardware.ProcessorType,
		hardware.CPUCoreType,
	}

	if suite.Cluster != nil {
		// cloud VMs might not publish PCI devices
		resourceList = append(resourceList, hardware.PCIDeviceType)
	}

	for _, resourceType := range resourceList {
		items, err := suite.Client.COSI.List(client.WithNode(suite.ctx, node), resource.NewMetadata(hardware.NamespaceName, resourceType, "", resource.VersionUndefined))
		suite.Require().NoError(err)

		suite.Assert().NotEmpty(items.Items, "resource type %s is not populated", resourceType)
	}
}

// TestPCRStatus tests that the PCR was correctly extended on every node.
//
// The PCRStatus resource is destroyed right before the PCR is locked, so it should be gone on a booted node,
// both when the TPM is not available, and when the TPM was locked.
//
// The PCRLockStatus resource is created once the PCR is locked (CRI waits for it), so it should be present.
func (suite *HardwareSuite) TestPCRStatus() {
	for _, node := range suite.DiscoverNodeInternalIPs(suite.ctx) {
		suite.Run(node, func() {
			ctx := client.WithNode(suite.ctx, node)

			pcrID := hardware.NewPCCRStatus(constants.UKIPCR).Metadata().ID()

			rtestutils.AssertNoResource[*hardware.PCRStatus](ctx, suite.T(), suite.Client.COSI, pcrID)

			if suite.Capabilities().RunsTalosKernel {
				rtestutils.AssertResource(ctx, suite.T(), suite.Client.COSI, pcrID, func(*hardware.PCRLockStatus, *assert.Assertions) {})
			}
		})
	}
}

// TestBIOSVersion tests that SystemInformation.BIOSVersion is populated.
//
// BIOSVersion comes from SMBIOS. SMBIOS is essentially always present on
// amd64, so we require non-empty there. On other architectures (most embedded
// arm64 hardware exposes no SMBIOS) we accept empty.
func (suite *HardwareSuite) TestBIOSVersion() {
	node := suite.RandomDiscoveredNodeInternalIP()
	ctx := client.WithNode(suite.ctx, node)

	sysInfo, err := safe.StateGetByID[*hardware.SystemInformation](
		ctx, suite.Client.COSI, hardware.SystemInformationID,
	)
	suite.Require().NoError(err)

	if arch := suite.ReadMachineArch(ctx); arch != "amd64" {
		suite.T().Skipf("skipping BIOS version check on arch %q", arch)
	}

	suite.Assert().NotEmpty(sysInfo.TypedSpec().BIOSVersion, "amd64 node reported no BIOSVersion")
}

// TestDiskFirmwareVersion tests that Disk.FirmwareVersion is populated for NVMe disks.
func (suite *HardwareSuite) TestDiskFirmwareVersion() {
	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)
	ctx := client.WithNode(suite.ctx, node)

	items, err := safe.StateListAll[*block.Disk](
		ctx,
		suite.Client.COSI,
	)
	suite.Require().NoError(err)

	var nvmeChecked int

	for disk := range items.All() {
		if disk.TypedSpec().Transport != "nvme" {
			continue
		}

		nvmeChecked++

		suite.Assert().NotEmpty(disk.TypedSpec().FirmwareVersion)
	}

	if nvmeChecked == 0 {
		suite.T().Skip("no NVMe disks discovered")
	}
}

func init() {
	allSuites = append(allSuites, new(HardwareSuite))
}
