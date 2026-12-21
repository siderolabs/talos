// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//nolint:revive
package volumeconfig

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/block/internal/volumes"
	"github.com/siderolabs/talos/internal/pkg/celmatch"
	"github.com/siderolabs/talos/internal/pkg/partition"
	"github.com/siderolabs/talos/internal/pkg/selinux/selabel"
	configconfig "github.com/siderolabs/talos/pkg/machinery/config/config"
	blockcfg "github.com/siderolabs/talos/pkg/machinery/config/types/block"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/imager/quirks"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

// GetSystemVolumeTransformers returns the transformers for system volumes.
//
// The stateKeySyncDeferred defers the sync of the key slots of the STATE volume with the configured keys,
// it only applies if the machine configuration is present: the encryption config stored in META
// is only used to open the volume, so the sync is always deferred until the machine configuration is loaded.
func GetSystemVolumeTransformers(ctx context.Context,
	encryptionMeta *runtime.MetaKey,
	stateKeySyncDeferred, inContainer, isAgent bool,
) []volumeConfigTransformer { //nolint:gocyclo
	metaVolumeTransformer := func(_ configconfig.Config) ([]VolumeResource, error) {
		return []VolumeResource{
			{
				VolumeID: constants.MetaPartitionLabel,
				Label:    block.SystemVolumeLabel,
				TransformFunc: NewBuilder().
					WithType(block.VolumeTypePartition).
					WithLocator(celmatch.Meta()).
					WriterFunc(),
			},
		}, nil
	}

	return []volumeConfigTransformer{
		metaVolumeTransformer,
		GetStateVolumeTransformer(encryptionMeta, stateKeySyncDeferred, inContainer, isAgent),
		GetEphemeralVolumeTransformer(inContainer),
		GetPromotableSystemVolumesTransformer(inContainer),
		StandardDirectoryVolumesTransformer,
		GetOverlayVolumesTransformer(inContainer),
	}
}

// GetStateVolumeTransformer returns the transformer for the STATE volume.
func GetStateVolumeTransformer(encryptionMeta *runtime.MetaKey, stateKeySyncDeferred, inContainer, isAgent bool) volumeConfigTransformer {
	return func(cfg configconfig.Config) ([]VolumeResource, error) {
		var volumeConfigurator func(*block.VolumeConfig) error

		if inContainer {
			volumeConfigurator = NewBuilder().
				WithType(block.VolumeTypeDirectory).
				WithMount(block.MountSpec{
					TargetPath:   constants.StateMountPoint,
					SelinuxLabel: selabel.SystemState(),
					FileMode:     0o700,
					UID:          0,
					GID:          0,
					Secure:       true,
					NoExec:       true,
				}).WriterFunc()
		} else {
			// STATE configuration should be always created, but it depends on the configuration presence
			if cfg != nil && cfg.Machine() != nil {
				volumeConfigurator = manageStateConfigPresent(cfg, stateKeySyncDeferred)
			} else {
				volumeConfigurator = manageStateNoConfig(encryptionMeta, isAgent)
			}
		}

		return []VolumeResource{
			{
				VolumeID:      constants.StatePartitionLabel,
				Label:         block.SystemVolumeLabel,
				TransformFunc: volumeConfigurator,
			},
		}, nil
	}
}

