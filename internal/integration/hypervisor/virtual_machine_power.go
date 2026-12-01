// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_api

package hypervisor

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/internal/integration/base"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/client"
	hypervisorcfg "github.com/siderolabs/talos/pkg/machinery/config/types/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
	"github.com/siderolabs/talos/pkg/machinery/hypervisorhelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
)

// PowerSuite verifies power state changes and their overrides.
type PowerSuite struct{ LibvirtSuite }

// SuiteName implements base.NamedSuite.
func (suite *PowerSuite) SuiteName() string { return "hypervisor.PowerSuite" }

// prepareDisklessVM creates a disposable diskless guest for host-local power tests.
func (suite *LibvirtSuite) prepareDisklessVM() (string, context.Context, string) {
	suite.T().Helper()

	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(suite.ctx, node)

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})

	name := "vm-power-" + uuid.NewString()
	doc := hypervisorcfg.NewVirtualMachineConfigV1Alpha1()
	doc.MetaName = name
	doc.PowerStateConfig = hypervisorhelpers.PowerStateRunning
	doc.FirmwareConfig.FirmwareType = suite.guestArch(node).firmware
	doc.CPUConfig.CPUCount = 1
	doc.MemoryConfig.MemorySize = meta.MustByteSize("256MiB")

	suite.T().Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		cleanupCtx := client.WithNode(ctx, node)
		suite.RemoveMachineConfigDocumentsByName(cleanupCtx, hypervisorcfg.VirtualMachineConfigKind, name)
		rtestutils.AssertNoResource[*hypervisor.VirtualMachineDomainStatus](cleanupCtx, suite.T(), suite.Client.State(), name)
	})

	suite.PatchMachineConfig(nodeCtx, doc)
	suite.assertRunningTransientDomainWithDevices(node, name, 1, 0, 0)

	return node, nodeCtx, name
}

// TestPowerUncooperativeVM exercises power requests and the forced escape from an uncooperative guest.
func (suite *PowerSuite) TestPowerUncooperativeVM() {
	node, nodeCtx, name := suite.prepareDisklessVM()

	running := suite.assertStatusStateSince(nodeCtx, name,
		hypervisorhelpers.VirtualMachinePowerStateRunning, hypervisorhelpers.VirtualMachineStageReady, time.Time{})

	// The diskless guest has no OS to answer the power button,
	// so it stays up. We expect a forced stop to happen.
	_, err := suite.Client.HypervisorService().Stop(nodeCtx, &machine.VirtualMachineStopRequest{Name: name})
	suite.Require().NoError(err)

	suite.assertPowerOverride(nodeCtx, name, hypervisorhelpers.PowerStateStopped.String())

	// The wait only has to outlast the status reporting the pending stop.
	const gracefulStopTimeout = 10 * time.Second

	suite.Require().False(suite.waitForGracefulStop(nodeCtx, node, name, gracefulStopTimeout),
		"a guest with no OS cannot power itself off after the power button was pressed")

	// Still running, but no longer ready: the stage alone moves the clock.
	stopping := suite.assertStatusStateSince(nodeCtx, name,
		hypervisorhelpers.VirtualMachinePowerStateRunning, hypervisorhelpers.VirtualMachineStagePending, running)

	// Forced is the escape from a graceful stop a guest refuses, and the only stop a guest cannot
	// refuse, so after it the domain is gone.
	_, err = suite.Client.HypervisorService().Stop(nodeCtx, &machine.VirtualMachineStopRequest{Name: name, Force: true})
	suite.Require().NoError(err)

	suite.assertPowerOverride(nodeCtx, name, hypervisorhelpers.PowerStateStopped.String())
	suite.assertStoppedDomain(nodeCtx, node, name)

	// The stop request of the override says how the stop was carried out.
	suite.assertStopMode(nodeCtx, name, hypervisorhelpers.StopModeForced)

	stopped := suite.assertStatusStateSince(nodeCtx, name,
		hypervisorhelpers.VirtualMachinePowerStateStopped, hypervisorhelpers.VirtualMachineStageReady, stopping)

	// Rebooting something which is not running has nothing to ask.
	_, err = suite.Client.HypervisorService().Reboot(nodeCtx, &machine.VirtualMachineRebootRequest{Name: name})
	suite.Require().Error(err, "a stopped virtual machine cannot be rebooted")

	_, err = suite.Client.HypervisorService().Start(nodeCtx, &machine.VirtualMachineStartRequest{Name: name})
	suite.Require().NoError(err)

	suite.assertPowerOverride(nodeCtx, name, "")
	suite.assertRunningTransientDomainWithDevices(node, name, 1, 0, 0)
	suite.assertStatusStateSince(nodeCtx, name,
		hypervisorhelpers.VirtualMachinePowerStateRunning, hypervisorhelpers.VirtualMachineStageReady, stopped)

	// A graceful reboot resets the guest inside the process it is already running in.
	before := suite.qemuPID(nodeCtx, name)
	suite.Require().NotZero(before)

	_, err = suite.Client.HypervisorService().Reboot(nodeCtx, &machine.VirtualMachineRebootRequest{Name: name})
	suite.Require().NoError(err)

	suite.Require().Never(func() bool {
		return suite.qemuPID(nodeCtx, name) != before
	}, 15*time.Second, time.Second, "a graceful reboot must keep the domain it was started from")

	// A forced one destroys the domain, and the definition which is live brings it back.
	_, err = suite.Client.HypervisorService().Reboot(nodeCtx, &machine.VirtualMachineRebootRequest{Name: name, Force: true})
	suite.Require().NoError(err)

	suite.Require().Eventually(func() bool {
		pid := suite.qemuPID(nodeCtx, name)

		return pid != 0 && pid != before
	}, 2*time.Minute, time.Second, "a forced reboot must have the domain defined again")

	suite.assertRunningTransientDomainWithDevices(node, name, 1, 0, 0)
	suite.assertPowerOverride(nodeCtx, name, "")
}

