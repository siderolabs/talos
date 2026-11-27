// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_api

package api

import (
	"context"
	_ "embed"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/integration/base"
	machineapi "github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/config"
	"github.com/siderolabs/talos/pkg/machinery/config/configloader"
	"github.com/siderolabs/talos/pkg/machinery/config/container"
	hypervisorcfg "github.com/siderolabs/talos/pkg/machinery/config/types/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/hypervisorhelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
	networkres "github.com/siderolabs/talos/pkg/machinery/resources/network"
)

//go:embed testdata/virtualmachinespec/created.xml
var virtualMachineCreatedXML string

//go:embed testdata/virtualmachinespec/updated.xml
var virtualMachineUpdatedXML string

// VirtualMachineSuite exercises the machine-config and resource APIs on a running node.
// It observes definitions only: no libvirt connection, guest, disk or network is needed.
// Direct desired-spec injection is not available through this harness: the public
// COSI AccessPolicy rejects all writes, including those made with administrator credentials.
type VirtualMachineSuite struct {
	base.APISuite
}

// SuiteName implements base.NamedSuite.
func (suite *VirtualMachineSuite) SuiteName() string {
	return "api.VirtualMachineSuite"
}

// TestConfigProjectionLifecycle verifies both projection layers across create, update and removal.
func (suite *VirtualMachineSuite) TestConfigProjectionLifecycle() {
	if testing.Short() {
		suite.T().Skip("skipping machine configuration changes in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(ctx, node)
	name := "vm-integration-" + uuid.NewString()

	// Virtual machine profiles are only shipped for amd64, so no domain spec is rendered elsewhere.
	//
	// TODO(@shanduur): we need to support arm64 in the future, revert this check
	if arch := suite.ReadMachineArch(nodeCtx); arch != constants.ArchAmd64 {
		suite.T().Skipf("skipping virtual machine projections on arch %q", arch)
	}

	suite.T().Logf("testing virtual machine projections %q on node %s", name, node)

	original, err := suite.ReadConfigFromNode(nodeCtx)
	suite.Require().NoError(err)

	originalBytes, err := original.Bytes()
	suite.Require().NoError(err)

	for _, vm := range original.VirtualMachineConfigs() {
		suite.Require().NotEqual(name, vm.Name(), "test name collides with an existing document")
	}

	// Do not take over an existing spec from another producer, even if no document names it.
	rtestutils.AssertNoResource[*hypervisor.VirtualMachineSpec](nodeCtx, suite.T(), suite.Client.State(), name)
	rtestutils.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](nodeCtx, suite.T(), suite.Client.State(), name)

	doc := hypervisorcfg.NewVirtualMachineConfigV1Alpha1()
	doc.MetaName = name
	doc.PowerStateConfig = hypervisorhelpers.PowerStateStopped
	doc.FirmwareConfig.FirmwareType = hypervisorhelpers.VirtualMachineFirmwareTypeUEFI
	doc.CPUConfig = hypervisorcfg.VirtualMachineCPU{
		CPUCount: 3,
		CPULimit: "2500m",
	}
	doc.MemoryConfig = hypervisorcfg.VirtualMachineMemory{
		MemorySize: meta.MustByteSize("4GiB"),
		BallooningConfig: &hypervisorcfg.VirtualMachineBallooning{
			BallooningEnabled: new(true),
		},
	}
	created, err := container.New(append(slices.Clone(original.Documents()), doc)...)
	suite.Require().NoError(err)
	suite.validateVirtualMachineConfig(created, doc)

	createdBytes, err := created.Bytes()
	suite.Require().NoError(err)
	suite.validateVirtualMachineConfigBytes(createdBytes, doc)

	// Replace the whole document rather than merge it: omission must actually remove
	// the previously enabled ballooning section, not preserve it as a merge patch would.
	doc = doc.DeepCopy()
	doc.CPUConfig.CPUCount = 1
	doc.CPUConfig.CPULimit = ""
	doc.MemoryConfig.MemorySize = meta.MustByteSize("512MiB")
	doc.MemoryConfig.BallooningConfig = nil
	suite.Require().Equal(hypervisorhelpers.PowerStateStopped, doc.PowerStateConfig)
	suite.Require().Equal(hypervisorhelpers.VirtualMachineFirmwareTypeUEFI, doc.FirmwareConfig.FirmwareType)

	updated, err := container.New(append(slices.Clone(original.Documents()), doc)...)
	suite.Require().NoError(err)
	suite.validateVirtualMachineConfig(updated, doc)

	updatedBytes, err := updated.Bytes()
	suite.Require().NoError(err)
	suite.validateVirtualMachineConfigBytes(updatedBytes, doc)

	suite.registerConfigRestore(node, name, originalBytes)

	suite.applyVirtualMachineConfig(nodeCtx, createdBytes)
	suite.assertVirtualMachineProjection(nodeCtx, name, hypervisor.VirtualMachineSpecSpec{
		Profile:    "host",
		PowerState: "stopped",
		Firmware: hypervisor.VirtualMachineFirmwareSpec{
			Type: "uefi",
		},
		CPU: hypervisor.VirtualMachineCPUSpec{
			Count: 3,
			Limit: 2500,
		},
		Memory: hypervisor.VirtualMachineMemorySpec{
			Size: 4 * 1024 * 1024 * 1024,
			Ballooning: hypervisor.VirtualMachineMemoryBallooningSpec{
				Enabled: true,
			},
		},
		Guest: hypervisor.VirtualMachineGuestSpec{
			Agent: hypervisor.VirtualMachineAgentSpec{
				Enabled: true,
			},
		},
		Video: hypervisor.VirtualMachineVideoSpec{
			Enabled: true,
		},
	}, virtualMachineCreatedXML)

	suite.applyVirtualMachineConfig(nodeCtx, updatedBytes)
	suite.assertVirtualMachineProjection(nodeCtx, name, hypervisor.VirtualMachineSpecSpec{
		Profile:    "host",
		PowerState: "stopped",
		Firmware: hypervisor.VirtualMachineFirmwareSpec{
			Type: "uefi",
		},
		CPU: hypervisor.VirtualMachineCPUSpec{
			Count: 1,
		},
		Memory: hypervisor.VirtualMachineMemorySpec{
			Size: 512 * 1024 * 1024,
			Ballooning: hypervisor.VirtualMachineMemoryBallooningSpec{
				Enabled: false,
			},
		},
		Guest: hypervisor.VirtualMachineGuestSpec{
			Agent: hypervisor.VirtualMachineAgentSpec{
				Enabled: true,
			},
		},
		Video: hypervisor.VirtualMachineVideoSpec{
			Enabled: true,
		},
	}, virtualMachineUpdatedXML)

	// Restoring the snapshot removes only our document, preserving all original VMs.
	suite.applyVirtualMachineConfig(nodeCtx, originalBytes)
	rtestutils.AssertNoResource[*hypervisor.VirtualMachineSpec](nodeCtx, suite.T(), suite.Client.State(), name)
	rtestutils.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](nodeCtx, suite.T(), suite.Client.State(), name)
}

