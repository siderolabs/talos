// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hypervisor

//docgen:jsonschema

import (
	"errors"
	"fmt"
	"slices"

	"github.com/siderolabs/gen/optional"
	"github.com/siderolabs/go-pointer"

	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/internal/registry"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
	"github.com/siderolabs/talos/pkg/machinery/config/types/runtime"
	"github.com/siderolabs/talos/pkg/machinery/config/validation"
	"github.com/siderolabs/talos/pkg/machinery/hypervisorhelpers"
)

// VirtualMachineConfigKind is a config document kind.
const VirtualMachineConfigKind = "VirtualMachineConfig"

func init() {
	registry.Register(VirtualMachineConfigKind, func(version string) config.Document {
		switch version {
		case versionV1Alpha1:
			return &VirtualMachineConfigV1Alpha1{}
		default:
			return nil
		}
	})
}

// Check interfaces.
var (
	_ config.VirtualMachineConfig           = &VirtualMachineConfigV1Alpha1{}
	_ config.NamedDocument                  = &VirtualMachineConfigV1Alpha1{}
	_ config.Validator                      = &VirtualMachineConfigV1Alpha1{}
	_ config.SecretDocument                 = &VirtualMachineConfigV1Alpha1{}
	_ config.VirtualMachineCPUConfig        = &VirtualMachineCPU{}
	_ config.VirtualMachineMemoryConfig     = &VirtualMachineMemory{}
	_ config.VirtualMachineBallooningConfig = &VirtualMachineBallooning{}
)

// VirtualMachineConfigV1Alpha1 is a virtual machine configuration document.
//
//	description: |
//	  VirtualMachineConfig declares a virtual machine run by Talos.
//
//	  This document is the skeleton of the virtual machine: the rest of the machine's shape
//	  (firmware, disks, network interfaces, guest seeding, consoles) is added to it over time,
//	  and every addition is a new field rather than a change to an existing one.
//
//	  Status is reported via `VirtualMachineStatus`.
//	examples:
//	  - value: exampleVirtualMachineConfigV1Alpha1()
//	alias: VirtualMachineConfig
//	schemaRoot: true
//	schemaMeta: v1alpha1/VirtualMachineConfig
type VirtualMachineConfigV1Alpha1 struct {
	meta.Meta `yaml:",inline"`

	//   description: |
	//     Name of the virtual machine.
	//
	//     Must be between 1 and 63 characters long, and can only contain ASCII letters,
	//     digits and hyphens. It is the ID used to address the virtual machine over the API.
	//   schemaRequired: true
	MetaName string `yaml:"name"`
	//   description: |
	//     Guest hardware profile name. Omission selects builtin `host`. Profile edits
	//     affect the next guest boot; custom names require a VirtualMachineProfileConfig.
	ProfileConfig *string `yaml:"profile,omitempty"`
	//   description: |
	//     Power state the virtual machine is driven towards.
	//   values:
	//     - running
	//     - stopped
	//     - suspended
	//   schemaRequired: true
	PowerStateConfig hypervisorhelpers.PowerState `yaml:"powerState"`
	//   description: |
	//     Processor settings for the virtual machine.
	//   schemaRequired: true
	CPUConfig VirtualMachineCPU `yaml:"cpu"`
	//   description: |
	//     Memory settings for the virtual machine.
	//   schemaRequired: true
	MemoryConfig VirtualMachineMemory `yaml:"memory"`
	//   description: |
	//     Firmware the virtual machine boots.
	//   schemaRequired: true
	FirmwareConfig VirtualMachineFirmware `yaml:"firmware"`
	//   description: |
	//     Disks attached to the virtual machine.
	//
	//     Removing a disk detaches it from the virtual machine; the volume backing it stays in
	//     its storage pool and is deleted separately.
	//
	//     A configuration patch merges into this list by disk name: a patch entry naming an
	//     existing disk updates that disk, and any other entry is appended. Removing a disk
	//     requires supplying the document in full.
	DisksConfig VirtualMachineDiskList `yaml:"disks,omitempty"`
	//   description: |
	//     Consoles attached to the virtual machine.
	//
	//     Optional; omitting it leaves both consoles detached.
	ConsoleConfig VirtualMachineConsole `yaml:"console,omitempty"`
	//   description: |
	//     Networking settings for the virtual machine.
	//
	//     Optional; a virtual machine with no interfaces has no network connectivity at all.
	NetworkingConfig VirtualMachineNetworking `yaml:"networking,omitempty"`
	//   description: |
	//     Settings which apply inside the guest.
	//
	//     Optional; omitting it leaves the guest to boot its image unmodified.
	GuestConfig VirtualMachineGuest `yaml:"guest,omitempty"`
	//   description: |
	//     Video device presented to the guest, with or without a VNC console.
	//     Optional; omitting it uses `vga` on amd64 and `virtio` on arm64, with libvirt's default VRAM.
	VideoConfig VirtualMachineVideo `yaml:"video,omitempty"`
}

