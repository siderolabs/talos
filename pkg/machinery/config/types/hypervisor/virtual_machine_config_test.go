// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hypervisor_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/siderolabs/gen/optional"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/machinery/config/configloader"
	"github.com/siderolabs/talos/pkg/machinery/config/configpatcher"
	"github.com/siderolabs/talos/pkg/machinery/config/container"
	"github.com/siderolabs/talos/pkg/machinery/config/encoder"
	"github.com/siderolabs/talos/pkg/machinery/config/types/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/hypervisorhelpers"
	"github.com/siderolabs/talos/pkg/machinery/nethelpers"
)

// exampleDigest is a well-formed sha256 digest, used wherever a valid one is needed.
const exampleDigest = "sha256:5f2bc19e8b4b5b4a8b5e9c0d1f2a3b4c5d6e7f8091a2b3c4d5e6f708192a3b4c"

func TestCloudInitPoolRequired(t *testing.T) {
	cfg := hypervisor.NewVirtualMachineConfigV1Alpha1()
	cfg.GuestConfig.CloudInitConfig = &hypervisor.VirtualMachineCloudInit{
		UserDataConfig: "#cloud-config\n",
	}
	_, err := cfg.Validate(validationMode{})
	require.ErrorContains(t, err, "guest.cloudInit.pool is required")
}

func TestVirtualMachineFromImageRejectsRemovedMode(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"copy", "linked", `""`} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			document := strings.Replace(enumDoc, "            file: talos.qcow2\n",
				"            file: talos.qcow2\n            mode: "+value+"\n", 1)
			_, err := configloader.NewFromBytes([]byte(document))
			require.ErrorContains(t, err, "unknown keys found during decoding")
			assert.Contains(t, err.Error(), "mode:")
		})
	}
}

func TestVirtualMachineFromImageRoundTrip(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string
		disk hypervisor.VirtualMachineDisk
	}{
		{name: "qcow2", disk: imageDisk("system")},
		{name: "raw", disk: imageDisk("system")},
		{name: "cdrom", disk: cdromDisk()},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := validVirtualMachineConfig()

			if test.name == "raw" {
				test.disk.DiskFormat = hypervisorhelpers.VirtualMachineDiskFormatRaw
			}

			test.disk.ProvisionConfig.FromImageConfig.ImageDigest = exampleDigest
			cfg.DisksConfig = []hypervisor.VirtualMachineDisk{test.disk}
			_, err := cfg.Validate(validationMode{})
			require.NoError(t, err)

			encoded, err := encoder.NewEncoder(cfg, encoder.WithComments(encoder.CommentsDisabled)).Encode()
			require.NoError(t, err)
			assert.NotContains(t, string(encoded), "mode:")
			provider, err := configloader.NewFromBytes(encoded)
			require.NoError(t, err)
			require.Len(t, provider.Documents(), 1)
			assert.Equal(t, cfg, provider.Documents()[0])
			roundTrip, err := encoder.NewEncoder(provider.Documents()[0], encoder.WithComments(encoder.CommentsDisabled)).Encode()
			require.NoError(t, err)
			assert.Equal(t, string(encoded), string(roundTrip))
		})
	}
}

func TestWritableImageDisks(t *testing.T) {
	for _, format := range []hypervisorhelpers.VirtualMachineDiskFormat{
		hypervisorhelpers.VirtualMachineDiskFormatRaw,
		hypervisorhelpers.VirtualMachineDiskFormatQCOW2,
	} {
		t.Run(format.String(), func(t *testing.T) {
			cfg := validVirtualMachineConfig()
			disk := imageDisk("system")
			disk.DiskFormat = format

			cfg.DisksConfig = []hypervisor.VirtualMachineDisk{disk}
			_, err := cfg.Validate(validationMode{})
			require.NoError(t, err)
		})
	}
}

func TestCDROMPoolRequired(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string
		pool string
		want string
	}{
		{name: "pool required", want: "disks[0]: pool is required"},
		{name: "pooled cdrom", pool: "pool1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := validVirtualMachineConfig()
			disk := cdromDisk()
			disk.DiskPool = test.pool

			cfg.DisksConfig = []hypervisor.VirtualMachineDisk{disk}

			_, err := cfg.Validate(validationMode{})
			if test.want == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, test.want)
			}

			assert.Equal(t, hypervisorhelpers.VirtualMachineDiskFormatRaw, disk.Format())
		})
	}
}

// An empty cdrom takes no pool; everything else requires one.
func TestEmptyCDROMPool(t *testing.T) {
	t.Parallel()

	emptyCDROM := func(pool string) hypervisor.VirtualMachineDisk {
		disk := cdromDisk()
		disk.DiskPool = pool
		disk.ProvisionConfig = hypervisor.VirtualMachineDiskProvision{BlankConfig: &hypervisor.VirtualMachineDiskBlank{}}

		return disk
	}

	blankWithoutPool := blankDisk("system")
	blankWithoutPool.DiskPool = ""

	loadedWithoutPool := cdromDisk()
	loadedWithoutPool.DiskPool = ""

	for _, test := range []struct {
		name string
		disk hypervisor.VirtualMachineDisk
		want string
	}{
		{name: "empty cdrom without pool", disk: emptyCDROM("")},
		{name: "empty cdrom with pool", disk: emptyCDROM("pool1"), want: "disks[0]: pool is not allowed on an empty cdrom"},
		{name: "blank disk without pool", disk: blankWithoutPool, want: "disks[0]: pool is required"},
		{name: "loaded cdrom without pool", disk: loadedWithoutPool, want: "disks[0]: pool is required"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := validVirtualMachineConfig()
			cfg.DisksConfig = []hypervisor.VirtualMachineDisk{test.disk}

			_, err := cfg.Validate(validationMode{})
			if test.want == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, test.want)
			}
		})
	}
}

// instanceIDWarning is the warning a seed with no instance-id earns.
const instanceIDWarning = "guest.cloudInit: no instance-id, so cloud-init cannot tell a reboot from a new instance " +
	"and edits to userData may not take effect"

const (
	exampleMetaData      = "instance-id: vm1-001\nlocal-hostname: vm1\n"
	exampleUserData      = "#cloud-config\nusers:\n  - name: op\n    sudo: ALL=(ALL) NOPASSWD:ALL\n    ssh_authorized_keys:\n      - ssh-ed25519 AAAAC3NzaC1lZDI1NTE5...\n"
	exampleNetworkConfig = "version: 2\nethernets:\n    eth0:\n        addresses:\n          - 10.0.0.10/24\n        gateway4: 10.0.0.1\n"
)