func (suite *VirtualMachineSuite) validateVirtualMachineConfig(cfg *container.Container, doc *hypervisorcfg.VirtualMachineConfigV1Alpha1) {
	suite.T().Helper()

	// Container construction checks document identity, but not document validation.
	// The server calls ValidateAtRuntime (which includes this client-side validation)
	// before accepting a NO_REBOOT apply.
	_, err := cfg.ValidateAsClient(runtime.ModeCloud)
	suite.Require().NoError(err, "validate configuration containing virtual machine %q", doc.MetaName)
}

func (suite *VirtualMachineSuite) validateVirtualMachineConfigBytes(data []byte, doc *hypervisorcfg.VirtualMachineConfigV1Alpha1) {
	suite.T().Helper()

	// Exercise the same decoder used by ApplyConfiguration, not only the Go document.
	decoded, err := configloader.NewFromBytes(data)
	suite.Require().NoError(err)

	_, err = decoded.ValidateAsClient(runtime.ModeCloud)
	suite.Require().NoError(err)

	for _, vm := range decoded.VirtualMachineConfigs() {
		if vm.Name() == doc.MetaName {
			suite.Require().Equal(doc.PowerStateConfig, vm.PowerState())
			suite.Require().Equal(doc.FirmwareConfig.FirmwareType, vm.Firmware().Type())

			return
		}
	}

	suite.T().Fatalf("decoded configuration is missing virtual machine %q", doc.MetaName)
}

