// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_api

package hypervisor

import (
	"context"
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"libvirt.org/go/libvirtxml"

	"github.com/siderolabs/talos/internal/integration/base"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/client"
	hypervisorcfg "github.com/siderolabs/talos/pkg/machinery/config/types/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/hypervisorhelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

// DomainSuite verifies domain definition and console access through libvirt.
type DomainSuite struct{ LibvirtSuite }

// SuiteName implements base.NamedSuite.
func (suite *DomainSuite) SuiteName() string { return "hypervisor.DomainSuite" }

const libvirtDomainName = "talos-integration-libvirt"

// TestDomainDefinition verifies the running/stopped lifecycle of transient domains.
func (suite *DomainSuite) TestDomainDefinition() {
	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(suite.ctx, node)
	name := "vm-define-" + uuid.NewString()

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})

	doc := hypervisorcfg.NewVirtualMachineConfigV1Alpha1()
	doc.MetaName = name
	doc.PowerStateConfig = hypervisorhelpers.PowerStateStopped
	doc.FirmwareConfig.FirmwareType = suite.guestArch(node).firmware
	doc.CPUConfig.CPUCount = 1
	doc.MemoryConfig.MemorySize = meta.MustByteSize("128MiB")

	// Register cleanup before applying configuration: a failed apply can still
	// leave a guest behind. Do not reuse the test's expiring context.
	suite.T().Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		suite.RemoveMachineConfigDocumentsByName(client.WithNode(ctx, node), hypervisorcfg.VirtualMachineConfigKind, name)
	})

	suite.PatchMachineConfig(nodeCtx, doc)
	suite.assertStoppedDomain(nodeCtx, node, name)
	suite.assertConsoleRejected(nodeCtx, name, codes.FailedPrecondition)
	suite.assertScreenshotRejected(nodeCtx, name, codes.FailedPrecondition)

	doc.PowerStateConfig = hypervisorhelpers.PowerStateRunning
	suite.PatchMachineConfig(nodeCtx, doc)
	suite.assertRunningTransientDomain(node, name, 1)

	// Guests get a video device without VNC too.
	suite.assertLiveVideo(node, name, suite.guestArch(node).videoModel, 0)

	rtestutils.AssertResource(nodeCtx, suite.T(), suite.Client.State(), name,
		func(spec *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
			asrt.True(spec.Metadata().Finalizers().Has("hypervisor.VirtualMachineController"))
		},
	)

	doc.CPUConfig.CPUCount = 2
	suite.PatchMachineConfig(nodeCtx, doc)
	suite.assertRunningTransientDomain(node, name, 2)

	doc.PowerStateConfig = hypervisorhelpers.PowerStateStopped
	suite.PatchMachineConfig(nodeCtx, doc)
	suite.assertStoppedDomain(nodeCtx, node, name)

	suite.RemoveMachineConfigDocumentsByName(nodeCtx, hypervisorcfg.VirtualMachineConfigKind, name)
	rtestutils.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](nodeCtx, suite.T(), suite.Client.State(), name)
	rtestutils.AssertNoResource[*hypervisor.VirtualMachineStatus](nodeCtx, suite.T(), suite.Client.State(), name)

	// No status exists after document removal; inspect libvirt to catch an orphaned domain.
	suite.assertNoDomain(node, name)
}

