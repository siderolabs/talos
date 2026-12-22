// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package storage

import (
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/meta"
	"github.com/cosi-project/runtime/pkg/resource/protobuf"
	"github.com/cosi-project/runtime/pkg/resource/typed"

	"github.com/siderolabs/talos/pkg/machinery/proto"
)

// StoragePoolStatusType is the type of StoragePoolStatus resource.
const StoragePoolStatusType = resource.Type("StoragePoolStatuses.storage.talos.dev")

// StoragePoolVolumeMutationFinalizerPrefix identifies recoverable volume mutation markers.
const StoragePoolVolumeMutationFinalizerPrefix = "storage.StoragePoolVolumeController/mutating/"

// StoragePoolVolumeMutationFinalizer excludes new domain starts on one pool volume.
// Storage publishes it on the pool status before reading disk holds, and removes
// it after mutation or immediately when a hold defers growth.
func StoragePoolVolumeMutationFinalizer(name string) resource.Finalizer {
	return StoragePoolVolumeMutationFinalizerPrefix + name
}

func StoragePoolVolumeDeleteFinalizer(name string) resource.Finalizer {
	return StoragePoolVolumeMutationFinalizerPrefix + "delete/" + name
}

func StoragePoolVolumeBusy(pool *StoragePoolStatus, name string) bool {
	finalizers := pool.Metadata().Finalizers()

	return finalizers.Has(StoragePoolVolumeMutationFinalizer(name)) || finalizers.Has(StoragePoolVolumeDeleteFinalizer(name))
}

// StoragePoolStatus is the observed state of a directory storage pool, keyed by pool name.
type StoragePoolStatus = typed.Resource[StoragePoolStatusSpec, StoragePoolStatusExtension]

// StoragePoolStatusSpec reports the pool's backing volume, directory and observed attachability.
//
//gotagsrewrite:gen
type StoragePoolStatusSpec struct {
	// VolumeID is the block volume ID of the backing volume, e.g. "u-vm-data".
	//
	// It is the internal identifier consumers match the pool's backing by; VolumeName is what
	// the user configured.
	VolumeID   string           `yaml:"volumeID" protobuf:"1"`
	TargetPath string           `yaml:"targetPath" protobuf:"2"`
	Phase      StoragePoolPhase `yaml:"phase" protobuf:"3"`
	Error      string           `yaml:"error,omitempty" protobuf:"4"`
	// VolumeName is the name of the user, existing or external volume backing the pool, e.g. "vm-data".
	//
	// It always names the same volume as VolumeID.
	VolumeName string `yaml:"volumeName" protobuf:"5"`
}

// NewStoragePoolStatus initializes a StoragePoolStatus resource.
func NewStoragePoolStatus(namespace resource.Namespace, id resource.ID) *StoragePoolStatus {
	return typed.NewResource[StoragePoolStatusSpec, StoragePoolStatusExtension](
		resource.NewMetadata(namespace, StoragePoolStatusType, id, resource.VersionUndefined),
		StoragePoolStatusSpec{},
	)
}

// StoragePoolStatusExtension is auxiliary resource data for StoragePoolStatus.
type StoragePoolStatusExtension struct{}

// ResourceDefinition implements meta.ResourceDefinitionProvider.
func (StoragePoolStatusExtension) ResourceDefinition() meta.ResourceDefinitionSpec {
	return meta.ResourceDefinitionSpec{
		Type:             StoragePoolStatusType,
		DefaultNamespace: NamespaceName,
		PrintColumns: []meta.PrintColumn{
			{Name: "Volume", JSONPath: "{.volumeName}"},
			{Name: "Target", JSONPath: "{.targetPath}"},
			{Name: "Phase", JSONPath: "{.phase}"},
			{Name: "Error", JSONPath: "{.error}"},
		},
	}
}

func init() {
	proto.RegisterDefaultTypes()

	if err := protobuf.RegisterDynamic(StoragePoolStatusType, &StoragePoolStatus{}); err != nil {
		panic(err)
	}
}