// VirtualMachineVideo describes the virtual graphics device.
type VirtualMachineVideo struct {
	//   description: |
	//     Attach a video device.
	//
	//     Optional; defaults to true. It cannot be disabled while VNC is enabled, as a VNC
	//     console needs a display.
	VideoEnabled *bool `yaml:"enabled,omitempty"`
	//   description: |
	//     Video model: `vga` (default), `virtio`, `bochs`, or `cirrus`.
	//     On arm64 the device is always `virtio`, as the UEFI firmware draws only to it; this setting is ignored there.
	//   examples:
	//     - value: >
	//        "vga"
	//   schema:
	//     enum: ["", vga, virtio, bochs, cirrus]
	ModelConfig string `yaml:"model,omitempty"`
	//   description: |
	//     Video RAM in MiB for `vga` and `bochs`. Zero leaves libvirt's default.
	//     Nonzero values must be powers of two: 1–512 MiB for `vga`, 4–256 MiB for `bochs`.
	//     Must be zero for `virtio` and `cirrus`, for which libvirt ignores this setting.
	//     Ignored on arm64, where the device is always `virtio`.
	//     This does not set the guest's resolution or enable 3D acceleration.
	VRAMMiBConfig uint32 `yaml:"vramMiB,omitempty"`
}

// VirtualMachineCPU describes the processors presented to the guest and the host time they may consume.
//
// There is deliberately no matching memory ceiling. Guest memory is already fixed by `memory.size`,
// and libvirt advises against a QEMU memory hard limit: the emulator's own footprint over guest RAM
// is not predictable, and a limit guessed too low has the kernel kill the virtual machine.
type VirtualMachineCPU struct {
	//   description: |
	//     Number of virtual CPUs presented to the guest.
	//
	//     This is the total vCPU count, not a per-socket or per-core figure: how those vCPUs are
	//     laid out into sockets, cores and threads can be configured with `topology`.
	//   examples:
	//     - value: 4
	//   schemaRequired: true
	CPUCount uint32 `yaml:"count"`
	//   description: |
	//     Host CPU ceiling in millicores for the whole virtual machine, vCPUs and emulator threads
	//     together, mapped onto the domain's global CFS quota.
	//
	//     `1000m` is one host core. The ceiling is independent of `count`: a guest with four
	//     vCPUs and a `2000m` ceiling sees four processors but is scheduled for at most two cores
	//     of host time.
	//
	//     The ceiling also sets the virtual machine's CPU weight, as the kubelet weighs a pod by
	//     its CPU request: under contention the virtual machine gets a share proportional to its
	//     ceiling, and its slice and the virtual machine root weigh as the sum of the ceilings of
	//     the running virtual machines below them, never less than one core.
	//
	//     Optional; omitting it leaves the virtual machine bounded only by its vCPU count, and it
	//     weighs as one core per vCPU.
	//   examples:
	//     - value: '"3000m"'
	//   schema:
	//     type: string
	CPULimit string `yaml:"limit,omitempty"`
	//   description: |
	//     Optional guest CPU geometry and host CPU pinning.
	//
	//     Geometry counts describe the guest, not host CPU IDs. When any dimension is set,
	//     all three must be positive and their product must equal `count`.
	//     Pinning may be configured without guest geometry.
	TopologyConfig VirtualMachineCPUTopology `yaml:"topology,omitempty"`
	//   description: |
	//     Name of the `CPUPartitionConfig` slice of the virtual machine root this virtual machine
	//     runs in.
	//
	//     Optional; omitting it selects the CPUs of the root outside every named slice. A slice
	//     requires a CPU partition policy which bounds the virtual machine root, and the host CPU
	//     pins must stay within the CPUs of the selected slice.
	//   examples:
	//     - value: '"database"'
	CPUSlice string `yaml:"slice,omitempty"`
}

