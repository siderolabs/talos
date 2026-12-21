// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hypervisor_test

import (
	"cmp"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/lestrrat-go/helium"
	"github.com/lestrrat-go/helium/relaxng"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"libvirt.org/go/libvirtxml"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	hypervisorctrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/hypervisor"
	libvirtstorage "github.com/siderolabs/talos/internal/pkg/libvirt/storage"
	"github.com/siderolabs/talos/pkg/machinery/config/container"
	hypervisorcfg "github.com/siderolabs/talos/pkg/machinery/config/types/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/hypervisorhelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/resources/storage"
)

//go:embed testdata/libvirt/*.rng
var libvirtSchemas embed.FS

var domainGrammar struct {
	sync.Once
	grammar *relaxng.Grammar
	err     error
}

func compileDomainGrammar(schemas fs.FS) (*relaxng.Grammar, error) {
	schema, err := fs.ReadFile(schemas, "domain.rng")
	if err != nil {
		return nil, fmt.Errorf("read libvirt domain schema: %w", err)
	}

	ctx := context.Background()

	parsed, err := helium.NewParser().Parse(ctx, schema)
	if err != nil {
		return nil, fmt.Errorf("parse libvirt domain schema: %w", err)
	}

	collector := helium.NewErrorCollector(ctx, helium.ErrorLevelNone)

	grammar, err := relaxng.NewCompiler().FS(schemas).BaseDir(".").ErrorHandler(collector).Compile(ctx, parsed)
	if err := errors.Join(err, errors.Join(collector.Errors()...)); err != nil {
		return nil, fmt.Errorf("compile libvirt domain schema: %w", err)
	}

	if grammar == nil {
		return nil, errors.New("compile libvirt domain schema: nil grammar")
	}

	return grammar, nil
}

var heliumDriverElement = regexp.MustCompile(`<driver[^>]*(></driver>|/>)`)

func validateDomainXML(data []byte) error {
	domainGrammar.Do(func() {
		schemas, err := fs.Sub(libvirtSchemas, "testdata/libvirt")
		if err != nil {
			domainGrammar.err = fmt.Errorf("open libvirt schemas: %w", err)

			return
		}

		domainGrammar.grammar, domainGrammar.err = compileDomainGrammar(schemas)
	})

	if domainGrammar.err != nil {
		return domainGrammar.err
	}

	doc, err := helium.NewParser().Parse(context.Background(), hoistInterfaceSources(heliumDriverElement.ReplaceAll(data, nil)))
	if err != nil {
		return fmt.Errorf("parse domain XML: %w", err)
	}

	return relaxng.NewValidator(domainGrammar.grammar).Validate(context.Background(), doc)
}

var interfaceSource = regexp.MustCompile(`(?s)(<interface[^>]*>)(.*?)(\s*<source[^>]*>(?:</source>)?)`)

// hoistInterfaceSources moves each interface's source element to be its first child.
//
// The domain schema interleaves the source with an inner interleave holding mac, model and
// alias. helium fails to match an outer element placed between two inner ones, which is exactly
// the order libvirtxml emits (mac, source, model), even though the document is valid; xmllint
// accepts it. Interleave makes child order irrelevant, so validating the reordered document
// checks the same content.
func hoistInterfaceSources(data []byte) []byte {
	return interfaceSource.ReplaceAll(data, []byte("${1}${3}${2}"))
}

func TestDomainSchemaMissingInclude(t *testing.T) {
	t.Parallel()

	schemas := fstest.MapFS{
		"domain.rng": &fstest.MapFile{Data: []byte(`<grammar xmlns="http://relaxng.org/ns/structure/1.0"><include href="missing.rng"/></grammar>`)},
	}

	_, err := compileDomainGrammar(schemas)
	require.ErrorContains(t, err, "missing.rng")
}

func TestDomainSchemaValidation(t *testing.T) {
	t.Parallel()

	fixtures, err := filepath.Glob(filepath.Join("testdata", "virtualmachinespec", "*.xml"))
	require.NoError(t, err)
	require.NotEmpty(t, fixtures)

	for _, fixture := range fixtures {
		t.Run(filepath.Base(fixture), func(t *testing.T) {
			t.Parallel()

			valid, err := os.ReadFile(fixture)
			require.NoError(t, err)
			require.NoError(t, validateDomainXML(valid))
		})
	}

	require.Error(t, validateDomainXML([]byte(`<domain type="kvm"><name>x</name><not-libvirt/></domain>`)))
	require.Error(t, validateDomainXML([]byte(`<domain>`)))
}

func (suite *VirtualMachineSpecSuite) TestExternalProducerPowerOverrideProjectsToDomain() {
	spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "external-override")
	*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 512 << 20},
		PowerState: "running",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Create(spec)
	ctest.AssertResource(suite, spec.Metadata().ID(), func(domain *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("running", domain.TypedSpec().PowerState)
	})

	override := hypervisor.NewVirtualMachinePowerOverride(hypervisor.NamespaceName, spec.Metadata().ID())
	override.TypedSpec().PowerState = "stopped"
	override.TypedSpec().StopRequest = "graceful/request-1"
	suite.Create(override)
	ctest.AssertResource(suite, spec.Metadata().ID(), func(domain *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("stopped", domain.TypedSpec().PowerState)
		asrt.Equal("graceful/request-1", domain.TypedSpec().StopRequest)
	})

	current, err := safe.StateGetByID[*hypervisor.VirtualMachineSpec](suite.Ctx(), suite.State(), spec.Metadata().ID())
	suite.Require().NoError(err)
	suite.Require().Equal("running", current.TypedSpec().PowerState)

	ctest.UpdateWithConflicts(suite, current, func(updated *hypervisor.VirtualMachineSpec) error {
		updated.TypedSpec().CPU.Count = 2

		return nil
	})
	ctest.AssertResource(suite, spec.Metadata().ID(), func(projected *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		var rendered libvirtxml.Domain
		if !asrt.NoError(rendered.Unmarshal(projected.TypedSpec().DomainXML)) {
			return
		}

		asrt.Equal(&libvirtxml.DomainVCPU{Value: 2}, rendered.VCPU)
		asrt.Equal("stopped", projected.TypedSpec().PowerState)
		asrt.Equal("graceful/request-1", projected.TypedSpec().StopRequest)
	})

	ctest.UpdateWithConflicts(suite, current, func(updated *hypervisor.VirtualMachineSpec) error {
		updated.TypedSpec().Profile = "missing"

		return nil
	})
	ctest.AssertResource(suite, spec.Metadata().ID(), func(projected *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("stopped", projected.TypedSpec().PowerState)
		asrt.Equal("forced", projected.TypedSpec().StopMode)
		asrt.Equal("graceful/request-1", projected.TypedSpec().StopRequest)
		asrt.NotEmpty(projected.TypedSpec().DomainXML)
	})

	ctest.UpdateWithConflicts(suite, override, func(updated *hypervisor.VirtualMachinePowerOverride) error {
		updated.TypedSpec().StopRequest = "graceful/request-2"

		return nil
	})
	ctest.AssertResource(suite, spec.Metadata().ID(), func(projected *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("stopped", projected.TypedSpec().PowerState)
		asrt.Equal("forced", projected.TypedSpec().StopMode)
		asrt.Equal("graceful/request-2", projected.TypedSpec().StopRequest)
	})
}

//nolint:gocyclo // Verify both architecture-specific defaults across console lifecycle transitions.
func (suite *VirtualMachineSpecSuite) TestVNCDevices() {
	for _, firmware := range []string{"bios", "uefi"} {
		for _, serial := range []bool{false, true} {
			name := fmt.Sprintf("vnc-%s-serial-%t", firmware, serial)
			spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, name)
			*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
				CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
				Memory:     hypervisor.VirtualMachineMemorySpec{Size: 512 << 20},
				PowerState: "stopped",
				Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: firmware},
				Console:    hypervisor.VirtualMachineConsoleSpec{Serial: serial},
				Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
			}
			suite.Create(spec)

			// Exercise enabling, disabling and re-enabling without leaving stale devices.
			for _, vnc := range []bool{false, true, false, true} {
				ctest.UpdateWithConflicts(suite, spec, func(current *hypervisor.VirtualMachineSpec) error {
					current.TypedSpec().Console.VNC = vnc
					current.TypedSpec().Video.Enabled = vnc

					return nil
				})
				ctest.AssertResource(suite, name, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
					var domain libvirtxml.Domain
					if !asrt.NoError(domain.Unmarshal(res.TypedSpec().DomainXML)) || !asrt.NotNil(domain.Devices) {
						return
					}

					if serial {
						if asrt.Len(domain.Devices.Serials, 1) {
							asrt.Equal(&libvirtxml.DomainChardevSource{
								Pty: &libvirtxml.DomainChardevSourcePty{},
							}, domain.Devices.Serials[0].Source)
						}
					} else {
						asrt.Empty(domain.Devices.Serials)
					}

					if vnc {
						if asrt.Len(domain.Devices.Graphics, 1) {
							// Exact equality excludes TCP, websocket and prescribed socket paths.
							asrt.Equal(&libvirtxml.DomainGraphicVNC{
								Listeners: []libvirtxml.DomainGraphicListener{{Socket: &libvirtxml.DomainGraphicListenerSocket{}}},
							}, domain.Devices.Graphics[0].VNC)
						}
					} else {
						asrt.Empty(domain.Devices.Graphics)
					}

					if vnc {
						if asrt.Len(domain.Devices.Controllers, 1) {
							asrt.Equal("usb", domain.Devices.Controllers[0].Type)
							asrt.Equal("qemu-xhci", domain.Devices.Controllers[0].Model)
						}

						if asrt.Len(domain.Devices.Inputs, 2) {
							asrt.Equal("tablet", domain.Devices.Inputs[0].Type)
							asrt.Equal("usb", domain.Devices.Inputs[0].Bus)
							asrt.Equal("keyboard", domain.Devices.Inputs[1].Type)
							asrt.Equal("usb", domain.Devices.Inputs[1].Bus)
						}
					} else {
						asrt.Empty(domain.Devices.Controllers)
						asrt.Empty(domain.Devices.Inputs)
					}
				})

				rendered, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](suite.Ctx(), suite.State(), name)
				suite.Require().NoError(err)
				suite.Require().NoError(validateDomainXML([]byte(rendered.TypedSpec().DomainXML)))
			}
		}
	}
}

func (suite *VirtualMachineSpecSuite) TestBuiltinProfilesRenderGuestHardware() {
	if runtime.GOARCH != constants.ArchAmd64 {
		suite.T().Skip("VM hardware profiles are only supported on amd64")
	}

	for _, tc := range []struct {
		name    string
		profile string
		machine string
		cpu     libvirtxml.DomainCPU
	}{
		{
			name:    "omitted",
			machine: "q35",
			cpu: libvirtxml.DomainCPU{
				Mode: "host-model",
			},
		},
		{
			name:    "host",
			profile: "host",
			machine: "q35",
			cpu: libvirtxml.DomainCPU{
				Mode: "host-model",
			},
		},
		{
			name:    "passthrough",
			profile: "passthrough",
			machine: "q35",
			cpu: libvirtxml.DomainCPU{
				Mode: "host-passthrough",
			},
		},
		{
			name:    "legacy",
			profile: "legacy",
			machine: "pc-i440fx-9.2",
			cpu: libvirtxml.DomainCPU{
				Mode:  "custom",
				Match: "exact",
				Model: &libvirtxml.DomainCPUModel{
					Value:    "kvm64",
					Fallback: "forbid",
				},
			},
		},
	} {
		for _, firmware := range []string{"bios", "uefi"} {
			suite.Run(tc.name+"-"+firmware, func() {
				name := "builtin-" + tc.name + "-" + firmware
				spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, name)
				*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
					Profile: tc.profile,
					CPU: hypervisor.VirtualMachineCPUSpec{
						Count: 6,
						Topology: &hypervisor.VirtualMachineCPUTopologySpec{
							Sockets: 2,
							Cores:   3,
							Threads: 1,
						},
					},
					Memory: hypervisor.VirtualMachineMemorySpec{
						Size: 768 << 20,
					},
					PowerState: "stopped",
					Firmware: hypervisor.VirtualMachineFirmwareSpec{
						Type: firmware,
					},
					Video: hypervisor.VirtualMachineVideoSpec{Enabled: true},
				}
				suite.Create(spec)

				wantXML, err := os.ReadFile(filepath.Join("testdata", "virtualmachinespec", name+".xml"))
				suite.Require().NoError(err)

				expectedCPU := tc.cpu
				expectedCPU.XMLName = xml.Name{Local: "cpu"}
				expectedCPU.Topology = &libvirtxml.DomainCPUTopology{
					Sockets: 2,
					Cores:   3,
					Threads: 1,
				}

				ctest.AssertResource(suite, name, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
					var domain libvirtxml.Domain
					if !asrt.NoError(domain.Unmarshal(res.TypedSpec().DomainXML)) || !asrt.NotNil(domain.OS) {
						return
					}

					asrt.NoError(validateDomainXML([]byte(res.TypedSpec().DomainXML)))
					asrt.Equal(&libvirtxml.DomainOSType{
						Type:    "hvm",
						Arch:    constants.KernelArchAmd64,
						Machine: tc.machine,
					}, domain.OS.Type)
					asrt.Equal(string(wantXML), res.TypedSpec().DomainXML+"\n")
					asrt.Equal(&expectedCPU, domain.CPU)
					asrt.Equal(&libvirtxml.DomainVCPU{Value: 6}, domain.VCPU)
					asrt.Equal(&libvirtxml.DomainMemory{Value: 768 << 20, Unit: "bytes"}, domain.Memory)

					if firmware == "uefi" {
						asrt.Equal("efi", domain.OS.Firmware)
					} else {
						asrt.Empty(domain.OS.Firmware)
						asrt.Nil(domain.OS.Loader)
						asrt.Nil(domain.OS.NVRam)
					}
				})
			})
		}
	}
}

