// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package qemu

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/siderolabs/go-blockdevice/v2/blkid"
	"github.com/siderolabs/go-blockdevice/v2/partitioning/gpt"

	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/provision/providers/qemu/internal/numa"
	"github.com/siderolabs/talos/pkg/provision/providers/qemu/internal/serialprompt"
	"github.com/siderolabs/talos/pkg/provision/providers/vm"
)

const (
	// qemuStartAttempts bounds how many times QEMU is launched before giving up on the VM.
	qemuStartAttempts = 5

	// qemuStartBackoff is the delay before the first relaunch, doubled on every further attempt.
	qemuStartBackoff = 500 * time.Millisecond

	// qemuStartupGracePeriod separates "QEMU never came up" from "the VM ran and then died": a
	// process which exits with an error this soon after being started never got to run the VM.
	qemuStartupGracePeriod = 5 * time.Second

	// xhciID is the QEMU id of the single xHCI controller shared by the USB disks and the USB boot stick.
	xhciID = "xhci"
)

// LaunchConfig is passed in to the Launch function over stdin.
type LaunchConfig struct {
	StatePath string

	// VM options
	DiskPaths                 []string
	DiskDrivers               []string
	DiskTags                  []string
	DiskSerials               []string
	DiskBlockSizes            []uint
	VCPUCount                 int64
	NUMANodes                 int
	MemSize                   int64
	MemShmPath                string
	KernelImagePath           string
	InitrdPath                string
	ISOPath                   string
	USBPath                   string
	UKIPath                   string
	ExtraISOPath              string
	PFlashImages              []string
	PFlashSpec                []PFlash
	KernelArgs                string
	SDStubKernelArgs          string
	MonitorPath               string
	DefaultBootOrder          string
	BootloaderEnabled         bool
	TPMConfig                 tpmConfig
	NodeUUID                  uuid.UUID
	BadRTC                    bool
	ArchitectureData          Arch
	IOMMUEnabled              bool
	TPM2PPIEnabled            bool
	IPMIEnabled               bool
	SkipInjectingExtraCmdline bool

	// Talos config
	Config string

	// PXE
	TFTPServer       string
	BootFilename     string
	IPXEBootFileName string

	// API
	APIBindAddress *net.TCPAddr

	// ExtraQEMUArgs is appended verbatim to the QEMU command line.
	ExtraQEMUArgs []string

	// sd-stub
	sdStubExtraCmdline       string
	sdStubExtraCmdlineConfig string

	// platform specific Network configuration
	Network networkConfig

	VMMac string

	// FabricUplinks describes additional L2-only BGP test NICs backed by a CNI bridge in the root
	// namespace and tc-redirect-tap in the node namespace.
	FabricUplinks []FabricUplink

	// CLOSNoNet0 means this node has no management net0 (no CNI bridge) — only the fabric uplinks. The
	// netns is still created; the net0 netdev, net0 CNI, and IPAM dump are skipped.
	CLOSNoNet0 bool

	// virtioNetDeviceArgs is appended to every virtio-net-pci device: it disables the GSO over UDP
	// tunnel offload on QEMU versions which have it (see virtioNetTunnelOffloadProperties).
	virtioNetDeviceArgs string

	// signals
	c chan os.Signal

	// controller
	controller *Controller
}

// tpm2PPIBootMediaSupported reports whether the in-process reset can switch the boot media as a
// relaunch would: it can switch the ISO, but not drop a USB stick or a direct kernel boot.
func (config *LaunchConfig) tpm2PPIBootMediaSupported() bool {
	return config.USBPath == "" && (config.ISOPath != "" || (config.UKIPath == "" && config.KernelImagePath == ""))
}

func (config *LaunchConfig) qmpPath() string {
	return filepath.Join(config.StatePath, config.Network.Hostname+".qmp")
}