// VirtualMachineMemory describes the memory presented to the guest.
type VirtualMachineMemory struct {
	//   description: |
	//     Memory allocated to the guest at boot.
	//
	//     Size is specified in bytes, but can be expressed in human readable format, e.g. 4GiB.
	//   examples:
	//     - value: >
	//         "4GiB"
	//   schema:
	//     type: string
	//   schemaRequired: true
	MemorySize meta.ByteSize `yaml:"size"`
	//   description: |
	//     Memory ballooning settings.
	//
	//     Optional; ballooning is disabled when this section is omitted.
	BallooningConfig *VirtualMachineBallooning `yaml:"ballooning,omitempty"`
	//   description: |
	//     Host NUMA nodes the guest memory is placed on.
	//
	//     Optional; omitting it leaves placement to the host.
	NUMAConfig *VirtualMachineNUMA `yaml:"numa,omitempty"`
}

// VirtualMachineBallooning describes the virtio-balloon settings for a virtual machine.
type VirtualMachineBallooning struct {
	//   description: |
	//     Attach a virtio-balloon device, letting the host reclaim memory the guest is not using.
	//
	//     Ballooning only shrinks the guest below `memory.size`; growing beyond it is memory
	//     hot-add, which is a separate mechanism.
	//
	//     Optional; defaults to disabled.
	BallooningEnabled *bool `yaml:"enabled,omitempty"`
}

// NewVirtualMachineConfigV1Alpha1 creates a new virtual machine config document.
func NewVirtualMachineConfigV1Alpha1() *VirtualMachineConfigV1Alpha1 {
	return &VirtualMachineConfigV1Alpha1{
		MetaKind:       VirtualMachineConfigKind,
		MetaAPIVersion: versionV1Alpha1,
	}
}