//nolint:dupl
func TestVirtualMachineConfigMarshalUnmarshal(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string

		filename string
		cfg      func() *hypervisor.VirtualMachineConfigV1Alpha1
	}{
		{
			name:     "ballooning",
			filename: "virtualmachineconfig.yaml",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := hypervisor.NewVirtualMachineConfigV1Alpha1()
				c.MetaName = "vm1"
				c.PowerStateConfig = hypervisorhelpers.PowerStateRunning
				c.CPUConfig.CPUCount = 4
				c.MemoryConfig.MemorySize = meta.MustByteSize("4GiB")
				c.MemoryConfig.BallooningConfig = &hypervisor.VirtualMachineBallooning{
					BallooningEnabled: new(true),
				}
				c.FirmwareConfig.FirmwareType = hypervisorhelpers.VirtualMachineFirmwareTypeUEFI

				return c
			},
		},
		{
			name:     "disks",
			filename: "virtualmachineconfig_disks.yaml",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := hypervisor.NewVirtualMachineConfigV1Alpha1()
				c.MetaName = "vm1"
				c.PowerStateConfig = hypervisorhelpers.PowerStateRunning
				c.CPUConfig.CPUCount = 4
				c.MemoryConfig.MemorySize = meta.MustByteSize("4GiB")
				c.FirmwareConfig.FirmwareType = hypervisorhelpers.VirtualMachineFirmwareTypeUEFI
				c.DisksConfig = []hypervisor.VirtualMachineDisk{
					{
						DiskName:      "system",
						DiskPool:      "pool1",
						DiskSize:      meta.MustByteSize("20GiB"),
						DiskFormat:    hypervisorhelpers.VirtualMachineDiskFormatQCOW2,
						DiskBus:       hypervisorhelpers.VirtualMachineDiskBusVirtio,
						DiskBootOrder: 1,
						ProvisionConfig: hypervisor.VirtualMachineDiskProvision{
							FromImageConfig: &hypervisor.VirtualMachineDiskFromImage{
								ImageLibrary: "images",
								ImageFile:    "guest.qcow2",
							},
						},
					},
					{
						DiskName: "data",
						DiskPool: "pool1",
						DiskSize: meta.MustByteSize("100GiB"),
						ProvisionConfig: hypervisor.VirtualMachineDiskProvision{
							BlankConfig: &hypervisor.VirtualMachineDiskBlank{},
						},
					},
					{
						DiskName:      "install",
						DiskPool:      "pool1",
						DiskType:      hypervisorhelpers.VirtualMachineDiskTypeCDROM,
						DiskBootOrder: 2,
						ProvisionConfig: hypervisor.VirtualMachineDiskProvision{
							FromImageConfig: &hypervisor.VirtualMachineDiskFromImage{
								ImageLibrary: "images",
								ImageFile:    "ubuntu-24.04.iso",
								ImageDigest:  "sha256:5f2bc19e8b4b5b4a8b5e9c0d1f2a3b4c5d6e7f8091a2b3c4d5e6f708192a3b4c",
							},
						},
					},
				}

				return c
			},
		},
		{
			name:     "console",
			filename: "virtualmachineconfig_console.yaml",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := hypervisor.NewVirtualMachineConfigV1Alpha1()
				c.MetaName = "vm1"
				c.PowerStateConfig = hypervisorhelpers.PowerStateRunning
				c.CPUConfig.CPUCount = 4
				c.MemoryConfig.MemorySize = meta.MustByteSize("4GiB")
				c.FirmwareConfig.FirmwareType = hypervisorhelpers.VirtualMachineFirmwareTypeUEFI
				c.ConsoleConfig = hypervisor.VirtualMachineConsole{
					SerialConfig: hypervisor.VirtualMachineSerial{SerialEnabled: new(true)},
					VNCConfig:    hypervisor.VirtualMachineVNC{VNCEnabled: new(true)},
				}

				return c
			},
		},
		{
			name:     "secure boot",
			filename: "virtualmachineconfig_firmware.yaml",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := hypervisor.NewVirtualMachineConfigV1Alpha1()
				c.MetaName = "vm1"
				c.PowerStateConfig = hypervisorhelpers.PowerStateRunning
				c.CPUConfig.CPUCount = 4
				c.MemoryConfig.MemorySize = meta.MustByteSize("4GiB")
				c.FirmwareConfig = hypervisor.VirtualMachineFirmware{
					FirmwareType: hypervisorhelpers.VirtualMachineFirmwareTypeUEFI,
					SecureBootConfig: hypervisor.VirtualMachineFirmwareSecureBoot{
						SecureBootEnabled: new(true),
					},
				}

				return c
			},
		},
		{
			name:     "networking",
			filename: "virtualmachineconfig_networking.yaml",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := hypervisor.NewVirtualMachineConfigV1Alpha1()
				c.MetaName = "vm1"
				c.PowerStateConfig = hypervisorhelpers.PowerStateRunning
				c.CPUConfig.CPUCount = 4
				c.MemoryConfig.MemorySize = meta.MustByteSize("4GiB")
				c.FirmwareConfig.FirmwareType = hypervisorhelpers.VirtualMachineFirmwareTypeUEFI
				c.NetworkingConfig.InterfacesConfig = []hypervisor.VirtualMachineInterface{
					{
						InterfaceName:             "net0",
						InterfaceLink:             "eth0",
						TrustGuestRxFiltersConfig: new(true),
					},
					{
						InterfaceName:    "net1",
						InterfaceLink:    "br0",
						AttachmentConfig: hypervisorhelpers.VirtualMachineInterfaceAttachmentBridge,
					},
				}

				return c
			},
		},
		{
			name:     "cpu limit",
			filename: "virtualmachineconfig_cpulimit.yaml",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := hypervisor.NewVirtualMachineConfigV1Alpha1()
				c.MetaName = "vm3"
				c.PowerStateConfig = hypervisorhelpers.PowerStateRunning
				c.CPUConfig.CPUCount = 4
				c.CPUConfig.CPULimit = "3000m"
				c.MemoryConfig.MemorySize = meta.MustByteSize("4GiB")
				c.FirmwareConfig.FirmwareType = hypervisorhelpers.VirtualMachineFirmwareTypeUEFI

				return c
			},
		},
		{
			name:     "placement",
			filename: "virtualmachineconfig_placement.yaml",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := hypervisor.NewVirtualMachineConfigV1Alpha1()
				c.MetaName = "vm4"
				c.PowerStateConfig = hypervisorhelpers.PowerStateRunning
				c.CPUConfig.CPUCount = 4
				c.CPUConfig.CPULimit = "3000m"
				c.CPUConfig.TopologyConfig.TopologySockets = new(uint32(1))
				c.CPUConfig.TopologyConfig.TopologyCores = new(uint32(2))
				c.CPUConfig.TopologyConfig.TopologyThreads = new(uint32(2))
				c.CPUConfig.TopologyConfig.PinningConfig = hypervisor.VirtualMachineCPUPinning{
					VCPUsConfig: []hypervisor.VirtualMachineVCPUPin{
						{PinVCPU: 0, PinCPUs: "8"},
						{PinVCPU: 1, PinCPUs: "9-10"},
					},
					EmulatorConfig: "0-1",
				}
				c.MemoryConfig.MemorySize = meta.MustByteSize("16GiB")
				c.MemoryConfig.NUMAConfig = &hypervisor.VirtualMachineNUMA{
					NUMAMode:  hypervisorhelpers.VirtualMachineNUMAModeStrict,
					NUMANodes: "1",
				}
				c.FirmwareConfig.FirmwareType = hypervisorhelpers.VirtualMachineFirmwareTypeUEFI

				return c
			},
		},
		{
			name:     "guest",
			filename: "virtualmachineconfig_guest.yaml",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := hypervisor.NewVirtualMachineConfigV1Alpha1()
				c.MetaName = "vm1"
				c.PowerStateConfig = hypervisorhelpers.PowerStateRunning
				c.CPUConfig.CPUCount = 4
				c.MemoryConfig.MemorySize = meta.MustByteSize("4GiB")
				c.FirmwareConfig.FirmwareType = hypervisorhelpers.VirtualMachineFirmwareTypeUEFI
				c.GuestConfig.CloudInitConfig = &hypervisor.VirtualMachineCloudInit{
					PoolConfig:          "pool1",
					MetaDataConfig:      exampleMetaData,
					UserDataConfig:      exampleUserData,
					NetworkConfigConfig: exampleNetworkConfig,
				}
				c.GuestConfig.AgentConfig = &hypervisor.VirtualMachineAgent{
					AgentEnabled: new(true),
				}

				return c
			},
		},
		{
			name:     "minimal",
			filename: "virtualmachineconfig_minimal.yaml",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := hypervisor.NewVirtualMachineConfigV1Alpha1()
				c.MetaName = "vm2"
				c.PowerStateConfig = hypervisorhelpers.PowerStateRunning
				c.CPUConfig.CPUCount = 1
				c.MemoryConfig.MemorySize = meta.MustByteSize("512MiB")
				c.FirmwareConfig.FirmwareType = hypervisorhelpers.VirtualMachineFirmwareTypeBIOS

				return c
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := test.cfg()

			warnings, err := cfg.Validate(validationMode{})
			require.NoError(t, err)
			require.Empty(t, warnings)

			marshaled, err := encoder.NewEncoder(cfg, encoder.WithComments(encoder.CommentsDisabled)).Encode()
			require.NoError(t, err)

			t.Log(string(marshaled))

			expectedMarshaled, err := os.ReadFile(filepath.Join("testdata", test.filename))
			require.NoError(t, err)

			assert.Equal(t, string(expectedMarshaled), string(marshaled))

			provider, err := configloader.NewFromBytes(expectedMarshaled)
			require.NoError(t, err)

			docs := provider.Documents()
			require.Len(t, docs, 1)

			assert.Equal(t, cfg, docs[0])
		})
	}
}

