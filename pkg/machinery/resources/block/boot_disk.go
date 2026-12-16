// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//nolint:dupl
package block

import (
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/meta"
	"github.com/cosi-project/runtime/pkg/resource/protobuf"
	"github.com/cosi-project/runtime/pkg/resource/typed"

	"github.com/siderolabs/talos/pkg/machinery/proto"
)

// BootDiskType is type of BootDisk resource.
const BootDiskType = resource.Type("BootDisks.block.talos.dev")

// BootDisk resource holds the disk Talos was booted from.
//
// The resource is created once the boot disk detection is done, and it doesn't change afterwards:
//   - the disk is set if it holds the boot partition and a META partition (and it's the only one which does);
//   - the disk is empty if the boot disk can't be determined (the boot partition is not known, it's not
//     discovered, or it's not on a disk with a META partition, or several disks match).
//
// While the resource doesn't exist, the detection is still in progress.
type BootDisk = typed.Resource[BootDiskSpec, BootDiskExtension]

// BootDiskID is the singleton resource ID.
const BootDiskID resource.ID = "boot-disk"

// BootDiskSpec is the spec for BootDisks resource.
//
//gotagsrewrite:gen
type BootDiskSpec struct {
	DiskID  string `yaml:"diskID" protobuf:"1"`
	DevPath string `yaml:"devPath" protobuf:"2"`
}

// NewBootDisk initializes a BootDisk resource.
func NewBootDisk(namespace resource.Namespace, id resource.ID) *BootDisk {
	return typed.NewResource[BootDiskSpec, BootDiskExtension](
		resource.NewMetadata(namespace, BootDiskType, id, resource.VersionUndefined),
		BootDiskSpec{},
	)
}

// BootDiskExtension is auxiliary resource data for BootDisk.
type BootDiskExtension struct{}

// ResourceDefinition implements meta.ResourceDefinitionProvider interface.
func (BootDiskExtension) ResourceDefinition() meta.ResourceDefinitionSpec {
	return meta.ResourceDefinitionSpec{
		Type:             BootDiskType,
		Aliases:          []resource.Type{},
		DefaultNamespace: NamespaceName,
		PrintColumns: []meta.PrintColumn{
			{
				Name:     "Disk",
				JSONPath: `{.diskID}`,
			},
		},
	}
}

func init() {
	proto.RegisterDefaultTypes()

	err := protobuf.RegisterDynamic(BootDiskType, &BootDisk{})
	if err != nil {
		panic(err)
	}
}