// FabricUplink is an additional L2-only BGP test NIC connected via tc-redirect-tap to the node netns.
type FabricUplink struct {
	BridgeName  string // host bridge name (root ns); the host fabric peer is reachable here
	CNIConfList string // CNI conflist (bridge + tc-redirect-tap), with no IPAM
	IfName      string // CNI runtimeConf IfName, unique within the node netns

	// filled by withNetworkContext at launch time
	mac     string
	tapName string
}

type networkConfigBase struct {
	BridgeName   string
	IPs          []netip.Addr
	CIDRs        []netip.Prefix
	GatewayAddrs []netip.Addr
	Hostname     string
	MTU          int
	Nameservers  []netip.Addr
}

type tpmConfig struct {
	NodeName string
	StateDir string

	TPM2 bool
}

// launchVM runs qemu with args built based on config.
//
//nolint:gocyclo,cyclop
func launchVM(config *LaunchConfig) error {
	bootOrder := config.DefaultBootOrder

	if config.controller.ForcePXEBoot() {
		bootOrder = "nc"
	}

	// with hardware acceleration, pass through the host CPU model as is,
	// `max` is only needed for TCG (and it might enable features with broken dependencies under KVM)
	cpuArg := "max"

	if config.ArchitectureData.acceleratorAvailable() {
		cpuArg = "host"
	}

	if config.BadRTC {
		cpuArg += ",-kvmclock"
	}

	args := []string{
		"-m", strconv.FormatInt(config.MemSize, 10),
		"-smp", numa.SMPArg(config.VCPUCount, config.NUMANodes),
		"-cpu", cpuArg,
		// don't create default devices (VGA, CD-ROM, serial, parallel, monitor, etc.),
		// everything the VM needs is declared explicitly (VGA is added back below on amd64)
		"-nodefaults",
		"-nographic",
		// serial console goes to stdio (the node log file), as `-nodefaults` disables the default serial port
		"-serial", "stdio",
	}

	// display device goes first to keep it at the same PCI slot as the QEMU default one
	args = append(args, config.ArchitectureData.DisplayDeviceArgs()...)

	args = append(args,
		// TODO: uncomment the following line to get another eth interface not connected to anything
		// "-nic", "tap,model=e1000,script=no,downscript=no",
		"-device", "virtio-rng-pci",
		"-device", "virtio-balloon,deflate-on-oom=on",
		"-monitor", fmt.Sprintf("unix:%s,server,nowait", config.MonitorPath),
		"-boot", fmt.Sprintf("order=%s,reboot-timeout=5000", bootOrder),
		"-smbios", fmt.Sprintf("type=1,uuid=%s", config.NodeUUID),
		"-chardev", fmt.Sprintf("socket,path=%s/%s.sock,server=on,wait=off,id=qga0", config.StatePath, config.Network.Hostname),
		"-device", "virtio-serial",
		"-device", "virtserialport,chardev=qga0,name=org.qemu.guest_agent.0",
		"-device", "i6300esb,id=watchdog0",
		"-watchdog-action", "pause",
	)

	if config.TPM2PPIEnabled {
		args = append(args,
			"-action", "reboot=shutdown,shutdown=pause",
			"-qmp", fmt.Sprintf("unix:%s,server=on,wait=off", config.qmpPath()),
		)
	} else {
		args = append(args, "-no-reboot")
	}

	// Fedora's OVMF binds virtio-keyboard and drops F12, so the PPI prompt is answered on a USB
	// keyboard, which only receives keys when it is the sole keyboard
	if !config.TPM2PPIEnabled {
		args = append(args, "-device", "virtio-keyboard-pci")
	} else {
		args = append(args, "-device", "qemu-xhci,id=ppi-xhci", "-device", "usb-kbd,bus=ppi-xhci.0")
	}

	memory, err := numa.MemoryArgs(numa.Config{
		MemShmPath:  config.MemShmPath,
		DiskDrivers: config.DiskDrivers,
		VCPUs:       config.VCPUCount,
		MemoryMiB:   config.MemSize,
		Nodes:       config.NUMANodes,
	})
	if err != nil {
		return err
	}

	args = append(args, memory...)

	// management net0 (skipped for authentic full-CLOS nodes, which have only fabric uplinks).
	if !config.CLOSNoNet0 {
		args = append(args,
			"-netdev", getNetdevParams(config.Network, "net0"),
			"-device", fmt.Sprintf("virtio-net-pci,netdev=net0,mac=%s,host_mtu=%d%s", config.VMMac, config.Network.MTU, config.virtioNetDeviceArgs),
		)
	}

	// dedicated BGP fabric uplinks: each is a NIC on its own per-uplink CNI bridge. tapName is filled by
	// withNetworkContext (Linux); on platforms without fabric provisioning it stays empty and the uplink
	// is skipped.
	for i, link := range config.FabricUplinks {
		if link.tapName == "" {
			continue
		}

		args = append(args,
			"-netdev", fmt.Sprintf("tap,id=fabric%d,ifname=%s,script=no,downscript=no", i, link.tapName),
			"-device", fabricDevice(config, i, link),
		)
	}

	var (
		scsiAttached, ahciAttached, nvmeAttached, megaraidAttached, xhciAttached bool
		ahciBus                                                                  int
	)

	for i, disk := range config.DiskPaths {
		driver := config.DiskDrivers[i]
		blockSize := config.DiskBlockSizes[i]

		tag := config.DiskTags[i]
		if tag == "" {
			tag = fmt.Sprintf("disk%d", i)
		}

		serial := ""
		if config.DiskSerials[i] != "" {
			serial = ",serial=" + config.DiskSerials[i]
		}

		switch driver {
		case "virtio":
			args = append(
				args,
				"-drive", fmt.Sprintf("id=virtio%d,format=raw,if=none,file=%s,cache=unsafe", i, disk),
				"-device", fmt.Sprintf("virtio-blk-pci,drive=virtio%d,logical_block_size=%d,physical_block_size=%d%s", i, blockSize, blockSize, serial),
			)

		case "ide":
			args = append(args, "-drive", fmt.Sprintf("format=raw,if=ide,file=%s,cache=unsafe", disk))

		case "ahci":
			if !ahciAttached {
				args = append(args, "-device", "ahci,id=ahci0")
				ahciAttached = true
			}

			args = append(
				args,
				"-drive", fmt.Sprintf("id=ide%d,format=raw,if=none,file=%s,cache=unsafe", i, disk),
				"-device", fmt.Sprintf("ide-hd,drive=ide%d,bus=ahci0.%d", i, ahciBus),
			)

			ahciBus++

		case "scsi":
			if !scsiAttached {
				args = append(args, "-device", "virtio-scsi-pci,id=scsi0")
				scsiAttached = true
			}

			args = append(
				args,
				"-drive", fmt.Sprintf("id=scsi%d,format=raw,if=none,file=%s,discard=unmap,cache=unsafe", i, disk),
				"-device", fmt.Sprintf("scsi-hd,drive=scsi%d,bus=scsi0.0,logical_block_size=%d,physical_block_size=%d", i, blockSize, blockSize),
			)

		case "nvme":
			if !nvmeAttached {
				// [TODO]: once Talos is fixed, use multipath NVME: https://qemu-project.gitlab.io/qemu/system/devices/nvme.html
				args = append(
					args,
					"-device", "nvme,id=nvme-ctrl-0,serial=deadbeef",
				)
				nvmeAttached = true
			}

			args = append(
				args,
				"-drive", fmt.Sprintf("id=nvme%d,format=raw,if=none,file=%s,discard=unmap,cache=unsafe", i, disk),
				"-device", fmt.Sprintf("nvme-ns,drive=nvme%d,logical_block_size=%d,physical_block_size=%d", i, blockSize, blockSize),
			)

		case "megaraid":
			if !megaraidAttached {
				args = append(args,
					"-device", "megasas-gen2,id=scsi1")

				megaraidAttached = true
			}

			args = append(
				args,
				"-drive", fmt.Sprintf("id=scsi%d,format=raw,if=none,file=%s,discard=unmap,cache=unsafe", i, disk),
				"-device", fmt.Sprintf("scsi-hd,drive=scsi%d,bus=scsi1.0,channel=0,scsi-id=%d,lun=0,logical_block_size=%d,physical_block_size=%d", i, i, blockSize, blockSize),
			)

		case "usb":
			if !xhciAttached {
				args = append(args, "-device", "nec-usb-xhci,id="+xhciID)
				xhciAttached = true
			}

			args = append(
				args,
				"-drive", fmt.Sprintf("id=usb%d,format=raw,if=none,file=%s,discard=unmap,cache=unsafe", i, disk),
				"-device", fmt.Sprintf("usb-storage,bus=%s.0,drive=usb%d,logical_block_size=%d,physical_block_size=%d%s", xhciID, i, blockSize, blockSize, serial),
			)

		case "mmc":
			// an SDHCI controller has a single slot, so each card gets its own controller;
			// QEMU attaches the card to the first SD bus with a free slot, i.e. the controller just added
			//
			// SD cards have a fixed 512-byte block size, and the image size must be a power of two (see CreateDisks)
			args = append(
				args,
				"-device", fmt.Sprintf("sdhci-pci,id=sdhci%d", i),
				"-drive", fmt.Sprintf("id=mmc%d,format=raw,if=none,file=%s,discard=unmap,cache=unsafe", i, disk),
				"-device", fmt.Sprintf("sd-card,drive=mmc%d", i),
			)

		case "virtiofs":
			if runtime.GOOS != "linux" {
				return fmt.Errorf("virtiofs driver is only supported on linux hosts")
			}

			args = append(
				args,
				"-chardev", fmt.Sprintf("socket,id=char%d,path=%s", i, disk),
				"-device", fmt.Sprintf("vhost-user-fs-pci,queue-size=1024,chardev=char%d,tag=%s", i, tag),
			)

		default:
			return fmt.Errorf("unsupported disk driver %q", driver)
		}
	}

	args = append(args, config.ArchitectureData.getMachineArgs(config.IOMMUEnabled)...)

	pflashArgs := make([]string, 2*len(config.PFlashImages))
	for i := range config.PFlashImages {
		pflashArgs[2*i] = "-drive"
		pflashArgs[2*i+1] = fmt.Sprintf("file=%s,format=raw,if=pflash", config.PFlashImages[i])
	}

	args = append(args, pflashArgs...)

	if config.ExtraISOPath != "" {
		args = append(
			args,
			"-drive",
			fmt.Sprintf("id=cdrom1,file=%s,media=cdrom", config.ExtraISOPath),
		)
	}

	// check if disk is empty/wiped
	diskBootable, err := checkPartitions(config)
	if err != nil {
		return err
	}

	if !diskBootable && config.TPMConfig.NodeName == "" {
		// When the guest disk has been wiped externally we will re-attach
		// boot media (ISO/USB/UKI/kernel) below - but UEFI keeps the
		// previous Talos install's Boot#### entries in the variable store
		// (flash1.img), and they point at the now-erased ESP. Without a
		// reset, UEFI tries those entries first, fails, and never falls
		// through to the freshly-attached boot media. Convention: pflash
		// index 1 is the variable store, index 0 is the firmware code.
		//
		// Skip wiping if TPM is enabled - vars contain SecureBoot state,
		// so we can't wipe them without losing SecureBoot state.
		if len(config.PFlashSpec) >= 2 && len(config.PFlashImages) >= 2 {
			if err := writePFlashImage(config.PFlashImages[1], config.PFlashSpec[1]); err != nil {
				return fmt.Errorf("reset UEFI variable store: %w", err)
			}
		}
	}

	if config.TPMConfig.NodeName != "" {
		tpm2SocketPath := filepath.Join(config.TPMConfig.StateDir, "swtpm.sock")

		swtpmArgs := []string{
			"socket",
			"--tpmstate",
			fmt.Sprintf("dir=%s,mode=0644", config.TPMConfig.StateDir),
			"--ctrl",
			fmt.Sprintf("type=unixio,path=%s", tpm2SocketPath),
			"--pid",
			fmt.Sprintf("file=%s", filepath.Join(config.TPMConfig.StateDir, "swtpm.pid")),
			"--log",
			fmt.Sprintf("file=%s,level=20", filepath.Join(config.TPMConfig.StateDir, "swtpm.log")),
		}

		if config.TPMConfig.TPM2 {
			swtpmArgs = append(swtpmArgs, "--tpm2")
		}

		cmd := exec.Command("swtpm", swtpmArgs...) //nolint:noctx // runs in background

		log.Printf("starting swtpm: %s", cmd.String())

		if err := cmd.Start(); err != nil {
			return err
		}

		if err := waitForFileToExist(tpm2SocketPath, 5*time.Second); err != nil {
			return err
		}

		args = append(
			args,
			config.ArchitectureData.TPMDeviceArgs(tpm2SocketPath)...,
		)
	}

	if config.IPMIEnabled {
		ipmiArgs, err := config.ArchitectureData.IPMIDeviceArgs()
		if err != nil {
			return err
		}

		args = append(args, ipmiArgs...)
	}

	// ref: https://wiki.qemu.org/Features/VT-d
	if config.IOMMUEnabled {
		args = append(
			args,
			"-device", "intel-iommu,intremap=on,device-iotlb=on",
			"-device", "ioh3420,id=pcie.1,chassis=1",
			"-device", "e1000,bus=pcie.1,netdev=net1",
			"-netdev", "tap,id=net1,vhostforce=on,script=no,downscript=no",
		)
	}

	// sdStubExtraCmdline is computed per-launch: the base value lives on the
	// shared *LaunchConfig, but the per-boot config URL must NOT be appended
	// back onto it, otherwise every relaunch (the for{} loop around launchVM)
	// accumulates another " talos.config=..." into the persistent field.
	sdStubExtraCmdline := config.sdStubExtraCmdline

	if !diskBootable || !config.BootloaderEnabled {
		// if the disk is bootable, and we were forced to disable disk bootloader,
		// we need to skip ISO/USB boot, as it will fall back to boot from disk
		skipBootloader := diskBootable && !config.BootloaderEnabled

		switch {
		case config.ISOPath != "" && !skipBootloader:
			args = append(
				args,
				"-drive",
				fmt.Sprintf("id=cdrom0,file=%s,media=cdrom", config.ISOPath),
			)
		case config.USBPath != "" && !skipBootloader:
			if !xhciAttached {
				args = append(args, "-device", "nec-usb-xhci,id="+xhciID)
			}

			args = append(
				args,
				"-drive", fmt.Sprintf("if=none,id=stick,format=raw,read-only=on,file=%s", config.USBPath),
				"-device", fmt.Sprintf("usb-storage,bus=%s.0,drive=stick,removable=on", xhciID),
			)
		case config.UKIPath != "":
			args = append(
				args,
				"-kernel", config.UKIPath,
				"-append", config.KernelArgs,
			)
		case config.KernelImagePath != "":
			args = append(
				args,
				"-kernel", config.KernelImagePath,
				"-initrd", config.InitrdPath,
				"-append", config.KernelArgs,
			)
		}
	}

	// the in-process reset switches the medium, so the drive has to exist from the start
	if config.TPM2PPIEnabled && config.ISOPath != "" && diskBootable {
		args = append(args, "-drive", "id=cdrom0,media=cdrom")
	}

	if (config.UKIPath != "" || config.KernelImagePath != "") && config.USBPath == "" && config.ISOPath == "" {
		// inject talos.config= into the boot, even if the disk is bootable,
		// as the tests might wipe just STATE partition relying on Talos being able to
		// re-download the config on boot
		//
		// but, don't activate this on USB/ISO boot options
		sdStubExtraCmdline += config.sdStubExtraCmdlineConfig
	}

	if !config.SkipInjectingExtraCmdline {
		args = append(
			args,
			"-smbios", fmt.Sprintf("type=11,value=%s=%s", constants.SDStubCmdlineExtraOEMVar, sdStubExtraCmdline),
		)
	}

	if config.BadRTC {
		args = append(
			args,
			"-rtc",
			"base=2011-11-11T11:11:00,clock=rt",
		)
	}

	// Extra caller-supplied QEMU arguments (e.g. an emulated BMC device set),
	// appended last so they can reference devices declared above.
	args = append(args, config.ExtraQEMUArgs...)

	// QEMU runs with `-no-reboot`, so every reboot of the VM is a relaunch, and a relaunch can lose
	// a race against the host services backing the VM's devices. The known case is virtiofsd: it
	// exits whenever its vhost-user client disconnects and its supervisor restarts it, so for a
	// moment after the VM goes down its socket is stale and QEMU gives up with
	// `Failed to connect to '...': Connection refused` instead of retrying the chardev itself.
	// Without a retry here the node stays down for the rest of the cluster's lifetime.
	var launchErr error

	for attempt := range qemuStartAttempts {
		launchErr = runQemu(config, args)

		if !errors.Is(launchErr, errQemuStartFailed) || attempt == qemuStartAttempts-1 {
			break
		}

		backoff := qemuStartBackoff << attempt

		fmt.Fprintf(os.Stderr, "%s, retrying in %s (attempt %d of %d)\n", launchErr, backoff, attempt+1, qemuStartAttempts)

		select {
		case <-time.After(backoff):
		case sig := <-config.c:
			fmt.Fprintf(os.Stderr, "exiting VM as signal %s was received\n", sig)

			return errors.New("process stopped")
		}
	}

	return launchErr
}