func (suite *VirtualMachineSpecSuite) TestCustomProfilesRenderGuestHardware() {
	if runtime.GOARCH != constants.ArchAmd64 {
		suite.T().Skip("VM hardware profiles are only supported on amd64")
	}

	for _, tc := range []struct {
		name    string
		machine string
		cpu     hypervisorcfg.VirtualMachineProfileCPU
		wantCPU libvirtxml.DomainCPU
	}{
		{
			name:    "host-model",
			machine: "pc-q35-9.2",
			cpu: hypervisorcfg.VirtualMachineProfileCPU{
				ModeConfig: hypervisorhelpers.VirtualMachineProfileCPUModeHostModel,
			},
			wantCPU: libvirtxml.DomainCPU{
				Mode: "host-model",
			},
		},
		{
			name:    "host-passthrough",
			machine: "pc",
			cpu: hypervisorcfg.VirtualMachineProfileCPU{
				ModeConfig: hypervisorhelpers.VirtualMachineProfileCPUModeHostPassthrough,
			},
			wantCPU: libvirtxml.DomainCPU{
				Mode: "host-passthrough",
			},
		},
		{
			name:    "default-fallback",
			machine: "q35",
			cpu: hypervisorcfg.VirtualMachineProfileCPU{
				ModeConfig:  hypervisorhelpers.VirtualMachineProfileCPUModeCustom,
				ModelConfig: "EPYC-Rome-v1",
			},
			wantCPU: libvirtxml.DomainCPU{
				Mode:  "custom",
				Match: "exact",
				Model: &libvirtxml.DomainCPUModel{
					Value:    "EPYC-Rome-v1",
					Fallback: "forbid",
				},
			},
		},
		{
			name:    "forbid-fallback",
			machine: "pc-i440fx-9.2",
			cpu: hypervisorcfg.VirtualMachineProfileCPU{
				ModeConfig:     hypervisorhelpers.VirtualMachineProfileCPUModeCustom,
				ModelConfig:    "Haswell-noTSX-IBRS",
				FallbackConfig: "forbid",
			},
			wantCPU: libvirtxml.DomainCPU{
				Mode:  "custom",
				Match: "exact",
				Model: &libvirtxml.DomainCPUModel{
					Value:    "Haswell-noTSX-IBRS",
					Fallback: "forbid",
				},
			},
		},
		{
			name:    "allow-fallback-and-features",
			machine: "pc-q35-9.2",
			cpu: hypervisorcfg.VirtualMachineProfileCPU{
				ModeConfig:     hypervisorhelpers.VirtualMachineProfileCPUModeCustom,
				ModelConfig:    "Cascadelake-Server-v3",
				FallbackConfig: "allow",
				FeaturesConfig: []hypervisorcfg.VirtualMachineProfileCPUFeature{
					{
						NameConfig:   "aes",
						PolicyConfig: hypervisorhelpers.VirtualMachineProfileCPUFeaturePolicyRequire,
					},
					{
						NameConfig:   "pku",
						PolicyConfig: hypervisorhelpers.VirtualMachineProfileCPUFeaturePolicyDisable,
					},
					{
						NameConfig:   "avx2",
						PolicyConfig: hypervisorhelpers.VirtualMachineProfileCPUFeaturePolicyOptional,
					},
					{
						NameConfig:   "hypervisor",
						PolicyConfig: hypervisorhelpers.VirtualMachineProfileCPUFeaturePolicyForce,
					},
					{
						NameConfig:   "vmx",
						PolicyConfig: hypervisorhelpers.VirtualMachineProfileCPUFeaturePolicyForbid,
					},
				},
			},
			wantCPU: libvirtxml.DomainCPU{
				Mode:  "custom",
				Match: "exact",
				Model: &libvirtxml.DomainCPUModel{
					Value:    "Cascadelake-Server-v3",
					Fallback: "allow",
				},
				Features: []libvirtxml.DomainCPUFeature{
					{
						Name:   "aes",
						Policy: "require",
					},
					{
						Name:   "pku",
						Policy: "disable",
					},
					{
						Name:   "avx2",
						Policy: "optional",
					},
					{
						Name:   "hypervisor",
						Policy: "force",
					},
					{
						Name:   "vmx",
						Policy: "forbid",
					},
				},
			},
		},
	} {
		for _, firmware := range []hypervisorhelpers.VirtualMachineFirmwareType{
			hypervisorhelpers.VirtualMachineFirmwareTypeBIOS,
			hypervisorhelpers.VirtualMachineFirmwareTypeUEFI,
		} {
			suite.Run(tc.name+"-"+firmware.String(), func() {
				name := "custom-" + tc.name + "-" + firmware.String()
				profile := hypervisorcfg.NewVirtualMachineProfileConfigV1Alpha1()
				profile.MetaName = name
				profile.MachineConfig = tc.machine
				profile.CPUConfig = tc.cpu

				vm := newVirtualMachine(name)
				vm.ProfileConfig = new(name)
				vm.FirmwareConfig.FirmwareType = firmware
				vm.CPUConfig.CPUCount = 6
				vm.CPUConfig.TopologyConfig.TopologySockets = new(uint32(2))
				vm.CPUConfig.TopologyConfig.TopologyCores = new(uint32(3))
				vm.CPUConfig.TopologyConfig.TopologyThreads = new(uint32(1))
				vm.MemoryConfig.MemorySize = meta.MustByteSize("768MiB")
				cfg, err := container.New(profile, vm)
				suite.Require().NoError(err)

				machine := config.NewMachineConfig(cfg)
				suite.Create(machine)

				wantXML, err := os.ReadFile(filepath.Join("testdata", "virtualmachinespec", name+".xml"))
				suite.Require().NoError(err)

				expectedCPU := tc.wantCPU
				expectedCPU.XMLName = xml.Name{Local: "cpu"}
				expectedCPU.Topology = &libvirtxml.DomainCPUTopology{
					Sockets: 2,
					Cores:   3,
					Threads: 1,
				}

				ctest.AssertResource(suite, name, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
					var domain libvirtxml.Domain
					if !asrt.NoError(domain.Unmarshal(res.TypedSpec().DomainXML)) || !asrt.NotNil(domain.OS) {
						return
					}

					asrt.NoError(validateDomainXML([]byte(res.TypedSpec().DomainXML)))
					asrt.Equal(&libvirtxml.DomainOSType{
						Type:    "hvm",
						Arch:    constants.KernelArchAmd64,
						Machine: tc.machine,
					}, domain.OS.Type)
					asrt.Equal(string(wantXML), res.TypedSpec().DomainXML+"\n")
					asrt.Equal(&expectedCPU, domain.CPU)
					asrt.Equal(&libvirtxml.DomainVCPU{Value: 6}, domain.VCPU)
					asrt.Equal(&libvirtxml.DomainMemory{Value: 768 << 20, Unit: "bytes"}, domain.Memory)

					if firmware == hypervisorhelpers.VirtualMachineFirmwareTypeUEFI {
						asrt.Equal("efi", domain.OS.Firmware)
					} else {
						asrt.Empty(domain.OS.Firmware)
					}
				})
				suite.Destroy(machine)
				ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, name)
			})
		}
	}
}

func (suite *VirtualMachineSpecSuite) TestProfileUpdatesReplaceGuestHardware() {
	if runtime.GOARCH != constants.ArchAmd64 {
		suite.T().Skip("VM hardware profiles are only supported on amd64")
	}

	profile := hypervisor.NewVirtualMachineProfileSpec(hypervisor.NamespaceName, "rack-a")
	*profile.TypedSpec() = hypervisor.VirtualMachineProfileSpecSpec{
		Machine: "pc-q35-9.2",
		CPU: hypervisor.VirtualMachineProfileCPUSpec{
			Mode:     hypervisorhelpers.VirtualMachineProfileCPUModeCustom,
			Model:    "Haswell-noTSX-IBRS",
			Fallback: "allow",
			Features: []hypervisor.VirtualMachineProfileCPUFeatureSpec{
				{
					Name:   "aes",
					Policy: hypervisorhelpers.VirtualMachineProfileCPUFeaturePolicyRequire,
				},
				{
					Name:   "pku",
					Policy: hypervisorhelpers.VirtualMachineProfileCPUFeaturePolicyDisable,
				},
			},
		},
		Timers: hypervisor.DefaultVirtualMachineProfileTimersSpec(),
	}
	suite.Create(profile)

	vm := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "changing-profile")
	*vm.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		Profile: "rack-a",
		CPU: hypervisor.VirtualMachineCPUSpec{
			Count: 4,
			Topology: &hypervisor.VirtualMachineCPUTopologySpec{
				Sockets: 2,
				Cores:   1,
				Threads: 2,
			},
		},
		Memory: hypervisor.VirtualMachineMemorySpec{
			Size: 1 << 30,
		},
		PowerState: "running",
		Firmware: hypervisor.VirtualMachineFirmwareSpec{
			Type: "bios",
		},
		Video: hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Create(vm)

	// This suite renders desired XML only; it does not start or restart live guests.
	assertRendered := func(machine string, cpu libvirtxml.DomainCPU) {
		suite.T().Helper()

		cpu.XMLName = xml.Name{Local: "cpu"}
		cpu.Topology = &libvirtxml.DomainCPUTopology{
			Sockets: 2,
			Cores:   1,
			Threads: 2,
		}

		ctest.AssertResource(suite, vm.Metadata().ID(), func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
			var domain libvirtxml.Domain
			if !asrt.NoError(domain.Unmarshal(res.TypedSpec().DomainXML)) || !asrt.NotNil(domain.OS) || !asrt.NotNil(domain.OS.Type) {
				return
			}

			asrt.NoError(validateDomainXML([]byte(res.TypedSpec().DomainXML)))
			asrt.Equal("running", res.TypedSpec().PowerState)
			asrt.Equal(machine, domain.OS.Type.Machine)
			asrt.Equal(&cpu, domain.CPU)
			asrt.Equal(&libvirtxml.DomainVCPU{Value: 4}, domain.VCPU)
			asrt.Equal(&libvirtxml.DomainMemory{Value: 1 << 30, Unit: "bytes"}, domain.Memory)
			asrt.Empty(domain.OS.Firmware)
		})
	}
	assertRendered("pc-q35-9.2", libvirtxml.DomainCPU{
		Mode:  "custom",
		Match: "exact",
		Model: &libvirtxml.DomainCPUModel{
			Value:    "Haswell-noTSX-IBRS",
			Fallback: "allow",
		},
		Features: []libvirtxml.DomainCPUFeature{
			{
				Name:   "aes",
				Policy: "require",
			},
			{
				Name:   "pku",
				Policy: "disable",
			},
		},
	})

	// Editing the referenced profile must replace the machine, model and feature
	// list even though the VM spec itself has not changed.
	before, err := safe.StateGetByID[*hypervisor.VirtualMachineSpec](suite.Ctx(), suite.State(), vm.Metadata().ID())
	suite.Require().NoError(err)
	ctest.UpdateWithConflicts(suite, profile, func(current *hypervisor.VirtualMachineProfileSpec) error {
		*current.TypedSpec() = hypervisor.VirtualMachineProfileSpecSpec{
			Machine: "pc-i440fx-9.2",
			CPU: hypervisor.VirtualMachineProfileCPUSpec{
				Mode:  hypervisorhelpers.VirtualMachineProfileCPUModeCustom,
				Model: "EPYC-Rome-v1",
				Features: []hypervisor.VirtualMachineProfileCPUFeatureSpec{
					{
						Name:   "pku",
						Policy: hypervisorhelpers.VirtualMachineProfileCPUFeaturePolicyOptional,
					},
				},
			},
			Timers: hypervisor.DefaultVirtualMachineProfileTimersSpec(),
		}

		return nil
	})
	assertRendered("pc-i440fx-9.2", libvirtxml.DomainCPU{
		Mode:  "custom",
		Match: "exact",
		Model: &libvirtxml.DomainCPUModel{
			Value:    "EPYC-Rome-v1",
			Fallback: "forbid",
		},
		Features: []libvirtxml.DomainCPUFeature{
			{
				Name:   "pku",
				Policy: "optional",
			},
		},
	})

	after, err := safe.StateGetByID[*hypervisor.VirtualMachineSpec](suite.Ctx(), suite.State(), vm.Metadata().ID())
	suite.Require().NoError(err)
	suite.Equal(before.Metadata().Version(), after.Metadata().Version())

	// Switching away from custom mode must remove model, match and features.
	ctest.UpdateWithConflicts(suite, profile, func(current *hypervisor.VirtualMachineProfileSpec) error {
		current.TypedSpec().Machine = "pc"
		current.TypedSpec().CPU = hypervisor.VirtualMachineProfileCPUSpec{
			Mode: hypervisorhelpers.VirtualMachineProfileCPUModeHostPassthrough,
		}

		return nil
	})
	assertRendered("pc", libvirtxml.DomainCPU{Mode: "host-passthrough"})

	// Selecting another profile replaces the old hardware in both directions.
	ctest.UpdateWithConflicts(suite, vm, func(current *hypervisor.VirtualMachineSpec) error {
		current.TypedSpec().Profile = "legacy"

		return nil
	})
	assertRendered("pc-i440fx-9.2", libvirtxml.DomainCPU{
		Mode:  "custom",
		Match: "exact",
		Model: &libvirtxml.DomainCPUModel{
			Value:    "kvm64",
			Fallback: "forbid",
		},
	})
	ctest.UpdateWithConflicts(suite, vm, func(current *hypervisor.VirtualMachineSpec) error {
		current.TypedSpec().Profile = "rack-a"

		return nil
	})
	assertRendered("pc", libvirtxml.DomainCPU{Mode: "host-passthrough"})

	rendered, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](suite.Ctx(), suite.State(), vm.Metadata().ID())
	suite.Require().NoError(err)
	profile, err = safe.StateGetByID[*hypervisor.VirtualMachineProfileSpec](suite.Ctx(), suite.State(), "rack-a")
	suite.Require().NoError(err)
	suite.Destroy(profile)
	ctest.AssertResource(suite, vm.Metadata().ID(), func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("stopped", res.TypedSpec().PowerState)
		asrt.Equal(rendered.TypedSpec().DomainXML, res.TypedSpec().DomainXML)
	})

	profile.Metadata().SetVersion(resource.VersionUndefined)
	suite.Create(profile)
	assertRendered("pc", libvirtxml.DomainCPU{Mode: "host-passthrough"})
}

func (suite *VirtualMachineSpecSuite) TestProfileRendersGuestHardwareAndMissingProfile() {
	if runtime.GOARCH != constants.ArchAmd64 {
		suite.T().Skip("VM hardware profiles are only supported on amd64")
	}

	name := "profile-guest"
	spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, name)
	*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 2},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 512 << 20},
		PowerState: "stopped",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Profile:    "rack-a",
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Create(spec)
	suite.Require().Eventually(func() bool {
		return suite.logs.Filter(func(entry observer.LoggedEntry) bool {
			message, ok := entry.ContextMap()["error"].(string)

			return ok && strings.Contains(message, `virtual machine "profile-guest": profile "rack-a" not found`)
		}).Len() > 0
	}, 5*time.Second, 10*time.Millisecond)
	ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, name)

	profile := hypervisor.NewVirtualMachineProfileSpec(hypervisor.NamespaceName, "rack-a")
	*profile.TypedSpec() = hypervisor.VirtualMachineProfileSpecSpec{
		Machine: "pc-q35-9.2",
		CPU: hypervisor.VirtualMachineProfileCPUSpec{
			Mode:     hypervisorhelpers.VirtualMachineProfileCPUModeCustom,
			Model:    "x86-64-v3",
			Fallback: "forbid",
			Features: []hypervisor.VirtualMachineProfileCPUFeatureSpec{
				{
					Name:   "pku",
					Policy: hypervisorhelpers.VirtualMachineProfileCPUFeaturePolicyDisable,
				},
			},
		},
		Timers: hypervisor.DefaultVirtualMachineProfileTimersSpec(),
	}
	suite.Create(profile)
	ctest.AssertResource(suite, name, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		var domain libvirtxml.Domain
		if !asrt.NoError(domain.Unmarshal(res.TypedSpec().DomainXML)) || !asrt.NotNil(domain.CPU) || !asrt.NotNil(domain.CPU.Model) {
			return
		}

		asrt.Equal("pc-q35-9.2", domain.OS.Type.Machine)
		asrt.Equal("custom", domain.CPU.Mode)
		asrt.Equal("x86-64-v3", domain.CPU.Model.Value)
		asrt.Equal("forbid", domain.CPU.Model.Fallback)

		if asrt.Len(domain.CPU.Features, 1) {
			asrt.Equal("pku", domain.CPU.Features[0].Name)
			asrt.Equal("disable", domain.CPU.Features[0].Policy)
		}
	})
}

// The profile's timer settings reach the rendered clock.
func (suite *VirtualMachineSpecSuite) TestProfileTimers() {
	if runtime.GOARCH != constants.ArchAmd64 {
		suite.T().Skip("VM hardware profiles are only supported on amd64")
	}

	profile := hypervisor.NewVirtualMachineProfileSpec(hypervisor.NamespaceName, "with-hpet")
	*profile.TypedSpec() = hypervisor.VirtualMachineProfileSpecSpec{
		Machine: "q35",
		CPU: hypervisor.VirtualMachineProfileCPUSpec{
			Mode: hypervisorhelpers.VirtualMachineProfileCPUModeHostModel,
		},
		Timers: hypervisor.DefaultVirtualMachineProfileTimersSpec(),
	}
	profile.TypedSpec().Timers.HPET = true
	suite.Create(profile)

	vm := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "timers")
	*vm.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		Profile:    "with-hpet",
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 512 << 20},
		PowerState: "stopped",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "bios"},
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Create(vm)

	assertClock := func(rtc, pit, hpet string) {
		suite.T().Helper()

		ctest.AssertResource(suite, vm.Metadata().ID(), func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
			var domain libvirtxml.Domain
			if !asrt.NoError(domain.Unmarshal(res.TypedSpec().DomainXML)) {
				return
			}

			asrt.NoError(validateDomainXML([]byte(res.TypedSpec().DomainXML)))
			asrt.Equal(&libvirtxml.DomainClock{
				Offset: "utc",
				Timer: []libvirtxml.DomainTimer{
					{Name: "rtc", TickPolicy: rtc},
					{Name: "pit", TickPolicy: pit},
					{Name: "hpet", Present: hpet},
				},
			}, domain.Clock)
		})
	}

	defaults := hypervisor.DefaultVirtualMachineProfileTimersSpec()

	assertClock(defaults.RTCTickPolicy.String(), defaults.PITTickPolicy.String(), "yes")

	ctest.UpdateWithConflicts(suite, profile, func(current *hypervisor.VirtualMachineProfileSpec) error {
		current.TypedSpec().Timers = hypervisor.VirtualMachineProfileTimersSpec{
			RTCTickPolicy: hypervisorhelpers.VirtualMachineProfileRTCTickPolicyDelay,
			PITTickPolicy: hypervisorhelpers.VirtualMachineProfilePITTickPolicyDiscard,
		}

		return nil
	})
	assertClock("delay", "discard", "no")

	ctest.UpdateWithConflicts(suite, vm, func(current *hypervisor.VirtualMachineSpec) error {
		current.TypedSpec().Profile = "host"

		return nil
	})
	assertClock(defaults.RTCTickPolicy.String(), defaults.PITTickPolicy.String(), "no")
}

// expectedVideo is the video model and VRAM in KiB rendered for the settings on this architecture.
func expectedVideo(video hypervisor.VirtualMachineVideoSpec) (string, uint) {
	if runtime.GOARCH == constants.ArchArm64 {
		return "virtio", 0
	}

	return cmp.Or(video.Model, "vga"), uint(video.VRAMMiB) * 1024
}