func TestVirtualMachineConfigProfile(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name          string
		field         string
		profile       optional.Optional[string]
		expectedError string
	}{
		{
			name:    "omitted",
			profile: optional.None[string](),
		},
		{
			name:    "host",
			field:   "profile: host\n",
			profile: optional.Some("host"),
		},
		{
			name:    "custom",
			field:   "profile: rack-a\n",
			profile: optional.Some("rack-a"),
		},
		{
			name:          "empty",
			field:         "profile: \"\"\n",
			profile:       optional.Some(""),
			expectedError: "profile: name is required",
		},
		{
			name:          "invalid name",
			field:         "profile: bad_name\n",
			profile:       optional.Some("bad_name"),
			expectedError: "profile:",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			provider, err := configloader.NewFromBytes([]byte(`apiVersion: v1alpha1
kind: VirtualMachineConfig
name: vm1
powerState: running
cpu: {count: 1}
memory: {size: 1GiB}
firmware: {type: uefi}
` + test.field))
			require.NoError(t, err)

			cfg := provider.VirtualMachineConfigs()[0]
			assert.Equal(t, test.profile, cfg.Profile())

			doc := provider.Documents()[0].(*hypervisor.VirtualMachineConfigV1Alpha1)

			_, err = doc.Validate(validationMode{})
			if test.expectedError != "" {
				require.ErrorContains(t, err, test.expectedError)
			} else {
				require.NoError(t, err)
			}

			marshaled, err := encoder.NewEncoder(doc, encoder.WithComments(encoder.CommentsDisabled)).Encode()
			require.NoError(t, err)
			reloaded, err := configloader.NewFromBytes(marshaled)
			require.NoError(t, err)
			assert.Equal(t, test.profile, reloaded.VirtualMachineConfigs()[0].Profile())

			if test.name == "omitted" {
				assert.NotContains(t, string(marshaled), "profile:")
			}
		})
	}
}