// errQemuStartFailed marks a QEMU process which never got past its own startup, as opposed to a VM
// which ran for a while and then died: only the former is worth relaunching.
var errQemuStartFailed = errors.New("QEMU failed to start")

// runQemu starts QEMU with the given args and supervises it until the VM exits or is stopped.
//
//nolint:gocyclo
func runQemu(config *LaunchConfig, args []string) error {
	fmt.Fprintf(os.Stderr, "starting %s with args:\n%s\n", config.ArchitectureData.QemuExecutable(), strings.Join(args, " "))
	cmd := exec.Command( //nolint:noctx // runs in background
		config.ArchitectureData.QemuExecutable(),
		args...,
	)

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	prompts := make(chan struct{}, 1)

	if config.TPM2PPIEnabled {
		cmd.Stdout = io.MultiWriter(os.Stdout, &serialprompt.Watcher{Prompt: []byte("Press F12 "), Hit: prompts})
	}

	if err := startQemuCmd(config, cmd); err != nil {
		return fmt.Errorf("%w: %w", errQemuStartFailed, err)
	}

	if config.TPM2PPIEnabled {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		go superviseInProcessReset(ctx, config, prompts)
	}

	startedAt := time.Now()

	done := make(chan error)

	go func() {
		done <- cmd.Wait()
	}()

	for {
		select {
		case sig := <-config.c:
			fmt.Fprintf(os.Stderr, "exiting VM as signal %s was received\n", sig)

			if err := cmd.Process.Kill(); err != nil {
				return fmt.Errorf("failed to kill process %w", err)
			}

			<-done

			return errors.New("process stopped")
		case err := <-done:
			if err != nil {
				if time.Since(startedAt) < qemuStartupGracePeriod {
					return fmt.Errorf("%w: %w", errQemuStartFailed, err)
				}

				return fmt.Errorf("process exited with error %s", err)
			}

			// graceful exit
			return nil
		case command := <-config.controller.CommandsCh():
			if command == VMCommandStop {
				gracePeriod := config.controller.GracePeriod()

				if gracePeriod > 0 {
					fmt.Fprintf(os.Stderr, "gracefully shutting down VM via QEMU monitor (timeout %s)\n", gracePeriod)

					if err := sendMonitorCommand(config.MonitorPath, "system_powerdown"); err != nil {
						fmt.Fprintf(os.Stderr, "failed to send system_powerdown: %s, falling back to kill\n", err)
					} else {
						select {
						case err := <-done:
							if err != nil {
								return fmt.Errorf("process exited with error %s", err)
							}

							return nil
						case <-time.After(gracePeriod):
							fmt.Fprintf(os.Stderr, "graceful shutdown timed out, killing VM\n")
						}
					}
				}

				if err := cmd.Process.Kill(); err != nil {
					return fmt.Errorf("failed to kill process %w", err)
				}

				<-done

				return nil
			}
		}
	}
}

