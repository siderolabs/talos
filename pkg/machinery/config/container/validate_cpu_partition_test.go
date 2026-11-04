// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package container_test

import (
	"testing"

	"github.com/cosi-project/runtime/pkg/state"
	"github.com/cosi-project/runtime/pkg/state/impl/inmem"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/container"
	hypervisorcfg "github.com/siderolabs/talos/pkg/machinery/config/types/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/config/types/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/hardware"
	runtimeres "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

func newCPUPartitionDocument(kubepods string, slices ...runtime.CPUPartitionSlice) *runtime.CPUPartitionConfigV1Alpha1 {
	doc := runtime.NewCPUPartitionConfigV1Alpha1()
	doc.SystemConfig = &runtime.CPUPartitionRoot{RootCPUs: "0"}
	doc.KubepodsConfig = &runtime.CPUPartitionRoot{RootCPUs: kubepods}

	if len(slices) > 0 {
		doc.VirtualMachinesConfig = &runtime.CPUPartitionVirtualMachines{RootCPUs: "4-7", SlicesConfig: slices}
	}

	return doc
}

func TestRuntimeValidateCPUPartition(t *testing.T) {
	t.Parallel()

	const rebootWarning = "CPUPartitionConfig: the CPU partition policy changes take effect only after a reboot"

	database := runtime.CPUPartitionSlice{SliceName: "database", SliceCPUs: "6-7"}
	batch := runtime.CPUPartitionSlice{SliceName: "batch", SliceCPUs: "5"}
	bootPolicy := container.ProjectCPUPartition(newCPUPartitionDocument("1-3", database, batch))

	for _, test := range []struct {
		name string
		boot *runtimeres.CPUPartitionSpecSpec
		doc  config.Document

		warnings []string
	}{
		{name: "nothing booted yet", doc: newCPUPartitionDocument("1-3")},
		{name: "booted policy unchanged", boot: &bootPolicy, doc: newCPUPartitionDocument("1-3", database, batch)},
		{name: "slices reordered", boot: &bootPolicy, doc: newCPUPartitionDocument("1-3", batch, database)},
		{
			name: "CPU lists respelled",
			boot: &bootPolicy,
			doc:  newCPUPartitionDocument("1,2,3", runtime.CPUPartitionSlice{SliceName: "database", SliceCPUs: "6,7"}, batch),
		},
		{name: "booted policy changed", boot: &bootPolicy, doc: newCPUPartitionDocument("1-2", database, batch), warnings: []string{rebootWarning}},
		{name: "booted policy removed", boot: &bootPolicy, warnings: []string{rebootWarning}},
		{name: "policy added", boot: &runtimeres.CPUPartitionSpecSpec{}, doc: newCPUPartitionDocument("1-3"), warnings: []string{rebootWarning}},
		{name: "no policy", boot: &runtimeres.CPUPartitionSpecSpec{}},
		{
			name: "kubepods takes every online CPU",
			doc:  newCPUPartitionDocument("0-7"),
			warnings: []string{
				`CPUPartitionConfig: root kubepods: CPUs "0-7" leave no online CPU outside kubepods, which the kubelet static CPU manager policy requires`,
			},
		},
		{
			name:     "root names offline CPUs",
			boot:     &bootPolicy,
			doc:      newCPUPartitionDocument("1-15", database, batch),
			warnings: []string{`CPUPartitionConfig: root kubepods: CPUs "8-15" are offline`, rebootWarning},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			st := state.WrapCore(inmem.NewState())

			topology := hardware.NewNUMATopology()
			topology.TypedSpec().OnlineCPUs = []uint32{0, 1, 2, 3, 4, 5, 6, 7}
			topology.TypedSpec().Nodes = []hardware.NUMANodeSpec{{ID: 0, MemoryTotalBytes: 8 << 30}}
			require.NoError(t, st.Create(ctx, topology))

			if test.boot != nil {
				spec := runtimeres.NewCPUPartitionSpec()
				*spec.TypedSpec() = *test.boot
				require.NoError(t, st.Create(ctx, spec))
			}

			var docs []config.Document

			if test.doc != nil {
				docs = append(docs, test.doc)
			}

			cfg, err := container.New(docs...)
			require.NoError(t, err)

			warnings, err := cfg.RuntimeValidate(ctx, st, validationMode{})
			require.NoError(t, err)
			assert.Equal(t, test.warnings, warnings)
		})
	}
}