// TestVideoDevice checks the rendered video device against expectedVideo, with and without VNC,
// and that a disabled video device is not rendered.
func (suite *VirtualMachineSpecSuite) TestVideoDevice() {
	for _, tc := range []struct {
		name     string
		video    hypervisor.VirtualMachineVideoSpec
		noVNC    bool
		disabled bool
	}{
		{name: "default"},
		{name: "default-vram", video: hypervisor.VirtualMachineVideoSpec{VRAMMiB: 32}},
		{name: "vga-512", video: hypervisor.VirtualMachineVideoSpec{Model: "vga", VRAMMiB: 512}},
		{name: "bochs-32", video: hypervisor.VirtualMachineVideoSpec{Model: "bochs", VRAMMiB: 32}},
		{name: "virtio-no-vram", video: hypervisor.VirtualMachineVideoSpec{Model: "virtio"}},
		{name: "cirrus-no-vram", video: hypervisor.VirtualMachineVideoSpec{Model: "cirrus"}},
		{name: "no-vnc", video: hypervisor.VirtualMachineVideoSpec{Model: "bochs", VRAMMiB: 32}, noVNC: true},
		{name: "no-vnc-default", noVNC: true},
		{name: "disabled", video: hypervisor.VirtualMachineVideoSpec{Model: "bochs", VRAMMiB: 32}, noVNC: true, disabled: true},
	} {
		tc.video.Enabled = !tc.disabled
		model, vramKiB := expectedVideo(tc.video)

		spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "video-"+tc.name)
		*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
			CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
			Memory:     hypervisor.VirtualMachineMemorySpec{Size: 512 << 20},
			PowerState: "stopped",
			Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
			Console:    hypervisor.VirtualMachineConsoleSpec{VNC: !tc.noVNC},
			Video:      tc.video,
		}
		suite.Create(spec)

		ctest.AssertResource(suite, "video-"+tc.name, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
			var domain libvirtxml.Domain
			if !asrt.NoError(domain.Unmarshal(res.TypedSpec().DomainXML)) {
				return
			}

			asrt.NoError(validateDomainXML([]byte(res.TypedSpec().DomainXML)))

			if tc.disabled {
				asrt.Empty(domain.Devices.Videos)

				return
			}

			if !asrt.Len(domain.Devices.Videos, 1) {
				return
			}

			asrt.Equal(model, domain.Devices.Videos[0].Model.Type)
			asrt.Equal(vramKiB, domain.Devices.Videos[0].Model.VRam)
		})
	}
}

// Both production controllers remain registered in these tests. No MachineConfig
// is needed to create, update, validate, or remove externally authored specs.
func (suite *VirtualMachineSpecSuite) TestExternalSpecLifecycle() {
	suite.externalSpecLifecycle("external")
}

func (suite *VirtualMachineSpecSuite) TestUnownedSpecLifecycle() {
	suite.externalSpecLifecycle("")
}

func (suite *VirtualMachineSpecSuite) externalSpecLifecycle(owner string) {
	spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "balloon")
	*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU: hypervisor.VirtualMachineCPUSpec{Count: 3},
		Memory: hypervisor.VirtualMachineMemorySpec{
			Size:       4 << 30,
			Ballooning: hypervisor.VirtualMachineMemoryBallooningSpec{Enabled: true},
		},
		PowerState: "running",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Guest:      hypervisor.VirtualMachineGuestSpec{Agent: hypervisor.VirtualMachineAgentSpec{Enabled: true}},
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Require().NoError(suite.State().Create(suite.Ctx(), spec, state.WithCreateOwner(owner)))
	suite.assertDomain("balloon", "balloon-enabled")
	ctest.AssertNoResource[*config.MachineConfig](suite, config.ActiveID)

	spec, err := safe.StateGetByID[*hypervisor.VirtualMachineSpec](suite.Ctx(), suite.State(), "balloon")
	suite.Require().NoError(err)

	*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 7},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 1 << 30},
		PowerState: "running",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Guest:      hypervisor.VirtualMachineGuestSpec{Agent: hypervisor.VirtualMachineAgentSpec{Enabled: true}},
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Require().NoError(suite.State().Update(suite.Ctx(), spec, state.WithUpdateOwner(owner)))
	suite.assertDomain("balloon", "balloon-omitted")

	// A config reconcile and subsequent cleanup must leave external input alone.
	cfg, err := container.New(newVirtualMachine("configured"))
	suite.Require().NoError(err)
	suite.Create(config.NewMachineConfig(cfg))
	ctest.AssertResource(suite, "configured", func(_ *hypervisor.VirtualMachineDomainSpec, _ *assert.Assertions) {})
	suite.Destroy(config.NewMachineConfig(cfg))
	ctest.AssertNoResource[*hypervisor.VirtualMachineSpec](suite, "configured")
	ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, "configured")
	ctest.AssertResource(suite, "balloon", func(res *hypervisor.VirtualMachineSpec, asrt *assert.Assertions) {
		asrt.Equal(owner, res.Metadata().Owner())
		asrt.Equal(spec.TypedSpec(), res.TypedSpec())
	})
	suite.assertDomain("balloon", "balloon-omitted")

	suite.Require().NoError(suite.State().Destroy(suite.Ctx(), spec.Metadata(), state.WithDestroyOwner(owner)))
	ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, "balloon")
}

func (suite *VirtualMachineSpecSuite) TestBIOSDomainUsesDefaultFirmware() {
	spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "bios-default")
	*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 128 << 20},
		PowerState: "stopped",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "bios"},
		Guest:      hypervisor.VirtualMachineGuestSpec{Agent: hypervisor.VirtualMachineAgentSpec{Enabled: true}},
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Create(spec)
	ctest.AssertResource(suite, spec.Metadata().ID(), func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Contains(res.TypedSpec().DomainXML, "<os>")
		asrt.NotContains(res.TypedSpec().DomainXML, `firmware="bios"`)
		asrt.Equal("stopped", res.TypedSpec().PowerState)
		// Regression guard: ACPI must stay enabled for BIOS firmware too.
		asrt.Contains(res.TypedSpec().DomainXML, "<acpi></acpi>")
	})
}

// Every domain gets ACPI, not only the UEFI ones which cannot boot without it: without it a
// guest has no power button, so it could only ever be stopped by being destroyed.
func (suite *VirtualMachineSpecSuite) TestEveryDomainEnablesACPI() {
	for _, firmware := range []string{"bios", "uefi"} {
		spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, firmware+"-acpi")
		*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
			CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
			Memory:     hypervisor.VirtualMachineMemorySpec{Size: 512 << 20},
			PowerState: "stopped",
			Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: firmware},
			Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
		}
		suite.Create(spec)
		ctest.AssertResource(suite, spec.Metadata().ID(), func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
			asrt.Contains(res.TypedSpec().DomainXML, "<acpi></acpi>")
		})
	}
}

// The stop mode asked for through the API reaches the controller which takes the domain down, and
// a virtual machine nothing asked anything of is stopped the way every stop used to be.
func (suite *VirtualMachineSpecSuite) TestStopModeReachesTheDomainSpec() {
	for _, stopMode := range []string{"", hypervisorhelpers.StopModeGraceful.String(), hypervisorhelpers.StopModeForced.String()} {
		name := "stop-mode-" + stopMode

		spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, name)

		*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
			CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
			Memory:     hypervisor.VirtualMachineMemorySpec{Size: 512 << 20},
			PowerState: "stopped",
			Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
			Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
		}

		request := ""

		if stopMode != "" {
			request = stopMode + "/" + name

			override := hypervisor.NewVirtualMachinePowerOverride(hypervisor.NamespaceName, name)
			override.TypedSpec().PowerState = "stopped"
			override.TypedSpec().StopRequest = request
			suite.Create(override)
		}

		suite.Create(spec)
		ctest.AssertResource(suite, name, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
			asrt.Equal(stopMode, res.TypedSpec().StopMode)
			asrt.Equal(request, res.TypedSpec().StopRequest)
			asrt.Equal("stopped", res.TypedSpec().PowerState)
		})

		if stopMode != "" {
			suite.Destroy(hypervisor.NewVirtualMachinePowerOverride(hypervisor.NamespaceName, name))
			ctest.AssertResource(suite, name, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
				asrt.Equal("stopped", res.TypedSpec().PowerState)
				asrt.Empty(res.TypedSpec().StopRequest)
				asrt.Empty(res.TypedSpec().StopMode)
			})
		}
	}
}

// A stopped virtual machine whose stop request outlives its stop is still rendered: editing it
// while it is stopped reaches its domain spec.
func (suite *VirtualMachineSpecSuite) TestStoppedVirtualMachineEditReachesTheDomainSpec() {
	name := "stopped-edit"
	spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, name)
	*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 512 << 20},
		PowerState: "stopped",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}

	override := hypervisor.NewVirtualMachinePowerOverride(hypervisor.NamespaceName, name)
	override.TypedSpec().PowerState = "stopped"
	override.TypedSpec().StopRequest = hypervisorhelpers.StopModeGraceful.String() + "/request-a"
	suite.Create(override)
	suite.Create(spec)
	ctest.AssertResource(suite, name, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Contains(res.TypedSpec().DomainXML, "<vcpu>1</vcpu>")
	})

	ctest.UpdateWithConflicts(suite, spec, func(current *hypervisor.VirtualMachineSpec) error {
		current.TypedSpec().CPU.Count = 2

		return nil
	})
	ctest.AssertResource(suite, name, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Contains(res.TypedSpec().DomainXML, "<vcpu>2</vcpu>")
		asrt.Equal(hypervisorhelpers.StopModeGraceful.String(), res.TypedSpec().StopMode)
	})
}

func (suite *VirtualMachineSpecSuite) TestDomainSpecCleanupWaitsForFinalizer() {
	spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "held-domain")
	*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 512 << 20},
		PowerState: "stopped",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Guest:      hypervisor.VirtualMachineGuestSpec{Agent: hypervisor.VirtualMachineAgentSpec{Enabled: true}},
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Create(spec)

	domain := hypervisor.NewVirtualMachineDomainSpec(hypervisor.NamespaceName, spec.Metadata().ID())
	ctest.AssertResource(suite, domain.Metadata().ID(), func(_ *hypervisor.VirtualMachineDomainSpec, _ *assert.Assertions) {})
	suite.AddFinalizer(domain.Metadata(), "test.libvirt-cleanup")
	suite.Destroy(spec)

	ctest.AssertResource(suite, domain.Metadata().ID(), func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal(resource.PhaseTearingDown, res.Metadata().Phase())
		asrt.True(res.Metadata().Finalizers().Has("test.libvirt-cleanup"))
	})
	suite.RemoveFinalizer(domain.Metadata(), "test.libvirt-cleanup")
	ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, domain.Metadata().ID())
}

func (suite *VirtualMachineSpecSuite) TestExternalSpecRejectsConfigCollision() {
	for _, owner := range []string{"", "external"} {
		spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "guest-one")
		*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
			CPU:        hypervisor.VirtualMachineCPUSpec{Count: 3},
			Memory:     hypervisor.VirtualMachineMemorySpec{Size: 4 << 30},
			PowerState: "running",
			Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
			Guest:      hypervisor.VirtualMachineGuestSpec{Agent: hypervisor.VirtualMachineAgentSpec{Enabled: true}},
			Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
		}
		suite.Require().NoError(suite.State().Create(suite.Ctx(), spec, state.WithCreateOwner(owner)))
		suite.assertDomain("guest-one", "default")
		suite.logs.TakeAll()

		doc := newVirtualMachine("guest-one")
		doc.CPUConfig.CPUCount = 7
		cfg, err := container.New(doc)
		suite.Require().NoError(err)
		suite.Create(config.NewMachineConfig(cfg))
		suite.Require().Eventually(func() bool {
			return suite.logs.Filter(func(entry observer.LoggedEntry) bool {
				message, ok := entry.ContextMap()["error"].(string)

				return ok && strings.Contains(message, `failed to write virtual machine spec "guest-one"`)
			}).Len() > 0
		}, 3*time.Second, time.Millisecond)
		ctest.AssertResource(suite, "guest-one", func(res *hypervisor.VirtualMachineSpec, asrt *assert.Assertions) {
			asrt.Equal(owner, res.Metadata().Owner())
			asrt.Equal(spec.TypedSpec(), res.TypedSpec())
		})
		suite.assertDomain("guest-one", "default")

		// Clear the conflict and force a successful config pass before checking cleanup.
		suite.replaceConfig(newVirtualMachine("barrier"))
		ctest.AssertResource(suite, "barrier", func(_ *hypervisor.VirtualMachineDomainSpec, _ *assert.Assertions) {})
		suite.Destroy(config.NewMachineConfig(cfg))
		ctest.AssertNoResource[*hypervisor.VirtualMachineSpec](suite, "barrier")
		suite.assertDomain("guest-one", "default")
		suite.Require().NoError(suite.State().Destroy(suite.Ctx(), spec.Metadata(), state.WithDestroyOwner(owner)))
		ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, "guest-one")
	}
}

func (suite *VirtualMachineSpecSuite) TestPersistentCollisionDoesNotBlockProjectionOrCleanup() {
	cfg, err := container.New(newVirtualMachine("removed"), newVirtualMachine("retained"))
	suite.Require().NoError(err)
	suite.Create(config.NewMachineConfig(cfg))
	ctest.AssertResource(suite, "removed", func(_ *hypervisor.VirtualMachineDomainSpec, _ *assert.Assertions) {})
	ctest.AssertResource(suite, "retained", func(_ *hypervisor.VirtualMachineDomainSpec, _ *assert.Assertions) {})

	external := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "guest-one")
	*external.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 3},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 4 << 30},
		PowerState: "running",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Guest:      hypervisor.VirtualMachineGuestSpec{Agent: hypervisor.VirtualMachineAgentSpec{Enabled: true}},
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Require().NoError(suite.State().Create(suite.Ctx(), external, state.WithCreateOwner("external")))
	suite.assertDomain("guest-one", "default")

	// A phase conflict exercises failed modification tracking for an owned spec.
	retained, err := safe.StateGetByID[*hypervisor.VirtualMachineSpec](suite.Ctx(), suite.State(), "retained")
	suite.Require().NoError(err)
	_, err = suite.State().Teardown(suite.Ctx(), retained.Metadata(), state.WithTeardownOwner(retained.Metadata().Owner()))
	suite.Require().NoError(err)

	collision := newVirtualMachine("guest-one")
	collision.CPUConfig.CPUCount = 7
	retainedDoc := newVirtualMachine("retained")
	retainedDoc.CPUConfig.CPUCount = 7
	suite.replaceConfig(collision, retainedDoc, newVirtualMachine("balloon"))
	suite.assertDomain("balloon", "balloon-disabled")
	ctest.AssertNoResource[*hypervisor.VirtualMachineSpec](suite, "removed")
	ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, "removed")
	ctest.AssertResource(suite, "retained", func(res *hypervisor.VirtualMachineSpec, asrt *assert.Assertions) {
		asrt.Equal(retained.Metadata().Owner(), res.Metadata().Owner())
		asrt.Equal(retained.TypedSpec(), res.TypedSpec())
	})
	ctest.AssertResource(suite, "guest-one", func(res *hypervisor.VirtualMachineSpec, asrt *assert.Assertions) {
		asrt.Equal("external", res.Metadata().Owner())
		asrt.Equal(external.TypedSpec(), res.TypedSpec())
	})
	suite.assertDomain("guest-one", "default")
}

func (suite *VirtualMachineSpecSuite) TestEqualConfigCollisionPreservesExternalOwnership() {
	for _, owner := range []string{"", "external"} {
		spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "guest-one")
		*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
			Profile:    "host",
			CPU:        hypervisor.VirtualMachineCPUSpec{Count: 3},
			Memory:     hypervisor.VirtualMachineMemorySpec{Size: 4 << 30},
			PowerState: "running",
			Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
			Guest:      hypervisor.VirtualMachineGuestSpec{Agent: hypervisor.VirtualMachineAgentSpec{Enabled: true}},
			Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
		}
		suite.Require().NoError(suite.State().Create(suite.Ctx(), spec, state.WithCreateOwner(owner)))
		suite.assertDomain("guest-one", "default")

		cfg, err := container.New(newVirtualMachine("guest-one"), newVirtualMachine("barrier"))
		suite.Require().NoError(err)
		suite.logs.TakeAll()
		suite.Create(config.NewMachineConfig(cfg))
		ctest.AssertResource(suite, "barrier", func(_ *hypervisor.VirtualMachineSpec, _ *assert.Assertions) {})
		suite.Destroy(config.NewMachineConfig(cfg))
		ctest.AssertNoResource[*hypervisor.VirtualMachineSpec](suite, "barrier")
		ctest.AssertResource(suite, "guest-one", func(res *hypervisor.VirtualMachineSpec, asrt *assert.Assertions) {
			asrt.Equal(owner, res.Metadata().Owner())
			asrt.Equal(spec.TypedSpec(), res.TypedSpec())
			asrt.Equal(spec.Metadata().Version(), res.Metadata().Version())
		})
		suite.Empty(suite.logs.FilterLevelExact(zap.ErrorLevel).All())
		suite.assertDomain("guest-one", "default")
		suite.Require().NoError(suite.State().Destroy(suite.Ctx(), spec.Metadata(), state.WithDestroyOwner(owner)))
		ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, "guest-one")
	}
}