func fabricDevice(config *LaunchConfig, index int, link FabricUplink) string {
	// With net0 present (Phase 1), e1000 avoids colliding with the net0 alias selector
	// (link.driver == "virtio_net"). A full-CLOS node has no net0, so the fabric NICs are virtio.
	if !config.CLOSNoNet0 {
		return fmt.Sprintf("e1000,netdev=fabric%d,mac=%s", index, link.mac)
	}

	// Pin to a known PCI slot so the guest kernel interface name is deterministic. Advertise the host
	// fabric MTU as well; otherwise virtio defaults to 1500 even when the CNI bridge uses a lower MTU.
	return fmt.Sprintf(
		"virtio-net-pci,netdev=fabric%d,mac=%s,addr=0x%x,host_mtu=%d%s",
		index,
		link.mac,
		vm.CLOSFabricPCIBase+index,
		config.Network.MTU,
		config.virtioNetDeviceArgs,
	)
}

func sendMonitorCommand(monitorPath, command string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", monitorPath)
	if err != nil {
		return fmt.Errorf("failed to connect to QEMU monitor: %w", err)
	}

	defer conn.Close() //nolint:errcheck

	if _, err = fmt.Fprintf(conn, "%s\n", command); err != nil {
		return fmt.Errorf("failed to send command: %w", err)
	}

	return nil
}