func TestVirtualMachineConfigValidate(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string

		cfg func() *hypervisor.VirtualMachineConfigV1Alpha1

		expectedErrors string
		// expectedErrorPrefix is for errors wrapping a message from outside this package, whose
		// exact wording is not ours to pin.
		expectedErrorPrefix string
		expectedWarnings    []string
	}{
		{
			name: "empty",
			cfg:  hypervisor.NewVirtualMachineConfigV1Alpha1,

			expectedErrors: "name is required\npowerState is required\ncpu.count is required\nmemory.size is required\nfirmware.type is required",
		},
		{
			name: "invalid name",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.MetaName = "my vm"

				return c
			},

			expectedErrors: `name "my vm": name can only contain ASCII letters, digits and hyphens`,
		},
		{
			name: "name too long",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.MetaName = strings.Repeat("a", 64)

				return c
			},

			expectedErrors: fmt.Sprintf("name %q must be 63 characters or fewer", strings.Repeat("a", 64)),
		},
		{
			name: "unsupported nvme bus",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				disk := blankDisk("system")
				disk.DiskBus = hypervisorhelpers.VirtualMachineDiskBusNVMe
				c.DisksConfig = []hypervisor.VirtualMachineDisk{disk}

				return c
			},
			expectedErrors: "disks[0]: bus nvme is not supported",
		},
		{
			name: "no vCPUs",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.CPUConfig.CPUCount = 0

				return c
			},

			expectedErrors: "cpu.count is required",
		},
		{
			name: "no memory",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.MemoryConfig.MemorySize = meta.ByteSize{}

				return c
			},

			expectedErrors: "memory.size is required",
		},
		{
			name: "zero memory",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.MemoryConfig.MemorySize = meta.MustByteSize("0")

				return c
			},

			expectedErrors: "memory.size must be greater than zero",
		},
		{
			name: "negative memory",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.MemoryConfig.MemorySize = meta.MustByteSize("-4GiB")

				return c
			},

			expectedErrors: "memory.size must not be negative",
		},
		{
			name: "disk without a pool or a source",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{
					{
						DiskName: "system",
						DiskSize: meta.MustByteSize("20GiB"),
					},
				}

				return c
			},

			expectedErrors: "disks[0]: pool is required\ndisks[0]: provision: exactly one of blank or fromImage must be set",
		},
		{
			name: "disk with both provisioning sources",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{blankDisk("system")}
				c.DisksConfig[0].ProvisionConfig.FromImageConfig = &hypervisor.VirtualMachineDiskFromImage{
					ImageLibrary: "images",
					ImageFile:    "talos.qcow2",
				}

				return c
			},

			expectedErrors: "disks[0]: provision: blank and fromImage are mutually exclusive",
		},
		{
			name: "duplicate disk name",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{blankDisk("system"), blankDisk("system")}

				return c
			},

			expectedErrors: `disks[1]: duplicate disk name "system"`,
		},
		{
			name: "duplicate disk name where one disk has another error",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{blankDisk("system"), blankDisk("system")}
				c.DisksConfig[0].DiskPool = ""

				return c
			},

			expectedErrors: "disks[0]: pool is required\ndisks[1]: duplicate disk name \"system\"",
		},
		{
			name: "duplicate bootOrder",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{blankDisk("system"), blankDisk("data")}
				c.DisksConfig[0].DiskBootOrder = 1
				c.DisksConfig[1].DiskBootOrder = 1

				return c
			},

			expectedErrors: "disks[1]: duplicate bootOrder 1",
		},
		{
			name: "underscored pool name",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{blankDisk("system")}
				// Accepted: a StoragePoolConfig document may be named with underscores, and a reference
				// this rejected would be a pool nothing could ever name.
				c.DisksConfig[0].DiskPool = "VM_images"

				return c
			},
		},
		{
			name: "pool name starting with an underscore",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{blankDisk("system")}
				c.DisksConfig[0].DiskPool = "_images"

				return c
			},

			expectedErrors: `disks[0]: pool: storage pool name "_images": name can only contain ASCII letters, digits, hyphens and underscores, and must start with a letter or digit`,
		},
		{
			name: "overlong pool name",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{blankDisk("system")}
				c.DisksConfig[0].DiskPool = strings.Repeat("a", 64)

				return c
			},

			expectedErrors: `disks[0]: pool: storage pool name "` + strings.Repeat("a", 64) + `" must be 63 characters or fewer`,
		},
		{
			name: "cdrom missing pool",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{cdromDisk()}
				c.DisksConfig[0].DiskPool = ""

				return c
			},

			expectedErrors: "disks[0]: pool is required",
		},
		{
			name: "sized cdrom",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{cdromDisk()}
				c.DisksConfig[0].DiskSize = meta.MustByteSize("20GiB")

				return c
			},

			expectedErrors: "disks[0]: size is not allowed on a cdrom",
		},
		{
			name: "virtio cdrom",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{cdromDisk()}
				c.DisksConfig[0].DiskBus = hypervisorhelpers.VirtualMachineDiskBusVirtio

				return c
			},

			expectedErrors: "disks[0]: bus virtio is not allowed on a cdrom, which presents ejectable media",
		},
		{
			name: "blank cdrom",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{blankDisk("install")}
				c.DisksConfig[0].DiskType = hypervisorhelpers.VirtualMachineDiskTypeCDROM
				c.DisksConfig[0].DiskSize = meta.ByteSize{}
				c.DisksConfig[0].DiskPool = ""

				return c
			},
		},
		{
			name: "bus outside the enum",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{blankDisk("system")}
				c.DisksConfig[0].DiskBus = hypervisorhelpers.VirtualMachineDiskBus(99)

				return c
			},

			expectedErrors: `disks[0]: unsupported bus "VirtualMachineDiskBus(99)", expected virtio, scsi or sata`,
		},
		{
			name: "malformed digest",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{cdromDisk()}
				c.DisksConfig[0].ProvisionConfig.FromImageConfig.ImageDigest = "sha256:beef"

				return c
			},

			expectedErrors: `disks[0]: provision.fromImage.digest "sha256:beef" is invalid: invalid checksum digest length`,
		},
		{
			name: "sha512 digest",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{cdromDisk()}
				c.DisksConfig[0].ProvisionConfig.FromImageConfig.ImageDigest = "sha512:" + strings.Repeat("a", 128)

				return c
			},
		},
		{
			name: "unsupported digest algorithm",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{cdromDisk()}
				c.DisksConfig[0].ProvisionConfig.FromImageConfig.ImageDigest = "sha384:" + strings.Repeat("a", 96)

				return c
			},

			expectedErrors: `disks[0]: provision.fromImage.digest algorithm "sha384" is not supported, expected one of [sha256 sha512]`,
		},
		{
			name: "image file with a path separator",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{cdromDisk()}
				c.DisksConfig[0].ProvisionConfig.FromImageConfig.ImageFile = "sub/talos.qcow2"

				return c
			},

			expectedErrors: `disks[0]: provision.fromImage.file "sub/talos.qcow2" must not contain a path separator`,
		},
		{
			name: "firmware type outside the enum",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.FirmwareConfig.FirmwareType = hypervisorhelpers.VirtualMachineFirmwareType(99)

				return c
			},

			expectedErrors: `unsupported firmware.type "VirtualMachineFirmwareType(99)", expected uefi or bios`,
		},
		{
			name: "secure boot on bios",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.FirmwareConfig.FirmwareType = hypervisorhelpers.VirtualMachineFirmwareTypeBIOS
				c.FirmwareConfig.SecureBootConfig = hypervisor.VirtualMachineFirmwareSecureBoot{
					SecureBootEnabled: new(true),
				}

				return c
			},

			expectedErrors: "firmware.secureBoot.enabled: secure boot requires firmware type uefi",
		},
		{
			name: "secure boot off on bios",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.FirmwareConfig.FirmwareType = hypervisorhelpers.VirtualMachineFirmwareTypeBIOS
				c.FirmwareConfig.SecureBootConfig = hypervisor.VirtualMachineFirmwareSecureBoot{
					SecureBootEnabled: new(false),
				}

				return c
			},
		},
		{
			name: "empty cloudInit",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.GuestConfig.CloudInitConfig = &hypervisor.VirtualMachineCloudInit{}

				return c
			},

			expectedErrors: "guest.cloudInit: at least one of metaData, userData or networkConfig must be set",
		},
		{
			name: "library alone is not a seed payload",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.GuestConfig.CloudInitConfig = &hypervisor.VirtualMachineCloudInit{}

				return c
			},

			expectedErrors: "guest.cloudInit: at least one of metaData, userData or networkConfig must be set",
		},

		{
			name: "metaData is not YAML",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.GuestConfig.CloudInitConfig = &hypervisor.VirtualMachineCloudInit{
					PoolConfig:     "pool1",
					MetaDataConfig: "instance-id: vm1\n  local-hostname: vm1\n",
				}

				return c
			},

			expectedErrorPrefix: "guest.cloudInit.metaData: must be valid YAML:",
		},
		{
			name: "networkConfig is not YAML",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.GuestConfig.CloudInitConfig = &hypervisor.VirtualMachineCloudInit{
					PoolConfig:          "pool1",
					NetworkConfigConfig: "version: 2\n  ethernets: {}\n",
				}

				return c
			},

			expectedErrorPrefix: "guest.cloudInit.networkConfig: must be valid YAML:",
			// No metaData, so the instance-id warning fires alongside the error.
			expectedWarnings: []string{instanceIDWarning},
		},
		{
			// user-data is as legitimately a script or a MIME archive as it is a cloud-config
			// document, so it is never parsed.
			name: "userData is not YAML",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.GuestConfig.CloudInitConfig = &hypervisor.VirtualMachineCloudInit{
					PoolConfig:     "pool1",
					UserDataConfig: "#!/bin/sh\necho hello\n",
				}

				return c
			},

			expectedWarnings: []string{instanceIDWarning},
		},
		{
			name: "seed without an instance-id",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.GuestConfig.CloudInitConfig = &hypervisor.VirtualMachineCloudInit{
					PoolConfig:     "pool1",
					MetaDataConfig: "local-hostname: vm1\n",
					UserDataConfig: exampleUserData,
				}

				return c
			},

			expectedWarnings: []string{instanceIDWarning},
		},
		{
			// The most likely first thing anyone writes, and the case the warning exists for.
			name: "seed with only userData",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.GuestConfig.CloudInitConfig = &hypervisor.VirtualMachineCloudInit{
					PoolConfig:     "pool1",
					UserDataConfig: exampleUserData,
				}

				return c
			},

			expectedWarnings: []string{instanceIDWarning},
		},
		{
			name: "metaData is not a mapping",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.GuestConfig.CloudInitConfig = &hypervisor.VirtualMachineCloudInit{
					PoolConfig:     "pool1",
					MetaDataConfig: "- instance-id: vm1\n",
				}

				return c
			},

			expectedErrors: "guest.cloudInit.metaData: must be a YAML mapping",
		},
		{
			name: "valid with a guest seed",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.GuestConfig.CloudInitConfig = &hypervisor.VirtualMachineCloudInit{
					PoolConfig:          "pool1",
					MetaDataConfig:      exampleMetaData,
					UserDataConfig:      exampleUserData,
					NetworkConfigConfig: exampleNetworkConfig,
				}

				return c
			},
		},
		{
			name: "power state outside the enum",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.PowerStateConfig = hypervisorhelpers.PowerState(99)

				return c
			},

			expectedErrors: `unsupported powerState "PowerState(99)"`,
		},
		{
			name: "suspended",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.PowerStateConfig = hypervisorhelpers.PowerStateSuspended

				return c
			},
		},
		{
			name: "interface without a link",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.NetworkingConfig.InterfacesConfig = []hypervisor.VirtualMachineInterface{linkInterface("net0")}
				c.NetworkingConfig.InterfacesConfig[0].InterfaceLink = ""

				return c
			},

			expectedErrors: "networking.interfaces[0]: link is required",
		},
		{
			name: "multicast hardware address",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.NetworkingConfig.InterfacesConfig = []hypervisor.VirtualMachineInterface{linkInterface("net0")}
				c.NetworkingConfig.InterfacesConfig[0].HardwareAddressConfig = nethelpers.HardwareAddr{0x01, 0x54, 0x00, 0x00, 0x31, 0x31}

				return c
			},

			expectedErrors: "networking.interfaces[0]: hardwareAddr \"01:54:00:00:31:31\" must be a unicast address",
		},
		{
			name: "unsupported attachment",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.NetworkingConfig.InterfacesConfig = []hypervisor.VirtualMachineInterface{linkInterface("net0")}
				c.NetworkingConfig.InterfacesConfig[0].AttachmentConfig = 42

				return c
			},

			expectedErrors: "networking.interfaces[0]: unsupported attachment \"VirtualMachineInterfaceAttachment(42)\", expected macvtap or bridge",
		},
		{
			name: "short hardware address",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.NetworkingConfig.InterfacesConfig = []hypervisor.VirtualMachineInterface{linkInterface("net0")}
				c.NetworkingConfig.InterfacesConfig[0].HardwareAddressConfig = nethelpers.HardwareAddr{0x52, 0x54, 0x00}

				return c
			},

			expectedErrors: "networking.interfaces[0]: hardwareAddr \"52:54:00\" must be a 6 byte MAC address",
		},
		{
			name: "zero hardware address",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.NetworkingConfig.InterfacesConfig = []hypervisor.VirtualMachineInterface{linkInterface("net0")}
				c.NetworkingConfig.InterfacesConfig[0].HardwareAddressConfig = nethelpers.HardwareAddr{0, 0, 0, 0, 0, 0}

				return c
			},

			expectedErrors: "networking.interfaces[0]: hardwareAddr must not be all zeroes",
		},
		{
			name: "link too long",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.NetworkingConfig.InterfacesConfig = []hypervisor.VirtualMachineInterface{linkInterface("net0")}
				c.NetworkingConfig.InterfacesConfig[0].InterfaceLink = "eth0123456789abc"

				return c
			},

			expectedErrors: "networking.interfaces[0]: link \"eth0123456789abc\" must not exceed 15 bytes",
		},
		{
			name: "link with a slash",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.NetworkingConfig.InterfacesConfig = []hypervisor.VirtualMachineInterface{linkInterface("net0")}
				c.NetworkingConfig.InterfacesConfig[0].InterfaceLink = "eth0/1"

				return c
			},

			expectedErrors: "networking.interfaces[0]: link \"eth0/1\" must not contain '/' or ':'",
		},
		{
			name: "link with whitespace",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.NetworkingConfig.InterfacesConfig = []hypervisor.VirtualMachineInterface{linkInterface("net0")}
				c.NetworkingConfig.InterfacesConfig[0].InterfaceLink = "eth 0"

				return c
			},

			expectedErrors: "networking.interfaces[0]: link \"eth 0\" must not contain whitespace or non-printable characters",
		},
		{
			name: "duplicate interface name",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.NetworkingConfig.InterfacesConfig = []hypervisor.VirtualMachineInterface{linkInterface("net0"), linkInterface("net0")}

				return c
			},

			expectedErrors: `networking.interfaces[1]: duplicate interface name "net0"`,
		},
		{
			name: "duplicate interface name after unrelated error",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.NetworkingConfig.InterfacesConfig = []hypervisor.VirtualMachineInterface{linkInterface("net0"), linkInterface("net0")}
				c.NetworkingConfig.InterfacesConfig[0].InterfaceLink = ""

				return c
			},

			expectedErrors: "networking.interfaces[0]: link is required\n" +
				"networking.interfaces[1]: duplicate interface name \"net0\"",
		},
		{
			name: "cpu limit without millicores",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.CPUConfig.CPULimit = "2"

				return c
			},

			expectedErrors: `cpu.limit "2" must be expressed in millicores, e.g. 1500m`,
		},
		{
			name: "zero cpu limit",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.CPUConfig.CPULimit = "0m"

				return c
			},

			expectedErrors: `cpu.limit "0m" must be greater than zero`,
		},
		{
			name: "cpu limit below minimum",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.CPUConfig.CPULimit = "9m"

				return c
			},

			expectedErrors: "cpu.limit must be between 10 and 175921860444 millicores",
		},
		{
			name: "minimum cpu limit",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.CPUConfig.CPULimit = "10m"

				return c
			},
		},
		{
			name: "maximum cpu limit",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.CPUConfig.CPULimit = "175921860444m"

				return c
			},
		},
		{
			name: "cpu limit above maximum",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.CPUConfig.CPULimit = "175921860445m"

				return c
			},

			expectedErrors: "cpu.limit must be between 10 and 175921860444 millicores",
		},
		{
			name: "missing cpu count with invalid cpu limit",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.CPUConfig.CPUCount = 0
				c.CPUConfig.CPULimit = "2"

				return c
			},

			expectedErrors: "cpu.count is required\n" +
				`cpu.limit "2" must be expressed in millicores, e.g. 1500m`,
		},
		{
			name: "pins outside the guest and the host",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.CPUConfig.TopologyConfig.PinningConfig = hypervisor.VirtualMachineCPUPinning{
					VCPUsConfig: []hypervisor.VirtualMachineVCPUPin{
						{PinVCPU: 4, PinCPUs: "0"},
						{PinVCPU: 1, PinCPUs: "0-1000000000"},
						{PinVCPU: 1, PinCPUs: ""},
						{PinVCPU: 2, PinCPUs: "3-1"},
					},
					EmulatorConfig: "0-3,^1",
				}

				return c
			},

			expectedErrors: "cpu.topology.pinning.vcpus[0]: vcpu 4 must be less than cpu.count 4\n" +
				`cpu.topology.pinning.vcpus[1].cpus "0-1000000000": 1000000000 is out of range, IDs must be between 0 and 999` + "\n" +
				"cpu.topology.pinning.vcpus[2]: duplicate vcpu 1\n" +
				"cpu.topology.pinning.vcpus[2].cpus is required\n" +
				`cpu.topology.pinning.vcpus[3].cpus "3-1": invalid range "3-1" (3 > 1)` + "\n" +
				`cpu.topology.pinning.emulator "0-3,^1": strconv.Atoi: parsing "^1": invalid syntax`,
		},
		{
			name: "pin without a count is reported once",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.CPUConfig.CPUCount = 0
				c.CPUConfig.TopologyConfig.PinningConfig.VCPUsConfig = []hypervisor.VirtualMachineVCPUPin{{PinVCPU: 0, PinCPUs: "0"}}

				return c
			},

			expectedErrors: "cpu.count is required",
		},
		{
			name: "numa without nodes",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.MemoryConfig.NUMAConfig = &hypervisor.VirtualMachineNUMA{NUMAMode: hypervisorhelpers.VirtualMachineNUMAModePreferred}

				return c
			},

			expectedErrors: "memory.numa.nodes is required",
		},
		{
			name: "numa outside the mask and the enum",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.MemoryConfig.NUMAConfig = &hypervisor.VirtualMachineNUMA{NUMAMode: 7, NUMANodes: "16384"}

				return c
			},

			expectedErrors: `unsupported memory.numa.mode "VirtualMachineNUMAMode(7)", expected strict, preferred or interleave` + "\n" +
				`memory.numa.nodes "16384": 16384 is out of range, IDs must be between 0 and 16383`,
		},
		{
			name: "valid",
			cfg:  validVirtualMachineConfig,
		},
		{
			name: "valid with placement",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.CPUConfig.TopologyConfig.PinningConfig = hypervisor.VirtualMachineCPUPinning{
					VCPUsConfig: []hypervisor.VirtualMachineVCPUPin{
						{PinVCPU: 0, PinCPUs: "999"},
						{PinVCPU: 3, PinCPUs: "+1,0-1"},
					},
					EmulatorConfig: "0",
				}
				c.MemoryConfig.NUMAConfig = &hypervisor.VirtualMachineNUMA{NUMANodes: "16383"}

				return c
			},
		},
		{
			name: "valid with interfaces",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.NetworkingConfig.InterfacesConfig = []hypervisor.VirtualMachineInterface{
					linkInterface("net0"), linkInterface("net1"), linkInterface("net2"),
				}

				return c
			},
		},
		{
			name: "valid with disks",
			cfg: func() *hypervisor.VirtualMachineConfigV1Alpha1 {
				c := validVirtualMachineConfig()
				c.DisksConfig = []hypervisor.VirtualMachineDisk{blankDisk("system"), cdromDisk()}
				c.DisksConfig[0].DiskBootOrder = 1

				return c
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := test.cfg()

			warnings, err := cfg.Validate(validationMode{})

			assert.Equal(t, test.expectedWarnings, warnings)

			switch {
			case test.expectedErrorPrefix != "":
				require.Error(t, err)
				assert.True(t, strings.HasPrefix(err.Error(), test.expectedErrorPrefix),
					"error %q does not start with %q", err, test.expectedErrorPrefix)
			case test.expectedErrors != "":
				assert.EqualError(t, err, test.expectedErrors)
			default:
				require.NoError(t, err)
			}
		})
	}
}