func (suite *VirtualMachineSpecSuite) TestInjectedInvalidNames() {
	for _, name := range []string{"", "bad\nname", "bad\x00name", "bad\x01name", "bad\ufffename", "bad\uffffname", "bad\xffname", "bad\xed\xa0\x80name"} {
		suite.Run(fmt.Sprintf("%q", name), func() {
			suite.logs.TakeAll()

			spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, name)
			*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
				CPU:        hypervisor.VirtualMachineCPUSpec{Count: 3},
				Memory:     hypervisor.VirtualMachineMemorySpec{Size: 4 << 30},
				PowerState: "running",
				Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
				Guest:      hypervisor.VirtualMachineGuestSpec{Agent: hypervisor.VirtualMachineAgentSpec{Enabled: true}},
				Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
			}

			suite.Create(spec)
			defer suite.Destroy(spec)

			suite.assertConversionError(name, "")
			ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, name)
		})
	}
}

func (suite *VirtualMachineSpecSuite) TestInjectedEscapedName() {
	spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "guest/&<\u96ea>\t\r🙂")
	*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 3},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 4 << 30},
		PowerState: "running",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Guest:      hypervisor.VirtualMachineGuestSpec{Agent: hypervisor.VirtualMachineAgentSpec{Enabled: true}},
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Create(spec)
	suite.assertDomain(spec.Metadata().ID(), "escaped-name")
}

// Resource IDs are not machine-configuration names. Each escaped ID must reach
// the storage request boundary without being treated as a path or truncated.
func (suite *VirtualMachineDiskSuite) TestInjectedEscapedBlankVolumeNames() {
	ids := []string{
		"guest/&<\u96ea>	\r🙂",
		"guest/&<\u96ea>	\r🙂-other",
		"../guest",
		"guest__data",
		strings.Repeat("long", 1024),
		strings.Repeat("long", 1024) + "different",
		"vm-a",
		"vm",
	}
	seen := map[string]struct{}{}

	for _, id := range ids {
		for _, diskName := range []string{"data", "a-data"} {
			disk := blankDiskSpec(diskName, "pool1", "raw", 1<<20)
			vm := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, id)

			vm.TypedSpec().Disks = []hypervisor.VirtualMachineDiskSpec{disk}
			if diskName == "data" {
				suite.Create(vm)
			} else {
				ctest.UpdateWithConflicts(suite, vm, func(current *hypervisor.VirtualMachineSpec) error {
					current.TypedSpec().Disks = append(current.TypedSpec().Disks, disk)

					return nil
				})
			}

			var volume string

			ctest.AssertResource(suite, hypervisor.VirtualMachineDiskStatusID(id, disk), func(status *hypervisor.VirtualMachineDiskStatus, asrt *assert.Assertions) {
				asrt.NotEmpty(status.TypedSpec().Volume)
				asrt.NotContains(status.TypedSpec().Error, "unsupported")
				volume = status.TypedSpec().Volume
			})
			suite.Require().NotEmpty(volume)
			suite.Require().LessOrEqual(len(volume), 255)
			suite.Require().NotContains(volume, "/")
			suite.Require().Equal(filepath.Base(volume), volume)
			_, duplicate := seen[volume]
			suite.Require().False(duplicate, "distinct ID/disk pairs must not share a volume")

			seen[volume] = struct{}{}

			expectedVolume := id + "__" + diskName + ".raw"
			if hypervisorhelpers.ValidateName(id) != nil {
				expectedVolume = fmt.Sprintf("_vm-%x__%s.raw", sha256.Sum256([]byte(id)), diskName)
			}

			suite.Equal(expectedVolume, volume, "mapping must be stable")

			if id == "vm" || id == "vm-a" {
				suite.Equal(id+"__"+diskName+".raw", volume, "preserve existing filenames")
			}

			ctest.AssertResource(suite, storage.StoragePoolVolumeID("pool1", volume), func(request *storage.StoragePoolVolumeSpec, asrt *assert.Assertions) {
				asrt.Equal(volume, request.TypedSpec().Name)
				asrt.Equal(uint64(1<<20), request.TypedSpec().Capacity)
			})
		}
	}
}

func (suite *VirtualMachineSpecSuite) TestInjectedInvalidSpecs() {
	for _, invalid := range []hypervisor.VirtualMachineSpecSpec{
		// Missing power and firmware are independently invalid even with valid CPU/memory.
		{
			CPU:      hypervisor.VirtualMachineCPUSpec{Count: 1},
			Memory:   hypervisor.VirtualMachineMemorySpec{Size: 1024},
			Firmware: hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
			Guest:    hypervisor.VirtualMachineGuestSpec{Agent: hypervisor.VirtualMachineAgentSpec{Enabled: true}},
		},
		{
			CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
			Memory:     hypervisor.VirtualMachineMemorySpec{Size: 1024},
			PowerState: "running",
		},
		{
			CPU:    hypervisor.VirtualMachineCPUSpec{Count: 0},
			Memory: hypervisor.VirtualMachineMemorySpec{Size: 1024},
		},
		{
			CPU:    hypervisor.VirtualMachineCPUSpec{Count: 65536},
			Memory: hypervisor.VirtualMachineMemorySpec{Size: 1024},
		},
		{
			CPU:    hypervisor.VirtualMachineCPUSpec{Count: 4294967295},
			Memory: hypervisor.VirtualMachineMemorySpec{Size: 1024},
		},
		{
			CPU:    hypervisor.VirtualMachineCPUSpec{Count: 1},
			Memory: hypervisor.VirtualMachineMemorySpec{Size: 0},
		},
		{
			CPU:    hypervisor.VirtualMachineCPUSpec{Count: 1},
			Memory: hypervisor.VirtualMachineMemorySpec{Size: 1023},
		},
		{
			CPU:    hypervisor.VirtualMachineCPUSpec{Count: 1},
			Memory: hypervisor.VirtualMachineMemorySpec{Size: 1025},
		},
		{
			CPU:    hypervisor.VirtualMachineCPUSpec{Count: 1},
			Memory: hypervisor.VirtualMachineMemorySpec{Size: 1 << 63},
		},
		{
			CPU:    hypervisor.VirtualMachineCPUSpec{Count: 1},
			Memory: hypervisor.VirtualMachineMemorySpec{Size: 1<<64 - 1},
		},
		// Interface names become libvirt user aliases and must be unique; links are required.
		{
			CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
			Memory:     hypervisor.VirtualMachineMemorySpec{Size: 1024},
			Interfaces: []hypervisor.VirtualMachineInterfaceSpec{{Name: "", Link: "eth0"}},
		},
		{
			CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
			Memory:     hypervisor.VirtualMachineMemorySpec{Size: 1024},
			Interfaces: []hypervisor.VirtualMachineInterfaceSpec{{Name: "net.0", Link: "eth0"}},
		},
		{
			CPU:    hypervisor.VirtualMachineCPUSpec{Count: 1},
			Memory: hypervisor.VirtualMachineMemorySpec{Size: 1024},
			Interfaces: []hypervisor.VirtualMachineInterfaceSpec{
				{Name: "net0", Link: "eth0"},
				{Name: "net0", Link: "eth1"},
			},
		},
		{
			CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
			Memory:     hypervisor.VirtualMachineMemorySpec{Size: 1024},
			Interfaces: []hypervisor.VirtualMachineInterfaceSpec{{Name: "net0"}},
		},
	} {
		suite.logs.TakeAll()

		spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "invalid")

		*spec.TypedSpec() = invalid
		if invalid.PowerState == "" && invalid.Firmware.Type == "" {
			// CPU/memory cases must reach their own validation, not fail on missing intent.
			spec.TypedSpec().PowerState = "running"
			spec.TypedSpec().Firmware.Type = "uefi"
		}

		suite.Create(spec)

		reason := ""
		if invalid.Firmware.Type != "" && invalid.PowerState == "" {
			reason = `unsupported power state ""`
		} else if invalid.PowerState != "" && invalid.Firmware.Type == "" {
			reason = `unsupported firmware type ""`
		}

		suite.assertConversionError("invalid", reason)
		ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, "invalid")
		suite.Destroy(spec)

		// A successful render resets restart backoff between invalid cases.
		barrier := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "balloon")
		*barrier.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
			CPU:        hypervisor.VirtualMachineCPUSpec{Count: 3},
			Memory:     hypervisor.VirtualMachineMemorySpec{Size: 4 << 30},
			PowerState: "running",
			Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
			Guest:      hypervisor.VirtualMachineGuestSpec{Agent: hypervisor.VirtualMachineAgentSpec{Enabled: true}},
			Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
		}
		suite.Create(barrier)
		suite.assertDomain("balloon", "balloon-disabled")
		suite.Destroy(barrier)
		ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, "balloon")
	}
}

func (suite *VirtualMachineSpecSuite) TestInvalidSpecDoesNotBlockOtherDomains() {
	stale := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "balloon")
	*stale.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 3},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 4 << 30},
		PowerState: "running",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Guest:      hypervisor.VirtualMachineGuestSpec{Agent: hypervisor.VirtualMachineAgentSpec{Enabled: true}},
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Create(stale)
	suite.assertDomain("balloon", "balloon-disabled")

	invalid := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "aaa-invalid")
	suite.Create(invalid)
	suite.assertConversionError("aaa-invalid", "")
	suite.Destroy(stale)

	healthy := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "guest-one")
	*healthy.TypedSpec() = *stale.TypedSpec()
	suite.Create(healthy)
	suite.assertDomain("guest-one", "default")
	ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, "balloon")
}

func (suite *VirtualMachineSpecSuite) TestInjectedInvalidUpdateRecovers() {
	spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "balloon")
	*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 3},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 4 << 30},
		PowerState: "running",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Guest:      hypervisor.VirtualMachineGuestSpec{Agent: hypervisor.VirtualMachineAgentSpec{Enabled: true}},
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Create(spec)
	suite.assertDomain("balloon", "balloon-disabled")
	suite.logs.TakeAll()

	spec, err := safe.StateGetByID[*hypervisor.VirtualMachineSpec](suite.Ctx(), suite.State(), "balloon")
	suite.Require().NoError(err)

	spec.TypedSpec().Memory.Size++
	suite.Update(spec)
	suite.assertConversionError("balloon", "memory size must be a multiple of 1024 bytes")
	suite.assertDomain("balloon", "balloon-disabled")

	spec, err = safe.StateGetByID[*hypervisor.VirtualMachineSpec](suite.Ctx(), suite.State(), "balloon")
	suite.Require().NoError(err)

	spec.TypedSpec().Memory.Size--
	spec.TypedSpec().Memory.Ballooning.Enabled = true
	suite.Update(spec)
	suite.assertDomain("balloon", "balloon-enabled")
	suite.Destroy(spec)
	ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, "balloon")
}

// Register an alternate COSI producer, rather than merely asserting an output
// declaration. The runtime must allow it alongside the machine-config projector.
func (suite *VirtualMachineSpecSuite) TestAllowsSharedSpecProducer() {
	suite.Require().NoError(suite.Runtime().RegisterController(&externalSpecProducer{}))
}

type externalSpecProducer struct {
	hypervisorctrl.VirtualMachineSpecController
}

func (*externalSpecProducer) Name() string {
	return "external.VirtualMachineSpecController"
}

func (*externalSpecProducer) Inputs() []controller.Input {
	return nil
}

func (*externalSpecProducer) Run(ctx context.Context, _ controller.Runtime, _ *zap.Logger) error {
	<-ctx.Done()

	return nil
}

// contentLibraryPlaceholder stands in for the library's mount point, which is a temporary
// directory and therefore differs between runs, so that the fixture can stay exact.
const contentLibraryPlaceholder = "/content-library"

// publishCDROMCopy completes the disk controller's pool copy request without running storage.
func (suite *VirtualMachineSpecSuite) publishCDROMCopy(vmName, diskName, poolPath string) string {
	suite.T().Helper()

	var volumeName string

	suite.Require().Eventually(func() bool {
		vm, err := safe.StateGetByID[*hypervisor.VirtualMachineSpec](suite.Ctx(), suite.State(), vmName)
		if err != nil || len(vm.TypedSpec().Disks) == 0 {
			return false
		}

		for _, disk := range vm.TypedSpec().Disks {
			if disk.Name != diskName {
				continue
			}

			status, err := safe.StateGetByID[*hypervisor.VirtualMachineDiskStatus](suite.Ctx(), suite.State(), hypervisor.VirtualMachineDiskStatusID(vmName, disk))
			if err == nil && status.TypedSpec().Volume != "" {
				volumeName = status.TypedSpec().Volume

				return true
			}
		}

		return false
	}, 5*time.Second, 10*time.Millisecond)

	pool, err := safe.StateGetByID[*storage.StoragePoolStatus](suite.Ctx(), suite.State(), "pool1")
	if state.IsNotFoundError(err) {
		pool = storage.NewStoragePoolStatus(storage.NamespaceName, "pool1")
		*pool.TypedSpec() = storage.StoragePoolStatusSpec{
			TargetPath: poolPath,
			Phase:      storage.StoragePoolPhaseReady,
		}
		suite.Create(pool)
		pool, err = safe.StateGetByID[*storage.StoragePoolStatus](suite.Ctx(), suite.State(), "pool1")
	}

	suite.Require().NoError(err)
	suite.Require().Equal(poolPath, pool.TypedSpec().TargetPath)

	id := storage.StoragePoolVolumeID("pool1", volumeName)

	var request *storage.StoragePoolVolumeSpec

	suite.Require().Eventually(func() bool {
		request, err = safe.StateGetByID[*storage.StoragePoolVolumeSpec](suite.Ctx(), suite.State(), id)

		return err == nil && request.TypedSpec().Copy != nil
	}, 5*time.Second, 10*time.Millisecond)

	path := filepath.Join(pool.TypedSpec().TargetPath, request.TypedSpec().Name)
	volume := storage.NewStoragePoolVolumeStatus(storage.NamespaceName, id)
	*volume.TypedSpec() = storage.StoragePoolVolumeStatusSpec{
		Pool:   request.TypedSpec().Pool,
		Name:   request.TypedSpec().Name,
		Path:   path,
		Format: request.TypedSpec().Format,
		Phase:  storage.StoragePoolVolumePhaseReady,
		Copy: &storage.StoragePoolVolumeCopyStatusSpec{
			Phase:  storage.StoragePoolVolumeCopyPhaseSucceeded,
			Intent: storage.StoragePoolVolumeCopyInitializationIntent(request, pool),
		},
	}
	suite.Create(volume)

	return path
}

func (suite *VirtualMachineSpecSuite) TestRendersCDROMFromContentLibrary() {
	path := suite.T().TempDir()
	writeLibraryImage(suite.T(), path, "talos.iso", "iso")

	library := hypervisor.NewContentLibraryStatus(hypervisor.NamespaceName, "images")
	*library.TypedSpec() = hypervisor.ContentLibraryStatusSpec{
		VolumeName: "images",
		Path:       path,
		Phase:      hypervisor.ContentLibraryPhaseReady,
	}
	suite.Create(library)

	doc := newVirtualMachine("booted")
	doc.DisksConfig = []hypervisorcfg.VirtualMachineDisk{
		{
			DiskName:      "install",
			DiskType:      hypervisorhelpers.VirtualMachineDiskTypeCDROM,
			DiskPool:      "pool1",
			DiskFormat:    hypervisorhelpers.VirtualMachineDiskFormatRaw,
			DiskBootOrder: 1,
			ProvisionConfig: hypervisorcfg.VirtualMachineDiskProvision{
				FromImageConfig: &hypervisorcfg.VirtualMachineDiskFromImage{
					ImageLibrary: "images",
					ImageFile:    "talos.iso",
				},
			},
		},
	}

	cfg, err := container.New(doc)
	suite.Require().NoError(err)
	suite.Create(config.NewMachineConfig(cfg))
	copyPath := suite.publishCDROMCopy(doc.Name(), "install", suite.T().TempDir())

	want, err := os.ReadFile(filepath.Join("testdata", "virtualmachinespec", "cdrom.xml"))
	suite.Require().NoError(err)

	ctest.AssertResource(suite, doc.Name(), func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal(string(want), strings.ReplaceAll(res.TypedSpec().DomainXML+"\n", copyPath, "/storage-pool/install.iso"))
	})

	res, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](suite.Ctx(), suite.State(), doc.Name())
	suite.Require().NoError(err)
	suite.Require().NoError(validateDomainXML([]byte(res.TypedSpec().DomainXML)))
}

// A configured disk carries its name as the device alias.
func (suite *VirtualMachineSpecSuite) TestNamesConfiguredDisks() {
	path := suite.T().TempDir()
	writeLibraryImage(suite.T(), path, "talos.iso", "iso")

	library := hypervisor.NewContentLibraryStatus(hypervisor.NamespaceName, "images")
	*library.TypedSpec() = hypervisor.ContentLibraryStatusSpec{VolumeName: "images", Path: path, Phase: hypervisor.ContentLibraryPhaseReady}
	suite.Create(library)

	doc := newVirtualMachine("booted")
	doc.DisksConfig = []hypervisorcfg.VirtualMachineDisk{
		{
			DiskName:      "install",
			DiskType:      hypervisorhelpers.VirtualMachineDiskTypeCDROM,
			DiskPool:      "pool1",
			DiskFormat:    hypervisorhelpers.VirtualMachineDiskFormatRaw,
			DiskBootOrder: 1,
			ProvisionConfig: hypervisorcfg.VirtualMachineDiskProvision{
				FromImageConfig: &hypervisorcfg.VirtualMachineDiskFromImage{
					ImageLibrary: "images",
					ImageFile:    "talos.iso",
				},
			},
		},
	}

	cfg, err := container.New(doc)
	suite.Require().NoError(err)
	suite.Create(config.NewMachineConfig(cfg))
	copyPath := suite.publishCDROMCopy(doc.Name(), "install", suite.T().TempDir())

	ctest.AssertResource(suite, doc.Name(), func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Contains(res.TypedSpec().DomainXML, `<alias name="ua-talos-disk-install">`)
		asrt.Contains(res.TypedSpec().DomainXML, copyPath)
	})
}

