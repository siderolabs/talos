// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package domain_test

import (
	"slices"
	"testing"

	"libvirt.org/go/libvirtxml"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/hypervisor/internal/domain"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
)

func TestARM64PlatformHardware(t *testing.T) {
	definition, _, err := domain.Build(testInputs(domain.ARM64{}))
	if err != nil {
		t.Fatal(err)
	}

	if definition.OS.Type.Arch != "aarch64" || len(definition.Clock.Timer) != 0 {
		t.Fatalf("arm64 platform: %#v %#v", definition.OS, definition.Clock)
	}

	if definition.Devices.Disks[0].Target.Bus != "scsi" {
		t.Fatalf("arm64 seed: %#v", definition.Devices.Disks[0])
	}

	if !slices.ContainsFunc(definition.Devices.Controllers, func(c libvirtxml.DomainController) bool {
		return c.Type == "scsi" && c.Model == "virtio-scsi"
	}) {
		t.Fatalf("arm64 controller: %#v", definition.Devices.Controllers)
	}
}

func TestARM64PlatformVideo(t *testing.T) {
	for _, video := range []hypervisor.VirtualMachineVideoSpec{
		{},
		{VRAMMiB: 32},
		{Model: "vga", VRAMMiB: 16},
		{Model: "bochs"},
		{Model: "cirrus"},
	} {
		inputs := testInputs(domain.ARM64{})
		inputs.Spec.Video = video
		inputs.Spec.Video.Enabled = true

		definition, _, err := domain.Build(inputs)
		if err != nil {
			t.Fatal(err)
		}

		if len(definition.Devices.Videos) != 1 || definition.Devices.Videos[0].Model != (libvirtxml.DomainVideoModel{Type: "virtio"}) || len(definition.Devices.Inputs) != 2 {
			t.Fatalf("arm64 video %#v: %#v", video, definition.Devices)
		}
	}
}