// Launch a control process around qemu VM manager.
//
// This function is invoked from 'talosctl qemu-launch' hidden command
// and wraps starting, controlling 'qemu' VM process.
//
// Launch restarts VM forever until control process is stopped itself with a signal.
//
// Process is expected to receive configuration on stdin. Current working directory
// should be cluster state directory, process output should be redirected to the
// logfile in state directory.
//
// When signals SIGINT, SIGTERM are received, control process stops qemu and exits.
//
//nolint:gocyclo
func Launch() error {
	var config LaunchConfig

	ctx := context.Background()

	if err := vm.ReadConfig(&config); err != nil {
		return err
	}

	config.c = vm.ConfigureSignals()
	config.controller = NewController()

	virtioNetProperties, err := virtioNetDeviceProperties(ctx, config.ArchitectureData.QemuExecutable())
	if err != nil {
		return err
	}

	config.virtioNetDeviceArgs = virtioNetTunnelOffloadArgs(virtioNetProperties)

	apiBindAddrs, err := netip.ParseAddr(config.APIBindAddress.IP.String())
	if err != nil {
		return err
	}

	httpServer, err := vm.NewHTTPServer(ctx, apiBindAddrs, config.APIBindAddress.Port, []byte(config.Config), config.controller)
	if err != nil {
		return err
	}

	httpServer.Serve()
	defer httpServer.Shutdown(ctx) //nolint:errcheck

	if err := patchKernelArgs(&config, httpServer.GetAddr()); err != nil {
		return err
	}

	return withNetworkContext(ctx, &config, func(config *LaunchConfig) error {
		// full-CLOS nodes have no net0 and no DHCP, so there are no IPAM records to dump.
		if !config.CLOSNoNet0 {
			if err = dumpIpam(*config); err != nil {
				return err
			}
		}

		for {
			for config.controller.PowerState() != PoweredOn {
				select {
				case <-config.controller.CommandsCh():
					// machine might have been powered on
				case sig := <-config.c:
					fmt.Fprintf(os.Stderr, "exiting stopped launcher as signal %s was received\n", sig)

					return errors.New("process stopped")
				}
			}

			if err := launchVM(config); err != nil {
				return err
			}
		}
	})
}