// GetEphemeralVolumeTransformer returns the transformer for the EPHEMERAL volume.
func GetEphemeralVolumeTransformer(inContainer bool) volumeConfigTransformer {
	return func(cfg configconfig.Config) ([]VolumeResource, error) {
		// skip if no config
		if cfg == nil || cfg.Machine() == nil {
			return nil, nil
		}

		var volumeConfigurator func(*block.VolumeConfig) error

		if inContainer {
			volumeConfigurator = NewBuilder().
				WithType(block.VolumeTypeDirectory).
				WithMount(block.MountSpec{
					TargetPath:   constants.EphemeralMountPoint,
					SelinuxLabel: selabel.Ephemeral(),
					FileMode:     0o755,
					UID:          0,
					GID:          0,
				}).WriterFunc()
		} else {
			volumeConfigurator = func(vc *block.VolumeConfig) error {
				extraVolumeConfig, _ := cfg.Volumes().ByName(constants.EphemeralPartitionLabel)

				return NewBuilder().
					WithType(block.VolumeTypePartition).
					WithProvisioning(block.ProvisioningSpec{
						Wave: block.WaveSystemDisk,
						DiskSelector: block.DiskSelector{
							Match: extraVolumeConfig.Provisioning().DiskSelector().ValueOr(celmatch.SystemDisk()),
						},
						PartitionSpec: block.PartitionSpec{
							MinSize:         extraVolumeConfig.Provisioning().MinSize().ValueOr(quirks.New("").PartitionSizes().EphemeralMinSize()),
							MaxSize:         extraVolumeConfig.Provisioning().MaxSize().ValueOrZero(),
							RelativeMaxSize: extraVolumeConfig.Provisioning().RelativeMaxSize().ValueOrZero(),
							NegativeMaxSize: extraVolumeConfig.Provisioning().MaxSizeNegative(),
							Grow:            extraVolumeConfig.Provisioning().Grow().ValueOr(true),
							Label:           constants.EphemeralPartitionLabel,
							TypeUUID:        partition.LinuxFilesystemData,
						},
						FilesystemSpec: block.FilesystemSpec{
							Type:                   block.FilesystemTypeXFS,
							Label:                  constants.EphemeralPartitionLabel,
							MinAllocationGroupSize: minAllocationGroupSize(extraVolumeConfig.Filesystem()),
						},
					}).
					WithMount(block.MountSpec{
						TargetPath:          constants.EphemeralMountPoint,
						SelinuxLabel:        selabel.Ephemeral(),
						FileMode:            0o755,
						UID:                 0,
						GID:                 0,
						ProjectQuotaSupport: cfg.Machine().Features().DiskQuotaSupportEnabled(),
						Secure:              extraVolumeConfig.Mount().Secure(),
					}).
					WithLocator(celmatch.VolumePartitionLabel(constants.EphemeralPartitionLabel)).
					WithTrim(cfg, extraVolumeConfig).
					WithScrub(cfg, extraVolumeConfig).
					WithFunc(func(vcs *block.VolumeConfigSpec) error {
						encryptionConfig := extraVolumeConfig.Encryption()
						if encryptionConfig == nil {
							// fall back to v1alpha1 encryption config
							encryptionConfig = cfg.Machine().SystemDiskEncryption().Get(constants.EphemeralPartitionLabel)
						}

						if err := volumes.ConvertEncryptionConfiguration(
							encryptionConfig,
							vc.TypedSpec(),
						); err != nil {
							return fmt.Errorf("error converting encryption for %s: %w", constants.EphemeralPartitionLabel, err)
						}

						return nil
					}).
					Apply(vc.TypedSpec())
			}
		}

		return []VolumeResource{{
			VolumeID:      constants.EphemeralPartitionLabel,
			Label:         block.SystemVolumeLabel,
			TransformFunc: volumeConfigurator,
		}}, nil
	}
}

// GetOverlayVolumesTransformer returns the transformer for overlay volumes.
func GetOverlayVolumesTransformer(inContainer bool) func(configconfig.Config) ([]VolumeResource, error) {
	return func(cfg configconfig.Config) ([]VolumeResource, error) {
		// skip if no config or in container
		if cfg == nil || cfg.Machine() == nil || inContainer {
			return nil, nil
		}

		var resources []VolumeResource

		for _, overlay := range selabel.Overlays {
			resources = append(resources, VolumeResource{
				VolumeID: overlay.Path,
				Label:    block.SystemVolumeLabel,
				TransformFunc: NewBuilder().
					WithType(block.VolumeTypeOverlay).
					WithParentID(constants.EphemeralPartitionLabel).
					WithMount(block.MountSpec{
						TargetPath:   overlay.Path,
						SelinuxLabel: overlay.Label,
						FileMode:     0o755,
						UID:          0,
						GID:          0,
						Secure:       overlay.Secure,
						NoExec:       overlay.Secure,
					}).WriterFunc(),
			})
		}

		return resources, nil
	}
}

// stateMountSpec is the mount spec of the STATE partition.
//
// STATE is only mounted detached, and the root of the filesystem gets the label on every read-write mount.
// The whole content is relabeled, so that a raw mount of the partition (e.g. from a privileged pod) shows
// system_state_t, not unlabeled_t files: no pod domain may read or relabel system_state_t.
func stateMountSpec() block.MountSpec {
	return block.MountSpec{
		TargetPath:       constants.StateMountPoint,
		SelinuxLabel:     selabel.SystemState(),
		FileMode:         0o700,
		UID:              0,
		GID:              0,
		Secure:           true,
		NoExec:           true,
		RecursiveRelabel: true,
	}
}