// TestAlpineGracefulPower requires guest-visible reboot and shutdown, not only accepted RPCs.
func (suite *PowerSuite) TestAlpineGracefulPower() {
	node, nodeCtx := suite.requireAlpineGuestNode()
	doc := suite.prepareAlpineGuestOnNode(node, nodeCtx, nil, 512<<20, "")
	name := doc.Name()
	console := suite.loginAlpineConsole(nodeCtx, name)
	beforeBootID := suite.alpinePowerBootID(console)
	suite.detachAlpineConsole(console)
	beforePID := suite.qemuPID(nodeCtx, name)
	suite.Require().Positive(beforePID, "the booted guest must have a live QEMU process")

	_, err := suite.Client.HypervisorService().Reboot(nodeCtx, &machine.VirtualMachineRebootRequest{Name: name})
	suite.Require().NoError(err)

	console = suite.loginAlpineConsole(nodeCtx, name)
	afterBootID := suite.alpinePowerBootID(console)
	suite.detachAlpineConsole(console)
	suite.Require().NotEqual(beforeBootID, afterBootID, "the guest must actually reboot")
	suite.Require().Equal(beforePID, suite.qemuPID(nodeCtx, name), "graceful reboot must retain QEMU")

	_, err = suite.Client.HypervisorService().Stop(nodeCtx, &machine.VirtualMachineStopRequest{Name: name})
	suite.Require().NoError(err)
	suite.assertPowerOverride(nodeCtx, name, hypervisorhelpers.PowerStateStopped.String())
	suite.assertStoppedDomain(nodeCtx, node, name)
	suite.assertStopMode(nodeCtx, name, hypervisorhelpers.StopModeGraceful)
}

// alpinePowerBootID enables the stock guest's ACPI handler and reads a guest-generated boot ID.
func (suite *LibvirtSuite) alpinePowerBootID(console *alpineConsole) string {
	suite.T().Helper()

	nonce := uuid.NewString()
	start := console.mark()
	suite.Require().NoError(console.send("rc-service acpid start && " +
		"printf '\\nPOWER_BOOT_%s_%s_END\\n' '" + nonce + "' \"$(cat /proc/sys/kernel/random/boot_id)\"\n"))
	prefix := "\r\nPOWER_BOOT_" + nonce + "_"
	suite.Require().NoError(console.expectAfter(start, []byte(prefix)), "ACPI setup/boot ID probe failed: %q", console.transcript)
	begin := start + strings.Index(string(console.transcript[start:]), prefix) + len(prefix)
	suite.Require().NoError(console.expectAfter(begin, []byte("_END\r\n")))
	bootID, _, _ := strings.Cut(string(console.transcript[begin:]), "_END\r\n")
	_, err := uuid.Parse(bootID)
	suite.Require().NoError(err, "guest boot ID is not a UUID: %q", bootID)

	return bootID
}