func patchKernelArgs(config *LaunchConfig, httpServerAddr net.Addr) error {
	configServerAddr, err := getConfigServerAddr(httpServerAddr, *config)
	if err != nil {
		return err
	}

	config.sdStubExtraCmdline = "console=ttyS0"

	if config.SDStubKernelArgs != "" {
		config.sdStubExtraCmdline += " " + config.SDStubKernelArgs
	}

	if strings.Contains(config.KernelArgs, "{TALOS_CONFIG_URL}") {
		config.KernelArgs = strings.ReplaceAll(config.KernelArgs, "{TALOS_CONFIG_URL}", fmt.Sprintf("http://%s/config.yaml", configServerAddr))
		config.sdStubExtraCmdlineConfig = fmt.Sprintf(" talos.config=http://%s/config.yaml", httpServerAddr)
	}

	return nil
}

func waitForFileToExist(path string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			if _, err := os.Stat(path); err == nil {
				return nil
			}
		}

		time.Sleep(100 * time.Millisecond)
	}
}

func dumpIpam(config LaunchConfig) error {
	for j := range config.Network.CIDRs {
		nameservers := make([]netip.Addr, 0, len(config.Network.Nameservers))

		// filter nameservers by IPv4/IPv6 matching IPs
		for i := range config.Network.Nameservers {
			if config.Network.IPs[j].Is6() {
				if config.Network.Nameservers[i].Is6() {
					nameservers = append(nameservers, config.Network.Nameservers[i])
				}
			} else {
				if config.Network.Nameservers[i].Is4() {
					nameservers = append(nameservers, config.Network.Nameservers[i])
				}
			}
		}

		// dump node IP/mac/hostname for dhcp
		if err := vm.DumpIPAMRecord(config.StatePath, vm.IPAMRecord{
			IP:               config.Network.IPs[j],
			Netmask:          byte(config.Network.CIDRs[j].Bits()),
			MAC:              config.VMMac,
			Hostname:         config.Network.Hostname,
			Gateway:          config.Network.GatewayAddrs[j],
			MTU:              config.Network.MTU,
			Nameservers:      nameservers,
			TFTPServer:       config.TFTPServer,
			IPXEBootFilename: config.IPXEBootFileName,
		}); err != nil {
			return err
		}
	}

	return nil
}