func manageStateNoConfig(encryptionMeta *runtime.MetaKey, isAgent bool) func(vc *block.VolumeConfig) error {
	match := celmatch.VolumePartitionLabelNonEmptyOnSystemDisk(constants.StatePartitionLabel)
	if isAgent { // mark as missing
		match = celmatch.NoMatch()
	}

	return NewBuilder().
		WithType(block.VolumeTypePartition).
		WithMount(stateMountSpec()).WithLocator(match).
		WithFunc(func(spec *block.VolumeConfigSpec) error {
			if encryptionMeta != nil {
				encryptionFromMeta, err := volumes.UnmarshalEncryptionMeta([]byte(encryptionMeta.TypedSpec().Value))
				if err != nil {
					return err
				}

				if err := volumes.ConvertEncryptionConfiguration(
					encryptionFromMeta,
					spec,
				); err != nil {
					return fmt.Errorf("error converting encryption for %s: %w", constants.StatePartitionLabel, err)
				}

				// the encryption config in META is only a hint to open the volume, the key slots are synced
				// with the encryption config of the machine configuration once it is acquired
				spec.Encryption.KeySyncDeferred = true
			} else {
				spec.Encryption = block.EncryptionSpec{}
			}

			return nil
		}).
		WriterFunc()
}

func manageStateConfigPresent(cfg configconfig.Config, keySyncDeferred bool) func(vc *block.VolumeConfig) error {
	return func(vc *block.VolumeConfig) error {
		extraVolumeConfig, _ := cfg.Volumes().ByName(constants.StatePartitionLabel)

		encryptionConfig := extraVolumeConfig.Encryption()
		if encryptionConfig == nil {
			// fall back to v1alpha1 encryption config
			encryptionConfig = cfg.Machine().SystemDiskEncryption().Get(constants.StatePartitionLabel)
		}

		return NewBuilder().
			WithType(block.VolumeTypePartition).
			WithMount(stateMountSpec()).
			WithProvisioning(block.ProvisioningSpec{
				Wave: block.WaveSystemDisk,
				DiskSelector: block.DiskSelector{
					Match: celmatch.SystemDisk(),
				},
				PartitionSpec: block.PartitionSpec{
					MinSize:  quirks.New("").PartitionSizes().StateSize(),
					MaxSize:  quirks.New("").PartitionSizes().StateSize(),
					Label:    constants.StatePartitionLabel,
					TypeUUID: partition.LinuxFilesystemData,
				},
				FilesystemSpec: block.FilesystemSpec{
					Type:                   block.FilesystemTypeXFS,
					Label:                  constants.StatePartitionLabel,
					MinAllocationGroupSize: minAllocationGroupSize(extraVolumeConfig.Filesystem()),
				},
			}).
			WithTrim(cfg, extraVolumeConfig).
			WithScrub(cfg, extraVolumeConfig).
			WithLocator(celmatch.VolumePartitionLabelOnSystemDisk(constants.StatePartitionLabel)).
			WithConvertEncryptionConfiguration(encryptionConfig).
			WithFunc(func(spec *block.VolumeConfigSpec) error {
				spec.Encryption.KeySyncDeferred = keySyncDeferred

				return nil
			}).
			Apply(vc.TypedSpec())
	}
}

// promotableVolumeDefinitions are the system volumes that default to a directory under the
// EPHEMERAL volume, but can be placed on a dedicated partition via a VolumeConfig document at
// cluster creation time.
var promotableVolumeDefinitions = []struct {
	ID           string
	Path         string
	Mode         os.FileMode
	UID          int
	GID          int
	Recursive    bool
	SELinuxLabel string
}{
	{
		ID:           constants.EtcdDataVolumeID,
		Path:         constants.EtcdDataPath,
		SELinuxLabel: selabel.EtcdData(),
		Mode:         0o700,
		UID:          constants.EtcdUserID,
		GID:          constants.EtcdUserID,
		Recursive:    true,
	},
	{
		ID:           constants.CRIContainerdVolumeID,
		Path:         constants.CRIContainerdDataPath,
		SELinuxLabel: selabel.ContainerdState(),
		Mode:         0o000,
	},
	{
		ID:           constants.KubeletDataVolumeID,
		Path:         constants.KubeletDataPath,
		SELinuxLabel: selabel.KubeletState(),
		Mode:         0o700,
	},
	{
		ID:           constants.LogVolumeID,
		Path:         constants.LogMountPoint,
		SELinuxLabel: selabel.VarLog(),
		Mode:         0o755,
	},
}