// An empty cdrom renders as the loaded drive without its source.
func (suite *VirtualMachineSpecSuite) TestRendersAnEmptyCDROM() {
	doc := newVirtualMachine("booted")
	doc.DisksConfig = []hypervisorcfg.VirtualMachineDisk{
		{
			DiskName:      "install",
			DiskType:      hypervisorhelpers.VirtualMachineDiskTypeCDROM,
			DiskBootOrder: 1,
			ProvisionConfig: hypervisorcfg.VirtualMachineDiskProvision{
				BlankConfig: &hypervisorcfg.VirtualMachineDiskBlank{},
			},
		},
	}

	cfg, err := container.New(doc)
	suite.Require().NoError(err)
	suite.Create(config.NewMachineConfig(cfg))

	want, err := os.ReadFile(filepath.Join("testdata", "virtualmachinespec", "cdrom-empty.xml"))
	suite.Require().NoError(err)

	ctest.AssertResource(suite, doc.Name(), func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal(string(want), res.TypedSpec().DomainXML+"\n")
	})

	res, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](suite.Ctx(), suite.State(), doc.Name())
	suite.Require().NoError(err)
	suite.Require().NoError(validateDomainXML([]byte(res.TypedSpec().DomainXML)))

	loaded, err := os.ReadFile(filepath.Join("testdata", "virtualmachinespec", "cdrom.xml"))
	suite.Require().NoError(err)

	suite.Equal(string(want), strings.NewReplacer(
		` type="file"`, "",
		"      <source file=\"/storage-pool/install.iso\"></source>\n", "",
	).Replace(string(loaded)))
}

// Two cdroms on the same driver must not both claim sda.
func (suite *VirtualMachineSpecSuite) TestAllocatesDistinctTargetDevices() {
	path := suite.T().TempDir()
	writeLibraryImage(suite.T(), path, "talos.iso", "iso")

	library := hypervisor.NewContentLibraryStatus(hypervisor.NamespaceName, "two-images")
	*library.TypedSpec() = hypervisor.ContentLibraryStatusSpec{
		VolumeName: "two-images",
		Path:       path,
		Phase:      hypervisor.ContentLibraryPhaseReady,
	}
	suite.Create(library)

	cdrom := func(name string, bus hypervisorhelpers.VirtualMachineDiskBus) hypervisorcfg.VirtualMachineDisk {
		return hypervisorcfg.VirtualMachineDisk{
			DiskName:   name,
			DiskType:   hypervisorhelpers.VirtualMachineDiskTypeCDROM,
			DiskPool:   "pool1",
			DiskFormat: hypervisorhelpers.VirtualMachineDiskFormatRaw,
			DiskBus:    bus,
			ProvisionConfig: hypervisorcfg.VirtualMachineDiskProvision{
				FromImageConfig: &hypervisorcfg.VirtualMachineDiskFromImage{
					ImageLibrary: "two-images",
					ImageFile:    "talos.iso",
				},
			},
		}
	}

	doc := newVirtualMachine("two-cdroms")
	doc.DisksConfig = []hypervisorcfg.VirtualMachineDisk{
		cdrom("install", hypervisorhelpers.VirtualMachineDiskBusSATA),
		cdrom("rescue", hypervisorhelpers.VirtualMachineDiskBusSCSI),
		cdrom("boot", hypervisorhelpers.VirtualMachineDiskBusUnknown),
	}
	doc.DisksConfig[2].DiskBootOrder = 1

	cfg, err := container.New(doc)
	suite.Require().NoError(err)
	suite.Create(config.NewMachineConfig(cfg))
	poolPath := suite.T().TempDir()
	suite.publishCDROMCopy(doc.Name(), "install", poolPath)
	suite.publishCDROMCopy(doc.Name(), "rescue", poolPath)
	suite.publishCDROMCopy(doc.Name(), "boot", poolPath)

	ctest.AssertResource(suite, doc.Name(), func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Contains(res.TypedSpec().DomainXML, `<target dev="sda" bus="sata"></target>`)
		asrt.Contains(res.TypedSpec().DomainXML, `<target dev="sdb" bus="scsi"></target>`)

		if runtime.GOARCH == constants.ArchArm64 {
			asrt.Contains(res.TypedSpec().DomainXML, `<controller type="scsi" model="virtio-scsi"></controller>`)
		}

		var rendered libvirtxml.Domain
		if !asrt.NoError(rendered.Unmarshal(res.TypedSpec().DomainXML)) {
			return
		}

		asrt.Len(rendered.Devices.Disks, 3)

		if len(rendered.Devices.Disks) == 3 {
			bus := "sata"
			if runtime.GOARCH == constants.ArchArm64 {
				bus = "scsi"
			}

			asrt.Equal(bus, rendered.Devices.Disks[2].Target.Bus)
			asrt.Equal(uint(1), rendered.Devices.Disks[2].Boot.Order)
		}
	})
}

// libvirt has no nvme disk bus, so the domain is refused rather than rendered unusably.
func (suite *VirtualMachineSpecSuite) TestRejectsNVMeBus() {
	suite.testRejectsNVMeBus(false)
}

func (suite *VirtualMachineSpecSuite) TestRejectsNVMeBusBeforeWaitingForSeed() {
	suite.testRejectsNVMeBus(true)
}

func (suite *VirtualMachineSpecSuite) testRejectsNVMeBus(withPendingSeed bool) {
	name := "nvme-cdrom"
	if withPendingSeed {
		name += "-pending-seed"
	}

	path := suite.T().TempDir()
	writeLibraryImage(suite.T(), path, "talos.iso", "iso")

	library := hypervisor.NewContentLibraryStatus(hypervisor.NamespaceName, "nvme-images")
	*library.TypedSpec() = hypervisor.ContentLibraryStatusSpec{
		VolumeName: "nvme-images",
		Path:       path,
		Phase:      hypervisor.ContentLibraryPhaseReady,
	}
	suite.Create(library)

	doc := newVirtualMachine(name)
	doc.DisksConfig = []hypervisorcfg.VirtualMachineDisk{
		{
			DiskName:   "install",
			DiskType:   hypervisorhelpers.VirtualMachineDiskTypeCDROM,
			DiskPool:   "pool1",
			DiskFormat: hypervisorhelpers.VirtualMachineDiskFormatRaw,
			DiskBus:    hypervisorhelpers.VirtualMachineDiskBusNVMe,
			ProvisionConfig: hypervisorcfg.VirtualMachineDiskProvision{
				FromImageConfig: &hypervisorcfg.VirtualMachineDiskFromImage{
					ImageLibrary: "nvme-images",
					ImageFile:    "talos.iso",
				},
			},
		},
	}

	if withPendingSeed {
		doc.GuestConfig.CloudInitConfig = &hypervisorcfg.VirtualMachineCloudInit{
			PoolConfig: "missing-pool",
		}
	}

	cfg, err := container.New(doc)
	suite.Require().NoError(err)
	suite.Create(config.NewMachineConfig(cfg))

	suite.publishCDROMCopy(doc.Name(), "install", suite.T().TempDir())
	suite.assertConversionError(doc.Name(), `disk "install": unsupported bus "nvme"`)
	ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, doc.Name())
}

// VirtualMachineStaleDiskSuite runs the domain renderer without VirtualMachineDiskController, so
// that the disk statuses it reads are the ones the test writes.
type VirtualMachineStaleDiskSuite struct {
	ctest.DefaultSuite
}

func TestVirtualMachineStaleDiskSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &VirtualMachineStaleDiskSuite{
		Timeout: 15 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			ctest.CPUPartitionReady(suite)
			suite.Require().NoError(suite.Runtime().RegisterController(&hypervisorctrl.VirtualMachineProfileSpecController{}))
			suite.Require().NoError(suite.Runtime().RegisterController(&hypervisorctrl.VirtualMachineDomainSpecController{}))
		},
	})
}

type copiedOutageFixture struct {
	vm      *hypervisor.VirtualMachineSpec
	disk    *hypervisor.VirtualMachineDiskStatus
	pool    *storage.StoragePoolStatus
	request *storage.StoragePoolVolumeSpec
	volume  *storage.StoragePoolVolumeStatus
	xml     string
}

// completedCDROM runs a VM with a ready copied cdrom, followed by any empty drives.
func completedCDROM(suite *ctest.DefaultSuite, name string, emptyDrives ...hypervisor.VirtualMachineDiskSpec) copiedOutageFixture {
	return completedCopy(suite, name, false, emptyDrives...)
}

func completedCopy(suite *ctest.DefaultSuite, name string, writable bool, emptyDrives ...hypervisor.VirtualMachineDiskSpec) copiedOutageFixture {
	disk := cdromDiskSpec("install", libraryName, "talos.iso", "")

	disk.Pool = name + "-pool"
	if writable {
		disk.Type, disk.Bus, disk.Size = "disk", "virtio", 1024
	}

	dir := suite.T().TempDir()
	pool := storage.NewStoragePoolStatus(storage.NamespaceName, disk.Pool)
	*pool.TypedSpec() = storage.StoragePoolStatusSpec{
		VolumeID:   name + "-backing",
		TargetPath: dir,
		Phase:      storage.StoragePoolPhaseReady,
	}
	suite.Create(pool)

	request := storage.NewStoragePoolVolumeSpec(storage.NamespaceName, storage.StoragePoolVolumeID(disk.Pool, "copy.raw"))
	*request.TypedSpec() = storage.StoragePoolVolumeSpecSpec{
		Pool:   disk.Pool,
		Name:   "copy.raw",
		Format: "raw",
		Copy: &storage.StoragePoolVolumeCopySpec{
			Digest: "sha256:" + strings.Repeat("a", 64),
			Image:  writable,
		},
	}
	image := disk.Provision.FromImage

	binding := fmt.Sprintf("%x", sha256.Sum256([]byte(name+"\x00"+disk.Name+"\x00"+disk.Pool+"\x00"+disk.Format+"\x00"+image.Library+"\x00"+image.File+"\x00"+image.Digest)))
	if writable {
		binding = fmt.Sprintf("%x", sha256.Sum256([]byte("writable\x00"+name+"\x00"+disk.Name+"\x00"+disk.Pool)))
		request.TypedSpec().Capacity = disk.Size
	}

	request.Metadata().Labels().Set(libvirtstorage.CopyBindingLabel, binding)
	suite.Create(request, state.WithCreateOwner("hypervisor.VirtualMachineDiskController"))
	volume := storage.NewStoragePoolVolumeStatus(storage.NamespaceName, request.Metadata().ID())
	*volume.TypedSpec() = storage.StoragePoolVolumeStatusSpec{
		Pool:   disk.Pool,
		Name:   "copy.raw",
		Path:   filepath.Join(dir, "copy.raw"),
		Format: "raw",
		Phase:  storage.StoragePoolVolumePhaseReady,
		Copy: &storage.StoragePoolVolumeCopyStatusSpec{
			Phase:  storage.StoragePoolVolumeCopyPhaseSucceeded,
			Intent: storage.StoragePoolVolumeCopyInitializationIntent(request, pool),
		},
	}
	suite.Create(volume)

	status := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID(name, disk))
	*status.TypedSpec() = hypervisor.VirtualMachineDiskStatusSpec{
		VirtualMachine: name,
		Name:           disk.Name,
		Pool:           disk.Pool,
		Volume:         "copy.raw",
		SourcePath:     volume.TypedSpec().Path,
		Format:         "raw",
		ReadOnly:       !writable,
		Image:          *image,
		Phase:          hypervisor.VirtualMachineDiskPhaseReady,
	}
	suite.Create(status)

	for _, empty := range emptyDrives {
		emptyStatus := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID(name, empty))
		*emptyStatus.TypedSpec() = hypervisor.VirtualMachineDiskStatusSpec{
			VirtualMachine: name,
			Name:           empty.Name,
			Format:         "raw",
			ReadOnly:       true,
			Phase:          hypervisor.VirtualMachineDiskPhaseReady,
		}
		suite.Create(emptyStatus)
	}

	vm := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, name)
	*vm.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 512 << 20},
		PowerState: "running",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "bios"},
		Disks:      append([]hypervisor.VirtualMachineDiskSpec{disk}, emptyDrives...),
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Create(vm)
	ctest.AssertResource(suite, name, func(domain *hypervisor.VirtualMachineDomainSpec, a *assert.Assertions) {
		a.Equal("running", domain.TypedSpec().PowerState)
		a.Contains(domain.TypedSpec().DomainXML, volume.TypedSpec().Path)
	})
	domain, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](suite.Ctx(), suite.State(), name)
	suite.Require().NoError(err)

	return copiedOutageFixture{vm: vm, disk: status, pool: pool, request: request, volume: volume, xml: domain.TypedSpec().DomainXML}
}

func loseCopyObservation(suite *ctest.DefaultSuite, f copiedOutageFixture) {
	ctest.UpdateWithConflicts(suite, f.volume, func(current *storage.StoragePoolVolumeStatus) error {
		current.TypedSpec().Phase = storage.StoragePoolVolumePhaseObservationUnavailable

		return nil
	})
	ctest.UpdateWithConflicts(suite, f.disk, func(current *hypervisor.VirtualMachineDiskStatus) error {
		current.TypedSpec().Phase = hypervisor.VirtualMachineDiskPhaseObservationUnavailable

		return nil
	})
}

// An empty drive does not break retention through a storage outage.
func (suite *VirtualMachineStaleDiskSuite) TestObservationOutageWithAnEmptyDrive() {
	f := completedCDROM(&suite.DefaultSuite, "with-empty", blankCDROMDiskSpec("spare"))
	loseCopyObservation(&suite.DefaultSuite, f)
	ctx, st := suite.Ctx(), suite.State()
	changed := func() bool {
		domain, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](ctx, st, "with-empty")

		return err != nil || domain.TypedSpec().PowerState != "running" || domain.TypedSpec().DomainXML != f.xml
	}
	suite.Require().Never(changed, 300*time.Millisecond, 10*time.Millisecond)
}

// A retained drive with media does not stand in for an empty one, whatever its source type.
func (suite *VirtualMachineStaleDiskSuite) TestObservationOutageRejectsMediaInAnEmptyDrive() {
	spare := blankCDROMDiskSpec("spare")
	f := completedCDROM(&suite.DefaultSuite, "media-in-empty", spare)
	loseCopyObservation(&suite.DefaultSuite, f)

	const (
		emptyDrive = "<disk device=\"cdrom\">\n"
		mediaDrive = "<disk type=\"block\" device=\"cdrom\">\n      <source dev=\"/dev/sr0\"></source>\n"
	)

	spareStatus := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID("media-in-empty", spare))
	errNotCleanRender := errors.New("domain spec is not the running render with an empty drive")

	// A reconcile in flight when the outage began renders from ready disks and may overwrite the
	// edit; the next one sees the outage. Put the media back until the controller acts on it.
	deadline := time.Now().Add(10 * time.Second)

	for {
		domain, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](suite.Ctx(), suite.State(), "media-in-empty")
		suite.Require().NoError(err)

		if domain.TypedSpec().PowerState == "stopped" {
			// The stop keeps the definition it refused, so the media must still be there.
			suite.Require().Contains(domain.TypedSpec().DomainXML, mediaDrive, "virtual machine stopped without media in its empty drive")

			break
		}

		suite.Require().True(time.Now().Before(deadline), "virtual machine was not stopped with media in its empty drive")

		if !strings.Contains(domain.TypedSpec().DomainXML, mediaDrive) {
			suite.Require().Contains(domain.TypedSpec().DomainXML, emptyDrive)

			_, err = safe.StateUpdateWithConflicts(suite.Ctx(), suite.State(), domain.Metadata(), func(current *hypervisor.VirtualMachineDomainSpec) error {
				if current.TypedSpec().PowerState != "running" || !strings.Contains(current.TypedSpec().DomainXML, emptyDrive) {
					return errNotCleanRender
				}

				current.TypedSpec().DomainXML = strings.Replace(current.TypedSpec().DomainXML, emptyDrive, mediaDrive, 1)

				return nil
			}, state.WithUpdateOwner("hypervisor.VirtualMachineDomainSpecController"))
			if errors.Is(err, errNotCleanRender) {
				continue // a newer revision landed; reread it
			}

			suite.Require().NoError(err)

			ctest.UpdateWithConflicts(suite, spareStatus, func(current *hypervisor.VirtualMachineDiskStatus) error {
				current.TypedSpec().Size++ // only to wake the controller

				return nil
			})
		}

		time.Sleep(10 * time.Millisecond)
	}

	ctest.AssertResource(suite, "media-in-empty", func(domain *hypervisor.VirtualMachineDomainSpec, a *assert.Assertions) {
		a.Equal("stopped", domain.TypedSpec().PowerState)
		a.Equal("forced", domain.TypedSpec().StopMode)
	})
}