// registerConfigRestore restores the node's original configuration when the test ends, and asserts
// the virtual machine's projections are gone. Register it before the first RPC: a failed apply may
// still have changed the node. The cleanup does not reuse the test deadline, which may already have
// expired.
func (suite *VirtualMachineSuite) registerConfigRestore(node, name string, originalBytes []byte) {
	suite.T().Helper()

	suite.T().Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cleanupCancel()

		cleanupCtx = client.WithNode(cleanupCtx, node)

		_, applyErr := suite.Client.ApplyConfiguration(cleanupCtx, &machineapi.ApplyConfigurationRequest{
			Data: originalBytes,
			Mode: machineapi.ApplyConfigurationRequest_NO_REBOOT,
		})
		if !suite.Assert().NoError(applyErr, "restore original configuration on node %s", node) {
			return
		}

		rtestutils.AssertNoResource[*hypervisor.VirtualMachineSpec](cleanupCtx, suite.T(), suite.Client.State(), name)
		rtestutils.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](cleanupCtx, suite.T(), suite.Client.State(), name)
	})
}

func (suite *VirtualMachineSuite) applyVirtualMachineConfig(ctx context.Context, data []byte) {
	suite.T().Helper()

	_, err := suite.Client.ApplyConfiguration(ctx, &machineapi.ApplyConfigurationRequest{
		Data: data,
		Mode: machineapi.ApplyConfigurationRequest_NO_REBOOT,
	})
	suite.Require().NoError(err)
}

func (suite *VirtualMachineSuite) assertVirtualMachineProjection(ctx context.Context, name string, expected hypervisor.VirtualMachineSpecSpec, fixture string) {
	suite.T().Helper()

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), name,
		func(spec *hypervisor.VirtualMachineSpec, asrt *assert.Assertions) {
			asrt.Equal(expected, *spec.TypedSpec())
		},
	)

	// Only the run-specific name varies. Compare every other byte, including the
	// explicit disabled balloon and absence of stale CPU/memory or device fields.
	expectedXML := strings.Replace(strings.TrimSuffix(fixture, "\n"), "<name>vm-integration</name>", "<name>"+name+"</name>", 1)

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), name,
		func(spec *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
			asrt.Equal(expectedXML, spec.TypedSpec().DomainXML)
		},
	)
}

