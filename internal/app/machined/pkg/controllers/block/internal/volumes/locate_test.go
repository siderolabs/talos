// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package volumes_test

import (
	"testing"

	"cel.dev/cel-go/cel"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/block/internal/volumes"
	blockpb "github.com/siderolabs/talos/pkg/machinery/api/resource/definitions/block"
	taloscel "github.com/siderolabs/talos/pkg/machinery/cel"
	"github.com/siderolabs/talos/pkg/machinery/cel/celenv"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

const metaLocator = `volume.partition_label == "META" && volume.size == 1048576u && boot_disk.orValue(true)`

func TestLocateAndProvision(t *testing.T) {
	// Helpers to reduce boilerplate in test table
	mkCEL := func(expr string, env *cel.Env) taloscel.Expression {
		return taloscel.MustExpression(taloscel.ParseBooleanExpression(expr, env))
	}

	mkDisk := func(dev string, size uint64, opts ...func(*blockpb.DiskSpec)) volumes.DiskContext {
		d := &blockpb.DiskSpec{DevPath: dev, Size: size}
		for _, opt := range opts {
			opt(d)
		}

		return volumes.DiskContext{Disk: d}
	}

	mkVol := func(dev string, parent string, size uint64, opts ...func(*blockpb.DiscoveredVolumeSpec)) *blockpb.DiscoveredVolumeSpec {
		v := &blockpb.DiscoveredVolumeSpec{DevPath: dev, ParentDevPath: parent, Size: size}
		for _, opt := range opts {
			opt(v)
		}

		return v
	}

	// Option helpers
	withLabel := func(l string) func(*blockpb.DiscoveredVolumeSpec) {
		return func(v *blockpb.DiscoveredVolumeSpec) { v.PartitionLabel = l }
	}
	withName := func(n string) func(*blockpb.DiscoveredVolumeSpec) {
		return func(v *blockpb.DiscoveredVolumeSpec) { v.Name = n }
	}
	withUUID := func(u string) func(*blockpb.DiscoveredVolumeSpec) {
		return func(v *blockpb.DiscoveredVolumeSpec) { v.Uuid = u }
	}
	withSerial := func(s string) func(*blockpb.DiskSpec) { return func(d *blockpb.DiskSpec) { d.Serial = s } }
	readOnly := func(d *blockpb.DiskSpec) { d.Readonly = true }

	// Constants
	const gb = 1 << 30

	//nolint:dupl
	tests := []struct {
		name                string
		volumeConfig        block.VolumeConfigSpec
		discoveredVolumes   []*blockpb.DiscoveredVolumeSpec
		disks               []volumes.DiskContext
		devicesReady        bool
		prevWaveProvisioned bool
		bootDisk            volumes.DiskState
		systemDisk          volumes.DiskState
		expectedPhase       block.VolumePhase
		expectedError       string
		assertStatus        func(*testing.T, block.VolumeStatusSpec)
	}{
		// --- Simple Volume Types ---
		{
			name: "tmpfs volume is ready",
			volumeConfig: block.VolumeConfigSpec{
				Type: block.VolumeTypeTmpfs,
				Mount: block.MountSpec{
					Parameters: []block.ParameterSpec{block.NewStringParameter(block.TmpfsSizeParameter, "1048576")},
				},
			},
			expectedPhase: block.VolumePhaseReady,
			assertStatus: func(t *testing.T, s block.VolumeStatusSpec) {
				assert.EqualValues(t, 1048576, s.Size)
				assert.Equal(t, block.FilesystemTypeTmpfs, s.Filesystem)
			},
		},
		{
			name:          "tmpfs volume without size fails",
			volumeConfig:  block.VolumeConfigSpec{Type: block.VolumeTypeTmpfs},
			expectedError: `invalid tmpfs volume: tmpfs requires the "size" parameter`,
		},
		{
			name: "external volume is ready with location",
			volumeConfig: block.VolumeConfigSpec{
				Type: block.VolumeTypeExternal,
				Provisioning: block.ProvisioningSpec{
					DiskSelector:   block.DiskSelector{External: "/dev/ext0"},
					FilesystemSpec: block.FilesystemSpec{Type: block.FilesystemTypeXFS},
				},
			},
			expectedPhase: block.VolumePhaseReady,
			assertStatus: func(t *testing.T, s block.VolumeStatusSpec) {
				assert.Equal(t, block.FilesystemTypeXFS, s.Filesystem)
				assert.Equal(t, "/dev/ext0", s.Location)
			},
		},

		// --- Validation ---
		{
			name:          "partition with zero locator fails",
			volumeConfig:  block.VolumeConfigSpec{Type: block.VolumeTypePartition},
			expectedError: "volume locator is not set",
		},

		// --- Locator Logic ---
		{
			name: "located via Match expression (Partition)",
			volumeConfig: block.VolumeConfigSpec{
				Type: block.VolumeTypePartition,
				Locator: block.LocatorSpec{
					Match: mkCEL(`volume.partition_label == "STATE"`, celenv.VolumeLocator()),
				},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				mkVol("/dev/sda1", "/dev/sda", 1*gb, withLabel("STATE"), withUUID("uuid-123")),
			},
			disks: []volumes.DiskContext{mkDisk("/dev/sda", 10*gb)},

			expectedPhase: block.VolumePhaseLocated,
			assertStatus: func(t *testing.T, s block.VolumeStatusSpec) {
				assert.Equal(t, "/dev/sda1", s.Location)
				assert.Equal(t, "uuid-123", s.UUID)
			},
		},
		{
			name: "partition without a device is skipped",
			volumeConfig: block.VolumeConfigSpec{
				Type: block.VolumeTypeDisk,
				Locator: block.LocatorSpec{
					Match: mkCEL(`volume.name == "iso9660" && volume.label.startsWith("TALOS_")`, celenv.VolumeLocator()),
				},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				// the ISO9660 partition of a hybrid ISO image on a CD-ROM, which has no device of its own
				mkVol("", "/dev/sr0", 1*gb, withName("iso9660"), func(v *blockpb.DiscoveredVolumeSpec) { v.Label = "TALOS_V1" }),
				mkVol("/dev/sr0", "", 1*gb, withName("iso9660"), func(v *blockpb.DiscoveredVolumeSpec) { v.Label = "TALOS_V1" }),
			},

			expectedPhase: block.VolumePhaseLocated,
			assertStatus: func(t *testing.T, s block.VolumeStatusSpec) {
				assert.Equal(t, "/dev/sr0", s.Location)
			},
		},
		{
			name: "located via Match expression (Disk without parent)",
			volumeConfig: block.VolumeConfigSpec{
				Type: block.VolumeTypeDisk,
				Locator: block.LocatorSpec{
					Match: mkCEL(`volume.name == "xfs"`, celenv.VolumeLocator()),
				},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				mkVol("/dev/sdb", "", 5*gb, withName("xfs"), withUUID("uuid-disk")),
			},
			disks: []volumes.DiskContext{mkDisk("/dev/sdb", 5*gb)},

			expectedPhase: block.VolumePhaseLocated,
			assertStatus: func(t *testing.T, s block.VolumeStatusSpec) {
				assert.Equal(t, "/dev/sdb", s.Location)
				assert.Equal(t, "", s.ParentLocation)
			},
		},
		{
			name: "partition with DiskMatch locator fails",
			volumeConfig: block.VolumeConfigSpec{
				Type: block.VolumeTypePartition,
				Locator: block.LocatorSpec{
					DiskMatch: mkCEL(`disk.serial == "SERIAL001"`, celenv.DiskLocator()),
				},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				mkVol("/dev/sda1", "/dev/sda", 2*gb, withLabel("DATA")),
			},
			disks: []volumes.DiskContext{
				mkDisk("/dev/sda", 10*gb, withSerial("SERIAL001")),
			},
			expectedError: "DiskMatch locator is only valid for disk volumes",
		},

		// --- Waiting / Missing States ---
		{
			name: "volume not located, devices NOT ready -> Waiting",
			volumeConfig: block.VolumeConfigSpec{
				Type: block.VolumeTypePartition,
				Locator: block.LocatorSpec{
					Match: mkCEL(`volume.partition_label == "MISSING"`, celenv.VolumeLocator()),
				},
			},
			devicesReady:  false,
			expectedPhase: block.VolumePhaseWaiting,
		},
		{
			name: "volume not located, devices ready, NO provisioning spec -> Missing",
			volumeConfig: block.VolumeConfigSpec{
				Type: block.VolumeTypePartition,
				Locator: block.LocatorSpec{
					Match: mkCEL(`volume.partition_label == "MISSING"`, celenv.VolumeLocator()),
				},
			},
			devicesReady:  true,
			expectedPhase: block.VolumePhaseMissing,
		},
		{
			name: "volume not located, previous wave NOT provisioned -> Waiting",
			volumeConfig: block.VolumeConfigSpec{
				Type: block.VolumeTypePartition,
				Locator: block.LocatorSpec{
					Match: mkCEL(`volume.partition_label == "MISSING"`, celenv.VolumeLocator()),
				},
				Provisioning: block.ProvisioningSpec{
					DiskSelector: block.DiskSelector{
						Match: mkCEL(`!disk.readonly`, celenv.DiskLocator()),
					},
				},
			},
			devicesReady:        true,
			prevWaveProvisioned: false,
			expectedPhase:       block.VolumePhaseWaiting,
		},

		// --- Provisioning Logic Errors ---
		{
			name: "provisioning: no disks matched selector",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypePartition,
				Locator: block.LocatorSpec{Match: mkCEL(`false`, celenv.VolumeLocator())}, // Force miss
				Provisioning: block.ProvisioningSpec{
					DiskSelector: block.DiskSelector{
						Match: mkCEL(`disk.serial == "NONEXISTENT"`, celenv.DiskLocator()),
					},
				},
			},
			disks:               []volumes.DiskContext{mkDisk("/dev/sda", 10*gb, withSerial("ACTUAL"))},
			devicesReady:        true,
			prevWaveProvisioned: true,
			expectedError:       "no disks matched selector for volume",
		},
		{
			name: "provisioning: match fail due to readonly",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypePartition,
				Locator: block.LocatorSpec{Match: mkCEL(`false`, celenv.VolumeLocator())},
				Provisioning: block.ProvisioningSpec{
					DiskSelector: block.DiskSelector{
						Match: mkCEL(`!disk.readonly`, celenv.DiskLocator()),
					},
				},
			},
			disks:               []volumes.DiskContext{mkDisk("/dev/sda", 10*gb, readOnly)},
			devicesReady:        true,
			prevWaveProvisioned: true,
			expectedError:       "no disks matched selector for volume",
		},
		{
			name: "provisioning: multiple disks matched for Disk Volume",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypeDisk,
				Locator: block.LocatorSpec{Match: mkCEL(`false`, celenv.VolumeLocator())},
				Provisioning: block.ProvisioningSpec{
					DiskSelector: block.DiskSelector{
						Match: mkCEL(`!disk.readonly`, celenv.DiskLocator()),
					},
				},
			},
			disks: []volumes.DiskContext{
				mkDisk("/dev/sda", 10*gb),
				mkDisk("/dev/sdb", 20*gb),
			},
			devicesReady:        true,
			prevWaveProvisioned: true,
			expectedError:       "multiple disks matched locator for disk volume",
		},
		{
			name: "disk volume with DiskMatch locates disk device, not partition",
			volumeConfig: block.VolumeConfigSpec{
				Type: block.VolumeTypeDisk,
				Locator: block.LocatorSpec{
					DiskMatch: mkCEL(`disk.serial == "SN100"`, celenv.DiskLocator()),
				},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				// partition entry appears first
				mkVol("/dev/sda1", "/dev/sda", 1*gb, withLabel("EFI")),
				// whole-disk entry appears second
				mkVol("/dev/sda", "", 10*gb),
			},
			disks: []volumes.DiskContext{
				mkDisk("/dev/sda", 10*gb, withSerial("SN100")),
			},
			expectedPhase: block.VolumePhaseLocated,
			assertStatus: func(t *testing.T, s block.VolumeStatusSpec) {
				assert.Equal(t, "/dev/sda", s.Location, "disk volume should locate the disk device, not a partition")
				assert.Equal(t, "", s.ParentLocation, "disk volume should have no parent location")
			},
		},
		{
			name: "disk volume with DiskMatch errors on multiple disks during locate",
			volumeConfig: block.VolumeConfigSpec{
				Type: block.VolumeTypeDisk,
				Locator: block.LocatorSpec{
					DiskMatch: mkCEL(`!disk.readonly`, celenv.DiskLocator()),
				},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				mkVol("/dev/sda", "", 10*gb),
				mkVol("/dev/sdb1", "/dev/sdb", 4*gb, withLabel("DATA")),
			},
			disks: []volumes.DiskContext{
				mkDisk("/dev/sda", 10*gb, withSerial("SN-A")),
				mkDisk("/dev/sdb", 20*gb, withSerial("SN-B")),
			},
			expectedError: "multiple disks matched locator for disk volume",
		},

		// --- Boot disk and system disk ---
		{
			name: "META waits while the boot disk is being detected",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypePartition,
				Locator: block.LocatorSpec{Match: mkCEL(metaLocator, celenv.VolumeLocator())},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				mkVol("/dev/dm-0p4", "/dev/dm-0", 1<<20, withLabel("META")),
				mkVol("/dev/sda4", "/dev/sda", 1<<20, withLabel("META")),
			},
			disks:         []volumes.DiskContext{mkDisk("/dev/dm-0", 10*gb), mkDisk("/dev/sda", 10*gb)},
			devicesReady:  true,
			bootDisk:      volumes.PendingDisk(),
			expectedPhase: block.VolumePhaseWaiting,
		},
		{
			name: "META is located on the boot disk",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypePartition,
				Locator: block.LocatorSpec{Match: mkCEL(metaLocator, celenv.VolumeLocator())},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				mkVol("/dev/dm-0p4", "/dev/dm-0", 1<<20, withLabel("META")),
				mkVol("/dev/sda4", "/dev/sda", 1<<20, withLabel("META")),
			},
			disks:         []volumes.DiskContext{mkDisk("/dev/dm-0", 10*gb), mkDisk("/dev/sda", 10*gb)},
			bootDisk:      volumes.KnownDisk("/dev/sda"),
			expectedPhase: block.VolumePhaseLocated,
			assertStatus: func(t *testing.T, s block.VolumeStatusSpec) {
				assert.Equal(t, "/dev/sda4", s.Location)
			},
		},
		{
			name: "META is located on any disk if the boot disk can't be determined",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypePartition,
				Locator: block.LocatorSpec{Match: mkCEL(metaLocator, celenv.VolumeLocator())},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				mkVol("/dev/dm-0p4", "/dev/dm-0", 1<<20, withLabel("META")),
				mkVol("/dev/sda4", "/dev/sda", 1<<20, withLabel("META")),
			},
			disks:         []volumes.DiskContext{mkDisk("/dev/dm-0", 10*gb), mkDisk("/dev/sda", 10*gb)},
			bootDisk:      volumes.NoDisk(),
			expectedPhase: block.VolumePhaseLocated,
			assertStatus: func(t *testing.T, s block.VolumeStatusSpec) {
				assert.Equal(t, "/dev/dm-0p4", s.Location)
			},
		},
		{
			name: "META on the boot disk is missing",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypePartition,
				Locator: block.LocatorSpec{Match: mkCEL(metaLocator, celenv.VolumeLocator())},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				mkVol("/dev/dm-0p4", "/dev/dm-0", 1<<20, withLabel("META")),
			},
			disks:         []volumes.DiskContext{mkDisk("/dev/dm-0", 10*gb), mkDisk("/dev/sda", 10*gb)},
			devicesReady:  true,
			bootDisk:      volumes.KnownDisk("/dev/sda"),
			expectedPhase: block.VolumePhaseMissing,
		},
		{
			name: "STATE waits while META is not located",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypePartition,
				Locator: block.LocatorSpec{Match: mkCEL(`volume.partition_label == "STATE" && (system_disk || !boot_disk.hasValue())`, celenv.VolumeLocator())},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				mkVol("/dev/sda5", "/dev/sda", 1*gb, withLabel("STATE")),
			},
			disks:         []volumes.DiskContext{mkDisk("/dev/sda", 10*gb)},
			devicesReady:  true,
			systemDisk:    volumes.PendingDisk(),
			expectedPhase: block.VolumePhaseWaiting,
		},
		{
			name: "STATE is located on the system disk",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypePartition,
				Locator: block.LocatorSpec{Match: mkCEL(`volume.partition_label == "STATE" && (system_disk || !boot_disk.hasValue())`, celenv.VolumeLocator())},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				mkVol("/dev/dm-0p5", "/dev/dm-0", 1*gb, withLabel("STATE")),
				mkVol("/dev/sda5", "/dev/sda", 1*gb, withLabel("STATE")),
			},
			disks:         []volumes.DiskContext{mkDisk("/dev/dm-0", 10*gb), mkDisk("/dev/sda", 10*gb)},
			bootDisk:      volumes.KnownDisk("/dev/sda"),
			systemDisk:    volumes.KnownDisk("/dev/sda"),
			expectedPhase: block.VolumePhaseLocated,
			assertStatus: func(t *testing.T, s block.VolumeStatusSpec) {
				assert.Equal(t, "/dev/sda5", s.Location)
			},
		},
		{
			name: "STATE on another disk is missing if the boot disk is known",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypePartition,
				Locator: block.LocatorSpec{Match: mkCEL(`volume.partition_label == "STATE" && (system_disk || !boot_disk.hasValue())`, celenv.VolumeLocator())},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				mkVol("/dev/dm-0p5", "/dev/dm-0", 1*gb, withLabel("STATE")),
			},
			disks:         []volumes.DiskContext{mkDisk("/dev/dm-0", 10*gb), mkDisk("/dev/sda", 10*gb)},
			devicesReady:  true,
			bootDisk:      volumes.KnownDisk("/dev/sda"),
			systemDisk:    volumes.KnownDisk("/dev/sda"),
			expectedPhase: block.VolumePhaseMissing,
		},
		{
			name: "STATE prefers the system disk if the boot disk can't be determined",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypePartition,
				Locator: block.LocatorSpec{Match: mkCEL(`volume.partition_label == "STATE" && (system_disk || !boot_disk.hasValue())`, celenv.VolumeLocator())},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				mkVol("/dev/dm-0p5", "/dev/dm-0", 1*gb, withLabel("STATE")),
				mkVol("/dev/sda5", "/dev/sda", 1*gb, withLabel("STATE")),
				mkVol("/dev/sdb5", "/dev/sdb", 1*gb, withLabel("STATE")),
			},
			disks:         []volumes.DiskContext{mkDisk("/dev/dm-0", 10*gb), mkDisk("/dev/sda", 10*gb), mkDisk("/dev/sdb", 10*gb)},
			bootDisk:      volumes.NoDisk(),
			systemDisk:    volumes.KnownDisk("/dev/sda"),
			expectedPhase: block.VolumePhaseLocated,
			assertStatus: func(t *testing.T, s block.VolumeStatusSpec) {
				assert.Equal(t, "/dev/sda5", s.Location)
			},
		},
		{
			name: "STATE is located on another disk if the boot disk can't be determined",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypePartition,
				Locator: block.LocatorSpec{Match: mkCEL(`volume.partition_label == "STATE" && (system_disk || !boot_disk.hasValue())`, celenv.VolumeLocator())},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				// a leftover META partition on sda, Talos is installed on sdb
				mkVol("/dev/sda4", "/dev/sda", 1<<20, withLabel("META")),
				mkVol("/dev/sdb4", "/dev/sdb", 1<<20, withLabel("META")),
				mkVol("/dev/sdb5", "/dev/sdb", 1*gb, withLabel("STATE")),
			},
			disks:         []volumes.DiskContext{mkDisk("/dev/sda", 10*gb), mkDisk("/dev/sdb", 10*gb)},
			bootDisk:      volumes.NoDisk(),
			systemDisk:    volumes.KnownDisk("/dev/sda"),
			expectedPhase: block.VolumePhaseLocated,
			assertStatus: func(t *testing.T, s block.VolumeStatusSpec) {
				assert.Equal(t, "/dev/sdb5", s.Location)
			},
		},
		{
			name: "STATE is located without a system disk if the boot disk can't be determined",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypePartition,
				Locator: block.LocatorSpec{Match: mkCEL(`volume.partition_label == "STATE" && (system_disk || !boot_disk.hasValue())`, celenv.VolumeLocator())},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				mkVol("/dev/sda5", "/dev/sda", 1*gb, withLabel("STATE")),
			},
			disks:         []volumes.DiskContext{mkDisk("/dev/sda", 10*gb)},
			devicesReady:  true,
			bootDisk:      volumes.NoDisk(),
			systemDisk:    volumes.NoDisk(),
			expectedPhase: block.VolumePhaseLocated,
			assertStatus: func(t *testing.T, s block.VolumeStatusSpec) {
				assert.Equal(t, "/dev/sda5", s.Location)
			},
		},
		{
			name: "the first match is located if none is on the system disk",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypePartition,
				Locator: block.LocatorSpec{Match: mkCEL(`volume.partition_label == "EPHEMERAL"`, celenv.VolumeLocator())},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				mkVol("/dev/sdb6", "/dev/sdb", 1*gb, withLabel("EPHEMERAL")),
				mkVol("/dev/sdc6", "/dev/sdc", 1*gb, withLabel("EPHEMERAL")),
			},
			disks:         []volumes.DiskContext{mkDisk("/dev/sda", 10*gb), mkDisk("/dev/sdb", 10*gb), mkDisk("/dev/sdc", 10*gb)},
			bootDisk:      volumes.KnownDisk("/dev/sda"),
			systemDisk:    volumes.KnownDisk("/dev/sda"),
			expectedPhase: block.VolumePhaseLocated,
			assertStatus: func(t *testing.T, s block.VolumeStatusSpec) {
				assert.Equal(t, "/dev/sdb6", s.Location)
			},
		},
		{
			name: "provisioning on the system disk waits while META is not located",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypePartition,
				Locator: block.LocatorSpec{Match: mkCEL(`volume.partition_label == "STATE" && (system_disk || !boot_disk.hasValue())`, celenv.VolumeLocator())},
				Provisioning: block.ProvisioningSpec{
					DiskSelector:  block.DiskSelector{Match: mkCEL(`system_disk`, celenv.DiskLocator())},
					PartitionSpec: block.PartitionSpec{MinSize: 1 * gb},
				},
			},
			disks:               []volumes.DiskContext{mkDisk("/dev/sda", 10*gb)},
			devicesReady:        true,
			prevWaveProvisioned: true,
			systemDisk:          volumes.PendingDisk(),
			expectedPhase:       block.VolumePhaseWaiting,
		},
		{
			name: "provisioning on the system disk fails without a system disk",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypePartition,
				Locator: block.LocatorSpec{Match: mkCEL(`volume.partition_label == "STATE" && (system_disk || !boot_disk.hasValue())`, celenv.VolumeLocator())},
				Provisioning: block.ProvisioningSpec{
					DiskSelector:  block.DiskSelector{Match: mkCEL(`system_disk`, celenv.DiskLocator())},
					PartitionSpec: block.PartitionSpec{MinSize: 1 * gb},
				},
			},
			disks:               []volumes.DiskContext{mkDisk("/dev/sda", 10*gb)},
			devicesReady:        true,
			prevWaveProvisioned: true,
			systemDisk:          volumes.NoDisk(),
			expectedError:       "no disks matched selector for volume",
		},
		{
			name: "disk locator with the system disk",
			volumeConfig: block.VolumeConfigSpec{
				Type:    block.VolumeTypeDisk,
				Locator: block.LocatorSpec{DiskMatch: mkCEL(`!system_disk`, celenv.DiskLocator())},
			},
			discoveredVolumes: []*blockpb.DiscoveredVolumeSpec{
				mkVol("/dev/sda", "", 10*gb),
				mkVol("/dev/sdb", "", 20*gb),
			},
			disks:         []volumes.DiskContext{mkDisk("/dev/sda", 10*gb), mkDisk("/dev/sdb", 20*gb)},
			systemDisk:    volumes.KnownDisk("/dev/sda"),
			expectedPhase: block.VolumePhaseLocated,
			assertStatus: func(t *testing.T, s block.VolumeStatusSpec) {
				assert.Equal(t, "/dev/sdb", s.Location)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			logger := zaptest.NewLogger(t)

			// Setup Config
			volumeCfg := block.NewVolumeConfig(block.NamespaceName, "TEST")
			*volumeCfg.TypedSpec() = test.volumeConfig

			status := block.VolumeStatusSpec{}

			// Build Context
			ctx := volumes.ManagerContext{
				Cfg:                     volumeCfg,
				Status:                  &status,
				DiscoveredVolumes:       test.discoveredVolumes,
				Disks:                   test.disks,
				DevicesReady:            test.devicesReady,
				PreviousWaveProvisioned: test.prevWaveProvisioned,
				BootDisk:                test.bootDisk,
				SystemDisk:              test.systemDisk,
			}

			// Execute
			err := volumes.LocateAndProvision(t.Context(), logger, ctx)

			// Assertions
			if test.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), test.expectedError)
			} else {
				require.NoError(t, err)
				assert.Equal(t, test.expectedPhase, status.Phase)
			}

			if test.assertStatus != nil {
				test.assertStatus(t, status)
			}
		})
	}
}