func (suite *VirtualMachineStaleDiskSuite) TestCompletedCDROMObservationOutage() {
	f := completedCDROM(&suite.DefaultSuite, "guest")
	loseCopyObservation(&suite.DefaultSuite, f)
	ctx, st := suite.Ctx(), suite.State()
	changed := func() bool {
		domain, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](ctx, st, "guest")

		return err != nil || domain.TypedSpec().PowerState != "running" || domain.TypedSpec().DomainXML != f.xml
	}
	suite.Require().Never(changed, 300*time.Millisecond, 10*time.Millisecond)
	ctest.UpdateWithConflicts(suite, f.pool, func(current *storage.StoragePoolStatus) error {
		current.TypedSpec().Phase = storage.StoragePoolPhaseObservationUnavailable

		return nil
	})
	suite.Require().Never(changed, 300*time.Millisecond, 10*time.Millisecond)

	// An identical new VM cannot render its first definition from an unavailable disk.
	other := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "new-guest")
	*other.TypedSpec() = *f.vm.TypedSpec()
	status := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID("new-guest", other.TypedSpec().Disks[0]))
	*status.TypedSpec() = *f.disk.TypedSpec()
	status.TypedSpec().VirtualMachine = "new-guest"
	status.TypedSpec().Phase = hypervisor.VirtualMachineDiskPhaseObservationUnavailable
	suite.Create(status)
	suite.Create(other)
	ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, "new-guest")

	ctest.UpdateWithConflicts(suite, f.pool, func(current *storage.StoragePoolStatus) error {
		current.TypedSpec().Phase = storage.StoragePoolPhaseReady

		return nil
	})
	ctest.UpdateWithConflicts(suite, f.volume, func(current *storage.StoragePoolVolumeStatus) error {
		current.TypedSpec().Phase = storage.StoragePoolVolumePhaseReady

		return nil
	})
	ctest.UpdateWithConflicts(suite, f.disk, func(current *hypervisor.VirtualMachineDiskStatus) error {
		current.TypedSpec().Phase = hypervisor.VirtualMachineDiskPhaseReady

		return nil
	})
	ctest.AssertResource(suite, "guest", func(domain *hypervisor.VirtualMachineDomainSpec, a *assert.Assertions) {
		a.Equal("running", domain.TypedSpec().PowerState)
		a.Equal(f.xml, domain.TypedSpec().DomainXML)
	})
}

func (suite *VirtualMachineStaleDiskSuite) TestCompletedCDROMOutageRejectsChangedDependencies() {
	for _, tc := range []struct {
		name   string
		change func(copiedOutageFixture)
	}{
		{name: "retarget", change: func(f copiedOutageFixture) {
			ctest.UpdateWithConflicts(suite, f.pool, func(current *storage.StoragePoolStatus) error {
				current.TypedSpec().VolumeID = "other-backing"

				return nil
			})
		}},
		{name: "mutation", change: func(f copiedOutageFixture) {
			suite.AddFinalizer(f.pool.Metadata(), storage.StoragePoolVolumeMutationFinalizer("copy.raw"))
		}},
		{name: "pool-teardown", change: func(f copiedOutageFixture) {
			_, err := suite.State().Teardown(suite.Ctx(), f.pool.Metadata())
			suite.Require().NoError(err)
		}},
		{name: "missing-pool", change: func(f copiedOutageFixture) {
			suite.Destroy(f.pool)
		}},
		{name: "missing-request", change: func(f copiedOutageFixture) {
			suite.Destroy(f.request, state.WithDestroyOwner("hypervisor.VirtualMachineDiskController"))
		}},
		{name: "missing-volume", change: func(f copiedOutageFixture) {
			suite.Destroy(f.volume)
		}},
		{name: "withdrawn-request", change: func(f copiedOutageFixture) {
			_, err := suite.State().Teardown(suite.Ctx(), f.request.Metadata(), state.WithTeardownOwner("hypervisor.VirtualMachineDiskController"))
			suite.Require().NoError(err)
		}},
		{name: "changed-copy", change: func(f copiedOutageFixture) {
			ctest.UpdateWithConflicts(suite, f.volume, func(current *storage.StoragePoolVolumeStatus) error {
				current.TypedSpec().Copy.Intent = "other-intent"

				return nil
			})
		}},
		{name: "incomplete-copy", change: func(f copiedOutageFixture) {
			ctest.UpdateWithConflicts(suite, f.volume, func(current *storage.StoragePoolVolumeStatus) error {
				current.TypedSpec().Copy.Phase = storage.StoragePoolVolumeCopyPhaseRunning

				return nil
			})
		}},
		{name: "vm-teardown", change: func(f copiedOutageFixture) {
			_, err := suite.State().Teardown(suite.Ctx(), f.vm.Metadata())
			suite.Require().NoError(err)
		}},
		{name: "changed-path", change: func(f copiedOutageFixture) {
			ctest.UpdateWithConflicts(suite, f.disk, func(current *hypervisor.VirtualMachineDiskStatus) error {
				current.TypedSpec().SourcePath = "/other/copy.raw"

				return nil
			})
		}},
		{name: "changed-vm", change: func(f copiedOutageFixture) {
			ctest.UpdateWithConflicts(suite, f.vm, func(current *hypervisor.VirtualMachineSpec) error {
				current.TypedSpec().CPU.Count++

				return nil
			})
		}},
	} {
		suite.Run(tc.name, func() {
			f := completedCDROM(&suite.DefaultSuite, tc.name)
			loseCopyObservation(&suite.DefaultSuite, f)
			tc.change(f)
			ctest.AssertResource(suite, tc.name, func(domain *hypervisor.VirtualMachineDomainSpec, a *assert.Assertions) {
				a.Equal("stopped", domain.TypedSpec().PowerState)
				a.Equal("forced", domain.TypedSpec().StopMode)
			})
		})
	}
}

func (suite *VirtualMachineStaleDiskSuite) TestDiskPhasesGateDomainRendering() {
	disk := cdromDiskSpec("install", libraryName, "talos.iso", "")
	vm := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, vmName)
	*vm.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU: hypervisor.VirtualMachineCPUSpec{
			Count: 1,
		},
		Memory: hypervisor.VirtualMachineMemorySpec{
			Size: 512 << 20,
		},
		PowerState: "running",
		Firmware: hypervisor.VirtualMachineFirmwareSpec{
			Type: "bios",
		},
		Disks: []hypervisor.VirtualMachineDiskSpec{disk},
		Video: hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	status := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID(vmName, disk))
	*status.TypedSpec() = hypervisor.VirtualMachineDiskStatusSpec{
		VirtualMachine: vmName,
		Name:           disk.Name,
		SourcePath:     filepath.Join(contentLibraryPlaceholder, "talos.iso"),
		Format:         "raw",
		ReadOnly:       true,
	}
	suite.Create(status)
	suite.Create(vm)

	ctx, st := suite.Ctx(), suite.State()

	for _, phase := range []hypervisor.VirtualMachineDiskPhase{
		hypervisor.VirtualMachineDiskPhaseUnknown,
		hypervisor.VirtualMachineDiskPhaseNotReady,
		hypervisor.VirtualMachineDiskPhaseObservationUnavailable,
	} {
		ctest.UpdateWithConflicts(suite, status, func(current *hypervisor.VirtualMachineDiskStatus) error {
			current.TypedSpec().Phase = phase

			return nil
		})
		suite.Require().Never(func() bool {
			_, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](ctx, st, vmName)

			return !state.IsNotFoundError(err)
		}, 100*time.Millisecond, 10*time.Millisecond)
	}

	ctest.UpdateWithConflicts(suite, status, func(current *hypervisor.VirtualMachineDiskStatus) error {
		current.TypedSpec().Phase = hypervisor.VirtualMachineDiskPhaseReady

		return nil
	})
	ctest.AssertResource(suite, vmName, func(domain *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("running", domain.TypedSpec().PowerState)
	})

	ctest.UpdateWithConflicts(suite, status, func(current *hypervisor.VirtualMachineDiskStatus) error {
		current.TypedSpec().Phase = hypervisor.VirtualMachineDiskPhaseUnknown

		return nil
	})
	ctest.AssertResource(suite, vmName, func(domain *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("stopped", domain.TypedSpec().PowerState)
	})
}

// Disk observation can lag behind the pool's recovered Ready status.
func (suite *VirtualMachineStaleDiskSuite) TestRecoveredPoolBeforeDiskObservation() {
	disk := hypervisor.VirtualMachineDiskSpec{
		Name:   "system",
		Pool:   "vms",
		Type:   "disk",
		Bus:    "virtio",
		Format: "raw",
		Size:   1 << 20,
		Provision: hypervisor.VirtualMachineDiskProvisionSpec{
			Blank: true,
		},
	}
	otherDisk := disk
	otherDisk.Name = "data"

	poolSpec := storage.NewStoragePoolSpec(storage.NamespaceName, "vms")
	poolSpec.TypedSpec().VolumeID = "u-vms"
	suite.Create(poolSpec)

	pool := storage.NewStoragePoolStatus(storage.NamespaceName, "vms")
	pool.TypedSpec().VolumeID = "u-vms"
	pool.TypedSpec().Phase = storage.StoragePoolPhaseReady
	suite.Create(pool)

	mount := block.NewVolumeMountStatus(block.NamespaceName, pool.TypedSpec().VolumeID)
	mount.TypedSpec().Target = suite.T().TempDir()
	suite.Create(mount)

	status := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID(vmName, disk))
	*status.TypedSpec() = hypervisor.VirtualMachineDiskStatusSpec{
		VirtualMachine: vmName, Name: disk.Name, Blank: true, Pool: disk.Pool, Volume: "vm__system.raw",
		SourcePath: "/tmp/vm__system.raw",
		Format:     "raw",
		Size:       disk.Size,
		Phase:      hypervisor.VirtualMachineDiskPhaseReady,
	}
	suite.Create(status)

	otherStatus := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID(vmName, otherDisk))
	*otherStatus.TypedSpec() = *status.TypedSpec()
	otherStatus.TypedSpec().Name = otherDisk.Name
	otherStatus.TypedSpec().Volume = "vm__data.raw"
	otherStatus.TypedSpec().SourcePath = "/tmp/vm__data.raw"
	suite.Create(otherStatus)

	vm := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, vmName)
	*vm.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 512 << 20},
		PowerState: "running", Firmware: hypervisor.VirtualMachineFirmwareSpec{Type: "bios"},
		Disks: []hypervisor.VirtualMachineDiskSpec{disk, otherDisk},
		Video: hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Create(vm)

	var original string

	suite.Require().Eventually(func() bool {
		domain, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](suite.Ctx(), suite.State(), vmName)
		if err != nil || domain.TypedSpec().DomainXML == "" || domain.TypedSpec().PowerState != "running" {
			return false
		}

		original = domain.TypedSpec().DomainXML

		return true
	}, 5*time.Second, 10*time.Millisecond)

	ctest.UpdateWithConflicts(suite, status, func(current *hypervisor.VirtualMachineDiskStatus) error {
		current.TypedSpec().Phase = hypervisor.VirtualMachineDiskPhaseObservationUnavailable
		current.TypedSpec().Error = "storage observation unavailable"

		return nil
	})
	// Pool is already Ready: current pool state alone cannot explain the stale disk.
	ctx := suite.Ctx()
	st := suite.State()
	suite.Require().Never(func() bool {
		domain, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](ctx, st, vmName)

		return err != nil || domain.TypedSpec().PowerState != "running" || domain.TypedSpec().DomainXML != original
	}, 200*time.Millisecond, 10*time.Millisecond)

	// Another attached disk disappearing during the outage must stop the guest,
	// even though the renderer reports the first disk's observation error.
	suite.Destroy(otherStatus)
	ctest.AssertResource(suite, vmName, func(domain *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("stopped", domain.TypedSpec().PowerState)
	})

	// Restore the missing disk and a fully observed definition before independently
	// exercising the owner's retarget signal.
	otherStatus.Metadata().SetVersion(resource.VersionUndefined)
	suite.Create(otherStatus)
	ctest.UpdateWithConflicts(suite, status, func(current *hypervisor.VirtualMachineDiskStatus) error {
		current.TypedSpec().Phase = hypervisor.VirtualMachineDiskPhaseReady

		return nil
	})
	ctest.AssertResource(suite, vmName, func(domain *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("running", domain.TypedSpec().PowerState)
	})
	ctest.UpdateWithConflicts(suite, status, func(current *hypervisor.VirtualMachineDiskStatus) error {
		current.TypedSpec().Phase = hypervisor.VirtualMachineDiskPhaseObservationUnavailable

		return nil
	})

	// Storage owns retarget/mount lifecycle and reports intentional withdrawal as
	// NotReady; the renderer reads status, never reconstructs the pool specification.
	ctest.UpdateWithConflicts(suite, pool, func(current *storage.StoragePoolStatus) error {
		current.TypedSpec().Phase = storage.StoragePoolPhaseNotReady
		current.TypedSpec().Error = "backing retarget held"

		return nil
	})
	ctest.AssertResource(suite, vmName, func(domain *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("stopped", domain.TypedSpec().PowerState)
	})
}

// A disk status is keyed by what the disk is provisioned from, so a status left over from another
// image is a different resource and is simply not found. Rendering from it would attach the
// previous image, and a rendered domain is started.
func (suite *VirtualMachineStaleDiskSuite) TestWaitsOutADiskStatusForAnotherImage() {
	wanted := cdromDiskSpec("install", libraryName, "new.iso", "")

	spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, vmName)
	*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 1 << 30},
		PowerState: "running",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Guest:      hypervisor.VirtualMachineGuestSpec{Agent: hypervisor.VirtualMachineAgentSpec{Enabled: true}},
		Disks:      []hypervisor.VirtualMachineDiskSpec{wanted},
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Create(spec)

	stale := cdromDiskSpec("install", libraryName, "old.iso", "")

	status := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID(vmName, stale))
	*status.TypedSpec() = hypervisor.VirtualMachineDiskStatusSpec{
		VirtualMachine: vmName,
		Name:           "install",
		SourcePath:     filepath.Join(contentLibraryPlaceholder, "old.iso"),
		Format:         "raw",
		ReadOnly:       true,
		Phase:          hypervisor.VirtualMachineDiskPhaseReady,
		Image:          hypervisor.VirtualMachineDiskFromImageSpec{Library: libraryName, File: "old.iso"},
	}
	suite.Create(status)

	ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](suite, vmName)

	current := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID(vmName, wanted))
	*current.TypedSpec() = hypervisor.VirtualMachineDiskStatusSpec{
		VirtualMachine: vmName,
		Name:           "install",
		SourcePath:     filepath.Join(contentLibraryPlaceholder, "new.iso"),
		Format:         "raw",
		ReadOnly:       true,
		Phase:          hypervisor.VirtualMachineDiskPhaseReady,
		Image:          hypervisor.VirtualMachineDiskFromImageSpec{Library: libraryName, File: "new.iso"},
	}
	suite.Create(current)

	ctest.AssertResource(suite, vmName, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Contains(res.TypedSpec().DomainXML, filepath.Join(contentLibraryPlaceholder, "new.iso"))
		asrt.NotContains(res.TypedSpec().DomainXML, "old.iso")
		// The definition carries what it was rendered from, so the controller which starts it can
		// hold exactly those disks.
		asrt.Equal([]string{current.Metadata().ID()}, res.TypedSpec().Disks)
	})
}