func TestVirtualMachineConfigVideo(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name  string
		model string
		vram  uint32
		valid bool
	}{
		{"default", "", 0, true},
		{"default-vram", "", 32, true},
		{"default-vram-rounded", "", 3, false},
		{"vga-min", "vga", 1, true},
		{"vga-max", "vga", 512, true},
		{"bochs-min", "bochs", 4, true},
		{"bochs-max", "bochs", 256, true},
		{"virtio", "virtio", 0, true},
		{"cirrus", "cirrus", 0, true},
		{"qxl", "qxl", 0, false},
		{"unknown", "unknown", 0, false},
		{"virtio-vram", "virtio", 32, false},
		{"cirrus-vram", "cirrus", 32, false},
		{"vga-too-large", "vga", 1024, false},
		{"vga-rounded", "vga", 3, false},
		{"bochs-too-small", "bochs", 2, false},
		{"bochs-too-large", "bochs", 512, false},
		{"bochs-rounded", "bochs", 5, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := validVirtualMachineConfig()
			cfg.VideoConfig = hypervisor.VirtualMachineVideo{ModelConfig: test.model, VRAMMiBConfig: test.vram}
			marshaled, err := encoder.NewEncoder(cfg, encoder.WithComments(encoder.CommentsDisabled)).Encode()
			require.NoError(t, err)
			provider, err := configloader.NewFromBytes(marshaled)
			require.NoError(t, err)
			require.Len(t, provider.Documents(), 1)
			decoded := provider.Documents()[0].(*hypervisor.VirtualMachineConfigV1Alpha1)
			assert.Equal(t, test.model, decoded.Video().Model())
			assert.Equal(t, test.vram, decoded.Video().VRAMMiB())

			warnings, err := decoded.Validate(validationMode{})
			if test.valid {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, "video")
			}

			if test.model == "" && test.vram != 0 {
				assert.Contains(t, warnings, "video.vramMiB without video.model applies to the default vga device on amd64 hosts, and is ignored on arm64 hosts")
			} else {
				assert.Empty(t, warnings)
			}
		})
	}
}

func TestVirtualMachineDiskBusDefault(t *testing.T) {
	t.Parallel()

	cdromBus := hypervisorhelpers.VirtualMachineDiskBusSATA
	if runtime.GOARCH == constants.ArchArm64 {
		cdromBus = hypervisorhelpers.VirtualMachineDiskBusSCSI
	}

	for _, test := range []struct {
		name string

		diskType hypervisorhelpers.VirtualMachineDiskType
		diskBus  hypervisorhelpers.VirtualMachineDiskBus

		expected hypervisorhelpers.VirtualMachineDiskBus
	}{
		{
			name:     "disk defaults to virtio",
			expected: hypervisorhelpers.VirtualMachineDiskBusVirtio,
		},
		{
			name:     "explicit disk type defaults to virtio",
			diskType: hypervisorhelpers.VirtualMachineDiskTypeDisk,
			expected: hypervisorhelpers.VirtualMachineDiskBusVirtio,
		},
		{
			name:     "cdrom defaults to a firmware-readable bus, not virtio-blk",
			diskType: hypervisorhelpers.VirtualMachineDiskTypeCDROM,
			expected: cdromBus,
		},
		{
			name:     "an explicit bus is left alone on a cdrom",
			diskType: hypervisorhelpers.VirtualMachineDiskTypeCDROM,
			diskBus:  hypervisorhelpers.VirtualMachineDiskBusSCSI,
			expected: hypervisorhelpers.VirtualMachineDiskBusSCSI,
		},
		{
			name:    "an explicit bus is left alone on a disk",
			diskBus: hypervisorhelpers.VirtualMachineDiskBusNVMe,

			expected: hypervisorhelpers.VirtualMachineDiskBusNVMe,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			disk := hypervisor.VirtualMachineDisk{
				DiskType: test.diskType,
				DiskBus:  test.diskBus,
			}

			assert.Equal(t, test.expected, disk.Bus())
		})
	}
}