func exampleVirtualMachineConfigV1Alpha1() *VirtualMachineConfigV1Alpha1 {
	cfg := NewVirtualMachineConfigV1Alpha1()
	cfg.MetaName = "vm1"
	cfg.CPUConfig = VirtualMachineCPU{
		CPUCount: 4,
		CPULimit: "3000m",
		TopologyConfig: VirtualMachineCPUTopology{
			TopologySockets: new(uint32(1)),
			TopologyCores:   new(uint32(2)),
			TopologyThreads: new(uint32(2)),
			PinningConfig: VirtualMachineCPUPinning{
				VCPUsConfig: []VirtualMachineVCPUPin{
					{PinVCPU: 0, PinCPUs: "8"},
					{PinVCPU: 1, PinCPUs: "9-10"},
				},
				EmulatorConfig: "0-1",
			},
		},
	}
	cfg.MemoryConfig = VirtualMachineMemory{
		MemorySize: meta.MustByteSize("4GiB"),
		BallooningConfig: &VirtualMachineBallooning{
			BallooningEnabled: new(true),
		},
		NUMAConfig: &VirtualMachineNUMA{
			NUMAMode:  hypervisorhelpers.VirtualMachineNUMAModeStrict,
			NUMANodes: "1",
		},
	}
	cfg.PowerStateConfig = hypervisorhelpers.PowerStateRunning
	cfg.FirmwareConfig = VirtualMachineFirmware{
		FirmwareType: hypervisorhelpers.VirtualMachineFirmwareTypeUEFI,
		SecureBootConfig: VirtualMachineFirmwareSecureBoot{
			SecureBootEnabled: new(true),
		},
	}
	cfg.DisksConfig = []VirtualMachineDisk{
		{
			DiskName:      "system",
			DiskPool:      "pool1",
			DiskSize:      meta.MustByteSize("20GiB"),
			DiskBootOrder: 1,
			ProvisionConfig: VirtualMachineDiskProvision{
				BlankConfig: &VirtualMachineDiskBlank{},
			},
		},
		{
			DiskName: "data",
			DiskPool: "pool1",
			DiskSize: meta.MustByteSize("100GiB"),
			ProvisionConfig: VirtualMachineDiskProvision{
				BlankConfig: &VirtualMachineDiskBlank{},
			},
		},
		{
			DiskName:      "install",
			DiskPool:      "pool1",
			DiskType:      hypervisorhelpers.VirtualMachineDiskTypeCDROM,
			DiskBootOrder: 2,
			ProvisionConfig: VirtualMachineDiskProvision{
				FromImageConfig: &VirtualMachineDiskFromImage{
					ImageLibrary: "images",
					ImageFile:    "ubuntu-24.04.iso",
				},
			},
		},
	}
	cfg.NetworkingConfig = VirtualMachineNetworking{
		InterfacesConfig: []VirtualMachineInterface{
			{
				InterfaceName: "net0",
				InterfaceLink: "eth0",
			},
			{
				InterfaceName: "net1",
				InterfaceLink: "eth1",
			},
		},
	}
	cfg.ConsoleConfig = VirtualMachineConsole{
		SerialConfig: VirtualMachineSerial{
			SerialEnabled: new(true),
		},
		VNCConfig: VirtualMachineVNC{
			VNCEnabled: new(true),
		},
	}
	cfg.GuestConfig = VirtualMachineGuest{
		CloudInitConfig: &VirtualMachineCloudInit{
			PoolConfig:     "pool1",
			MetaDataConfig: "instance-id: vm1-001\nlocal-hostname: vm1\n",
			UserDataConfig: "#cloud-config\nusers:\n  - name: op\n    ssh_authorized_keys:\n      - ssh-ed25519 AAAAC3NzaC1lZDI1NTE5...\n",
		},
		AgentConfig: &VirtualMachineAgent{
			AgentEnabled: new(true),
		},
	}

	return cfg
}

// Name implements config.NamedDocument interface.
func (c *VirtualMachineConfigV1Alpha1) Name() string {
	return c.MetaName
}

// Clone implements config.Document interface.
func (c *VirtualMachineConfigV1Alpha1) Clone() config.Document {
	return c.DeepCopy()
}

// VirtualMachineConfigSignal is a signal for virtual machine config.
func (c *VirtualMachineConfigV1Alpha1) VirtualMachineConfigSignal() {}

// Profile implements config.VirtualMachineConfig interface.
func (c *VirtualMachineConfigV1Alpha1) Profile() optional.Optional[string] {
	if c.ProfileConfig == nil {
		return optional.None[string]()
	}

	return optional.Some(*c.ProfileConfig)
}

// CPU implements config.VirtualMachineConfig interface.
func (c *VirtualMachineConfigV1Alpha1) CPU() config.VirtualMachineCPUConfig {
	return &c.CPUConfig
}

// Memory implements config.VirtualMachineConfig interface.
func (c *VirtualMachineConfigV1Alpha1) Memory() config.VirtualMachineMemoryConfig {
	return &c.MemoryConfig
}

// Count implements config.VirtualMachineCPUConfig interface.
func (c *VirtualMachineCPU) Count() uint32 {
	return c.CPUCount
}

// Limit implements config.VirtualMachineCPUConfig interface.
func (c *VirtualMachineCPU) Limit() optional.Optional[uint64] {
	if c.CPULimit == "" {
		return optional.None[uint64]()
	}

	millicores, err := meta.ParseMillicores(c.CPULimit)
	if err != nil {
		return optional.None[uint64]()
	}

	return optional.Some(millicores)
}