// TestPowerOverrideEndsWithHostReboot verifies a stop lasts only for the boot it was asked in: the
// next boot drives the virtual machine to the power state its configuration declares.
func (suite *PowerSuite) TestPowerOverrideEndsWithHostReboot() {
	if testing.Short() {
		suite.T().Skip("skipping the host reboot test in short mode")
	}

	if !suite.Capabilities().SupportsReboot || !suite.hostRebootSupported() {
		suite.T().Skip("skipping as host reboots are only supported on qemu")
	}

	suite.ctxCancel()
	suite.ctx, suite.ctxCancel = context.WithTimeout(context.Background(), 20*time.Minute)

	node, nodeCtx, name := suite.prepareDisklessVM()
	_, err := suite.Client.HypervisorService().Stop(nodeCtx, &machine.VirtualMachineStopRequest{Name: name, Force: true})
	suite.Require().NoError(err)
	suite.assertPowerOverride(nodeCtx, name, hypervisorhelpers.PowerStateStopped.String())
	suite.assertStoppedDomain(nodeCtx, node, name)

	suite.AssertRebooted(suite.ctx, node, func(ctx context.Context) error {
		return base.IgnoreGRPCUnavailable(suite.Client.Reboot(ctx))
	}, 10*time.Minute)

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})
	suite.assertPowerOverride(nodeCtx, name, "")
	suite.assertRunningTransientDomainWithDevices(node, name, 1, 0, 0)
}

// assertPowerOverride checks the power state this VM is overridden to for the current boot, and
// that it is not overridden when powerState is empty.
func (suite *LibvirtSuite) assertPowerOverride(ctx context.Context, name, powerState string) {
	suite.T().Helper()

	if powerState == "" {
		rtestutils.AssertNoResource[*hypervisor.VirtualMachinePowerOverride](ctx, suite.T(), suite.Client.State(), name)

		return
	}

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), name,
		func(override *hypervisor.VirtualMachinePowerOverride, asrt *assert.Assertions) {
			asrt.Equal(powerState, override.TypedSpec().PowerState)
		},
	)
}

// assertStatusStateSince waits for the status of this VM to report powerState and stage, entered
// after the given time, and returns when it entered them. Times are only compared with each
// other, as they come from the node's clock.
func (suite *LibvirtSuite) assertStatusStateSince(
	ctx context.Context, name string,
	powerState hypervisorhelpers.VirtualMachinePowerState, stage hypervisorhelpers.VirtualMachineStage,
	after time.Time,
) time.Time {
	suite.T().Helper()

	var since time.Time

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), name,
		func(status *hypervisor.VirtualMachineStatus, asrt *assert.Assertions) {
			since = status.TypedSpec().StateSince

			asrt.Equal(powerState, status.TypedSpec().PowerState)
			asrt.Equal(stage, status.TypedSpec().Stage)
			asrt.True(since.After(after), "the state must have been entered after %s, not at %s", after, since)
		},
	)

	return since
}

// assertStopMode checks the mode of the stop request this VM is overridden with.
func (suite *LibvirtSuite) assertStopMode(ctx context.Context, name string, mode hypervisorhelpers.StopMode) {
	suite.T().Helper()

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), name,
		func(override *hypervisor.VirtualMachinePowerOverride, asrt *assert.Assertions) {
			asrt.Equal(mode, hypervisorhelpers.VirtualMachineStopRequestMode(override.TypedSpec().StopRequest))
		},
	)
}

// waitForGracefulStop reports whether the guest obeyed the power button, and asserts that the
// status says something useful about the wait either way. There is no deadline on the Talos side,
// so timeout is the test's own patience, and the caller knows best how much its guest deserves.
func (suite *LibvirtSuite) waitForGracefulStop(ctx context.Context, node, name string, timeout time.Duration) bool {
	suite.T().Helper()

	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		if _, code := suite.RunDebugContainer(suite.ctx, node, "/usr/local/bin/virsh", "--connect", libvirtURI, "dominfo", name); code != 0 {
			return true
		}

		time.Sleep(time.Second)
	}

	// Still there, so the status has to name the way out of a stop with no deadline on it.
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), name,
		func(status *hypervisor.VirtualMachineStatus, asrt *assert.Assertions) {
			asrt.Equal(hypervisorhelpers.VirtualMachineStagePending, status.TypedSpec().Stage)
			asrt.Equal(hypervisor.GracefulStopPendingError, status.TypedSpec().Error)
		},
	)

	return false
}

func init() {
	allSuites = append(allSuites, new(PowerSuite))
}