// TestDomainChurn verifies repeated VM create/destroy cycles neither crash
// virtqemud nor leave domain state behind which breaks later creates.
func (suite *DomainSuite) TestDomainChurn() {
	const (
		flaps  = 10
		cycles = 10
		batch  = 8
	)

	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(suite.ctx, node)

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})

	virtqemudPID, err := safe.ReaderGetByID[*runtime.ServicePID](nodeCtx, suite.Client.State(), "ext-virtqemud")
	suite.Require().NoError(err)

	assertVirtqemudSurvived := func(phase string, round int) {
		pid, err := safe.ReaderGetByID[*runtime.ServicePID](nodeCtx, suite.Client.State(), "ext-virtqemud")
		suite.Require().NoError(err)
		suite.Require().Equal(virtqemudPID.TypedSpec().PID, pid.TypedSpec().PID, "ext-virtqemud restarted in %s round %d", phase, round)
	}

	// Every name carries run, and is short enough that libvirt keeps it whole in domain-<id>-<name>.
	run := uuid.NewString()[:8]

	newBatch := func(phase string, round int) ([]string, []any) {
		names := make([]string, 0, batch)
		docs := make([]any, 0, batch)

		for i := range batch {
			doc := hypervisorcfg.NewVirtualMachineConfigV1Alpha1()
			doc.MetaName = fmt.Sprintf("%s-%s-%d-%d", phase, run, round, i)
			doc.PowerStateConfig = hypervisorhelpers.PowerStateRunning
			doc.FirmwareConfig.FirmwareType = suite.guestArch(node).firmware
			doc.CPUConfig.CPUCount = 1
			doc.MemoryConfig.MemorySize = meta.MustByteSize("128MiB")

			names = append(names, doc.MetaName)
			docs = append(docs, doc)
		}

		suite.T().Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()

			suite.RemoveMachineConfigDocumentsByName(client.WithNode(ctx, node), hypervisorcfg.VirtualMachineConfigKind, names...)
		})

		return names, docs
	}

	for round := range flaps {
		names, docs := newBatch("flap", round)

		suite.PatchMachineConfig(nodeCtx, docs...)
		suite.RemoveMachineConfigDocumentsByName(nodeCtx, hypervisorcfg.VirtualMachineConfigKind, names...)
		assertVirtqemudSurvived("flap", round)
	}

	suite.assertNoDomainsLeft(nodeCtx, node, run)
	assertVirtqemudSurvived("flap", flaps)

	for round := range cycles {
		names, docs := newBatch("cycle", round)

		suite.PatchMachineConfig(nodeCtx, docs...)

		for _, name := range names {
			suite.assertVirtualMachineStatus(nodeCtx, name, hypervisorhelpers.VirtualMachinePowerStateRunning)
		}

		suite.RemoveMachineConfigDocumentsByName(nodeCtx, hypervisorcfg.VirtualMachineConfigKind, names...)

		for _, name := range names {
			rtestutils.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](nodeCtx, suite.T(), suite.Client.State(), name)
		}

		suite.assertNoDomainsLeft(nodeCtx, node, run)
		assertVirtqemudSurvived("cycle", round)
	}
}

// assertNoDomainsLeft waits until neither libvirt nor its domain-<id>-<name>
// directories know any domain whose name contains marker.
func (suite *LibvirtSuite) assertNoDomainsLeft(ctx context.Context, node, marker string) {
	suite.T().Helper()

	script := "/usr/local/bin/virsh --connect '" + libvirtURI + "' list --all --name && " +
		"/nix/var/nix/profiles/default/bin/busybox ls -1 /var/lib/libvirt/qemu"

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		output, exitCode := suite.RunDebugContainer(ctx, node, "/nix/var/nix/profiles/default/bin/sh", "-c", script)
		if !assert.EqualValues(collect, 0, exitCode, "listing domains failed: %s", output) {
			return
		}

		assert.NotContains(collect, output, marker, "domains or domain directories left behind")
	}, 2*time.Minute, time.Second)
}