// A running definition is kept while a new medium resolves.
func (suite *VirtualMachineStaleDiskSuite) TestKeepsTheDomainRunningWhileANewMediumResolves() {
	loaded := cdromDiskSpec("install", libraryName, "old.iso", "")

	spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, vmName)
	*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 1 << 30},
		PowerState: "running",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Disks:      []hypervisor.VirtualMachineDiskSpec{loaded},
	}
	suite.Create(spec)

	status := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID(vmName, loaded))
	*status.TypedSpec() = hypervisor.VirtualMachineDiskStatusSpec{
		VirtualMachine: vmName,
		Name:           "install",
		SourcePath:     filepath.Join(contentLibraryPlaceholder, "old.iso"),
		Format:         "raw",
		ReadOnly:       true,
		Phase:          hypervisor.VirtualMachineDiskPhaseReady,
		Image:          hypervisor.VirtualMachineDiskFromImageSpec{Library: libraryName, File: "old.iso"},
	}
	suite.Create(status)

	var original string

	ctest.AssertResource(suite, vmName, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("running", res.TypedSpec().PowerState)
		asrt.Equal([]string{status.Metadata().ID()}, res.TypedSpec().Disks)

		original = res.TypedSpec().DomainXML
	})

	swapped := cdromDiskSpec("install", libraryName, "new.iso", "")

	ctest.UpdateWithConflicts(suite, spec, func(current *hypervisor.VirtualMachineSpec) error {
		current.TypedSpec().Disks = []hypervisor.VirtualMachineDiskSpec{swapped}

		return nil
	})

	ctx, st := suite.Ctx(), suite.State()
	suite.Require().Never(func() bool {
		domain, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](ctx, st, vmName)

		return err != nil || domain.TypedSpec().PowerState != "running" || domain.TypedSpec().DomainXML != original
	}, 200*time.Millisecond, 10*time.Millisecond)

	current := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID(vmName, swapped))
	*current.TypedSpec() = *status.TypedSpec()
	current.TypedSpec().SourcePath = filepath.Join(contentLibraryPlaceholder, "new.iso")
	current.TypedSpec().Image.File = "new.iso"
	suite.Create(current)

	ctest.AssertResource(suite, vmName, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("running", res.TypedSpec().PowerState)
		asrt.Contains(res.TypedSpec().DomainXML, filepath.Join(contentLibraryPlaceholder, "new.iso"))
		asrt.Equal([]string{current.Metadata().ID()}, res.TypedSpec().Disks)
	})

	// The current medium no longer resolving stops the guest.
	ctest.UpdateWithConflicts(suite, current, func(res *hypervisor.VirtualMachineDiskStatus) error {
		res.TypedSpec().Phase = hypervisor.VirtualMachineDiskPhaseNotReady

		return nil
	})
	ctest.AssertResource(suite, vmName, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("stopped", res.TypedSpec().PowerState)
	})
}

// A pending medium does not hold back another change made with it: the unrenderable spec stops
// the guest, as it would without the medium change.
func (suite *VirtualMachineStaleDiskSuite) TestPendingMediumDoesNotHoldBackOtherChanges() {
	loaded := cdromDiskSpec("install", libraryName, "old.iso", "")

	spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, vmName)
	*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 1 << 30},
		PowerState: "running",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Disks:      []hypervisor.VirtualMachineDiskSpec{loaded},
	}
	suite.Create(spec)

	status := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID(vmName, loaded))
	*status.TypedSpec() = hypervisor.VirtualMachineDiskStatusSpec{
		VirtualMachine: vmName,
		Name:           "install",
		SourcePath:     filepath.Join(contentLibraryPlaceholder, "old.iso"),
		Format:         "raw",
		ReadOnly:       true,
		Phase:          hypervisor.VirtualMachineDiskPhaseReady,
		Image:          hypervisor.VirtualMachineDiskFromImageSpec{Library: libraryName, File: "old.iso"},
	}
	suite.Create(status)

	ctest.AssertResource(suite, vmName, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("running", res.TypedSpec().PowerState)
	})

	ctest.UpdateWithConflicts(suite, spec, func(current *hypervisor.VirtualMachineSpec) error {
		current.TypedSpec().Memory.Size = 2 << 30
		current.TypedSpec().Disks = []hypervisor.VirtualMachineDiskSpec{cdromDiskSpec("install", libraryName, "new.iso", "")}

		return nil
	})

	ctest.AssertResource(suite, vmName, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("stopped", res.TypedSpec().PowerState)
	})
}

// Changing two drives at once keeps the guest running while one new medium is already ready
// (here an eject) and the other still resolves; both are applied once the second is ready.
func (suite *VirtualMachineStaleDiskSuite) TestKeepsTheDomainRunningWhileOneOfTwoNewMediaResolves() {
	first := cdromDiskSpec("first", libraryName, "first.iso", "")
	second := cdromDiskSpec("second", libraryName, "old.iso", "")

	spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, vmName)
	*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 1 << 30},
		PowerState: "running",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Disks:      []hypervisor.VirtualMachineDiskSpec{first, second},
	}
	suite.Create(spec)

	libraryStatus := func(disk hypervisor.VirtualMachineDiskSpec) *hypervisor.VirtualMachineDiskStatus {
		status := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID(vmName, disk))
		*status.TypedSpec() = hypervisor.VirtualMachineDiskStatusSpec{
			VirtualMachine: vmName,
			Name:           disk.Name,
			SourcePath:     filepath.Join(contentLibraryPlaceholder, disk.Provision.FromImage.File),
			Format:         "raw",
			ReadOnly:       true,
			Phase:          hypervisor.VirtualMachineDiskPhaseReady,
			Image:          *disk.Provision.FromImage,
		}
		suite.Create(status)

		return status
	}

	libraryStatus(first)
	libraryStatus(second)

	var original string

	ctest.AssertResource(suite, vmName, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("running", res.TypedSpec().PowerState)
		asrt.Len(res.TypedSpec().Disks, 2)

		original = res.TypedSpec().DomainXML
	})

	ejected := blankCDROMDiskSpec("first")
	swapped := cdromDiskSpec("second", libraryName, "new.iso", "")

	ejectedStatus := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID(vmName, ejected))
	*ejectedStatus.TypedSpec() = hypervisor.VirtualMachineDiskStatusSpec{
		VirtualMachine: vmName,
		Name:           ejected.Name,
		Format:         "raw",
		ReadOnly:       true,
		Phase:          hypervisor.VirtualMachineDiskPhaseReady,
	}
	suite.Create(ejectedStatus)

	ctest.UpdateWithConflicts(suite, spec, func(current *hypervisor.VirtualMachineSpec) error {
		current.TypedSpec().Disks = []hypervisor.VirtualMachineDiskSpec{ejected, swapped}

		return nil
	})

	ctx, st := suite.Ctx(), suite.State()
	suite.Require().Never(func() bool {
		domain, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](ctx, st, vmName)

		return err != nil || domain.TypedSpec().PowerState != "running" || domain.TypedSpec().DomainXML != original
	}, 300*time.Millisecond, 10*time.Millisecond)

	current := libraryStatus(swapped)

	ctest.AssertResource(suite, vmName, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("running", res.TypedSpec().PowerState)
		asrt.Contains(res.TypedSpec().DomainXML, filepath.Join(contentLibraryPlaceholder, "new.iso"))
		asrt.NotContains(res.TypedSpec().DomainXML, "first.iso")
		asrt.Equal([]string{ejectedStatus.Metadata().ID(), current.Metadata().ID()}, res.TypedSpec().Disks)
	})
}

// pendingMediumWithObservationOutage runs a VM with a copied writable disk and an empty drive,
// loads a medium which does not resolve yet into the drive, then loses the writable disk's
// observation.
func (suite *VirtualMachineStaleDiskSuite) pendingMediumWithObservationOutage(name string, prepare func(copiedOutageFixture)) func() bool {
	f := completedCopy(&suite.DefaultSuite, name, true, blankCDROMDiskSpec("spare"))

	ctest.UpdateWithConflicts(suite, f.vm, func(current *hypervisor.VirtualMachineSpec) error {
		current.TypedSpec().Disks[1] = cdromDiskSpec("spare", libraryName, "new.iso", "")

		return nil
	})

	if prepare != nil {
		prepare(f)
	}

	loseCopyObservation(&suite.DefaultSuite, f)

	ctx, st := suite.Ctx(), suite.State()

	return func() bool {
		domain, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](ctx, st, name)

		return err != nil || domain.TypedSpec().PowerState != "running" || domain.TypedSpec().DomainXML != f.xml
	}
}

// A lost observation of an unchanged disk does not stop a guest whose new medium still resolves.
func (suite *VirtualMachineStaleDiskSuite) TestPendingMediumRetainedThroughObservationOutage() {
	changed := suite.pendingMediumWithObservationOutage("pending-outage", nil)
	suite.Require().Never(changed, 300*time.Millisecond, 10*time.Millisecond)
}

// A lost observation of a disk whose backing is being mutated is not retained.
func (suite *VirtualMachineStaleDiskSuite) TestPendingMediumOutageWithMutatedBackingStops() {
	changed := suite.pendingMediumWithObservationOutage("pending-mutated", func(f copiedOutageFixture) {
		suite.AddFinalizer(f.pool.Metadata(), "storage.StoragePoolController/mutating/backing")
	})
	suite.Require().Eventually(changed, 5*time.Second, 10*time.Millisecond)

	ctest.AssertResource(suite, "pending-mutated", func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("stopped", res.TypedSpec().PowerState)
		asrt.Equal(hypervisorhelpers.StopModeForced.String(), res.TypedSpec().StopMode)
	})
}

// A directly authored spec may name a disk outside the configuration's alphabet, as long as
// the name is a valid device alias.
func (suite *VirtualMachineStaleDiskSuite) TestRendersDiskNameOutsideConfigAlphabet() {
	disk := blankCDROMDiskSpec("data_1.a")

	status := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID(vmName, disk))
	*status.TypedSpec() = hypervisor.VirtualMachineDiskStatusSpec{
		VirtualMachine: vmName,
		Name:           disk.Name,
		Format:         "raw",
		ReadOnly:       true,
		Phase:          hypervisor.VirtualMachineDiskPhaseReady,
	}
	suite.Create(status)

	spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, vmName)
	*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 1 << 30},
		PowerState: "running",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Disks:      []hypervisor.VirtualMachineDiskSpec{disk},
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Create(spec)

	ctest.AssertResource(suite, vmName, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("running", res.TypedSpec().PowerState)
		asrt.Contains(res.TypedSpec().DomainXML, `<alias name="ua-talos-disk-data_1.a"></alias>`)
	})
}

// A held status survives teardown, but its image is no longer selected by the
// configuration. Withdraw the domain before releasing its attachment holds.
func (suite *VirtualMachineStaleDiskSuite) TestStopsOnADiskStatusWhichIsTearingDown() {
	disk := cdromDiskSpec("install", libraryName, "talos.iso", "")

	// A graceful stop was asked for, which the withdrawal below is entitled to ignore.
	spec := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, vmName)
	*spec.TypedSpec() = hypervisor.VirtualMachineSpecSpec{
		CPU:        hypervisor.VirtualMachineCPUSpec{Count: 1},
		Memory:     hypervisor.VirtualMachineMemorySpec{Size: 1 << 30},
		PowerState: "running",
		Firmware:   hypervisor.VirtualMachineFirmwareSpec{Type: "uefi"},
		Guest:      hypervisor.VirtualMachineGuestSpec{Agent: hypervisor.VirtualMachineAgentSpec{Enabled: true}},
		Disks:      []hypervisor.VirtualMachineDiskSpec{disk},
		Video:      hypervisor.VirtualMachineVideoSpec{Enabled: true},
	}
	suite.Create(spec)

	status := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID(vmName, disk))
	*status.TypedSpec() = hypervisor.VirtualMachineDiskStatusSpec{
		VirtualMachine: vmName,
		Name:           "install",
		SourcePath:     filepath.Join(contentLibraryPlaceholder, "talos.iso"),
		Format:         "raw",
		ReadOnly:       true,
		Phase:          hypervisor.VirtualMachineDiskPhaseReady,
		Image:          hypervisor.VirtualMachineDiskFromImageSpec{Library: libraryName, File: "talos.iso"},
	}
	suite.Create(status)

	ctest.AssertResource(suite, vmName, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("running", res.TypedSpec().PowerState)
		asrt.Equal([]string{status.Metadata().ID()}, res.TypedSpec().Disks)
	})

	override := hypervisor.NewVirtualMachinePowerOverride(hypervisor.NamespaceName, vmName)
	override.TypedSpec().PowerState = "stopped"
	override.TypedSpec().StopRequest = hypervisorhelpers.StopModeGraceful.String() + "/" + vmName
	suite.Create(override)
	ctest.AssertResource(suite, vmName, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("stopped", res.TypedSpec().PowerState)
		asrt.Equal(hypervisorhelpers.StopModeGraceful.String(), res.TypedSpec().StopMode)
		asrt.Equal(override.TypedSpec().StopRequest, res.TypedSpec().StopRequest)
	})

	suite.AddFinalizer(status.Metadata(), "hypervisor.VirtualMachineController")

	ready, err := suite.State().Teardown(suite.Ctx(), status.Metadata())
	suite.Require().NoError(err)
	suite.Require().False(ready, "the hold must prevent immediate deletion")

	ctest.AssertResource(suite, vmName, func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("stopped", res.TypedSpec().PowerState)
		// A stop the controller demands to clear an unrenderable definition off the host is not
		// one the guest may refuse, whatever was asked for.
		asrt.Equal(hypervisorhelpers.StopModeForced.String(), res.TypedSpec().StopMode)
	})
}

type VirtualMachineCloudInitDomainSuite struct {
	ctest.DefaultSuite
}

func TestVirtualMachineCloudInitDomainSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &VirtualMachineCloudInitDomainSuite{
		ctest.DefaultSuite{
			Timeout: 30 * time.Second,
			AfterSetup: func(s *ctest.DefaultSuite) {
				ctest.CPUPartitionReady(s)
				s.Require().NoError(s.Runtime().RegisterController(&hypervisorctrl.CloudInitSpecController{}))

				s.Require().NoError(s.Runtime().RegisterController(&hypervisorctrl.VirtualMachineProfileSpecController{}))
				s.Require().NoError(s.Runtime().RegisterController(&hypervisorctrl.VirtualMachineDomainSpecController{}))
			},
		},
	})
}

func (s *VirtualMachineCloudInitDomainSuite) TestSeedReusesSCSIController() {
	readyCloudInitDomain(&s.DefaultSuite, true)
	vm, err := safe.StateGetByID[*hypervisor.VirtualMachineSpec](s.Ctx(), s.State(), "guest")
	s.Require().NoError(err)

	ctest.UpdateWithConflicts(s, vm, func(current *hypervisor.VirtualMachineSpec) error {
		current.TypedSpec().Disks[0].Bus = hypervisorhelpers.VirtualMachineDiskBusSCSI.String()

		return nil
	})

	ctest.AssertResource(s, "guest", func(res *hypervisor.VirtualMachineDomainSpec, a *assert.Assertions) {
		var domain libvirtxml.Domain

		a.NoError(domain.Unmarshal(res.TypedSpec().DomainXML))
		a.NotNil(domain.Devices)

		if domain.Devices == nil {
			return
		}

		a.Len(domain.Devices.Disks, 2)

		if len(domain.Devices.Disks) != 2 {
			return
		}

		a.Equal("scsi", domain.Devices.Disks[0].Target.Bus)
		a.Equal("sda", domain.Devices.Disks[0].Target.Dev)
		a.Equal("sdb", domain.Devices.Disks[1].Target.Dev)

		var models []string

		for _, controller := range domain.Devices.Controllers {
			if controller.Type == "scsi" {
				models = append(models, controller.Model)
			}
		}

		var expected []string

		if runtime.GOARCH == constants.ArchArm64 {
			expected = []string{"virtio-scsi"}
		}

		a.Equal(expected, models)
	})
}

func (s *VirtualMachineCloudInitDomainSuite) TestSeedIsAttachedOnlyWhenReady() {
	s.seedObservationOutage(false)
}

func (s *VirtualMachineCloudInitDomainSuite) TestSeedObservationOutageWithReadyDisk() {
	s.seedObservationOutage(true)
}

func (s *VirtualMachineCloudInitDomainSuite) TestSeedOutageRejectsMissingAsset() {
	s.rejectSeedOutage(func(_ *hypervisor.VirtualMachineSpec, _ *storage.StoragePoolStatus, asset *hypervisor.CloudInitStatus) {
		s.Destroy(asset)
	})
}

func (s *VirtualMachineCloudInitDomainSuite) TestSeedOutageRejectsMutation() {
	s.rejectSeedOutage(func(_ *hypervisor.VirtualMachineSpec, pool *storage.StoragePoolStatus, asset *hypervisor.CloudInitStatus) {
		s.AddFinalizer(pool.Metadata(), storage.StoragePoolVolumeMutationFinalizer(asset.TypedSpec().Name))
	})
}

func (s *VirtualMachineCloudInitDomainSuite) TestSeedOutageRejectsChangedIntent() {
	s.rejectSeedOutage(func(vm *hypervisor.VirtualMachineSpec, _ *storage.StoragePoolStatus, _ *hypervisor.CloudInitStatus) {
		ctest.UpdateWithConflicts(s, vm, func(current *hypervisor.VirtualMachineSpec) error {
			current.TypedSpec().CloudInit.UserData = "changed"

			return nil
		})
	})
}

func (s *VirtualMachineCloudInitDomainSuite) TestSeedOutageRejectsChangedPath() {
	s.rejectSeedOutage(func(_ *hypervisor.VirtualMachineSpec, pool *storage.StoragePoolStatus, _ *hypervisor.CloudInitStatus) {
		ctest.UpdateWithConflicts(s, pool, func(current *storage.StoragePoolStatus) error {
			current.TypedSpec().TargetPath = "/other-seed-pool"

			return nil
		})
	})
}

func (s *VirtualMachineCloudInitDomainSuite) TestSeedOutageRejectsPoolTeardown() {
	s.rejectSeedOutage(func(_ *hypervisor.VirtualMachineSpec, pool *storage.StoragePoolStatus, _ *hypervisor.CloudInitStatus) {
		_, err := s.State().Teardown(s.Ctx(), pool.Metadata())
		s.Require().NoError(err)
	})
}