// Topology implements config.VirtualMachineCPUConfig interface.
func (c *VirtualMachineCPU) Topology() config.VirtualMachineCPUTopologyConfig {
	return &c.TopologyConfig
}

// Slice implements config.VirtualMachineCPUConfig interface.
func (c *VirtualMachineCPU) Slice() string {
	return c.CPUSlice
}

// Size implements config.VirtualMachineMemoryConfig interface.
func (m *VirtualMachineMemory) Size() uint64 {
	return m.MemorySize.Value()
}

// NUMA implements config.VirtualMachineMemoryConfig interface.
func (m *VirtualMachineMemory) NUMA() optional.Optional[config.VirtualMachineNUMAConfig] {
	if m.NUMAConfig == nil {
		return optional.None[config.VirtualMachineNUMAConfig]()
	}

	return optional.Some[config.VirtualMachineNUMAConfig](m.NUMAConfig)
}

// Ballooning implements config.VirtualMachineMemoryConfig interface.
func (m *VirtualMachineMemory) Ballooning() config.VirtualMachineBallooningConfig {
	if m.BallooningConfig == nil {
		return &VirtualMachineBallooning{}
	}

	return m.BallooningConfig
}

// Enabled implements config.VirtualMachineBallooningConfig interface.
func (b *VirtualMachineBallooning) Enabled() bool {
	return pointer.SafeDeref(b.BallooningEnabled)
}

// Disks implements config.VirtualMachineConfig interface.
func (c *VirtualMachineConfigV1Alpha1) Disks() []config.VirtualMachineDiskConfig {
	out := make([]config.VirtualMachineDiskConfig, 0, len(c.DisksConfig))

	for i := range c.DisksConfig {
		out = append(out, &c.DisksConfig[i])
	}

	return out
}

// Console implements config.VirtualMachineConfig interface.
func (c *VirtualMachineConfigV1Alpha1) Console() config.VirtualMachineConsoleConfig {
	return &c.ConsoleConfig
}

// Firmware implements config.VirtualMachineConfig interface.
func (c *VirtualMachineConfigV1Alpha1) Firmware() config.VirtualMachineFirmwareConfig {
	return &c.FirmwareConfig
}

// PowerState implements config.VirtualMachineConfig interface.
func (c *VirtualMachineConfigV1Alpha1) PowerState() hypervisorhelpers.PowerState {
	return c.PowerStateConfig
}

// Networking implements config.VirtualMachineConfig interface.
func (c *VirtualMachineConfigV1Alpha1) Networking() config.VirtualMachineNetworkingConfig {
	return &c.NetworkingConfig
}

// Guest implements config.VirtualMachineConfig interface.
func (c *VirtualMachineConfigV1Alpha1) Guest() config.VirtualMachineGuestConfig {
	return &c.GuestConfig
}

// Video implements config.VirtualMachineConfig interface.
func (c *VirtualMachineConfigV1Alpha1) Video() config.VirtualMachineVideoConfig {
	return &c.VideoConfig
}

// Enabled implements config.VirtualMachineVideoConfig interface.
func (v *VirtualMachineVideo) Enabled() optional.Optional[bool] {
	if v.VideoEnabled == nil {
		return optional.None[bool]()
	}

	return optional.Some(*v.VideoEnabled)
}

// Model implements config.VirtualMachineVideoConfig interface.
func (v *VirtualMachineVideo) Model() string { return v.ModelConfig }

// VRAMMiB implements config.VirtualMachineVideoConfig interface.
func (v *VirtualMachineVideo) VRAMMiB() uint32 { return v.VRAMMiBConfig }

// Redact implements config.SecretDocument interface.
//
// Only the guest's `user-data` is redacted: it is where SSH keys, passwords and join tokens end up.
// `meta-data` and `network-config` carry identity and addressing, which are not secrets, and are
// more useful left readable in a support bundle.
func (c *VirtualMachineConfigV1Alpha1) Redact(replacement string) {
	c.GuestConfig.Redact(replacement)
}