// GetPromotableSystemVolumesTransformer returns the transformer for the promotable system volumes
// (ETCD, CRI, KUBELET, LOG).
//
// By default each is provisioned as a directory under the EPHEMERAL volume (identical to the
// legacy behavior). If a matching VolumeConfig with provisioning is present, the volume is instead
// provisioned as a dedicated partition mounted at the same path.
//
// The chosen backing (directory vs. dedicated partition) is fixed at cluster creation: switching an
// already-provisioned node between the two is rejected by VolumeConfig.RuntimeValidate, so this
// transformer never has to migrate existing volume data.
func GetPromotableSystemVolumesTransformer(inContainer bool) volumeConfigTransformer {
	return func(cfg configconfig.Config) ([]VolumeResource, error) {
		// skip if no config
		if cfg == nil || cfg.Machine() == nil {
			return nil, nil
		}

		resources := make([]VolumeResource, 0, len(promotableVolumeDefinitions))

		for _, volume := range promotableVolumeDefinitions {
			// the mount spec is the same whether the volume is a directory or a partition: it is
			// always mounted at `volume.Path`, under its parent directory volume (e.g. /var/lib).
			parentID := filepath.Dir(volume.Path)
			// the /var mount point is provided by the EPHEMERAL volume, whose ID is not "/var".
			if parentID == constants.EphemeralMountPoint {
				parentID = constants.EphemeralPartitionLabel
			}

			mountSpec := block.MountSpec{
				TargetPath:       filepath.Base(volume.Path),
				ParentID:         parentID,
				SelinuxLabel:     volume.SELinuxLabel,
				FileMode:         volume.Mode,
				UID:              volume.UID,
				GID:              volume.GID,
				RecursiveRelabel: volume.Recursive,
			}

			extraVolumeConfig, _ := cfg.Volumes().ByName(volume.ID)

			var builder *Builder

			if inContainer || !blockcfg.ProvisioningRequested(extraVolumeConfig.Provisioning()) {
				// default: directory under EPHEMERAL (partitions cannot be provisioned in a container)
				builder = NewBuilder().
					WithType(block.VolumeTypeDirectory).
					WithMount(mountSpec)
			} else {
				// placed on a dedicated partition
				provisioning := extraVolumeConfig.Provisioning()

				// A dedicated partition has its own mount, so honor the configured mount.secure.
				// ETCD and LOG remain noexec, while CRI and KUBELET host executables.
				mountSpec.Secure = extraVolumeConfig.Mount().Secure()
				mountSpec.NoExec = extraVolumeConfig.Mount().Secure() && (volume.ID == constants.EtcdDataVolumeID || volume.ID == constants.LogVolumeID)

				builder = NewBuilder().
					WithType(block.VolumeTypePartition).
					WithProvisioning(block.ProvisioningSpec{
						Wave: block.WaveSystemDisk,
						DiskSelector: block.DiskSelector{
							Match: provisioning.DiskSelector().ValueOr(celmatch.SystemDisk()),
						},
						PartitionSpec: block.PartitionSpec{
							MinSize:         provisioning.MinSize().ValueOr(quirks.New("").PartitionSizes().EphemeralMinSize()),
							MaxSize:         provisioning.MaxSize().ValueOrZero(),
							RelativeMaxSize: provisioning.RelativeMaxSize().ValueOrZero(),
							NegativeMaxSize: provisioning.MaxSizeNegative(),
							Grow:            provisioning.Grow().ValueOr(false),
							Label:           volume.ID,
							TypeUUID:        partition.LinuxFilesystemData,
						},
						FilesystemSpec: block.FilesystemSpec{
							Type:                   block.FilesystemTypeXFS,
							Label:                  volume.ID,
							MinAllocationGroupSize: minAllocationGroupSize(extraVolumeConfig.Filesystem()),
						},
					}).
					WithMount(mountSpec).
					WithLocator(celmatch.VolumePartitionLabel(volume.ID)).
					WithTrim(cfg, extraVolumeConfig).
					WithConvertEncryptionConfiguration(extraVolumeConfig.Encryption())
			}

			resources = append(resources, VolumeResource{
				VolumeID:      volume.ID,
				Label:         block.SystemVolumeLabel,
				TransformFunc: builder.WriterFunc(),
			})
		}

		return resources, nil
	}
}