func (s *VirtualMachineCloudInitDomainSuite) rejectSeedOutage(change func(*hypervisor.VirtualMachineSpec, *storage.StoragePoolStatus, *hypervisor.CloudInitStatus)) {
	vm, pool, asset, _ := readyCloudInitDomain(&s.DefaultSuite, false)
	ctest.UpdateWithConflicts(s, pool, func(current *storage.StoragePoolStatus) error {
		current.TypedSpec().Phase = storage.StoragePoolPhaseObservationUnavailable

		return nil
	})
	change(vm, pool, asset)
	ctest.AssertResource(s, "guest", func(domain *hypervisor.VirtualMachineDomainSpec, a *assert.Assertions) {
		a.Equal("stopped", domain.TypedSpec().PowerState)
		a.Equal("forced", domain.TypedSpec().StopMode)
	})
}

func readyCloudInitDomain(s *ctest.DefaultSuite, withDisk bool) (
	*hypervisor.VirtualMachineSpec, *storage.StoragePoolStatus, *hypervisor.CloudInitStatus, hypervisor.VirtualMachineDomainSpecSpec,
) {
	vm := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "guest")
	vm.TypedSpec().CPU.Count = 1
	vm.TypedSpec().Memory.Size = 512 << 20
	vm.TypedSpec().PowerState = "running"
	vm.TypedSpec().Firmware.Type = "bios"

	if runtime.GOARCH == constants.ArchArm64 {
		vm.TypedSpec().Firmware.Type = "uefi"
	}

	vm.TypedSpec().CloudInit = &hypervisor.VirtualMachineCloudInitSpec{Pool: "pool-a", MetaData: "instance-id: guest\n", UserData: "secret"}

	if withDisk {
		disk := blankDiskSpec("data", "other-pool", "raw", 1<<20)
		dataPool := storage.NewStoragePoolStatus(storage.NamespaceName, disk.Pool)
		dataPool.TypedSpec().Phase = storage.StoragePoolPhaseReady
		s.Create(dataPool)

		vm.TypedSpec().Disks = []hypervisor.VirtualMachineDiskSpec{disk}
		status := hypervisor.NewVirtualMachineDiskStatus(hypervisor.NamespaceName, hypervisor.VirtualMachineDiskStatusID("guest", disk))
		*status.TypedSpec() = hypervisor.VirtualMachineDiskStatusSpec{
			VirtualMachine: "guest",
			Name:           disk.Name,
			Pool:           disk.Pool,
			Volume:         "data.raw",
			SourcePath:     "/other-pool/data.raw",
			Format:         "raw",
			Blank:          true,
			Phase:          hypervisor.VirtualMachineDiskPhaseReady,
		}
		s.Create(status)
	}

	s.Create(vm)

	// No pool-backed seed: rendering must not start an unseeded guest.
	ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](s, "guest")

	dir := s.T().TempDir()
	pool := storage.NewStoragePoolStatus(storage.NamespaceName, "pool-a")
	pool.TypedSpec().Phase = storage.StoragePoolPhaseReady
	pool.TypedSpec().TargetPath = dir
	pool.TypedSpec().VolumeID = "volume-a"
	s.Create(pool)
	// Pool readiness alone does not grant a seed attachment.
	ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](s, "guest")

	seed := hypervisor.CloudInitSpecSpec{Pool: "pool-a", MetaData: "instance-id: guest\n", UserData: "secret"}
	id := hypervisor.CloudInitStatusID("guest", seed)

	ctest.AssertResource(s, "guest", func(projected *hypervisor.CloudInitSpec, a *assert.Assertions) {
		a.Equal(seed, *projected.TypedSpec())
	})
	projected, err := safe.StateGetByID[*hypervisor.CloudInitSpec](s.Ctx(), s.State(), "guest")
	s.Require().NoError(err)

	name := "cloud-init-guest.iso"
	path := filepath.Join(dir, name)
	s.Require().NoError(os.WriteFile(path, []byte("seed-content"), 0o600))

	asset := hypervisor.NewCloudInitStatus(hypervisor.NamespaceName, id)
	*asset.TypedSpec() = hypervisor.CloudInitStatusSpec{
		VirtualMachine: "guest", Pool: "pool-a", Name: name,
		Path: dir, VolumeID: "volume-a",
		Digest: "sha256:seed", SizeBytes: uint64(len("seed-content")),
		InputDigest: seed.InputDigest(), ObservedGeneration: projected.Metadata().Version().String(), Phase: hypervisor.CloudInitPhaseNotReady,
	}
	s.Create(asset)
	// An unfinished seed is not attachable.
	ctest.AssertNoResource[*hypervisor.VirtualMachineDomainSpec](s, "guest")

	ctest.UpdateWithConflicts(s, asset, func(current *hypervisor.CloudInitStatus) error {
		current.TypedSpec().Phase = hypervisor.CloudInitPhaseReady

		return nil
	})

	ctest.AssertResource(s, "guest", func(domain *hypervisor.VirtualMachineDomainSpec, a *assert.Assertions) {
		bus := "sata"
		if runtime.GOARCH == constants.ArchArm64 {
			bus = "scsi"
		}

		a.Contains(domain.TypedSpec().DomainXML, `device="cdrom"`)

		var rendered libvirtxml.Domain

		if !a.NoError(rendered.Unmarshal(domain.TypedSpec().DomainXML)) || !a.NotNil(rendered.Devices) || !a.NotEmpty(rendered.Devices.Disks) {
			return
		}

		seed := rendered.Devices.Disks[len(rendered.Devices.Disks)-1]
		a.Equal(bus, seed.Target.Bus)
		a.Nil(seed.Boot, "the seed must not change the guest boot order")

		var scsiControllers int

		for _, controller := range rendered.Devices.Controllers {
			if controller.Type == "scsi" {
				a.Equal("virtio-scsi", controller.Model)

				scsiControllers++
			}
		}

		if runtime.GOARCH == constants.ArchArm64 {
			a.Equal(1, scsiControllers, "the seed needs its controller even without a SCSI data disk")
		} else {
			a.Zero(scsiControllers, "amd64 keeps its existing controller selection")
		}

		a.Contains(domain.TypedSpec().DomainXML, `<readonly></readonly>`)
		a.Contains(domain.TypedSpec().DomainXML, path)
		a.Equal(id, domain.TypedSpec().CloudInit)
		a.Equal("running", domain.TypedSpec().PowerState)
	})
	domain, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](s.Ctx(), s.State(), "guest")
	s.Require().NoError(err)

	return vm, pool, asset, *domain.TypedSpec()
}

func (s *VirtualMachineCloudInitDomainSuite) seedObservationOutage(withDisk bool) {
	_, pool, _, original := readyCloudInitDomain(&s.DefaultSuite, withDisk)
	id := original.CloudInit

	ctest.UpdateWithConflicts(s, pool, func(current *storage.StoragePoolStatus) error {
		current.TypedSpec().Phase = storage.StoragePoolPhaseObservationUnavailable

		return nil
	})
	ctx, st := s.Ctx(), s.State()
	s.Require().Never(func() bool {
		current, getErr := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](ctx, st, "guest")

		return getErr != nil || current.TypedSpec().PowerState != "running" ||
			current.TypedSpec().DomainXML != original.DomainXML || current.TypedSpec().CloudInit != id
	}, 300*time.Millisecond, 10*time.Millisecond)

	ctest.UpdateWithConflicts(s, pool, func(current *storage.StoragePoolStatus) error {
		current.TypedSpec().Phase = storage.StoragePoolPhaseReady

		return nil
	})
	ctest.AssertResource(s, "guest", func(current *hypervisor.VirtualMachineDomainSpec, a *assert.Assertions) {
		a.Equal(original, *current.TypedSpec())
	})

	ctest.UpdateWithConflicts(s, pool, func(current *storage.StoragePoolStatus) error {
		current.TypedSpec().VolumeID = "volume-b"
		current.TypedSpec().Phase = storage.StoragePoolPhaseNotReady

		return nil
	})
	ctest.AssertResource(s, "guest", func(domain *hypervisor.VirtualMachineDomainSpec, a *assert.Assertions) {
		a.Equal("stopped", domain.TypedSpec().PowerState)
	})
}

func (s *VirtualMachineCloudInitDomainSuite) TestPoolSeedRendersAfterLibraryDisappears() {
	vm := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "guest")
	vm.TypedSpec().CPU.Count = 1
	vm.TypedSpec().Memory.Size = 512 << 20
	vm.TypedSpec().PowerState = "running"
	vm.TypedSpec().Firmware.Type = "bios"
	vm.TypedSpec().CloudInit = &hypervisor.VirtualMachineCloudInitSpec{Pool: "pool-a", UserData: "#cloud-config\n"}
	dir := s.T().TempDir()
	pool := storage.NewStoragePoolStatus(storage.NamespaceName, "pool-a")
	pool.TypedSpec().Phase = storage.StoragePoolPhaseReady
	pool.TypedSpec().TargetPath = dir
	pool.TypedSpec().VolumeID = "pool-volume"
	s.Create(pool)
	s.Create(vm)

	seed := hypervisor.CloudInitSpecSpec{Pool: "pool-a", UserData: "#cloud-config\n"}
	id := hypervisor.CloudInitStatusID("guest", seed)

	ctest.AssertResource(s, "guest", func(projected *hypervisor.CloudInitSpec, a *assert.Assertions) {
		a.Equal(seed, *projected.TypedSpec())
	})
	projected, err := safe.StateGetByID[*hypervisor.CloudInitSpec](s.Ctx(), s.State(), "guest")
	s.Require().NoError(err)

	name := "seed.iso"
	path := filepath.Join(dir, name)
	s.Require().NoError(os.WriteFile(path, []byte("seed"), 0o600))

	volume := storage.NewStoragePoolVolumeStatus(storage.NamespaceName, storage.StoragePoolVolumeID("pool-a", name))
	*volume.TypedSpec() = storage.StoragePoolVolumeStatusSpec{Pool: "pool-a", Name: name, Path: path, Format: "raw", Capacity: 4, Phase: storage.StoragePoolVolumePhaseReady}
	s.Create(volume)

	asset := hypervisor.NewCloudInitStatus(hypervisor.NamespaceName, id)
	*asset.TypedSpec() = hypervisor.CloudInitStatusSpec{
		VirtualMachine: "guest", Pool: "pool-a", Name: name, Path: dir,
		VolumeID:  "pool-volume",
		SizeBytes: 4, Digest: "sha256:seed", InputDigest: seed.InputDigest(), ObservedGeneration: projected.Metadata().Version().String(), Phase: hypervisor.CloudInitPhaseReady,
	}
	s.Create(asset)
	ctest.AssertResource(s, "guest", func(domain *hypervisor.VirtualMachineDomainSpec, a *assert.Assertions) {
		a.Contains(domain.TypedSpec().DomainXML, path)
		a.Equal("running", domain.TypedSpec().PowerState)
	})
	// A directly generated pool seed has no library dependency.
	lib := hypervisor.NewContentLibraryStatus(hypervisor.NamespaceName, "images")
	lib.TypedSpec().Phase = hypervisor.ContentLibraryPhaseReady
	s.Create(lib)
	s.Destroy(lib)
	ctest.AssertResource(s, "guest", func(domain *hypervisor.VirtualMachineDomainSpec, a *assert.Assertions) {
		a.Contains(domain.TypedSpec().DomainXML, path)
		a.Equal("running", domain.TypedSpec().PowerState)
	})
}

func (s *VirtualMachineCloudInitDomainSuite) TestProducedSeedAttachesWithoutLibraryOrVolumeRequest() {
	s.Require().NoError(s.Runtime().RegisterController(&hypervisorctrl.CloudInitISOController{}))
	dir := s.T().TempDir()
	pool := storage.NewStoragePoolStatus(storage.NamespaceName, "pool-a")
	pool.TypedSpec().TargetPath = filepath.Join(dir, "pool-a")
	pool.TypedSpec().VolumeID = "pool-backing"
	pool.TypedSpec().Phase = storage.StoragePoolPhaseReady
	s.Require().NoError(os.Mkdir(pool.TypedSpec().TargetPath, 0o700))

	mount := block.NewVolumeMountStatus(block.NamespaceName, "pool-backing")
	mount.TypedSpec().Target = dir
	s.Create(mount)
	s.Create(pool)

	vm := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "guest")
	vm.TypedSpec().CPU.Count = 1
	vm.TypedSpec().Memory.Size = 512 << 20
	vm.TypedSpec().Firmware.Type = "bios"
	vm.TypedSpec().PowerState = "running"
	vm.TypedSpec().CloudInit = &hypervisor.VirtualMachineCloudInitSpec{Pool: "pool-a", UserData: "#cloud-config\n"}
	s.Create(vm)
	ctest.AssertResource(s, "guest", func(domain *hypervisor.VirtualMachineDomainSpec, a *assert.Assertions) {
		a.Equal("running", domain.TypedSpec().PowerState)
		a.Contains(domain.TypedSpec().DomainXML, pool.TypedSpec().TargetPath+"/cloud-init-")
		a.Contains(domain.TypedSpec().DomainXML, "<readonly></readonly>")
		a.NotEmpty(domain.TypedSpec().CloudInit)
	})
	requests, err := safe.StateListAll[*storage.StoragePoolVolumeSpec](s.Ctx(), s.State())
	s.Require().NoError(err)
	s.Zero(requests.Len())
}

const blankVolumePath = "/storage-pool/booted__data.qcow2"

func (suite *VirtualMachineSpecSuite) TestRendersBlankDisk() {
	volume := storage.NewStoragePoolVolumeStatus(storage.NamespaceName, storage.StoragePoolVolumeID("pool1", "booted__data.qcow2"))
	*volume.TypedSpec() = storage.StoragePoolVolumeStatusSpec{
		Pool:     "pool1",
		Name:     "booted__data.qcow2",
		Path:     blankVolumePath,
		Format:   "qcow2",
		Capacity: 20 << 30,
		Phase:    storage.StoragePoolVolumePhaseReady,
	}
	suite.Create(volume, state.WithCreateOwner("storage.StoragePoolVolumeController"))

	doc := newVirtualMachine("booted")
	doc.DisksConfig = []hypervisorcfg.VirtualMachineDisk{
		{
			DiskName:      "data",
			DiskPool:      "pool1",
			DiskSize:      meta.MustByteSize("20GiB"),
			DiskFormat:    hypervisorhelpers.VirtualMachineDiskFormatQCOW2,
			DiskBootOrder: 1,
			ProvisionConfig: hypervisorcfg.VirtualMachineDiskProvision{
				BlankConfig: &hypervisorcfg.VirtualMachineDiskBlank{},
			},
		},
	}

	cfg, err := container.New(doc)
	suite.Require().NoError(err)
	suite.Create(config.NewMachineConfig(cfg))

	want, err := os.ReadFile(filepath.Join("testdata", "virtualmachinespec", "blank-disk.xml"))
	suite.Require().NoError(err)

	ctest.AssertResource(suite, doc.Name(), func(res *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal(string(want), res.TypedSpec().DomainXML+"\n")
	})

	res, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](suite.Ctx(), suite.State(), doc.Name())
	suite.Require().NoError(err)
	suite.Require().NoError(validateDomainXML([]byte(res.TypedSpec().DomainXML)))
}

func (suite *VirtualMachineStaleDiskSuite) TestCompletedWritableImageOutageIgnoresInitializationEdits() {
	f := completedCopy(&suite.DefaultSuite, "guest", true)
	ctest.UpdateWithConflicts(suite, f.vm, func(current *hypervisor.VirtualMachineSpec) error {
		current.TypedSpec().Disks[0].Size *= 2
		current.TypedSpec().Disks[0].Provision.FromImage.Library = "removed-library"
		current.TypedSpec().Disks[0].Provision.FromImage.File = "another.raw"

		return nil
	})
	updated, err := safe.StateGetByID[*hypervisor.VirtualMachineSpec](suite.Ctx(), suite.State(), "guest")
	suite.Require().NoError(err)
	ctest.AssertResource(suite, "guest", func(domain *hypervisor.VirtualMachineDomainSpec, asrt *assert.Assertions) {
		asrt.Equal("running", domain.TypedSpec().PowerState)
		asrt.Equal(f.xml, domain.TypedSpec().DomainXML)
		asrt.Equal(hypervisor.VirtualMachineEffectiveGeneration(updated, nil), domain.TypedSpec().ObservedGeneration)
	})
	// The renderer accepted initialization-only edits while the disk controller's
	// image selectors and the completed request still describe the original source.
	loseCopyObservation(&suite.DefaultSuite, f)
	ctx, st := suite.Ctx(), suite.State()
	suite.Require().Never(func() bool {
		domain, err := safe.StateGetByID[*hypervisor.VirtualMachineDomainSpec](ctx, st, "guest")

		return err != nil || domain.TypedSpec().PowerState != "running" || domain.TypedSpec().DomainXML != f.xml
	}, 400*time.Millisecond, 10*time.Millisecond)
}