func TestVirtualMachineConfigMergeDisks(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string

		base  hypervisor.VirtualMachineDiskList
		patch hypervisor.VirtualMachineDiskList

		expectedNames []string
		check         func(t *testing.T, disks hypervisor.VirtualMachineDiskList)
	}{
		{
			name:  "amends a disk by name",
			base:  hypervisor.VirtualMachineDiskList{blankDisk("system"), blankDisk("data")},
			patch: hypervisor.VirtualMachineDiskList{{DiskName: "data", DiskBootOrder: 2}},

			expectedNames: []string{"system", "data"},
			check: func(t *testing.T, disks hypervisor.VirtualMachineDiskList) {
				assert.Equal(t, uint32(2), disks[1].DiskBootOrder)
				assert.Equal(t, "pool1", disks[1].DiskPool)
				assert.NotNil(t, disks[1].ProvisionConfig.BlankConfig)
				assert.Zero(t, disks[0].DiskBootOrder)
			},
		},
		{
			name:  "appends a disk the base does not have",
			base:  hypervisor.VirtualMachineDiskList{blankDisk("system")},
			patch: hypervisor.VirtualMachineDiskList{blankDisk("scratch")},

			expectedNames: []string{"system", "scratch"},
		},
		{
			name:  "leaves the list alone when the patch omits disks",
			base:  hypervisor.VirtualMachineDiskList{blankDisk("system"), blankDisk("data")},
			patch: nil,

			expectedNames: []string{"system", "data"},
		},
		{
			name:  "merges a repeated name into a single entry",
			base:  hypervisor.VirtualMachineDiskList{blankDisk("system")},
			patch: hypervisor.VirtualMachineDiskList{{DiskName: "system", DiskPool: "pool2"}},

			expectedNames: []string{"system"},
			check: func(t *testing.T, disks hypervisor.VirtualMachineDiskList) {
				assert.Equal(t, "pool2", disks[0].DiskPool)
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			base := validVirtualMachineConfig()
			base.DisksConfig = test.base

			patch := hypervisor.NewVirtualMachineConfigV1Alpha1()
			patch.MetaName = base.MetaName
			patch.DisksConfig = test.patch

			left, err := container.New(base)
			require.NoError(t, err)

			right, err := container.New(patch)
			require.NoError(t, err)

			merged, err := configpatcher.StrategicMerge(left, configpatcher.NewStrategicMergePatch(right))
			require.NoError(t, err)

			documents := merged.Documents()
			require.Len(t, documents, 1)

			cfg, ok := documents[0].(*hypervisor.VirtualMachineConfigV1Alpha1)
			require.True(t, ok)

			names := make([]string, 0, len(cfg.DisksConfig))
			for _, disk := range cfg.DisksConfig {
				names = append(names, disk.DiskName)
			}

			assert.Equal(t, test.expectedNames, names)

			// the patch must not carry the CPU and memory of the base away with it
			assert.Equal(t, uint32(4), cfg.CPUConfig.CPUCount)
			assert.Equal(t, uint64(4*1024*1024*1024), cfg.MemoryConfig.MemorySize.Value())

			if test.check != nil {
				test.check(t, cfg.DisksConfig)
			}
		})
	}
}

func TestVirtualMachineConfigClone(t *testing.T) {
	t.Parallel()

	c := validVirtualMachineConfig()
	c.MemoryConfig.BallooningConfig = &hypervisor.VirtualMachineBallooning{
		BallooningEnabled: new(true),
	}

	clone := c.Clone().(*hypervisor.VirtualMachineConfigV1Alpha1) //nolint:forcetypeassert,errcheck

	assert.Equal(t, c, clone)
	assert.NotSame(t, c, clone)
	assert.NotSame(t, c.MemoryConfig.BallooningConfig, clone.MemoryConfig.BallooningConfig)
	assert.NotSame(t, c.MemoryConfig.BallooningConfig.BallooningEnabled, clone.MemoryConfig.BallooningConfig.BallooningEnabled)

	// MemorySize keeps its buffers unexported, so the independence of the copy is
	// asserted by TestRegistryDeepCopyAudit in config/types, which can reach them.
}

func validVirtualMachineConfig() *hypervisor.VirtualMachineConfigV1Alpha1 {
	c := hypervisor.NewVirtualMachineConfigV1Alpha1()
	c.MetaName = "vm1"
	c.PowerStateConfig = hypervisorhelpers.PowerStateRunning
	c.CPUConfig.CPUCount = 4
	c.MemoryConfig.MemorySize = meta.MustByteSize("4GiB")
	c.FirmwareConfig.FirmwareType = hypervisorhelpers.VirtualMachineFirmwareTypeUEFI

	return c
}

func blankDisk(name string) hypervisor.VirtualMachineDisk {
	return hypervisor.VirtualMachineDisk{
		DiskName: name,
		DiskPool: "pool1",
		DiskSize: meta.MustByteSize("20GiB"),
		ProvisionConfig: hypervisor.VirtualMachineDiskProvision{
			BlankConfig: &hypervisor.VirtualMachineDiskBlank{},
		},
	}
}

// cdromDisk is a valid cdrom: copied into a pool-owned volume, with no size or format.
func cdromDisk() hypervisor.VirtualMachineDisk {
	return hypervisor.VirtualMachineDisk{
		DiskName: "install",
		DiskPool: "pool1",
		DiskType: hypervisorhelpers.VirtualMachineDiskTypeCDROM,
		ProvisionConfig: hypervisor.VirtualMachineDiskProvision{
			FromImageConfig: &hypervisor.VirtualMachineDiskFromImage{
				ImageLibrary: "images",
				ImageFile:    "talos.iso",
			},
		},
	}
}

func linkInterface(name string) hypervisor.VirtualMachineInterface {
	return hypervisor.VirtualMachineInterface{
		InterfaceName: name,
		InterfaceLink: "eth0",
	}
}

func imageDisk(name string) hypervisor.VirtualMachineDisk {
	return hypervisor.VirtualMachineDisk{
		DiskName: name,
		DiskPool: "pool1",
		DiskSize: meta.MustByteSize("20GiB"),
		ProvisionConfig: hypervisor.VirtualMachineDiskProvision{
			FromImageConfig: &hypervisor.VirtualMachineDiskFromImage{
				ImageLibrary: "images",
				ImageFile:    "talos.qcow2",
				ImageDigest:  exampleDigest,
			},
		},
	}
}