// Validate implements config.Validator interface.
func (c *VirtualMachineConfigV1Alpha1) Validate(validation.RuntimeMode, ...validation.Option) ([]string, error) {
	var (
		validationErrors error
		warnings         []string //nolint:prealloc
	)

	validationErrors = errors.Join(validationErrors, c.ValidateName())
	if profile, ok := c.Profile().Get(); ok {
		if err := hypervisorhelpers.ValidateName(profile); err != nil {
			validationErrors = errors.Join(validationErrors, fmt.Errorf("profile: %w", err))
		}
	}

	validationErrors = errors.Join(validationErrors, c.ValidatePowerState())
	validationErrors = errors.Join(validationErrors, c.ValidateCPU())
	validationErrors = errors.Join(validationErrors, c.ValidateMemory())
	validationErrors = errors.Join(validationErrors, c.ValidateFirmware())

	videoWarnings, videoErrors := c.ValidateVideo()
	validationErrors = errors.Join(validationErrors, videoErrors)

	warnings = append(warnings, videoWarnings...)

	validationErrors = errors.Join(validationErrors, c.ValidateDisks())
	validationErrors = errors.Join(validationErrors, c.ValidateNetworking())

	guestWarnings, guestErrors := c.ValidateGuest()
	validationErrors = errors.Join(validationErrors, guestErrors)

	warnings = append(warnings, guestWarnings...)

	return warnings, validationErrors
}

// ValidateName checks the virtual machine name.
func (c *VirtualMachineConfigV1Alpha1) ValidateName() error {
	return hypervisorhelpers.ValidateName(c.MetaName)
}

// ValidateCPU checks the processor settings.
func (c *VirtualMachineConfigV1Alpha1) ValidateCPU() error {
	var validationErrors error

	if c.CPUConfig.CPUCount == 0 {
		validationErrors = errors.Join(validationErrors, errors.New("cpu.count is required"))
	}

	if c.CPUConfig.CPULimit != "" {
		if limit, err := meta.ParseMillicores(c.CPUConfig.CPULimit); err != nil {
			validationErrors = errors.Join(validationErrors, fmt.Errorf("cpu.limit %w", err))
		} else if limit < hypervisorhelpers.MinCPULimitMillicores || limit > hypervisorhelpers.MaxCPULimitMillicores {
			validationErrors = errors.Join(validationErrors, fmt.Errorf("cpu.limit must be between %d and %d millicores",
				hypervisorhelpers.MinCPULimitMillicores, hypervisorhelpers.MaxCPULimitMillicores))
		}
	}

	if c.CPUConfig.CPUSlice != "" {
		switch err := hypervisorhelpers.ValidateName(c.CPUConfig.CPUSlice); {
		case err != nil:
			validationErrors = errors.Join(validationErrors, fmt.Errorf("cpu.slice: %w", err))
		case c.CPUConfig.CPUSlice == runtime.CPUPartitionSharedSliceName:
			validationErrors = errors.Join(validationErrors,
				fmt.Errorf("cpu.slice: %q is reserved; omit the slice to select the shared CPUs", runtime.CPUPartitionSharedSliceName))
		case slices.Contains(runtime.ReservedCPUPartitionSliceNames, c.CPUConfig.CPUSlice):
			validationErrors = errors.Join(validationErrors, fmt.Errorf("cpu.slice: %q is reserved", c.CPUConfig.CPUSlice))
		}
	}

	return errors.Join(validationErrors, c.CPUConfig.TopologyConfig.validate(c.CPUConfig.CPUCount))
}

// ValidateMemory checks the memory settings.
func (c *VirtualMachineConfigV1Alpha1) ValidateMemory() error {
	var validationErrors error

	switch {
	case c.MemoryConfig.MemorySize.IsNegative():
		validationErrors = errors.New("memory.size must not be negative")
	case c.MemoryConfig.MemorySize.IsZero():
		validationErrors = errors.New("memory.size is required")
	case c.MemoryConfig.MemorySize.Value() == 0:
		validationErrors = errors.New("memory.size must be greater than zero")
	}

	if c.MemoryConfig.NUMAConfig != nil {
		validationErrors = errors.Join(validationErrors, c.MemoryConfig.NUMAConfig.validate())
	}

	return validationErrors
}