func checkPartitions(config *LaunchConfig) (bool, error) {
	info, err := blkid.ProbePath(config.DiskPaths[0], blkid.WithSectorSize(config.DiskBlockSizes[0]))
	if err != nil {
		return false, fmt.Errorf("error probing disk: %w", err)
	}

	switch info.Name {
	case "gpt":
		return len(info.Parts) > 0, nil
	case "linux_raid_member":
		// md member superblock survives a wipe of the array contents, so look inside:
		// with metadata 1.0 (bootable mirror), the array data starts at offset 0 of the member,
		// so the GPT of the array (if any) is readable directly from the member disk.
		//
		// check directly skipping blkid, as blkid would prefere MD label over GPT always.
		return checkRAIDMemberPartitions(config)
	default:
		return false, nil
	}
}

func checkRAIDMemberPartitions(config *LaunchConfig) (bool, error) {
	f, err := os.Open(config.DiskPaths[0])
	if err != nil {
		return false, fmt.Errorf("error opening disk: %w", err)
	}

	defer f.Close() //nolint:errcheck

	dev, err := gpt.DeviceFromFile(f, gpt.WithFileSectorSize(config.DiskBlockSizes[0]))
	if err != nil {
		return false, fmt.Errorf("error opening disk: %w", err)
	}

	table, err := gpt.Read(dev)
	if err != nil {
		// no (valid) GPT inside the array
		return false, nil //nolint:nilerr
	}

	return len(table.Partitions()) > 0, nil
}