func TestVirtualMachineConfigCPUTopology(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name     string
		cpu      string
		expected string
	}{
		{name: "count only", cpu: "count: 4"},
		{name: "SMT geometry", cpu: "count: 4, topology: {sockets: 1, cores: 2, threads: 2}"},
		{name: "pinning only", cpu: "count: 4, topology: {pinning: {vcpus: [{vcpu: 0, cpus: '8'}], emulator: '9'}}"},
		{name: "missing sockets", cpu: "count: 4, topology: {cores: 2, threads: 2}", expected: "must all be specified"},
		{name: "missing cores", cpu: "count: 4, topology: {sockets: 1, threads: 4}", expected: "must all be specified"},
		{name: "missing threads", cpu: "count: 4, topology: {sockets: 1, cores: 4}", expected: "must all be specified"},
		{name: "zero sockets", cpu: "count: 4, topology: {sockets: 0, cores: 2, threads: 2}", expected: "must all be positive"},
		{name: "zero cores", cpu: "count: 4, topology: {sockets: 1, cores: 0, threads: 4}", expected: "must all be positive"},
		{name: "zero threads", cpu: "count: 4, topology: {sockets: 1, cores: 4, threads: 0}", expected: "must all be positive"},
		{name: "all zero", cpu: "count: 4, topology: {sockets: 0, cores: 0, threads: 0}", expected: "must all be positive"},
		{name: "product mismatch", cpu: "count: 4, topology: {sockets: 1, cores: 2, threads: 1}", expected: "must equal cpu.count"},
		{name: "overflow", cpu: "count: 4, topology: {sockets: 4294967295, cores: 4294967295, threads: 4294967295}", expected: "must equal cpu.count"},
		{name: "overflow wrapping to zero", cpu: "count: 4, topology: {sockets: 2147483648, cores: 2147483648, threads: 4}", expected: "must equal cpu.count"},
		// The product is 2^64 + 4: unchecked uint64 multiplication would incorrectly match cpu.count.
		{name: "overflow wrapping to count", cpu: "count: 4, topology: {sockets: 111620, cores: 429509837, threads: 384773}", expected: "must equal cpu.count"},
		{name: "count required", cpu: "count: 0", expected: "cpu.count is required"},
		{name: "maximum count", cpu: "count: 65535, topology: {sockets: 1, cores: 65535, threads: 1}"},
		{name: "slice", cpu: "count: 4, slice: database"},
		{name: "invalid slice name", cpu: "count: 4, slice: Database_1", expected: "cpu.slice"},
		{name: "reserved slice name", cpu: "count: 4, slice: shared", expected: `"shared" is reserved`},
		{name: "reserved cgroup slice name", cpu: "count: 4, slice: cgroup", expected: `cpu.slice: "cgroup" is reserved`},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			provider, err := configloader.NewFromBytes([]byte("apiVersion: v1alpha1\nkind: VirtualMachineConfig\nname: vm1\ncpu: {" + test.cpu + "}\n"))
			require.NoError(t, err)

			cfg, ok := provider.Documents()[0].(*hypervisor.VirtualMachineConfigV1Alpha1)
			require.True(t, ok)

			if test.expected != "" {
				require.ErrorContains(t, cfg.ValidateCPU(), test.expected)

				return
			}

			require.NoError(t, cfg.ValidateCPU())
			marshaled, err := encoder.NewEncoder(cfg, encoder.WithComments(encoder.CommentsDisabled)).Encode()
			require.NoError(t, err)
			reloaded, err := configloader.NewFromBytes(marshaled)
			require.NoError(t, err)
			assert.Equal(t, cfg, reloaded.Documents()[0])

			switch test.name {
			case "count only":
				assert.NotContains(t, string(marshaled), "topology:")
				assert.NotContains(t, string(marshaled), "slice:")
				assert.Empty(t, cfg.CPU().Slice())
			case "slice":
				assert.Equal(t, "database", cfg.CPU().Slice())
			}
		})
	}
}

func TestVirtualMachineConfigRejectDirectCPUPinning(t *testing.T) {
	t.Parallel()

	_, err := configloader.NewFromBytes([]byte("apiVersion: v1alpha1\nkind: VirtualMachineConfig\nname: vm1\ncpu: {count: 4, pinning: {emulator: '0-1'}}\n"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "pinning")
}

func TestVirtualMachineConfigTopologyClone(t *testing.T) {
	t.Parallel()

	cfg := validVirtualMachineConfig()
	cfg.CPUConfig.TopologyConfig = hypervisor.VirtualMachineCPUTopology{
		TopologySockets: new(uint32(1)),
		TopologyCores:   new(uint32(2)),
		TopologyThreads: new(uint32(2)),
		PinningConfig: hypervisor.VirtualMachineCPUPinning{
			VCPUsConfig:    []hypervisor.VirtualMachineVCPUPin{{PinVCPU: 0, PinCPUs: "8"}},
			EmulatorConfig: "9",
		},
	}

	clone, ok := cfg.Clone().(*hypervisor.VirtualMachineConfigV1Alpha1)
	require.True(t, ok)
	assert.Equal(t, cfg, clone)
	*clone.CPUConfig.TopologyConfig.TopologySockets = 4
	*clone.CPUConfig.TopologyConfig.TopologyCores = 1
	*clone.CPUConfig.TopologyConfig.TopologyThreads = 1
	clone.CPUConfig.TopologyConfig.PinningConfig.VCPUsConfig[0].PinCPUs = "10"
	clone.CPUConfig.TopologyConfig.PinningConfig.EmulatorConfig = "11"

	assert.Equal(t, uint32(1), cfg.CPU().Topology().Sockets())
	assert.Equal(t, uint32(2), cfg.CPU().Topology().Cores())
	assert.Equal(t, uint32(2), cfg.CPU().Topology().Threads())
	assert.Equal(t, "8", cfg.CPU().Topology().Pinning().VCPUs()[0].CPUs())
	assert.Equal(t, "9", cfg.CPU().Topology().Pinning().Emulator())
}

func TestVirtualMachineConfigPlacementAccessors(t *testing.T) {
	t.Parallel()

	t.Run("omitted placement is a no-op", func(t *testing.T) {
		t.Parallel()

		cfg := hypervisor.NewVirtualMachineConfigV1Alpha1()

		require.NotNil(t, cfg.CPU().Topology())
		require.NotNil(t, cfg.CPU().Topology().Pinning())
		assert.Zero(t, cfg.CPU().Topology().Sockets())
		assert.Zero(t, cfg.CPU().Topology().Cores())
		assert.Zero(t, cfg.CPU().Topology().Threads())
		assert.Empty(t, cfg.CPU().Topology().Pinning().VCPUs())
		assert.Empty(t, cfg.CPU().Topology().Pinning().Emulator())
		assert.False(t, cfg.Memory().NUMA().IsPresent())
	})

	t.Run("host lists are canonical and numa mode defaults to strict", func(t *testing.T) {
		t.Parallel()

		cfg := hypervisor.NewVirtualMachineConfigV1Alpha1()
		cfg.CPUConfig.TopologyConfig.PinningConfig = hypervisor.VirtualMachineCPUPinning{
			VCPUsConfig:    []hypervisor.VirtualMachineVCPUPin{{PinVCPU: 1, PinCPUs: "10,9,+8"}},
			EmulatorConfig: "1,0,1",
		}
		cfg.MemoryConfig.NUMAConfig = &hypervisor.VirtualMachineNUMA{NUMANodes: "1-2,0"}

		pins := cfg.CPU().Topology().Pinning().VCPUs()
		require.Len(t, pins, 1)
		assert.Equal(t, uint32(1), pins[0].VCPU())
		assert.Equal(t, "8-10", pins[0].CPUs())
		assert.Equal(t, "0-1", cfg.CPU().Topology().Pinning().Emulator())

		numa, ok := cfg.Memory().NUMA().Get()
		require.True(t, ok)
		assert.Equal(t, hypervisorhelpers.VirtualMachineNUMAModeStrict, numa.Mode())
		assert.Equal(t, "0-2", numa.Nodes())

		cfg.MemoryConfig.NUMAConfig.NUMAMode = hypervisorhelpers.VirtualMachineNUMAModeInterleave
		numa, ok = cfg.Memory().NUMA().Get()
		require.True(t, ok)
		assert.Equal(t, hypervisorhelpers.VirtualMachineNUMAModeInterleave, numa.Mode())
	})
}

// A patch replaces the pin list as a whole: merging by position would leave stale pins behind, and
// merging by vCPU would need a second list type for a list this small.
func TestVirtualMachineConfigMergePins(t *testing.T) {
	t.Parallel()

	base := validVirtualMachineConfig()
	base.CPUConfig.TopologyConfig.PinningConfig = hypervisor.VirtualMachineCPUPinning{
		VCPUsConfig:    []hypervisor.VirtualMachineVCPUPin{{PinVCPU: 0, PinCPUs: "0"}, {PinVCPU: 1, PinCPUs: "1"}},
		EmulatorConfig: "2",
	}

	patch := hypervisor.NewVirtualMachineConfigV1Alpha1()
	patch.MetaName = base.MetaName
	patch.CPUConfig.TopologyConfig.PinningConfig.VCPUsConfig = []hypervisor.VirtualMachineVCPUPin{{PinVCPU: 1, PinCPUs: "3"}}

	left, err := container.New(base)
	require.NoError(t, err)

	right, err := container.New(patch)
	require.NoError(t, err)

	merged, err := configpatcher.StrategicMerge(left, configpatcher.NewStrategicMergePatch(right))
	require.NoError(t, err)

	documents := merged.Documents()
	require.Len(t, documents, 1)

	cfg, ok := documents[0].(*hypervisor.VirtualMachineConfigV1Alpha1)
	require.True(t, ok)

	assert.Equal(t, []hypervisor.VirtualMachineVCPUPin{{PinVCPU: 1, PinCPUs: "3"}}, cfg.CPUConfig.TopologyConfig.PinningConfig.VCPUsConfig)
	assert.Equal(t, "2", cfg.CPUConfig.TopologyConfig.PinningConfig.EmulatorConfig)
	assert.Equal(t, uint32(4), cfg.CPUConfig.CPUCount)
}

func TestVirtualMachineConfigConsoleDefaults(t *testing.T) {
	t.Parallel()

	t.Run("omitted console detaches both consoles", func(t *testing.T) {
		t.Parallel()

		cfg := hypervisor.NewVirtualMachineConfigV1Alpha1()

		assert.False(t, cfg.Console().Serial().Enabled())
		assert.False(t, cfg.Console().VNC().Enabled())
	})

	t.Run("serial can be turned on", func(t *testing.T) {
		t.Parallel()

		cfg := hypervisor.NewVirtualMachineConfigV1Alpha1()
		cfg.ConsoleConfig.SerialConfig = hypervisor.VirtualMachineSerial{SerialEnabled: new(true)}

		assert.True(t, cfg.Console().Serial().Enabled())
	})

	t.Run("vnc can be turned on", func(t *testing.T) {
		t.Parallel()

		cfg := hypervisor.NewVirtualMachineConfigV1Alpha1()
		cfg.ConsoleConfig.VNCConfig = hypervisor.VirtualMachineVNC{VNCEnabled: new(true)}

		assert.True(t, cfg.Console().VNC().Enabled())
	})
}

func TestVirtualMachineConfigFirmwareDefaults(t *testing.T) {
	t.Parallel()

	t.Run("omitted secureBoot reports disabled", func(t *testing.T) {
		t.Parallel()

		cfg := validVirtualMachineConfig()

		assert.Equal(t, hypervisorhelpers.VirtualMachineFirmwareTypeUEFI, cfg.Firmware().Type())
		assert.False(t, cfg.Firmware().SecureBoot().Enabled())
	})

	t.Run("secureBoot can be turned on", func(t *testing.T) {
		t.Parallel()

		cfg := validVirtualMachineConfig()
		cfg.FirmwareConfig.SecureBootConfig = hypervisor.VirtualMachineFirmwareSecureBoot{
			SecureBootEnabled: new(true),
		}

		assert.True(t, cfg.Firmware().SecureBoot().Enabled())
	})
}

// enumDoc is a valid document naming every enum-typed field, so that a case below can spoil one
// value at a time.
const enumDoc = `apiVersion: v1alpha1
kind: VirtualMachineConfig
name: vm1
powerState: running
cpu:
    count: 1
memory:
    size: 512MiB
    numa:
        mode: strict
        nodes: "0"
firmware:
    type: uefi
disks:
    - name: system
      pool: pool1
      size: 20GiB
      format: qcow2
      bus: virtio
      type: disk
      provision:
        fromImage:
            library: images
            file: talos.qcow2
`

// TestVirtualMachineConfigEnumUnmarshal checks that a value outside an enum is refused while the
// document is decoded, rather than carried into a struct and caught by validation later.
func TestVirtualMachineConfigEnumUnmarshal(t *testing.T) {
	t.Parallel()

	_, err := configloader.NewFromBytes([]byte(enumDoc))
	require.NoError(t, err, "the document every case below spoils must itself be valid")

	for _, test := range []struct {
		name     string
		valid    string
		spoiled  string
		expected string
	}{
		{
			name:     "power state",
			valid:    "powerState: running",
			spoiled:  "powerState: paused",
			expected: "paused does not belong to PowerState values",
		},
		{
			name:     "firmware type",
			valid:    "type: uefi",
			spoiled:  "type: seabios",
			expected: "seabios does not belong to VirtualMachineFirmwareType values",
		},
		{
			name:     "disk format",
			valid:    "format: qcow2",
			spoiled:  "format: vmdk",
			expected: "vmdk does not belong to VirtualMachineDiskFormat values",
		},
		{
			name:     "disk bus",
			valid:    "bus: virtio",
			spoiled:  "bus: ide",
			expected: "ide does not belong to VirtualMachineDiskBus values",
		},
		{
			name:     "disk type",
			valid:    "type: disk",
			spoiled:  "type: floppy",
			expected: "floppy does not belong to VirtualMachineDiskType values",
		},
		{
			name:     "numa mode",
			valid:    "mode: strict",
			spoiled:  "mode: bind",
			expected: "bind does not belong to VirtualMachineNUMAMode values",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := strings.Replace(enumDoc, test.valid, test.spoiled, 1)
			require.NotEqual(t, enumDoc, cfg, "%q not found in the document", test.valid)

			_, err := configloader.NewFromBytes([]byte(cfg))
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.expected)
		})
	}
}