var standardVolumeDefinitions = []struct {
	ID           string
	Path         string
	Mode         os.FileMode
	UID          int
	GID          int
	Recursive    bool
	SELinuxLabel string
}{
	// /var/log itself is a promotable system volume (LOG), handled by
	// GetPromotableSystemVolumesTransformer; only its child directories are created here.
	{
		Path:         "/var/log/audit",
		Mode:         0o700,
		SELinuxLabel: selabel.AuditLog(),
	},
	{
		Path:         constants.KubernetesAuditLogDir,
		Mode:         0o700,
		UID:          constants.KubernetesAPIServerRunUser,
		GID:          constants.KubernetesAPIServerRunGroup,
		Recursive:    true,
		SELinuxLabel: selabel.KubeLog(),
	},
	{
		Path:         "/var/log/containers",
		Mode:         0o755,
		SELinuxLabel: selabel.ContainersLog(),
	},
	{
		Path:         "/var/log/pods",
		Mode:         0o755,
		SELinuxLabel: selabel.PodsLog(),
	},
	// /var/lib
	{
		Path:         "/var/lib",
		Mode:         0o700,
		SELinuxLabel: selabel.Ephemeral(),
	},
	// ETCD, CRI (containerd), KUBELET and LOG (/var/log) are "promotable" system volumes: by
	// default they are directories under EPHEMERAL, but they can be promoted to a dedicated
	// partition via a VolumeConfig document. They are handled by GetPromotableSystemVolumesTransformer.
	{
		Path:         "/var/lib/cni",
		Mode:         0o700,
		Recursive:    true,
		SELinuxLabel: selabel.CNIState(),
	},
	{
		Path:         "/var/lib/kubelet/seccomp",
		Mode:         0o700,
		SELinuxLabel: selabel.SeccompProfile(),
	},
	{
		Path:         constants.SeccompProfilesDirectory,
		Mode:         0o700,
		Recursive:    true,
		SELinuxLabel: selabel.SeccompProfile(),
	},
	// /var/mnt
	{
		Path:         constants.UserVolumeMountPoint,
		Mode:         0o755,
		SELinuxLabel: selabel.Ephemeral(),
	},
	// /var/run
	{
		Path:         "/var/run/lock",
		Mode:         0o755,
		SELinuxLabel: selabel.VarLock(),
	},
}

// StandardDirectoryVolumesTransformer is the transformer for standard directory volumes,
// including the /var/run symlink.
func StandardDirectoryVolumesTransformer(cfg configconfig.Config) ([]VolumeResource, error) {
	// skip if no config
	if cfg == nil || cfg.Machine() == nil {
		return nil, nil
	}

	resources := []VolumeResource{
		// /var/run symlink
		{
			VolumeID: "/var/run",
			Label:    block.SystemVolumeLabel,
			TransformFunc: NewBuilder().
				WithType(block.VolumeTypeSymlink).
				WithSymlink(block.SymlinkProvisioningSpec{
					SymlinkTargetPath: "/run",
					Force:             true,
				}).
				WithMount(block.MountSpec{
					TargetPath: "/var/run",
				}).
				WriterFunc(),
		},
	}

	parentIDs := map[string]string{
		"/var":     constants.EphemeralPartitionLabel,
		"/var/run": "/var/run",
		// promotable system volumes are created by GetPromotableSystemVolumesTransformer, but
		// their child directories (e.g. /var/lib/kubelet/seccomp) are created here, so their
		// volume IDs must be known to resolve the parent mount.
		constants.EtcdDataPath:          constants.EtcdDataVolumeID,
		constants.CRIContainerdDataPath: constants.CRIContainerdVolumeID,
		constants.KubeletDataPath:       constants.KubeletDataVolumeID,
		constants.LogMountPoint:         constants.LogVolumeID,
	}

	for _, volume := range standardVolumeDefinitions {
		parentDir := filepath.Dir(volume.Path)
		targetDir := filepath.Base(volume.Path)

		parentID, ok := parentIDs[parentDir]
		if !ok {
			return nil, fmt.Errorf("unknown parent directory volume %q for %q", parentDir, volume.Path)
		}

		volumeID := volume.Path
		if volume.ID != "" {
			volumeID = volume.ID
		}

		resources = append(resources, VolumeResource{
			VolumeID: volumeID,
			Label:    block.SystemVolumeLabel,
			TransformFunc: NewBuilder().
				WithType(block.VolumeTypeDirectory).
				WithMount(block.MountSpec{
					TargetPath:       targetDir,
					ParentID:         parentID,
					SelinuxLabel:     volume.SELinuxLabel,
					FileMode:         volume.Mode,
					UID:              volume.UID,
					GID:              volume.GID,
					RecursiveRelabel: volume.Recursive,
				}).WriterFunc(),
		})

		parentIDs[volume.Path] = volumeID
	}

	return resources, nil
}