// TestInterfaceProjection verifies that network interfaces reach the rendered domain definition,
// and that an interface naming a link the host does not have holds the whole definition back.
func (suite *VirtualMachineSuite) TestInterfaceProjection() {
	if testing.Short() {
		suite.T().Skip("skipping machine configuration changes in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(ctx, node)
	name := "vm-integration-" + uuid.NewString()

	// Virtual machine profiles are only shipped for amd64, so no domain spec is rendered elsewhere.
	//
	// TODO(@shanduur): we need to support arm64 in the future, revert this check
	if arch := suite.ReadMachineArch(nodeCtx); arch != constants.ArchAmd64 {
		suite.T().Skipf("skipping virtual machine projections on arch %q", arch)
	}

	link := suite.physicalLinkName(nodeCtx)

	suite.T().Logf("testing virtual machine %q interfaces on node %s, attaching to host link %q", name, node, link)

	original, err := suite.ReadConfigFromNode(nodeCtx)
	suite.Require().NoError(err)

	originalBytes, err := original.Bytes()
	suite.Require().NoError(err)

	for _, vm := range original.VirtualMachineConfigs() {
		suite.Require().NotEqual(name, vm.Name(), "test name collides with an existing document")
	}

	rtestutils.AssertNoResource[*hypervisor.VirtualMachineSpec](nodeCtx, suite.T(), suite.Client.State(), name)
	rtestutils.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](nodeCtx, suite.T(), suite.Client.State(), name)

	// A link name the host cannot have. It is well formed, so it passes configuration validation
	// and is only rejected later, when the renderer fails to resolve it.
	const missingLink = "vmtestmissing0"

	missingBytes := suite.virtualMachineWithInterface(original, name, missingLink)
	attachedBytes := suite.virtualMachineWithInterface(original, name, link)

	suite.registerConfigRestore(node, name, originalBytes)

	// The unresolvable link goes first: a domain that was never rendered is indistinguishable
	// from a stale one left behind, and holding back does not remove an already rendered domain.
	suite.applyVirtualMachineConfig(nodeCtx, missingBytes)
	suite.assertVirtualMachineInterfaces(nodeCtx, name, missingLink)
	rtestutils.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](nodeCtx, suite.T(), suite.Client.State(), name)

	suite.applyVirtualMachineConfig(nodeCtx, attachedBytes)
	suite.assertVirtualMachineInterfaces(nodeCtx, name, link)

	rtestutils.AssertResource(nodeCtx, suite.T(), suite.Client.State(), name,
		func(spec *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
			domainXML := spec.TypedSpec().DomainXML

			asrt.Contains(domainXML, `<source dev="`+link+`" mode="bridge"></source>`)
			asrt.Contains(domainXML, `<model type="virtio"></model>`)
			// The user alias carries the configured interface name, not the generated macvtap name.
			asrt.Contains(domainXML, `<alias name="ua-net0"></alias>`)
			// The MAC is derived from the names rather than assigned by libvirt, so that a
			// transient domain keeps it across restarts.
			asrt.Regexp(`<mac address="52:54:00:[0-9a-f]{2}:[0-9a-f]{2}:[0-9a-f]{2}"></mac>`, domainXML)
		},
	)
}

// virtualMachineWithInterface renders the node configuration with one added virtual machine
// holding a single interface attached to link.
func (suite *VirtualMachineSuite) virtualMachineWithInterface(original config.Provider, name, link string) []byte {
	suite.T().Helper()

	doc := hypervisorcfg.NewVirtualMachineConfigV1Alpha1()
	doc.MetaName = name
	doc.PowerStateConfig = hypervisorhelpers.PowerStateStopped
	doc.FirmwareConfig.FirmwareType = hypervisorhelpers.VirtualMachineFirmwareTypeUEFI
	doc.CPUConfig = hypervisorcfg.VirtualMachineCPU{CPUCount: 1}
	doc.MemoryConfig = hypervisorcfg.VirtualMachineMemory{MemorySize: meta.MustByteSize("512MiB")}
	doc.NetworkingConfig.InterfacesConfig = []hypervisorcfg.VirtualMachineInterface{
		{InterfaceName: "net0", InterfaceLink: link},
	}

	cfg, err := container.New(append(slices.Clone(original.Documents()), doc)...)
	suite.Require().NoError(err)
	suite.validateVirtualMachineConfig(cfg, doc)

	data, err := cfg.Bytes()
	suite.Require().NoError(err)
	suite.validateVirtualMachineConfigBytes(data, doc)

	return data
}

func (suite *VirtualMachineSuite) assertVirtualMachineInterfaces(ctx context.Context, name, link string) {
	suite.T().Helper()

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), name,
		func(spec *hypervisor.VirtualMachineSpec, asrt *assert.Assertions) {
			asrt.Equal([]hypervisor.VirtualMachineInterfaceSpec{{Name: "net0", Link: link, Attachment: "macvtap"}}, spec.TypedSpec().Interfaces)
		},
	)
}

// physicalLinkName returns the node's first physical link, by name. The interface attached to it is
// only ever defined, never started, so the link carries no guest traffic.
func (suite *VirtualMachineSuite) physicalLinkName(nodeCtx context.Context) string {
	links, err := safe.StateListAll[*networkres.LinkStatus](nodeCtx, suite.Client.State())
	suite.Require().NoError(err)

	var names []string

	for link := range links.All() {
		if link.TypedSpec().Physical() {
			names = append(names, link.Metadata().ID())
		}
	}

	if len(names) == 0 {
		suite.T().Skip("no physical link on the node to attach an interface to")
	}

	slices.Sort(names)

	return names[0]
}

func init() {
	allSuites = append(allSuites, new(VirtualMachineSuite))
}