// TestConsoleAttach verifies a live console session owns the managed VM's libvirt console.
func (suite *DomainSuite) TestConsoleAttach() {
	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(suite.ctx, node)
	name := "vm-console-" + uuid.NewString()

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})

	doc := hypervisorcfg.NewVirtualMachineConfigV1Alpha1()
	doc.MetaName = name
	doc.PowerStateConfig = hypervisorhelpers.PowerStateRunning
	doc.FirmwareConfig.FirmwareType = suite.guestArch(node).firmware
	doc.CPUConfig.CPUCount = 1
	doc.MemoryConfig.MemorySize = meta.MustByteSize("128MiB")
	doc.ConsoleConfig.SerialConfig.SerialEnabled = new(true)

	// Register cleanup before applying configuration: a failed apply can still
	// leave a guest behind. Do not reuse the test's expiring context.
	suite.T().Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		suite.RemoveMachineConfigDocumentsByName(client.WithNode(ctx, node), hypervisorcfg.VirtualMachineConfigKind, name)
	})

	suite.PatchMachineConfig(nodeCtx, doc)
	suite.assertRunningTransientDomain(node, name, 1)

	streamCtx, cancelStream := context.WithCancel(nodeCtx)
	defer cancelStream()

	stream, err := suite.Client.HypervisorService().ConsoleStream(streamCtx)
	suite.Require().NoError(err)
	suite.Require().NoError(stream.Send(&machine.ConsoleRequest{
		Request: &machine.ConsoleRequest_Attach{
			Attach: &machine.ConsoleAttach{Name: name},
		},
	}))

	recvResult := make(chan error, 1)

	go func() {
		for {
			if _, recvErr := stream.Recv(); recvErr != nil {
				recvResult <- recvErr

				return
			}
		}
	}()

	suite.assertLibvirtConsoleAttached(nodeCtx, node, name, recvResult)

	cancelStream()

	select {
	case recvErr := <-recvResult:
		suite.Require().Equal(codes.Canceled, status.Code(recvErr), "console receive after detach returned %v", recvErr)
	case <-time.After(10 * time.Second):
		suite.Require().FailNow("console receive did not stop after detach")
	}
}

// TestVNCAttach verifies machined can connect to the guest's sVirt-labeled VNC socket.
func (suite *DomainSuite) TestVNCAttach() {
	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(suite.ctx, node)
	name := "vm-vnc-" + uuid.NewString()

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})

	doc := hypervisorcfg.NewVirtualMachineConfigV1Alpha1()
	doc.MetaName = name
	doc.PowerStateConfig = hypervisorhelpers.PowerStateRunning
	doc.FirmwareConfig.FirmwareType = suite.guestArch(node).firmware
	doc.CPUConfig.CPUCount = 1
	doc.MemoryConfig.MemorySize = meta.MustByteSize("128MiB")
	doc.ConsoleConfig.VNCConfig.VNCEnabled = new(true)

	suite.T().Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		suite.RemoveMachineConfigDocumentsByName(client.WithNode(ctx, node), hypervisorcfg.VirtualMachineConfigKind, name)
	})

	suite.PatchMachineConfig(nodeCtx, doc)
	suite.assertVirtualMachineStatus(nodeCtx, name, hypervisorhelpers.VirtualMachinePowerStateRunning)

	// Without a USB tablet and keyboard, a VNC client could watch the guest but not control it.
	devices := suite.liveDomain(node, name).Devices
	suite.Require().True(slices.ContainsFunc(devices.Controllers, func(controller libvirtxml.DomainController) bool {
		return controller.Type == "usb" && controller.Model == "qemu-xhci"
	}), "VNC guest must have a qemu-xhci controller: %#v", devices.Controllers)

	for _, inputType := range []string{"tablet", "keyboard"} {
		suite.Require().True(slices.ContainsFunc(devices.Inputs, func(input libvirtxml.DomainInput) bool {
			return input.Type == inputType && input.Bus == "usb"
		}), "VNC guest must have a USB %s: %#v", inputType, devices.Inputs)
	}

	ctx, cancel := context.WithTimeout(nodeCtx, 10*time.Second)
	defer cancel()

	stream, err := suite.Client.HypervisorService().VNCStream(ctx)
	suite.Require().NoError(err)
	suite.Require().NoError(stream.Send(&machine.VNCRequest{
		Request: &machine.VNCRequest_Attach{
			Attach: &machine.VNCAttach{Name: name},
		},
	}))

	const version = "RFB 003.008\n"

	var greeting []byte

	for len(greeting) < len(version) {
		response, recvErr := stream.Recv()
		suite.Require().NoError(recvErr, "VNC attachment must reach the guest socket and receive its RFB greeting")

		greeting = append(greeting, response.GetData()...)
	}

	suite.Require().Equal(version, string(greeting))
}