func TestValidateVirtualMachineCPUSlice(t *testing.T) {
	t.Parallel()

	vm := func(slice string) *hypervisorcfg.VirtualMachineConfigV1Alpha1 {
		doc := newBlankDiskVirtualMachineDoc("vm1")
		doc.CPUConfig.CPUSlice = slice

		return doc
	}

	pinned := func(slice, vcpu, emulator string) *hypervisorcfg.VirtualMachineConfigV1Alpha1 {
		doc := vm(slice)
		doc.CPUConfig.TopologyConfig.PinningConfig.EmulatorConfig = emulator

		if vcpu != "" {
			doc.CPUConfig.TopologyConfig.PinningConfig.VCPUsConfig = []hypervisorcfg.VirtualMachineVCPUPin{{PinVCPU: 0, PinCPUs: vcpu}}
		}

		return doc
	}

	database := runtime.CPUPartitionSlice{SliceName: "database", SliceCPUs: "6-7"}
	batch := runtime.CPUPartitionSlice{SliceName: "batch", SliceCPUs: "4-5"}

	for _, test := range []struct {
		name string
		docs []config.Document
		err  string
	}{
		{name: "declared slice", docs: []config.Document{newCPUPartitionDocument("1-3", database), vm("database")}},
		{name: "shared remainder", docs: []config.Document{newCPUPartitionDocument("1-3", database), vm("")}},
		{name: "no policy", docs: []config.Document{pinned("", "0", "1")}},
		{name: "pins within the slice", docs: []config.Document{newCPUPartitionDocument("1-3", database), pinned("database", "6", "7")}},
		{
			name: "slice without policy",
			docs: []config.Document{vm("database")},
			err:  `virtual machine "vm1": cpu.slice: CPUPartitionConfig does not bound the virtual machine root`,
		},
		{
			name: "slice with virtual machine root unbounded",
			docs: []config.Document{newCPUPartitionDocument("1-3"), vm("database")},
			err:  `virtual machine "vm1": cpu.slice: CPUPartitionConfig does not bound the virtual machine root`,
		},
		{
			name: "vCPU pin outside the slice",
			docs: []config.Document{newCPUPartitionDocument("1-3", database), pinned("database", "2", "")},
			err:  `virtual machine "vm1": vCPU 0 pin names host CPUs "2" outside the CPUs "6-7" of its pool`,
		},
		{
			name: "emulator pin outside the shared remainder",
			docs: []config.Document{newCPUPartitionDocument("1-3", database), pinned("", "", "6")},
			err:  `virtual machine "vm1": emulator pin names host CPUs "6" outside the CPUs "4-5" of its pool`,
		},
		{
			name: "undeclared slice",
			docs: []config.Document{newCPUPartitionDocument("1-3", database), vm("databse")},
			err:  `virtual machine "vm1": cpu.slice: CPUPartitionConfig declares no slice "databse"`,
		},
		{
			name: "no shared remainder",
			docs: []config.Document{newCPUPartitionDocument("1-3", database, batch), vm("")},
			err:  `virtual machine "vm1": cpu.slice: the CPUPartitionConfig slices take every CPU of the virtual machine root`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg, err := container.New(append(poolDocs(), test.docs...)...)
			require.NoError(t, err)

			_, err = cfg.ValidateAsClient(validationMode{})

			if test.err == "" {
				require.NoError(t, err)

				return
			}

			assert.ErrorContains(t, err, test.err)
		})
	}
}