// TestVirtualMachineConfigEnumDocValues guards the hand-written `values:` lists in the document
// against the enums they document: docgen copies those lists verbatim, so nothing else notices
// when a member is added to hypervisorhelpers and not to the comment. The zero member of each enum
// stands for "unset" and is not a value a document may name, so it is not documented either.
func TestVirtualMachineConfigEnumDocValues(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name     string
		doc      *encoder.Doc
		field    string
		expected []string
	}{
		{
			name:     "power state",
			doc:      hypervisor.VirtualMachineConfigV1Alpha1{}.Doc(),
			field:    "powerState",
			expected: hypervisorhelpers.NameableValues(hypervisorhelpers.PowerStateStrings()),
		},
		{
			name:     "firmware type",
			doc:      hypervisor.VirtualMachineFirmware{}.Doc(),
			field:    "type",
			expected: hypervisorhelpers.NameableValues(hypervisorhelpers.VirtualMachineFirmwareTypeStrings()),
		},
		{
			name:     "disk format",
			doc:      hypervisor.VirtualMachineDisk{}.Doc(),
			field:    "format",
			expected: hypervisorhelpers.NameableValues(hypervisorhelpers.VirtualMachineDiskFormatStrings()),
		},
		{
			name:  "disk bus",
			doc:   hypervisor.VirtualMachineDisk{}.Doc(),
			field: "bus",
			// NVMe is a reserved enum value, rejected by current validation/rendering.
			expected: []string{"virtio", "scsi", "sata"},
		},
		{
			name:     "disk type",
			doc:      hypervisor.VirtualMachineDisk{}.Doc(),
			field:    "type",
			expected: hypervisorhelpers.NameableValues(hypervisorhelpers.VirtualMachineDiskTypeStrings()),
		},
		{
			name:     "numa mode",
			doc:      hypervisor.VirtualMachineNUMA{}.Doc(),
			field:    "mode",
			expected: hypervisorhelpers.NameableValues(hypervisorhelpers.VirtualMachineNUMAModeStrings()),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			idx := slices.IndexFunc(test.doc.Fields, func(field encoder.Doc) bool { return field.Name == test.field })
			require.GreaterOrEqual(t, idx, 0, "%s field not found in the document's docs", test.field)

			assert.Equal(t, test.expected, test.doc.Fields[idx].Values)
		})
	}
}

func TestVirtualMachineConfigRedact(t *testing.T) {
	t.Parallel()

	t.Run("seed", func(t *testing.T) {
		t.Parallel()

		cfg := validVirtualMachineConfig()
		cfg.GuestConfig.CloudInitConfig = &hypervisor.VirtualMachineCloudInit{
			PoolConfig:          "pool1",
			MetaDataConfig:      exampleMetaData,
			UserDataConfig:      exampleUserData,
			NetworkConfigConfig: exampleNetworkConfig,
		}

		cfg.Redact("REDACTED")

		assert.Equal(t, "REDACTED", cfg.GuestConfig.CloudInitConfig.UserDataConfig)
		assert.Equal(t, "pool1", cfg.GuestConfig.CloudInitConfig.Pool())
		assert.Equal(t, exampleMetaData, cfg.GuestConfig.CloudInitConfig.MetaDataConfig)
		assert.Equal(t, exampleNetworkConfig, cfg.GuestConfig.CloudInitConfig.NetworkConfigConfig)
	})

	t.Run("empty userData is left alone", func(t *testing.T) {
		t.Parallel()

		cfg := validVirtualMachineConfig()
		cfg.GuestConfig.CloudInitConfig = &hypervisor.VirtualMachineCloudInit{
			MetaDataConfig: exampleMetaData,
		}

		cfg.Redact("REDACTED")

		assert.Empty(t, cfg.GuestConfig.CloudInitConfig.UserDataConfig)
	})

	t.Run("no seed at all", func(t *testing.T) {
		t.Parallel()

		cfg := validVirtualMachineConfig()

		cfg.Redact("REDACTED")

		assert.Nil(t, cfg.GuestConfig.CloudInitConfig)
	})
}