func (suite *LibvirtSuite) assertLibvirtConsoleAttached(ctx context.Context, node, name string, recvResult <-chan error) {
	suite.T().Helper()

	domainXML := suite.runVirsh(node, "dumpxml", name)

	var domain libvirtxml.Domain

	suite.Require().NoError(domain.Unmarshal(domainXML))
	suite.Require().NotNil(domain.Devices)
	suite.Require().NotEmpty(domain.Devices.Serials)
	suite.Require().NotNil(domain.Devices.Serials[0].Source)
	suite.Require().NotNil(domain.Devices.Serials[0].Source.Pty)

	ptyPath := domain.Devices.Serials[0].Source.Pty.Path
	suite.Require().NotEmpty(ptyPath)

	virtqemudPID, err := safe.ReaderGetByID[*runtime.ServicePID](ctx, suite.Client.State(), "ext-virtqemud")
	suite.Require().NoError(err)

	lockPath := "/var/run/lock/LCK.." + strings.ReplaceAll(strings.TrimPrefix(ptyPath, "/dev"), "/", "_")
	busybox := "/nix/var/nix/profiles/default/bin/busybox"
	check := `
if ! test -d /var/run/lock; then
  echo "/var/run/lock is missing"
  exit 2
fi
if ! test -f "$1"; then
  exit 1
fi
if ! test "$("$4" cat "$1")" -eq "$2"; then
  echo "console lock $1 is not owned by virtqemud PID $2"
  exit 3
fi
for fd in /proc/"$2"/fd/*; do
  if test "$("$4" readlink "$fd")" = "$3"; then
    exit 0
  fi
done
exit 1
`

	checkCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	for {
		select {
		case err := <-recvResult:
			suite.Require().FailNow("console attach ended before libvirt observed it", "receive returned %v", err)
		default:
		}

		output, exitCode := suite.RunDebugContainer(checkCtx, node,
			busybox, "sh", "-c", check, "check-console", lockPath,
			fmt.Sprintf("%d", virtqemudPID.TypedSpec().PID), ptyPath, busybox,
		)
		if exitCode == 0 {
			return
		}

		if exitCode == 2 || exitCode == 3 {
			suite.Require().FailNow("invalid libvirt console lock", "exit code %d, output: %s", exitCode, output)
		}

		select {
		case err := <-recvResult:
			suite.Require().FailNow("console attach ended before libvirt observed it", "receive returned %v", err)
		case <-checkCtx.Done():
			suite.Require().FailNow("libvirt did not open the VM console", "lock %q, PTY %q, last exit code %d, output: %s", lockPath, ptyPath, exitCode, output)
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// TestDomain verifies libvirt can run a QEMU domain and save it across a reboot.
func (suite *DomainSuite) TestDomain() {
	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(suite.ctx, node)

	suite.AssertServicesRunning(suite.ctx, node, map[string]string{
		"ext-virtlockd":    "Running",
		"ext-virtlogd":     "Running",
		"ext-virtqemud":    "Running",
		"ext-virtstoraged": "Running",
	})

	var (
		machineType string
		qemuArch    string
	)

	switch arch := suite.ReadMachineArch(nodeCtx); arch {
	case constants.ArchAmd64:
		machineType = "pc"
		qemuArch = constants.KernelArchAmd64
	case constants.ArchArm64:
		machineType = "virt"
		qemuArch = constants.KernelArchArm64
	default:
		suite.Require().FailNow("unsupported architecture", "architecture %q is not supported by the libvirt integration test", arch)
	}

	domainXMLPath := "/var/lib/libvirt/" + libvirtDomainName + ".xml"
	domainXML := fmt.Sprintf(`<domain type="kvm">
  <name>%s</name>
  <memory unit="MiB">128</memory>
  <vcpu placement="static">1</vcpu>
  <os>
    <type arch="%s" machine="%s">hvm</type>
  </os>
  <devices>
    <emulator>/usr/local/bin/qemu-system-%s</emulator>
  </devices>
</domain>
`, libvirtDomainName, qemuArch, machineType, qemuArch)

	writeDomainXML := fmt.Sprintf(
		"/nix/var/nix/profiles/default/bin/busybox echo %s | "+
			"/nix/var/nix/profiles/default/bin/busybox base64 -d > %s",
		base64.StdEncoding.EncodeToString([]byte(domainXML)), domainXMLPath,
	)
	output, exitCode := suite.RunDebugContainer(suite.ctx, node, "/nix/var/nix/profiles/default/bin/sh", "-c", writeDomainXML)
	suite.Require().EqualValues(0, exitCode, "failed to write libvirt domain XML: %s", output)

	defer func() {
		cleanup := fmt.Sprintf(
			"/usr/local/bin/virsh --connect '%s' destroy %s >/dev/null 2>&1 || true; "+
				"/usr/local/bin/virsh --connect '%s' undefine %s --managed-save >/dev/null 2>&1 || "+
				"/usr/local/bin/virsh --connect '%s' undefine %s >/dev/null 2>&1 || true; "+
				"/nix/var/nix/profiles/default/bin/busybox rm -f %s",
			libvirtURI, libvirtDomainName,
			libvirtURI, libvirtDomainName,
			libvirtURI, libvirtDomainName,
			domainXMLPath,
		)

		cleanupOutput, cleanupExitCode := suite.RunDebugContainer(suite.ctx, node, "/nix/var/nix/profiles/default/bin/sh", "-c", cleanup)
		if cleanupExitCode != 0 {
			suite.T().Logf("failed to clean up libvirt domain: %s", cleanupOutput)
		}
	}()

	suite.runVirsh(node, "define", domainXMLPath)
	suite.runVirsh(node, "start", libvirtDomainName)
	suite.Require().Equal("running", suite.runVirsh(node, "domstate", libvirtDomainName))
	suite.assertConsoleRejected(nodeCtx, libvirtDomainName, codes.NotFound)

	pidBeforeReboot, err := suite.libvirtDomainPID(nodeCtx)
	suite.Require().NoError(err)
	suite.Require().NotZero(pidBeforeReboot, "expected QEMU to run domain %q", libvirtDomainName)

	if testing.Short() {
		suite.T().Skip("skipping service restart and reboot checks in short mode")
	}

	virtqemudPID, err := safe.ReaderGetByID[*runtime.ServicePID](nodeCtx, suite.Client.State(), "ext-virtqemud")
	suite.Require().NoError(err)

	_, err = suite.Client.ServiceRestart(nodeCtx, "ext-virtqemud")
	suite.Require().NoError(err)

	rtestutils.AssertResource(
		nodeCtx, suite.T(), suite.Client.State(),
		"ext-virtqemud",
		func(servicePID *runtime.ServicePID, asrt *assert.Assertions) {
			asrt.NotEqual(virtqemudPID.TypedSpec().PID, servicePID.TypedSpec().PID)
		},
	)

	suite.Require().Equal("running", suite.runVirsh(node, "domstate", libvirtDomainName))

	// The last observed PID and error are reported on failure: 0 means QEMU is gone, another PID
	// means QEMU was restarted, an error means the process list could not be read.
	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		pidAfterServiceRestart, err := suite.libvirtDomainPID(nodeCtx)
		if !assert.NoError(collect, err) {
			return
		}

		assert.Equal(collect, pidBeforeReboot, pidAfterServiceRestart, "QEMU PID after the service restart")
	}, 30*time.Second, 100*time.Millisecond, "service restart must preserve the QEMU process with PID %d", pidBeforeReboot)

	if !suite.hostRebootSupported() {
		suite.T().Skip("skipping the host reboot check as host reboots are only supported on qemu")
	}

	// Node-level reboot check: this suite runs without Kubernetes.
	suite.AssertRebootedNoChecks(
		suite.ctx, node, func(nodeCtx context.Context) error {
			return base.IgnoreGRPCUnavailable(suite.Client.Reboot(nodeCtx))
		}, 5*time.Minute,
	)

	suite.WaitForBootDone(suite.ctx)
	suite.AssertServicesRunning(suite.ctx, node, map[string]string{"ext-virtqemud": "Running"})
	suite.Require().Regexp(`(?m)^Managed save:\s+yes$`, suite.runVirsh(node, "dominfo", libvirtDomainName))

	pidAfterReboot, err := suite.libvirtDomainPID(nodeCtx)
	suite.Require().NoError(err)
	suite.Require().Zero(pidAfterReboot, "managed-saved domain must not have a running QEMU process")

	suite.runVirsh(node, "start", libvirtDomainName)
	suite.Require().Equal("running", suite.runVirsh(node, "domstate", libvirtDomainName))
	suite.Require().Regexp(`(?m)^Managed save:\s+no$`, suite.runVirsh(node, "dominfo", libvirtDomainName))

	pidAfterRestore, err := suite.libvirtDomainPID(nodeCtx)
	suite.Require().NoError(err)
	suite.Require().NotZero(pidAfterRestore, "expected QEMU to restore domain %q", libvirtDomainName)
}

func (suite *LibvirtSuite) assertConsoleRejected(ctx context.Context, name string, code codes.Code) {
	suite.T().Helper()

	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	stream, err := suite.Client.HypervisorService().ConsoleStream(streamCtx)
	suite.Require().NoError(err)
	suite.Require().NoError(stream.Send(&machine.ConsoleRequest{
		Request: &machine.ConsoleRequest_Attach{
			Attach: &machine.ConsoleAttach{
				Name: name,
			},
		},
	}))

	_, err = stream.Recv()
	suite.Require().Equal(code, status.Code(err), "console attach for %q returned %v", name, err)
}

// assertScreenshotRejected checks that a screenshot of the virtual machine fails with code.
func (suite *LibvirtSuite) assertScreenshotRejected(ctx context.Context, name string, code codes.Code) {
	suite.T().Helper()

	stream, err := suite.Client.HypervisorService().Screenshot(ctx, &machine.VirtualMachineScreenshotRequest{Name: name})
	if err == nil {
		_, err = stream.Recv()
	}

	suite.Require().Equal(code, status.Code(err), "screenshot of %q returned %v", name, err)
}

// liveDomain returns the definition libvirt runs for a virtual machine.
func (suite *LibvirtSuite) liveDomain(node, name string) libvirtxml.Domain {
	suite.T().Helper()

	var domain libvirtxml.Domain

	suite.Require().NoError(domain.Unmarshal(suite.runVirsh(node, "dumpxml", name)))
	suite.Require().NotNil(domain.Devices)

	return domain
}

// assertLiveVideo checks the single video device libvirt runs; zero vramKiB accepts libvirt's default.
func (suite *LibvirtSuite) assertLiveVideo(node, name, model string, vramKiB uint) {
	suite.T().Helper()

	videos := suite.liveDomain(node, name).Devices.Videos
	suite.Require().Len(videos, 1, "guest must have one video device")
	suite.Require().Equal(model, videos[0].Model.Type, "video model")

	if vramKiB != 0 {
		suite.Require().Equal(vramKiB, videos[0].Model.VRam, "video VRAM in KiB")
	}
}

func (suite *LibvirtSuite) libvirtDomainPID(ctx context.Context) (int32, error) {
	response, err := suite.Client.Processes(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to list processes: %w", err)
	}

	for _, message := range response.Messages {
		for _, process := range message.Processes {
			if strings.Contains(process.Executable, "/qemu-system-") && strings.Contains(process.Args, "guest="+libvirtDomainName+",") {
				return process.Pid, nil
			}
		}
	}

	return 0, nil
}

func init() {
	allSuites = append(allSuites, new(DomainSuite))
}