// ValidateDisks checks the disks attached to the virtual machine.
func (c *VirtualMachineConfigV1Alpha1) ValidateDisks() error {
	var validationErrors error

	names := map[string]struct{}{}
	bootOrders := map[uint32]struct{}{}

	for i := range c.DisksConfig {
		disk := &c.DisksConfig[i]

		name, err := disk.Validate(i)
		if err != nil {
			validationErrors = errors.Join(validationErrors, err)
		}

		if _, exists := names[name]; exists {
			validationErrors = errors.Join(validationErrors, fmt.Errorf("disks[%d]: duplicate disk name %q", i, name))
		} else {
			names[name] = struct{}{}
		}

		if disk.DiskBootOrder == 0 {
			continue
		}

		if _, exists := bootOrders[disk.DiskBootOrder]; exists {
			validationErrors = errors.Join(validationErrors,
				fmt.Errorf("disks[%d]: duplicate bootOrder %d", i, disk.DiskBootOrder))
		}

		bootOrders[disk.DiskBootOrder] = struct{}{}
	}

	return validationErrors
}

// ValidateNetworking checks the network interfaces of the virtual machine.
func (c *VirtualMachineConfigV1Alpha1) ValidateNetworking() error {
	var validationErrors error

	names := map[string]struct{}{}

	for i := range c.NetworkingConfig.InterfacesConfig {
		iface := &c.NetworkingConfig.InterfacesConfig[i]

		// The uniqueness check below runs whatever the interface's own validation said: an
		// interface which fails a rule of its own still occupies its name, and skipping it would
		// hide a collision until the other error is fixed.
		name, err := iface.Validate(i)
		validationErrors = errors.Join(validationErrors, err)

		// An empty name is reported by the interface itself, so it is not also collided on.
		if name != "" {
			if _, exists := names[name]; exists {
				validationErrors = errors.Join(validationErrors,
					fmt.Errorf("networking.interfaces[%d]: duplicate interface name %q", i, name))
			}

			names[name] = struct{}{}
		}
	}

	return validationErrors
}

// ValidateVideo checks the graphics device settings.
func (c *VirtualMachineConfigV1Alpha1) ValidateVideo() ([]string, error) {
	var (
		warnings         []string
		validationErrors error
	)

	if c.VideoConfig.ModelConfig == "" && c.VideoConfig.VRAMMiBConfig != 0 {
		warnings = append(warnings, "video.vramMiB without video.model applies to the default vga device on amd64 hosts, and is ignored on arm64 hosts")
	}

	if enabled, ok := c.Video().Enabled().Get(); ok && !enabled && c.Console().VNC().Enabled() {
		validationErrors = errors.New("video.enabled cannot be false while console.vnc is enabled")
	}

	return warnings, errors.Join(validationErrors,
		hypervisorhelpers.ValidateVirtualMachineVideo(c.VideoConfig.ModelConfig, c.VideoConfig.VRAMMiBConfig))
}

// ValidateFirmware checks the firmware the virtual machine boots.
func (c *VirtualMachineConfigV1Alpha1) ValidateFirmware() error {
	return c.FirmwareConfig.validate()
}

// ValidatePowerState checks the power state the virtual machine is driven towards.
//
// Unmarshalling rejects any name outside the enum, so the only cases left are a field that was
// never set and a value built in Go rather than decoded.
func (c *VirtualMachineConfigV1Alpha1) ValidatePowerState() error {
	switch {
	case c.PowerStateConfig == hypervisorhelpers.PowerStateUnknown:
		return errors.New("powerState is required")
	case !c.PowerStateConfig.IsAPowerState():
		return fmt.Errorf("unsupported powerState %q", c.PowerStateConfig)
	}

	return nil
}

// ValidateGuest checks the settings which apply inside the guest.
func (c *VirtualMachineConfigV1Alpha1) ValidateGuest() ([]string, error) {
	return c.GuestConfig.validate()
}
