// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_api

package api

import (
	"context"
	"fmt"
	"io/fs"
	"math/rand"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/google/uuid"
	"github.com/siderolabs/gen/xslices"
	"github.com/stretchr/testify/assert"
	"go.yaml.in/yaml/v4"

	"github.com/siderolabs/talos/cmd/talosctl/pkg/talos/helpers"
	"github.com/siderolabs/talos/internal/integration/base"
	machineapi "github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/api/storage"
	"github.com/siderolabs/talos/pkg/machinery/cel"
	"github.com/siderolabs/talos/pkg/machinery/cel/celenv"
	"github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/configpatcher"
	"github.com/siderolabs/talos/pkg/machinery/config/container"
	"github.com/siderolabs/talos/pkg/machinery/config/machine"
	blockcfg "github.com/siderolabs/talos/pkg/machinery/config/types/block"
	cricfg "github.com/siderolabs/talos/pkg/machinery/config/types/cri"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	crires "github.com/siderolabs/talos/pkg/machinery/resources/cri"
	filesres "github.com/siderolabs/talos/pkg/machinery/resources/files"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

// VolumesSuite ...
type VolumesSuite struct {
	base.K8sSuite

	ctx       context.Context //nolint:containedctx
	ctxCancel context.CancelFunc
}

// SuiteName ...
func (suite *VolumesSuite) SuiteName() string {
	return "api.VolumesSuite"
}

// SetupTest ...
func (suite *VolumesSuite) SetupTest() {
	if !suite.Capabilities().SupportsVolumes {
		suite.T().Skip("cluster doesn't support volumes")
	}

	suite.ctx, suite.ctxCancel = context.WithTimeout(context.Background(), 2*time.Minute)
}

// TearDownTest ...
func (suite *VolumesSuite) TearDownTest() {
	if suite.ctxCancel != nil {
		suite.ctxCancel()
	}
}

// TestDiscoveredVolumes verifies that standard Talos partitions are discovered.
func (suite *VolumesSuite) TestDiscoveredVolumes() {
	for _, node := range suite.DiscoverNodeInternalIPs(suite.ctx) {
		suite.Run(node, func() {
			suite.testDiscoveredVolumes(node)
		})
	}
}

func (suite *VolumesSuite) testDiscoveredVolumes(node string) {
	ctx := client.WithNode(suite.ctx, node)

	volumes, err := safe.StateListAll[*block.DiscoveredVolume](ctx, suite.Client.State())
	suite.Require().NoError(err)

	expectedVolumes := map[string]struct {
		Names []string
	}{
		"META": {
			Names: []string{"talosmeta", ""}, // if META was never written, it will not be detected
		},
		"STATE": {
			Names: []string{"xfs"},
		},
		"EPHEMERAL": {
			Names: []string{"xfs"},
		},
	}

	for dv := range volumes.All() {
		suite.T().Logf("volume: %s %s %s %s", dv.Metadata().ID(), dv.TypedSpec().Name, dv.TypedSpec().PartitionLabel, dv.TypedSpec().Label)

		if dv.TypedSpec().Parent != "" {
			// partitions should always have an offset, even the first one
			suite.Assert().NotZero(dv.TypedSpec().Offset, "volume %s has a parent %s but no offset", dv.Metadata().ID(), dv.TypedSpec().Parent)
		}

		partitionLabel := dv.TypedSpec().PartitionLabel
		filesystemLabel := dv.TypedSpec().Label

		// this is encrypted partition, skip it, we should see another device with the actual filesystem
		if dv.TypedSpec().Name == "luks" {
			continue
		}

		// match either by partition or filesystem label
		id := partitionLabel

		expected, ok := expectedVolumes[id]
		if !ok {
			id = filesystemLabel

			expected, ok = expectedVolumes[id]

			if !ok {
				continue
			}
		}

		suite.Assert().Contains(expected.Names, dv.TypedSpec().Name, "node: %s", node)

		delete(expectedVolumes, id)
	}

	suite.Assert().Empty(expectedVolumes, "node: ", node)

	if suite.T().Failed() {
		suite.DumpLogs(suite.ctx, node, "controller-runtime", "block.")
	}
}

// TestSystemDisk verifies that Talos system disk is discovered.
func (suite *VolumesSuite) TestSystemDisk() {
	for _, node := range suite.DiscoverNodeInternalIPs(suite.ctx) {
		suite.Run(node, func() {
			ctx := client.WithNode(suite.ctx, node)

			systemDisk, err := safe.StateGetByID[*block.SystemDisk](ctx, suite.Client.State(), block.SystemDiskID)
			suite.Require().NoError(err)

			suite.Assert().NotEmpty(systemDisk.TypedSpec().DiskID)

			suite.T().Logf("system disk: %s", systemDisk.TypedSpec().DiskID)
		})
	}
}

// TestDisks verifies that Talos discovers disks.
func (suite *VolumesSuite) TestDisks() {
	for _, node := range suite.DiscoverNodeInternalIPs(suite.ctx) {
		suite.Run(node, func() {
			ctx := client.WithNode(suite.ctx, node)

			disks, err := safe.StateListAll[*block.Disk](ctx, suite.Client.State())
			suite.Require().NoError(err)

			// there should be at least two disks - loop0 for Talos squashfs and a system disk
			suite.Assert().Greater(disks.Len(), 1)

			var diskNames []string

			for disk := range disks.All() {
				if disk.TypedSpec().Readonly {
					continue
				}

				if !disk.TypedSpec().CDROM {
					suite.Assert().NotEmpty(disk.TypedSpec().Size, "disk: %s", disk.Metadata().ID())
				}

				suite.Assert().NotEmpty(disk.TypedSpec().Symlinks, "disk: %s", disk.Metadata().ID())
				suite.Assert().NotEmpty(disk.TypedSpec().IOSize, "disk: %s", disk.Metadata().ID())
				suite.Assert().NotEmpty(disk.TypedSpec().SectorSize, "disk: %s", disk.Metadata().ID())

				if suite.Cluster != nil {
					// running on our own provider, transport should be always detected
					switch {
					case strings.HasPrefix(disk.Metadata().ID(), "dm-"):
						// device-mapper disks report a "dm" transport
						suite.Assert().Equal("dm", disk.TypedSpec().Transport, "disk: %s", disk.Metadata().ID())
					case disk.TypedSpec().BusPath == "/virtual":
						suite.Assert().Empty(disk.TypedSpec().Transport, "disk: %s", disk.Metadata().ID())
					default:
						suite.Assert().NotEmpty(disk.TypedSpec().Transport, "disk: %s", disk.Metadata().ID())
					}
				}

				if strings.HasPrefix(disk.Metadata().ID(), "dm-") {
					// devicemapper disks should have secondaries
					suite.Assert().NotEmpty(disk.TypedSpec().SecondaryDisks, "disk: %s", disk.Metadata().ID())

					suite.T().Logf("disk: %s secondaries: %v", disk.Metadata().ID(), disk.TypedSpec().SecondaryDisks)
				}

				diskNames = append(diskNames, disk.Metadata().ID())
			}

			suite.T().Logf("disks: %v", diskNames)
		})
	}
}

// TestSymlinks that Talos can update disk symlinks on the fly.
func (suite *VolumesSuite) TestSymlinks() {
	if suite.SelinuxEnforcing {
		suite.T().Skip("skipping tests with nsenter in SELinux enforcing mode")
	}

	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	k8sNode, err := suite.GetK8sNodeByInternalIP(suite.ctx, node)
	suite.Require().NoError(err)

	nodeName := k8sNode.Name

	userDisks := suite.UserDisks(suite.ctx, node)

	if len(userDisks) < 1 {
		suite.T().Skipf("skipping test, not enough user disks available on node %s/%s: %q", node, nodeName, userDisks)
	}

	userDisk := userDisks[0]
	userDiskName := filepath.Base(userDisk)

	suite.T().Logf("performing a symlink test %s on %s/%s with disk %s", userDisk, node, nodeName, userDiskName)

	podDef, err := suite.NewPrivilegedPod("xfs-format")
	suite.Require().NoError(err)

	podDef = podDef.WithNodeName(nodeName)

	suite.Require().NoError(podDef.Create(suite.ctx, 5*time.Minute))

	defer podDef.Delete(suite.ctx) //nolint:errcheck

	fsUUID := uuid.New().String()

	_, _, err = podDef.Exec(
		suite.ctx,
		fmt.Sprintf("nsenter --mount=/proc/1/ns/mnt -- mkfs.xfs -m uuid=%s %s", fsUUID, userDisk),
	)
	suite.Require().NoError(err)

	expectedSymlink := "/dev/disk/by-uuid/" + fsUUID

	// Talos should report a symlink to the disk via FS UUID
	_, err = suite.Client.State().WatchFor(
		client.WithNode(suite.ctx, node), block.NewDisk(block.NamespaceName, userDiskName).Metadata(),
		state.WithCondition(func(r resource.Resource) (bool, error) {
			disk, ok := r.(*block.Disk)
			if !ok {
				return false, fmt.Errorf("unexpected resource type: %T", r)
			}

			return slices.Index(disk.TypedSpec().Symlinks, expectedSymlink) != -1, nil
		}),
	)
	suite.Require().NoError(err)

	suite.T().Logf("wiping user disk %s on %s/%s", userDisk, node, nodeName)

	suite.Require().NoError(suite.Client.BlockDeviceWipe(client.WithNode(suite.ctx, node), &storage.BlockDeviceWipeRequest{
		Devices: []*storage.BlockDeviceWipeDescriptor{
			{
				Device: userDiskName,
				Method: storage.BlockDeviceWipeDescriptor_FAST,
			},
		},
	}))

	// Talos should remove a symlink to the disk
	_, err = suite.Client.State().WatchFor(
		client.WithNode(suite.ctx, node), block.NewDisk(block.NamespaceName, userDiskName).Metadata(),
		state.WithCondition(func(r resource.Resource) (bool, error) {
			disk, ok := r.(*block.Disk)
			if !ok {
				return false, fmt.Errorf("unexpected resource type: %T", r)
			}

			return slices.Index(disk.TypedSpec().Symlinks, expectedSymlink) == -1, nil
		}),
	)
	suite.Require().NoError(err)
}

// TestUserVolumesStatus verifies that existing user volumes were provisioned successfully.
func (suite *VolumesSuite) TestUserVolumesStatus() {
	for _, node := range suite.DiscoverNodeInternalIPs(suite.ctx) {
		suite.Run(node, func() {
			ctx := client.WithNode(suite.ctx, node)

			userVolumeIDs := rtestutils.ResourceIDs[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), state.WithLabelQuery(resource.LabelExists(block.UserVolumeLabel)))

			// check that the volumes are ready
			rtestutils.AssertResources(
				ctx, suite.T(), suite.Client.State(),
				userVolumeIDs,
				func(vs *block.VolumeStatus, asrt *assert.Assertions) {
					asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
				},
			)

			if len(userVolumeIDs) > 0 {
				suite.T().Logf("found %d user volumes", len(userVolumeIDs))
			}

			// check that the volumes are mounted
			rtestutils.AssertResources(
				ctx, suite.T(), suite.Client.State(),
				userVolumeIDs,
				func(vs *block.MountStatus, _ *assert.Assertions) {},
			)
		})
	}
}

// TestVolumesStatus verifies that all volumes are either ready or missing.
func (suite *VolumesSuite) TestVolumesStatus() {
	for _, node := range suite.DiscoverNodeInternalIPs(suite.ctx) {
		suite.Run(node, func() {
			ctx := client.WithNode(suite.ctx, node)

			rtestutils.AssertAll(
				ctx, suite.T(), suite.Client.State(),
				func(vs *block.VolumeStatus, asrt *assert.Assertions) {
					asrt.Contains([]block.VolumePhase{block.VolumePhaseReady, block.VolumePhaseMissing}, vs.TypedSpec().Phase)
				},
			)
		})
	}
}

// TestUserVolumesPartition performs a series of operations on user volumes: creating, destroying, verifying, etc.
//
//nolint:gocyclo
func (suite *VolumesSuite) TestUserVolumesPartition() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	k8sNode, err := suite.GetK8sNodeByInternalIP(suite.ctx, node)
	suite.Require().NoError(err)

	nodeName := k8sNode.Name

	userDisks := suite.UserDisks(suite.ctx, node)

	if len(userDisks) < 1 {
		suite.T().Skipf("skipping test, not enough user disks available on node %s/%s: %q", node, nodeName, userDisks)
	}

	suite.T().Logf("verifying user volumes on node %s/%s with disk %s", node, nodeName, userDisks[0])

	ctx := client.WithNode(suite.ctx, node)

	disk, err := safe.StateGetByID[*block.Disk](ctx, suite.Client.State(), filepath.Base(userDisks[0]))
	suite.Require().NoError(err)

	volumeName := fmt.Sprintf("%04x", rand.Int31()) + "-"

	const numVolumes = 3

	volumeIDs := make([]string, numVolumes)

	for i := range numVolumes {
		volumeIDs[i] = volumeName + strconv.Itoa(i)
	}

	userVolumeIDs := xslices.Map(volumeIDs, func(volumeID string) string { return constants.UserVolumePrefix + volumeID })

	configDocs := xslices.Map(volumeIDs[:1], func(volumeID string) any {
		doc := blockcfg.NewUserVolumeConfigV1Alpha1()
		doc.MetaName = volumeID
		doc.ProvisioningSpec.DiskSelectorSpec.Match = cel.MustExpression(
			cel.ParseBooleanExpression(fmt.Sprintf("'%s' in disk.symlinks", disk.TypedSpec().Symlinks[0]), celenv.DiskLocator()),
		)
		doc.ProvisioningSpec.ProvisioningMinSize = blockcfg.MustByteSize("100MiB")
		doc.ProvisioningSpec.ProvisioningMaxSize = blockcfg.MustSize("1GiB")

		return doc
	})

	configDocs = append(configDocs, xslices.Map(volumeIDs[1:2], func(volumeID string) any {
		doc := blockcfg.NewUserVolumeConfigV1Alpha1()
		doc.MetaName = volumeID
		doc.ProvisioningSpec.DiskSelectorSpec.Match = cel.MustExpression(
			cel.ParseBooleanExpression(fmt.Sprintf("'%s' in disk.symlinks", disk.TypedSpec().Symlinks[0]), celenv.DiskLocator()),
		)
		doc.ProvisioningSpec.ProvisioningMinSize = blockcfg.MustByteSize("100MiB")
		doc.ProvisioningSpec.ProvisioningMaxSize = blockcfg.MustSize("-60%")

		doc.TrimSpec = &blockcfg.TrimConfig{
			TrimInterval: time.Hour,
		}

		return doc
	})...)

	configDocs = append(configDocs, xslices.Map(volumeIDs[2:], func(volumeID string) any {
		doc := blockcfg.NewUserVolumeConfigV1Alpha1()
		doc.MetaName = volumeID
		doc.ProvisioningSpec.DiskSelectorSpec.Match = cel.MustExpression(
			cel.ParseBooleanExpression(fmt.Sprintf("'%s' in disk.symlinks", disk.TypedSpec().Symlinks[0]), celenv.DiskLocator()),
		)
		doc.ProvisioningSpec.ProvisioningMinSize = blockcfg.MustByteSize("100MiB")
		doc.ProvisioningSpec.ProvisioningMaxSize = blockcfg.MustSize("20%")

		doc.TrimSpec = &blockcfg.TrimConfig{
			TrimEnabled: new(false),
		}

		return doc
	})...)

	suite.Require().Equal(len(configDocs), len(volumeIDs))

	// create user volumes
	suite.PatchMachineConfig(ctx, configDocs...)

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	// check that the volumes are mounted
	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(vs *block.MountStatus, _ *assert.Assertions) {})

	// the volumes have a bit different trim settings, let's verify that the trim schedule is updated accordingly
	//
	// the third volume has trim disabled, so it should not have a schedule at all
	//
	// first, verify if default trim interval is enabled
	testCfg, err := suite.ReadConfigFromNode(ctx)
	suite.Require().NoError(err)

	defaultTrimScheduleEnabled := testCfg.FilesystemTrimConfig() != nil

	userVolumesWithTrimSchedule := userVolumeIDs[:1]
	if !defaultTrimScheduleEnabled {
		// if the default schedule is not enabled, the volume 0 will not get a trim schedule
		userVolumesWithTrimSchedule = userVolumeIDs[1:2]
	}

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), userVolumesWithTrimSchedule,
		func(vs *block.VolumeTrimSchedule, asrt *assert.Assertions) {
			expectedInterval := constants.DefaultFilesystemTrimInterval

			if vs.Metadata().ID() == userVolumeIDs[1] {
				expectedInterval = time.Hour
			}

			asrt.Equal(expectedInterval, vs.TypedSpec().Interval)
		},
	)

	rtestutils.AssertNoResource[*block.VolumeTrimSchedule](ctx, suite.T(), suite.Client.State(), userVolumeIDs[2])

	// create a pod using user volumes
	podDef, err := suite.NewPod("user-volume-test")
	suite.Require().NoError(err)

	// using subdirectory here to test that the hostPath mount is properly propagated into the kubelet
	podDef = podDef.WithNodeName(nodeName).
		WithNamespace("kube-system").
		WithHostVolumeMount(filepath.Join(constants.UserVolumeMountPoint, volumeIDs[0], "data"), "/mnt/data")

	suite.Require().NoError(podDef.Create(suite.ctx, 1*time.Minute))

	_, _, err = podDef.Exec(suite.ctx, "mkdir -p /mnt/data/test")
	suite.Require().NoError(err)

	suite.Require().NoError(podDef.Delete(suite.ctx))

	// verify that directory exists
	expectedPath := filepath.Join(constants.UserVolumeMountPoint, volumeIDs[0], "data", "test")

	stream, err := suite.Client.LS(ctx, &machineapi.ListRequest{
		Root:  expectedPath,
		Types: []machineapi.ListRequest_Type{machineapi.ListRequest_DIRECTORY},
	})

	suite.Require().NoError(err)

	suite.Require().NoError(helpers.ReadGRPCStream(stream, func(info *machineapi.FileInfo, _ string, _ bool) error {
		suite.T().Logf("found %s on node %s", info.Name, node)
		suite.Require().Equal(expectedPath, info.Name, "expected %s to exist", expectedPath)

		return nil
	}))

	// verify that volume labels are set properly
	//
	// discovery runs independently of the volumes becoming ready, so the partitions might not be discovered yet
	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		expectedLabels := xslices.ToSet(userVolumeIDs)

		dvs, err := safe.StateListAll[*block.DiscoveredVolume](ctx, suite.Client.State())
		if !assert.NoError(collect, err) {
			return
		}

		for dv := range dvs.All() {
			delete(expectedLabels, dv.TypedSpec().PartitionLabel)
		}

		assert.Empty(collect, expectedLabels, "expected labels %v to be set on discovered volumes", expectedLabels)
	}, time.Minute, time.Second)

	// test disableAccessTime mount option
	configDocs[0].(*blockcfg.UserVolumeConfigV1Alpha1).MountSpec.MountDisableAccessTime = new(true)
	configDocs[0].(*blockcfg.UserVolumeConfigV1Alpha1).MountSpec.MountSecure = new(false)
	suite.PatchMachineConfig(ctx, configDocs...)

	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), []resource.ID{userVolumeIDs[0]},
		func(vs *block.MountStatus, asrt *assert.Assertions) {
			asrt.False(vs.TypedSpec().Spec.Secure, "expected Secure to be false")
			asrt.True(vs.TypedSpec().Spec.DisableAccessTime, "expected DisableAccessTime to be true")
		})

	// test secure mount option
	configDocs[0].(*blockcfg.UserVolumeConfigV1Alpha1).MountSpec.MountDisableAccessTime = new(false)
	configDocs[0].(*blockcfg.UserVolumeConfigV1Alpha1).MountSpec.MountSecure = new(true)
	suite.PatchMachineConfig(ctx, configDocs...)

	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), []resource.ID{userVolumeIDs[0]},
		func(vs *block.MountStatus, asrt *assert.Assertions) {
			asrt.False(vs.TypedSpec().Spec.DisableAccessTime, "expected DisableAccessTime to be false")
			asrt.True(vs.TypedSpec().Spec.Secure, "expected Secure to be true")
		})

	// now, remove one of the volumes, wipe the partition and re-create the volume
	vs, err := safe.ReaderGetByID[*block.VolumeStatus](ctx, suite.Client.State(), userVolumeIDs[0])
	suite.Require().NoError(err)

	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, volumeIDs[0])

	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), userVolumeIDs[0])

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		// a little retry loop, as the device might be considered busy for a little while after unmounting
		asrt := assert.New(collect)

		asrt.NoError(suite.Client.BlockDeviceWipe(ctx, &storage.BlockDeviceWipeRequest{
			Devices: []*storage.BlockDeviceWipeDescriptor{
				{
					Device:        filepath.Base(vs.TypedSpec().Location),
					Method:        storage.BlockDeviceWipeDescriptor_FAST,
					DropPartition: true,
				},
			},
		}))
	}, time.Minute, time.Second, "failed to wipe partition %s", vs.TypedSpec().Location)

	// wait for the discovered volume to disappear
	rtestutils.AssertNoResource[*block.DiscoveredVolume](ctx, suite.T(), suite.Client.State(), filepath.Base(vs.TypedSpec().Location))

	// re-create the volume with project quota support
	configDocs[0].(*blockcfg.UserVolumeConfigV1Alpha1).FilesystemSpec.ProjectQuotaSupportConfig = new(true)
	suite.PatchMachineConfig(ctx, configDocs[0])

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(vs *block.MountStatus, asrt *assert.Assertions) {
			if vs.Metadata().ID() == userVolumeIDs[0] {
				// check that the project quota support is enabled
				asrt.True(vs.TypedSpec().ProjectQuotaSupport, "project quota support should be enabled for %s", vs.Metadata().ID())
			} else {
				// check that the project quota support is disabled
				asrt.False(vs.TypedSpec().ProjectQuotaSupport, "project quota support should be disabled for %s", vs.Metadata().ID())
			}
		})

	// clean up
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, volumeIDs...)

	for _, userVolumeID := range userVolumeIDs {
		rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), userVolumeID)
	}

	// verify that the mount points were removed after unmount
	stream, err = suite.Client.LS(ctx, &machineapi.ListRequest{
		Root:  constants.UserVolumeMountPoint,
		Types: []machineapi.ListRequest_Type{machineapi.ListRequest_DIRECTORY},
	})
	suite.Require().NoError(err)

	suite.Require().NoError(helpers.ReadGRPCStream(stream, func(info *machineapi.FileInfo, _ string, _ bool) error {
		suite.Assert().NotContains(volumeIDs, info.RelativeName, "expected mount point %s to be removed", info.Name)

		return nil
	}))

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		// a little retry loop, as the device might be considered busy for a little while after unmounting
		asrt := assert.New(collect)

		asrt.NoError(suite.Client.BlockDeviceWipe(ctx, &storage.BlockDeviceWipeRequest{
			Devices: []*storage.BlockDeviceWipeDescriptor{
				{
					Device: filepath.Base(userDisks[0]),
					Method: storage.BlockDeviceWipeDescriptor_FAST,
				},
			},
		}))
	}, time.Minute, time.Second, "failed to wipe disk %s", userDisks[0])

	// wait for the discovered volume reflect wiped status
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), filepath.Base(userDisks[0]),
		func(dv *block.DiscoveredVolume, asrt *assert.Assertions) {
			asrt.Empty(dv.TypedSpec().Name, "expected discovered volume %s to be wiped", dv.Metadata().ID())
		})
}

// TestPromoteSystemVolumeRejected verifies that attempting to promote a promotable system volume
// (ETCD/CRI/KUBELET/LOG) from a directory to a dedicated partition on an already-running node is
// rejected by config validation. The backing of these volumes is fixed at cluster creation.
func (suite *VolumesSuite) TestPromoteSystemVolumeRejected() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	ctx := client.WithNode(suite.ctx, node)

	userDisks := suite.UserDisks(suite.ctx, node)

	if len(userDisks) < 1 {
		suite.T().Skipf("skipping test, not enough user disks available on node %s: %q", node, userDisks)
	}

	disk, err := safe.StateGetByID[*block.Disk](ctx, suite.Client.State(), filepath.Base(userDisks[0]))
	suite.Require().NoError(err)

	cfg, err := suite.ReadConfigFromNode(ctx)
	suite.Require().NoError(err)

	// Exercise every promotable system volume (ETCD/CRI/KUBELET/LOG). Which ones default to a
	// directory under EPHEMERAL vs. a dedicated partition depends on the node's config patches, so
	// only the directory-backed ones are candidates for a (rejected) promotion here.
	for _, volumeID := range config.PromotableSystemVolumeNames {
		suite.Run(volumeID, func() {
			// Only a directory-backed volume can be (attempted to be) promoted; skip the ones that
			// are already dedicated partitions.
			vs, err := safe.ReaderGetByID[*block.VolumeStatus](ctx, suite.Client.State(), volumeID)
			suite.Require().NoError(err)

			if vs.TypedSpec().Type != block.VolumeTypeDirectory {
				suite.T().Skipf("skipping, %s is not a directory on node %s", volumeID, node)
			}

			suite.T().Logf("attempting to promote %s volume on node %s with disk %s (expected to be rejected)", volumeID, node, userDisks[0])

			doc := blockcfg.NewVolumeConfigV1Alpha1()
			doc.MetaName = volumeID
			doc.ProvisioningSpec.DiskSelectorSpec.Match = cel.MustExpression(
				cel.ParseBooleanExpression(fmt.Sprintf("'%s' in disk.symlinks", disk.TypedSpec().Symlinks[0]), celenv.DiskLocator()),
			)
			doc.ProvisioningSpec.ProvisioningMinSize = blockcfg.MustByteSize("100MiB")
			doc.ProvisioningSpec.ProvisioningMaxSize = blockcfg.MustSize("2GiB")

			docBytes, err := yaml.Marshal(doc)
			suite.Require().NoError(err)

			patch, err := configpatcher.LoadPatch(docBytes)
			suite.Require().NoError(err)

			patchedOut, err := configpatcher.Apply(configpatcher.WithConfig(cfg), []configpatcher.Patch{patch})
			suite.Require().NoError(err)

			patchedCfg, err := patchedOut.Config()
			suite.Require().NoError(err)

			cfgBytes, err := patchedCfg.Bytes()
			suite.Require().NoError(err)

			_, err = suite.Client.ApplyConfiguration(ctx, &machineapi.ApplyConfigurationRequest{
				Data: cfgBytes,
				Mode: machineapi.ApplyConfigurationRequest_AUTO,
			})
			suite.Require().Error(err, "promoting a system volume on a running node must be rejected")
			suite.Require().Contains(err.Error(), "cannot be changed after creation",
				"rejection error must reference the create-only constraint")

			// The volume must still be a directory: the config was rejected, nothing changed.
			vs, err = safe.ReaderGetByID[*block.VolumeStatus](ctx, suite.Client.State(), volumeID)
			suite.Require().NoError(err)
			suite.Require().Equal(block.VolumeTypeDirectory, vs.TypedSpec().Type,
				"%s must remain a directory after the rejected apply", volumeID)
		})
	}
}

// TestDemoteSystemVolumeRejected verifies that attempting to demote a promotable system volume
// (ETCD/CRI/KUBELET/LOG) from a dedicated partition back to a directory on an already-running node
// is rejected by config validation. The backing of these volumes is fixed at cluster creation.
//
// On the QEMU integration cluster the control plane nodes provision these volumes as dedicated
// partitions (via hack/test/patches/dedicated-system-volumes-controlplane.yaml), so a control plane
// node is used.
func (suite *VolumesSuite) TestDemoteSystemVolumeRejected() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeControlPlane)

	ctx := client.WithNode(suite.ctx, node)

	cfg, err := suite.ReadConfigFromNode(ctx)
	suite.Require().NoError(err)

	// Exercise every promotable system volume (ETCD/CRI/KUBELET/LOG) provisioned as a dedicated
	// partition on the control plane.
	for _, volumeID := range config.PromotableSystemVolumeNames {
		suite.Run(volumeID, func() {
			// Verify the volume is currently a dedicated partition (the control plane default in this cluster).
			vs, err := safe.ReaderGetByID[*block.VolumeStatus](ctx, suite.Client.State(), volumeID)
			suite.Require().NoError(err)

			if vs.TypedSpec().Type != block.VolumeTypePartition {
				suite.T().Skipf("skipping, %s is not a dedicated partition on node %s", volumeID, node)
			}

			// Removing the VolumeConfig document requests the volume to revert to a directory, which
			// is a forbidden migration off a dedicated partition.
			remaining := xslices.Filter(cfg.Documents(), func(doc config.Document) bool {
				if doc.Kind() != blockcfg.VolumeConfigKind {
					return true
				}

				namedDoc, ok := doc.(config.NamedDocument)

				return !ok || namedDoc.Name() != volumeID
			})

			if len(remaining) == len(cfg.Documents()) {
				suite.T().Skipf("skipping, no %s VolumeConfig document present on node %s", volumeID, node)
			}

			suite.T().Logf("attempting to demote %s volume on node %s by removing its VolumeConfig (expected to be rejected)", volumeID, node)

			ctr, err := container.New(remaining...)
			suite.Require().NoError(err)

			cfgBytes, err := ctr.Bytes()
			suite.Require().NoError(err)

			_, err = suite.Client.ApplyConfiguration(ctx, &machineapi.ApplyConfigurationRequest{
				Data: cfgBytes,
				Mode: machineapi.ApplyConfigurationRequest_AUTO,
			})
			suite.Require().Error(err, "demoting a system volume on a running node must be rejected")
			suite.Require().Contains(err.Error(), "cannot be removed",
				"rejection error must reference the create-only constraint")

			// The volume must still be a partition: the config was rejected, nothing changed.
			vs, err = safe.ReaderGetByID[*block.VolumeStatus](ctx, suite.Client.State(), volumeID)
			suite.Require().NoError(err)
			suite.Require().Equal(block.VolumeTypePartition, vs.TypedSpec().Type,
				"%s must remain a dedicated partition after the rejected apply", volumeID)
		})
	}
}

// TestUserVolumeBTRFS verifies a user volume with BTRFS filesystem.
//
// The test only runs if the btrfs extension is loaded.
func (suite *VolumesSuite) TestUserVolumeBTRFS() {
	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)
	ctx := client.WithNode(suite.ctx, node)

	extensions, err := safe.StateListAll[*runtime.ExtensionStatus](ctx, suite.Client.State())
	suite.Require().NoError(err)

	extensionFound := false

	for ext := range extensions.All() {
		if ext.TypedSpec().Metadata.Name == "btrfs" {
			extensionFound = true

			break
		}
	}

	if !extensionFound {
		suite.T().Skip("skipping test, btrfs extension is not loaded")
	}

	k8sNode, err := suite.GetK8sNodeByInternalIP(suite.ctx, node)
	suite.Require().NoError(err)

	nodeName := k8sNode.Name

	userDisks := suite.UserDisks(suite.ctx, node)

	if len(userDisks) < 1 {
		suite.T().Skipf("skipping test, not enough user disks available on node %s/%s: %q", node, nodeName, userDisks)
	}

	suite.T().Logf("verifying btrfs user volumes on node %s/%s with disk %s", node, nodeName, userDisks[0])

	loadModuleDoc := map[string]any{
		"machine": map[string]any{
			"kernel": map[string]any{
				"modules": []any{
					map[string]any{
						"name": "btrfs",
					},
				},
			},
		},
	}

	suite.PatchMachineConfig(ctx, loadModuleDoc)

	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), "btrfs", func(*runtime.KernelModuleStatus, *assert.Assertions) {})

	disk, err := safe.StateGetByID[*block.Disk](ctx, suite.Client.State(), filepath.Base(userDisks[0]))
	suite.Require().NoError(err)

	volumeID := fmt.Sprintf("%04x", rand.Int31())
	userVolumeID := constants.UserVolumePrefix + volumeID

	doc := blockcfg.NewUserVolumeConfigV1Alpha1()
	doc.MetaName = volumeID
	doc.ProvisioningSpec.DiskSelectorSpec.Match = cel.MustExpression(
		cel.ParseBooleanExpression(fmt.Sprintf("'%s' in disk.symlinks", disk.TypedSpec().Symlinks[0]), celenv.DiskLocator()),
	)
	doc.ProvisioningSpec.ProvisioningMinSize = blockcfg.MustByteSize("100MiB")
	doc.ProvisioningSpec.ProvisioningMaxSize = blockcfg.MustSize("1GiB")
	doc.FilesystemSpec.FilesystemType = block.FilesystemTypeBtrfs

	// create user volume
	suite.PatchMachineConfig(ctx, doc)

	rtestutils.AssertResource(
		ctx, suite.T(), suite.Client.State(), userVolumeID,
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	// check that the volumes are mounted
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), userVolumeID,
		func(vs *block.MountStatus, _ *assert.Assertions) {})

	// create a pod using user volumes
	podDef, err := suite.NewPod("user-volume-test")
	suite.Require().NoError(err)

	// using subdirectory here to test that the hostPath mount is properly propagated into the kubelet
	podDef = podDef.WithNodeName(nodeName).
		WithNamespace("kube-system").
		WithHostVolumeMount(filepath.Join(constants.UserVolumeMountPoint, volumeID, "data"), "/mnt/data")

	suite.Require().NoError(podDef.Create(suite.ctx, 1*time.Minute))

	_, _, err = podDef.Exec(suite.ctx, "mkdir -p /mnt/data/test")
	suite.Require().NoError(err)

	suite.Require().NoError(podDef.Delete(suite.ctx))

	// verify that directory exists
	expectedPath := filepath.Join(constants.UserVolumeMountPoint, volumeID, "data", "test")

	stream, err := suite.Client.LS(ctx, &machineapi.ListRequest{
		Root:  expectedPath,
		Types: []machineapi.ListRequest_Type{machineapi.ListRequest_DIRECTORY},
	})

	suite.Require().NoError(err)

	suite.Require().NoError(helpers.ReadGRPCStream(stream, func(info *machineapi.FileInfo, _ string, _ bool) error {
		suite.T().Logf("found %s on node %s", info.Name, node)
		suite.Require().Equal(expectedPath, info.Name, "expected %s to exist", expectedPath)

		return nil
	}))

	// verify that volume labels are set properly
	dvs, err := safe.StateListAll[*block.DiscoveredVolume](ctx, suite.Client.State())
	suite.Require().NoError(err)

	found := false
	volumeSize := uint64(0)

	for dv := range dvs.All() {
		if dv.TypedSpec().PartitionLabel == userVolumeID {
			found = true
			volumeSize = dv.TypedSpec().Size

			suite.Assert().Equal("btrfs", dv.TypedSpec().Name, "expected filesystem type to be btrfs for %s", dv.Metadata().ID())
		}
	}

	suite.Require().True(found, "expected to find discovered volume with label %s", userVolumeID)

	// now unmount the volume, set it to grow, re-mount and re-check
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, volumeID)
	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), userVolumeID)

	doc.ProvisioningSpec.ProvisioningMaxSize = blockcfg.Size{}
	doc.ProvisioningSpec.ProvisioningGrow = new(true)
	suite.PatchMachineConfig(ctx, doc)

	rtestutils.AssertResource(
		ctx, suite.T(), suite.Client.State(), userVolumeID,
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
			asrt.Greater(vs.TypedSpec().Size, volumeSize, "volume should grow")
		},
	)

	// check that the volumes are mounted
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), userVolumeID,
		func(vs *block.MountStatus, _ *assert.Assertions) {})

	// clean up
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, volumeID)

	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), userVolumeID)

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		// a little retry loop, as the device might be considered busy for a little while after unmounting
		asrt := assert.New(collect)

		asrt.NoError(suite.Client.BlockDeviceWipe(ctx, &storage.BlockDeviceWipeRequest{
			Devices: []*storage.BlockDeviceWipeDescriptor{
				{
					Device: filepath.Base(userDisks[0]),
					Method: storage.BlockDeviceWipeDescriptor_FAST,
				},
			},
		}))
	}, time.Minute, time.Second, "failed to wipe disk %s", userDisks[0])

	// wait for the discovered volume reflect wiped status
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), filepath.Base(userDisks[0]),
		func(dv *block.DiscoveredVolume, asrt *assert.Assertions) {
			asrt.Empty(dv.TypedSpec().Name, "expected discovered volume %s to be wiped", dv.Metadata().ID())
		})
}

// TestUserVolumesDisk performs a series of operations on user volumes: creating, destroying, verifying, etc.
func (suite *VolumesSuite) TestUserVolumesDisk() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	k8sNode, err := suite.GetK8sNodeByInternalIP(suite.ctx, node)
	suite.Require().NoError(err)

	nodeName := k8sNode.Name

	userDisks := suite.UserDisks(suite.ctx, node)

	if len(userDisks) < 1 {
		suite.T().Skipf("skipping test, not enough user disks available on node %s/%s: %q", node, nodeName, userDisks)
	}

	suite.T().Logf("verifying user volumes on node %s/%s with disk %s", node, nodeName, userDisks[0])

	ctx := client.WithNode(suite.ctx, node)

	disk, err := safe.StateGetByID[*block.Disk](ctx, suite.Client.State(), filepath.Base(userDisks[0]))
	suite.Require().NoError(err)

	volumeName := fmt.Sprintf("%04x", rand.Int31()) + "-"

	const numVolumes = 1

	volumeIDs := make([]string, numVolumes)

	for i := range numVolumes {
		volumeIDs[i] = volumeName + strconv.Itoa(i)
	}

	userVolumeIDs := xslices.Map(volumeIDs, func(volumeID string) string { return constants.UserVolumePrefix + volumeID })

	configDocs := xslices.Map(volumeIDs, func(volumeID string) any {
		doc := blockcfg.NewUserVolumeConfigV1Alpha1()
		doc.MetaName = volumeID
		doc.VolumeType = new(block.VolumeTypeDisk)
		doc.ProvisioningSpec.DiskSelectorSpec.Match = cel.MustExpression(
			cel.ParseBooleanExpression(fmt.Sprintf("'%s' in disk.symlinks", disk.TypedSpec().Symlinks[0]), celenv.DiskLocator()),
		)

		return doc
	})

	// create user volumes
	suite.PatchMachineConfig(ctx, configDocs...)

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	// check that the volumes are mounted
	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(vs *block.MountStatus, _ *assert.Assertions) {})

	// create a pod using user volumes
	podDef, err := suite.NewPod("user-volume-test")
	suite.Require().NoError(err)

	// using subdirectory here to test that the hostPath mount is properly propagated into the kubelet
	podDef = podDef.WithNodeName(nodeName).
		WithNamespace("kube-system").
		WithHostVolumeMount(filepath.Join(constants.UserVolumeMountPoint, volumeIDs[0], "data"), "/mnt/data")

	suite.Require().NoError(podDef.Create(suite.ctx, 1*time.Minute))

	_, _, err = podDef.Exec(suite.ctx, "mkdir -p /mnt/data/test")
	suite.Require().NoError(err)

	suite.Require().NoError(podDef.Delete(suite.ctx))

	// verify that directory exists
	expectedPath := filepath.Join(constants.UserVolumeMountPoint, volumeIDs[0], "data", "test")

	stream, err := suite.Client.LS(ctx, &machineapi.ListRequest{
		Root:  expectedPath,
		Types: []machineapi.ListRequest_Type{machineapi.ListRequest_DIRECTORY},
	})

	suite.Require().NoError(err)

	suite.Require().NoError(helpers.ReadGRPCStream(stream, func(info *machineapi.FileInfo, _ string, _ bool) error {
		suite.T().Logf("found %s on node %s", info.Name, node)
		suite.Require().Equal(expectedPath, info.Name, "expected %s to exist", expectedPath)

		return nil
	}))

	// test disableAccessTime mount option
	configDocs[0].(*blockcfg.UserVolumeConfigV1Alpha1).MountSpec.MountDisableAccessTime = new(true)
	configDocs[0].(*blockcfg.UserVolumeConfigV1Alpha1).MountSpec.MountSecure = new(false)
	suite.PatchMachineConfig(ctx, configDocs...)

	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), []resource.ID{userVolumeIDs[0]},
		func(vs *block.MountStatus, asrt *assert.Assertions) {
			asrt.False(vs.TypedSpec().Spec.Secure, "expected Secure to be false")
			asrt.True(vs.TypedSpec().Spec.DisableAccessTime, "expected DisableAccessTime to be true")
		})

	// test secure mount option
	configDocs[0].(*blockcfg.UserVolumeConfigV1Alpha1).MountSpec.MountDisableAccessTime = new(false)
	configDocs[0].(*blockcfg.UserVolumeConfigV1Alpha1).MountSpec.MountSecure = new(true)
	suite.PatchMachineConfig(ctx, configDocs...)

	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), []resource.ID{userVolumeIDs[0]},
		func(vs *block.MountStatus, asrt *assert.Assertions) {
			asrt.False(vs.TypedSpec().Spec.DisableAccessTime, "expected DisableAccessTime to be false")
			asrt.True(vs.TypedSpec().Spec.Secure, "expected Secure to be true")
		})

	// now, remove one of the volumes, wipe the partition and re-create the volume
	vs, err := safe.ReaderGetByID[*block.VolumeStatus](ctx, suite.Client.State(), userVolumeIDs[0])
	suite.Require().NoError(err)

	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, volumeIDs[0])

	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), userVolumeIDs[0])

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		// a little retry loop, as the device might be considered busy for a little while after unmounting
		asrt := assert.New(collect)

		asrt.NoError(suite.Client.BlockDeviceWipe(ctx, &storage.BlockDeviceWipeRequest{
			Devices: []*storage.BlockDeviceWipeDescriptor{
				{
					Device:        filepath.Base(vs.TypedSpec().Location),
					Method:        storage.BlockDeviceWipeDescriptor_FAST,
					DropPartition: true,
				},
			},
		}))
	}, time.Minute, time.Second, "failed to wipe partition %s", vs.TypedSpec().Location)

	// wait for the discovered volume to lose filesystem
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), filepath.Base(vs.TypedSpec().Location), func(r *block.DiscoveredVolume, asrt *assert.Assertions) {
		asrt.Empty(r.TypedSpec().Name) // no filesystem
	})

	// re-create the volume with project quota support
	configDocs[0].(*blockcfg.UserVolumeConfigV1Alpha1).FilesystemSpec.ProjectQuotaSupportConfig = new(true)
	suite.PatchMachineConfig(ctx, configDocs[0])

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(vs *block.MountStatus, asrt *assert.Assertions) {
			if vs.Metadata().ID() == userVolumeIDs[0] {
				// check that the project quota support is enabled
				asrt.True(vs.TypedSpec().ProjectQuotaSupport, "project quota support should be enabled for %s", vs.Metadata().ID())
			} else {
				// check that the project quota support is disabled
				asrt.False(vs.TypedSpec().ProjectQuotaSupport, "project quota support should be disabled for %s", vs.Metadata().ID())
			}
		})

	// clean up
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, volumeIDs...)

	for _, userVolumeID := range userVolumeIDs {
		rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), userVolumeID)
	}

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		// a little retry loop, as the device might be considered busy for a little while after unmounting
		asrt := assert.New(collect)

		asrt.NoError(suite.Client.BlockDeviceWipe(ctx, &storage.BlockDeviceWipeRequest{
			Devices: []*storage.BlockDeviceWipeDescriptor{
				{
					Device: filepath.Base(userDisks[0]),
					Method: storage.BlockDeviceWipeDescriptor_FAST,
				},
			},
		}))
	}, time.Minute, time.Second, "failed to wipe disk %s", userDisks[0])

	// wait for the discovered volume reflect wiped status
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), filepath.Base(userDisks[0]),
		func(dv *block.DiscoveredVolume, asrt *assert.Assertions) {
			asrt.Empty(dv.TypedSpec().Name, "expected discovered volume %s to be wiped", dv.Metadata().ID())
		})
}

// TestUserVolumesDirectory performs a series of operations on user volumes: creating, destroying, verifying, etc.
func (suite *VolumesSuite) TestUserVolumesDirectory() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	k8sNode, err := suite.GetK8sNodeByInternalIP(suite.ctx, node)
	suite.Require().NoError(err)

	nodeName := k8sNode.Name

	ctx := client.WithNode(suite.ctx, node)

	volumeName := fmt.Sprintf("%04x", rand.Int31()) + "-"

	const numVolumes = 3

	volumeIDs := make([]string, numVolumes)

	for i := range numVolumes {
		volumeIDs[i] = volumeName + strconv.Itoa(i)
	}

	userVolumeIDs := xslices.Map(volumeIDs, func(volumeID string) string { return constants.UserVolumePrefix + volumeID })

	configDocs := xslices.Map(volumeIDs, func(volumeID string) any {
		doc := blockcfg.NewUserVolumeConfigV1Alpha1()
		doc.MetaName = volumeID
		doc.VolumeType = new(block.VolumeTypeDirectory)

		return doc
	})

	// create user volumes
	suite.PatchMachineConfig(ctx, configDocs...)

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	// check that the volumes are mounted
	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(vs *block.MountStatus, _ *assert.Assertions) {})

	// create a pod using user volumes
	podDef, err := suite.NewPod("user-volume-test")
	suite.Require().NoError(err)

	// using subdirectory here to test that the hostPath mount is properly propagated into the kubelet
	podDef = podDef.WithNodeName(nodeName).
		WithNamespace("kube-system").
		WithHostVolumeMount(filepath.Join(constants.UserVolumeMountPoint, volumeIDs[0], "data"), "/mnt/data")

	suite.Require().NoError(podDef.Create(suite.ctx, 1*time.Minute))

	_, _, err = podDef.Exec(suite.ctx, "mkdir -p /mnt/data/test")
	suite.Require().NoError(err)

	suite.Require().NoError(podDef.Delete(suite.ctx))

	// verify that directory exists
	expectedPath := filepath.Join(constants.UserVolumeMountPoint, volumeIDs[0], "data", "test")

	stream, err := suite.Client.LS(ctx, &machineapi.ListRequest{
		Root:  expectedPath,
		Types: []machineapi.ListRequest_Type{machineapi.ListRequest_DIRECTORY},
	})

	suite.Require().NoError(err)

	suite.Require().NoError(helpers.ReadGRPCStream(stream, func(info *machineapi.FileInfo, _ string, _ bool) error {
		suite.T().Logf("found %s on node %s", info.Name, node)
		suite.Require().Equal(expectedPath, info.Name, "expected %s to exist", expectedPath)

		return nil
	}))

	// now, remove one of the volumes and re-create the volume
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, volumeIDs[0])

	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), userVolumeIDs[0])

	// re-create the volume
	suite.PatchMachineConfig(ctx, configDocs[0])

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	// clean up
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, volumeIDs...)

	for _, userVolumeID := range userVolumeIDs {
		rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), userVolumeID)
	}
}

// TestUserVolumesOwnership verifies that the owner, group and mode of the mount point of a user volume follow
// mount.owner, mount.group and mount.mode, and that a change is applied to a mounted volume in place.
func (suite *VolumesSuite) TestUserVolumesOwnership() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)
	ctx := client.WithNode(suite.ctx, node)

	prefix := fmt.Sprintf("%04x", rand.Int31())

	// tmpfs takes the same mount path as disk and partition volumes
	volumeIDs := []string{prefix + "-dir", prefix + "-tmpfs"}
	userVolumeIDs := xslices.Map(volumeIDs, func(volumeID string) string { return constants.UserVolumePrefix + volumeID })

	newDocs := func(owner, group uint32, mode blockcfg.UserVolumeMountMode) []any {
		dirDoc := blockcfg.NewUserVolumeConfigV1Alpha1()
		dirDoc.MetaName = volumeIDs[0]
		dirDoc.VolumeType = new(block.VolumeTypeDirectory)

		tmpfsDoc := blockcfg.NewUserVolumeConfigV1Alpha1()
		tmpfsDoc.MetaName = volumeIDs[1]
		tmpfsDoc.VolumeType = new(block.VolumeTypeTmpfs)
		tmpfsDoc.ProvisioningSpec.ProvisioningMaxSize = blockcfg.MustSize("16MiB")

		for _, doc := range []*blockcfg.UserVolumeConfigV1Alpha1{dirDoc, tmpfsDoc} {
			doc.MountSpec.MountOwner = new(owner)
			doc.MountSpec.MountGroup = new(group)
			doc.MountSpec.MountMode = new(mode)
		}

		return []any{dirDoc, tmpfsDoc}
	}

	assertOwnership := func(uid, gid uint32, mode fs.FileMode) {
		for _, volumeID := range volumeIDs {
			suite.assertMountPointOwnership(ctx, filepath.Join(constants.UserVolumeMountPoint, volumeID), uid, gid, mode)
		}
	}

	suite.PatchMachineConfig(ctx, newDocs(1000, 2000, 0o750)...)

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(*block.MountStatus, *assert.Assertions) {})

	assertOwnership(1000, 2000, 0o750)

	mountStatuses := make(map[resource.ID]time.Time, len(userVolumeIDs))

	for _, userVolumeID := range userVolumeIDs {
		mountStatus, err := safe.ReaderGetByID[*block.MountStatus](ctx, suite.Client.State(), userVolumeID)
		suite.Require().NoError(err)

		mountStatuses[userVolumeID] = mountStatus.Metadata().Created()
	}

	// change the ownership of the mounted volumes, which is applied in place
	suite.PatchMachineConfig(ctx, newDocs(1100, 3000, 0o2770)...)

	assertOwnership(1100, 3000, fs.ModeSetgid|0o770)

	for _, userVolumeID := range userVolumeIDs {
		mountStatus, err := safe.ReaderGetByID[*block.MountStatus](ctx, suite.Client.State(), userVolumeID)
		suite.Require().NoError(err)

		suite.Assert().Equal(mountStatuses[userVolumeID], mountStatus.Metadata().Created(), "volume %s was remounted", userVolumeID)
	}

	// clean up
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, volumeIDs...)

	for _, userVolumeID := range userVolumeIDs {
		rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), userVolumeID)
	}
}

// assertMountPointOwnership waits for the mount point on the node to have the given owner, group and mode.
func (suite *VolumesSuite) assertMountPointOwnership(ctx context.Context, mountPoint string, uid, gid uint32, mode fs.FileMode) {
	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		stream, err := suite.Client.LS(ctx, &machineapi.ListRequest{
			Root:           mountPoint,
			RecursionDepth: 1,
			Types:          []machineapi.ListRequest_Type{machineapi.ListRequest_DIRECTORY},
		})
		if !assert.NoError(collect, err) {
			return
		}

		var found bool

		assert.NoError(collect, helpers.ReadGRPCStream(stream, func(info *machineapi.FileInfo, _ string, _ bool) error {
			if info.Name != mountPoint {
				return nil
			}

			found = true

			assert.Equal(collect, uid, info.Uid, mountPoint)
			assert.Equal(collect, gid, info.Gid, mountPoint)
			assert.Equal(collect, mode, fs.FileMode(info.Mode)&^fs.ModeDir, mountPoint)

			return nil
		}))

		assert.True(collect, found, "expected %s to exist", mountPoint)
	}, time.Minute, time.Second)
}

// TestUserVolumesTmpfs verifies memory-backed user volumes: from the config document through the volume manager
// and the mount controller to a tmpfs mounted on the node, usable from a pod, and unmounted on removal.
func (suite *VolumesSuite) TestUserVolumesTmpfs() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	k8sNode, err := suite.GetK8sNodeByInternalIP(suite.ctx, node)
	suite.Require().NoError(err)

	nodeName := k8sNode.Name

	ctx := client.WithNode(suite.ctx, node)

	prefix := fmt.Sprintf("%04x", rand.Int31())

	// an absolute size, which is reported in the volume status, and a percentage of the memory, which is not
	absVolumeID, pctVolumeID := prefix+"-abs", prefix+"-pct"
	absUserVolumeID, pctUserVolumeID := constants.UserVolumePrefix+absVolumeID, constants.UserVolumePrefix+pctVolumeID

	const absSize = 64 * 1024 * 1024

	newTmpfsDoc := func(name, size string) *blockcfg.UserVolumeConfigV1Alpha1 {
		doc := blockcfg.NewUserVolumeConfigV1Alpha1()
		doc.MetaName = name
		doc.VolumeType = new(block.VolumeTypeTmpfs)
		doc.ProvisioningSpec.ProvisioningMaxSize = blockcfg.MustSize(size)

		return doc
	}

	absDoc, pctDoc := newTmpfsDoc(absVolumeID, "64MiB"), newTmpfsDoc(pctVolumeID, "5%")

	suite.T().Logf("creating tmpfs user volumes %s and %s on node %s/%s", absUserVolumeID, pctUserVolumeID, node, nodeName)

	suite.PatchMachineConfig(ctx, absDoc, pctDoc)

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), []string{absUserVolumeID, pctUserVolumeID},
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s): %s",
				block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID(), vs.TypedSpec().ErrorMessage)
			asrt.Equal(block.VolumeTypeTmpfs, vs.TypedSpec().Type)

			if vs.Metadata().ID() == absUserVolumeID {
				asrt.EqualValues(absSize, vs.TypedSpec().Size)
			} else {
				asrt.Zero(vs.TypedSpec().Size, "a percentage of the memory is not resolved")
			}
		},
	)

	absTarget := filepath.Join(constants.UserVolumeMountPoint, absVolumeID)
	pctTarget := filepath.Join(constants.UserVolumeMountPoint, pctVolumeID)

	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), []string{absUserVolumeID, pctUserVolumeID},
		func(ms *block.MountStatus, asrt *assert.Assertions) {
			if ms.Metadata().ID() == absUserVolumeID {
				asrt.Equal(absTarget, ms.TypedSpec().Target)
			} else {
				asrt.Equal(pctTarget, ms.TypedSpec().Target)
			}

			asrt.False(ms.TypedSpec().Detached)
		})

	// the mounts on the node are tmpfs with the requested size
	mounts := suite.readNodeMountInfo(ctx)

	absMount, ok := findMount(mounts, absTarget)
	suite.Require().Truef(ok, "expected a mount at %s", absTarget)
	suite.Assert().Equal("tmpfs", absMount.fsType)
	suite.Assert().Equal(strconv.Itoa(absSize/1024)+"k", absMount.superOpts["size"])
	suite.Assert().True(absMount.has("nosuid") && absMount.has("nodev") && absMount.has("noexec"),
		"expected a secure mount, got %v", absMount.options)

	pctMount, ok := findMount(mounts, pctTarget)
	suite.Require().Truef(ok, "expected a mount at %s", pctTarget)
	suite.Assert().Equal("tmpfs", pctMount.fsType)
	suite.Assert().NotEmpty(pctMount.superOpts["size"], "expected a bounded tmpfs")

	// the root of the tmpfs gets the mode of the volume (applied after mounting, so it's not in the mount options)
	rootStream, err := suite.Client.LS(ctx, &machineapi.ListRequest{
		Root:  absTarget,
		Types: []machineapi.ListRequest_Type{machineapi.ListRequest_DIRECTORY},
	})
	suite.Require().NoError(err)

	var rootMode fs.FileMode

	suite.Require().NoError(helpers.ReadGRPCStream(rootStream, func(info *machineapi.FileInfo, _ string, _ bool) error {
		if info.Name == absTarget {
			rootMode = fs.FileMode(info.Mode)
		}

		return nil
	}))
	suite.Assert().Equal(fs.FileMode(0o755), rootMode.Perm())

	// a pod writes to the volume through a hostPath mount
	podDef, err := suite.NewPod("tmpfs-user-volume-test")
	suite.Require().NoError(err)

	podDef = podDef.WithNodeName(nodeName).
		WithNamespace("kube-system").
		WithHostVolumeMount(absTarget, "/mnt/data")

	suite.Require().NoError(podDef.Create(suite.ctx, 1*time.Minute))

	_, _, err = podDef.Exec(suite.ctx, "mkdir -p /mnt/data/test")
	suite.Require().NoError(err)

	suite.Require().NoError(podDef.Delete(suite.ctx))

	expectedPath := filepath.Join(absTarget, "test")

	stream, err := suite.Client.LS(ctx, &machineapi.ListRequest{
		Root:  expectedPath,
		Types: []machineapi.ListRequest_Type{machineapi.ListRequest_DIRECTORY},
	})
	suite.Require().NoError(err)

	var found bool

	suite.Require().NoError(helpers.ReadGRPCStream(stream, func(info *machineapi.FileInfo, _ string, _ bool) error {
		found = found || info.Name == expectedPath

		return nil
	}))
	suite.Require().Truef(found, "expected %s to exist", expectedPath)

	// removing the volume unmounts the tmpfs
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, absVolumeID)

	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), absUserVolumeID)
	rtestutils.AssertNoResource[*block.MountStatus](ctx, suite.T(), suite.Client.State(), absUserVolumeID)

	suite.Eventually(func() bool {
		_, mounted := findMount(suite.readNodeMountInfo(ctx), absTarget)

		return !mounted
	}, time.Minute, time.Second, "expected %s to be unmounted", absTarget)

	// clean up
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, pctVolumeID)

	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), pctUserVolumeID)
}

// TestInlineDataVolumes verifies inline data volumes: from the config document through the volume manager to a
// detached tmpfs with the files rendered, updated in place, protected against name conflicts, and released on removal.
//
//nolint:gocyclo
func (suite *VolumesSuite) TestInlineDataVolumes() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	ctx := client.WithNode(suite.ctx, node)

	volumeName := fmt.Sprintf("%04x", rand.Int31()) + "-inline"
	volumeID := constants.InlineDataVolumePrefix + volumeName
	mountPoint := filepath.Join(constants.InlineDataVolumeMountPoint, volumeID)

	doc := blockcfg.NewInlineDataVolumeConfigV1Alpha1()
	doc.MetaName = volumeName
	doc.FilesConfig = map[string]blockcfg.InlineDataVolumeFileV1Alpha1{
		"app.yaml": {
			FileContents: "listen: :8080\n",
		},
		"conf.d/extra.ini": {
			FileMode:     new(blockcfg.InlineDataVolumeFileMode(0o600)),
			FileContents: "[section]\nkey=value\n",
		},
	}

	// assertRendered waits for the volume to be rendered, returning its device and contents hash (changed vs previousHash or not).
	assertRendered := func(previousHash string, changed bool) (uint64, string) {
		expectedFiles := len(doc.FilesConfig)

		rtestutils.AssertResources(
			ctx, suite.T(), suite.Client.State(), []string{volumeID},
			func(vs *block.VolumeStatus, asrt *assert.Assertions) {
				asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s): %s",
					block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID(), vs.TypedSpec().ErrorMessage)
				asrt.Equal(block.VolumeTypeTmpfs, vs.TypedSpec().Type)
			},
		)

		rtestutils.AssertResources(
			ctx, suite.T(), suite.Client.State(), []string{volumeID},
			func(ms *block.MountStatus, asrt *assert.Assertions) {
				asrt.True(ms.TypedSpec().Detached, "expected the inline data volume to be mounted detached")
			},
		)

		var (
			device uint64
			hash   string
		)

		rtestutils.AssertResources(
			ctx, suite.T(), suite.Client.State(), []string{volumeName},
			func(status *filesres.InlineDataVolumeStatus, asrt *assert.Assertions) {
				asrt.Equal(volumeID, status.TypedSpec().VolumeID)
				asrt.NotEmpty(status.TypedSpec().ContentsHash)

				if changed {
					asrt.NotEqual(previousHash, status.TypedSpec().ContentsHash)
				} else {
					asrt.Equal(previousHash, status.TypedSpec().ContentsHash)
				}

				asrt.Equal(expectedFiles, status.TypedSpec().Files)
				asrt.NotZero(status.TypedSpec().Device)

				device = status.TypedSpec().Device
				hash = status.TypedSpec().ContentsHash
			},
		)

		// the volume is held by machined only, it is not attached to the host mount tree
		_, mounted := findMount(suite.readNodeMountInfo(ctx), mountPoint)
		suite.Assert().Falsef(mounted, "expected no mount at %s", mountPoint)

		return device, hash
	}

	suite.T().Logf("creating inline data volume %s on node %s", volumeID, node)

	suite.PatchMachineConfig(ctx, doc)

	device, hash := assertRendered("", true)

	// changing the contents of a file re-renders the files in place, on the same tmpfs
	doc.FilesConfig["app.yaml"] = blockcfg.InlineDataVolumeFileV1Alpha1{
		FileContents: "listen: :9090\n",
	}

	suite.PatchMachineConfig(ctx, doc)

	updatedDevice, updatedHash := assertRendered(hash, true)
	suite.Assert().Equal(device, updatedDevice, "expected the files to be updated without remounting the volume")

	hash = updatedHash

	// adding a file
	doc.FilesConfig["conf.d/more.ini"] = blockcfg.InlineDataVolumeFileV1Alpha1{
		FileMode:     new(blockcfg.InlineDataVolumeFileMode(0o640)),
		FileContents: "[more]\n",
	}

	suite.PatchMachineConfig(ctx, doc)

	updatedDevice, updatedHash = assertRendered(hash, true)
	suite.Assert().Equal(device, updatedDevice, "expected the files to be updated without remounting the volume")

	hash = updatedHash

	// a user volume with the same name is rejected by the node
	suite.Run("name conflict", func() {
		cfg, err := suite.ReadConfigFromNode(ctx)
		suite.Require().NoError(err)

		cfgBytes, err := cfg.Bytes()
		suite.Require().NoError(err)

		userVolumeDoc := blockcfg.NewUserVolumeConfigV1Alpha1()
		userVolumeDoc.MetaName = volumeName
		userVolumeDoc.VolumeType = new(block.VolumeTypeDirectory)

		userVolumeBytes, err := yaml.Marshal(userVolumeDoc)
		suite.Require().NoError(err)

		_, err = suite.Client.ApplyConfiguration(ctx, &machineapi.ApplyConfigurationRequest{
			Data: slices.Concat(cfgBytes, []byte("\n---\n"), userVolumeBytes),
			Mode: machineapi.ApplyConfigurationRequest_AUTO,
		})
		suite.Require().Error(err, "a user volume with the name of an inline data volume must be rejected")
		suite.Require().Contains(err.Error(), "conflicting documents")

		// nothing changed
		rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), constants.UserVolumePrefix+volumeName)

		unchangedDevice, _ := assertRendered(hash, false)
		suite.Assert().Equal(device, unchangedDevice)
	})

	// removing the volume releases the mount
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.InlineDataVolumeConfigKind, volumeName)

	rtestutils.AssertNoResource[*filesres.InlineDataVolumeStatus](ctx, suite.T(), suite.Client.State(), volumeName)
	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), volumeID)
	rtestutils.AssertNoResource[*block.MountStatus](ctx, suite.T(), suite.Client.State(), volumeID)

	// re-creating the volume renders the same hash, the key is kept by the node
	suite.PatchMachineConfig(ctx, doc)

	assertRendered(hash, false)

	// clean up
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.InlineDataVolumeConfigKind, volumeName)

	rtestutils.AssertNoResource[*filesres.InlineDataVolumeStatus](ctx, suite.T(), suite.Client.State(), volumeName)
	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), volumeID)
}

// TestSecretInlineDataVolume verifies that the secret flag doesn't affect rendering.
func (suite *VolumesSuite) TestSecretInlineDataVolume() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	ctx := client.WithNode(suite.ctx, node)

	volumeName := fmt.Sprintf("%04x", rand.Int31()) + "-secret"
	volumeID := constants.InlineDataVolumePrefix + volumeName

	doc := blockcfg.NewInlineDataVolumeConfigV1Alpha1()
	doc.MetaName = volumeName
	doc.SecretConfig = true
	doc.FilesConfig = map[string]blockcfg.InlineDataVolumeFileV1Alpha1{
		"password": {
			FileMode:     new(blockcfg.InlineDataVolumeFileMode(0o600)),
			FileContents: "top-secret-password",
		},
		"sub/token": {
			FileMode:     new(blockcfg.InlineDataVolumeFileMode(0o600)),
			FileContents: "top-secret-token",
		},
	}

	suite.T().Logf("creating secret inline data volume %s on node %s", volumeID, node)

	suite.PatchMachineConfig(ctx, doc)

	suite.T().Cleanup(func() {
		cleanupCtx := client.WithNode(context.Background(), node)

		suite.RemoveMachineConfigDocumentsByName(cleanupCtx, blockcfg.InlineDataVolumeConfigKind, volumeName)
	})

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), []string{volumeID},
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s): %s",
				block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID(), vs.TypedSpec().ErrorMessage)
			asrt.Equal(block.VolumeTypeTmpfs, vs.TypedSpec().Type)
		},
	)

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), []string{volumeName},
		func(status *filesres.InlineDataVolumeStatus, asrt *assert.Assertions) {
			asrt.Equal(volumeID, status.TypedSpec().VolumeID)
			asrt.Equal(len(doc.FilesConfig), status.TypedSpec().Files)
			asrt.NotEmpty(status.TypedSpec().ContentsHash)
		},
	)

	cfg, err := suite.ReadConfigFromNode(ctx)
	suite.Require().NoError(err)

	var found bool

	for _, volume := range cfg.InlineDataVolumeConfigs() {
		if volume.Name() != volumeName {
			continue
		}

		found = true

		contents := map[string]string{}

		for _, file := range volume.Files() {
			contents[file.Path] = file.Contents
		}

		suite.Assert().Equal(map[string]string{
			"password":  "top-secret-password",
			"sub/token": "top-secret-token",
		}, contents)
	}

	suite.Assert().True(found, "expected the inline data volume %s in the machine configuration", volumeName)

	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.InlineDataVolumeConfigKind, volumeName)

	rtestutils.AssertNoResource[*filesres.InlineDataVolumeStatus](ctx, suite.T(), suite.Client.State(), volumeName)
	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), volumeID)
}

// readNodeMountInfo fetches and parses /proc/self/mountinfo from the node in ctx.
func (suite *VolumesSuite) readNodeMountInfo(ctx context.Context) []mountInfo {
	r, err := suite.Client.Read(ctx, "/proc/self/mountinfo")
	suite.Require().NoError(err)

	defer r.Close() //nolint:errcheck

	mounts, err := parseMountInfo(r)
	suite.Require().NoError(err)

	return mounts
}

// findMount returns the last (topmost) mount at mountPoint.
func findMount(mounts []mountInfo, mountPoint string) (mountInfo, bool) {
	for _, m := range slices.Backward(mounts) {
		if m.mountPoint == mountPoint {
			return m, true
		}
	}

	return mountInfo{}, false
}

// TestRawVolumes performs a series of operations on raw volumes: creating, destroying, etc.
func (suite *VolumesSuite) TestRawVolumes() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	k8sNode, err := suite.GetK8sNodeByInternalIP(suite.ctx, node)
	suite.Require().NoError(err)

	nodeName := k8sNode.Name

	userDisks := suite.UserDisks(suite.ctx, node)

	if len(userDisks) < 1 {
		suite.T().Skipf("skipping test, not enough user disks available on node %s/%s: %q", node, nodeName, userDisks)
	}

	suite.T().Logf("verifying raw volumes on node %s/%s with disk %s", node, nodeName, userDisks[0])

	ctx := client.WithNode(suite.ctx, node)

	disk, err := safe.StateGetByID[*block.Disk](ctx, suite.Client.State(), filepath.Base(userDisks[0]))
	suite.Require().NoError(err)

	volumeName := fmt.Sprintf("%04x", rand.Int31()) + "-"

	const numVolumes = 2

	volumeIDs := make([]string, numVolumes)

	for i := range numVolumes {
		volumeIDs[i] = volumeName + strconv.Itoa(i)
	}

	rawVolumeIDs := xslices.Map(volumeIDs, func(volumeID string) string { return constants.RawVolumePrefix + volumeID })

	configDocs := xslices.Map(volumeIDs, func(volumeID string) any {
		doc := blockcfg.NewRawVolumeConfigV1Alpha1()
		doc.MetaName = volumeID
		doc.ProvisioningSpec.DiskSelectorSpec.Match = cel.MustExpression(
			cel.ParseBooleanExpression(fmt.Sprintf("'%s' in disk.symlinks", disk.TypedSpec().Symlinks[0]), celenv.DiskLocator()),
		)
		doc.ProvisioningSpec.ProvisioningMinSize = blockcfg.MustByteSize("100MiB")
		doc.ProvisioningSpec.ProvisioningMaxSize = blockcfg.MustSize("500MiB")

		return doc
	})

	// create raw volumes
	suite.PatchMachineConfig(ctx, configDocs...)

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), rawVolumeIDs,
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	// verify that volume labels are set properly
	for _, rawVolumeID := range rawVolumeIDs {
		vs, err := safe.StateGetByID[*block.VolumeStatus](ctx, suite.Client.State(), rawVolumeID)
		suite.Require().NoError(err)

		rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), filepath.Base(vs.TypedSpec().Location),
			func(dv *block.DiscoveredVolume, asrt *assert.Assertions) {
				asrt.Equal(vs.Metadata().ID(), dv.TypedSpec().PartitionLabel, "expected discovered volume %s to have label %s", dv.Metadata().ID(), vs.Metadata().ID())
			})
	}

	// now, remove one of the volumes, wipe the partition and re-create the volume
	vs, err := safe.ReaderGetByID[*block.VolumeStatus](ctx, suite.Client.State(), rawVolumeIDs[0])
	suite.Require().NoError(err)

	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.RawVolumeConfigKind, volumeIDs[0])

	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), rawVolumeIDs[0])

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		// a little retry loop, as the device might be considered busy for a little while after unmounting
		asrt := assert.New(collect)

		asrt.NoError(suite.Client.BlockDeviceWipe(ctx, &storage.BlockDeviceWipeRequest{
			Devices: []*storage.BlockDeviceWipeDescriptor{
				{
					Device:        filepath.Base(vs.TypedSpec().Location),
					Method:        storage.BlockDeviceWipeDescriptor_FAST,
					DropPartition: true,
				},
			},
		}))
	}, time.Minute, time.Second, "failed to wipe partition %s", vs.TypedSpec().Location)

	// wait for the discovered volume to disappear
	rtestutils.AssertNoResource[*block.DiscoveredVolume](ctx, suite.T(), suite.Client.State(), filepath.Base(vs.TypedSpec().Location))

	// re-create the volume
	suite.PatchMachineConfig(ctx, configDocs[0])

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), rawVolumeIDs,
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	// clean up
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.RawVolumeConfigKind, volumeIDs...)

	for _, rawVolumeID := range rawVolumeIDs {
		rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), rawVolumeID)
	}

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		// a little retry loop, as the device might be considered busy for a little while after unmounting
		asrt := assert.New(collect)

		asrt.NoError(suite.Client.BlockDeviceWipe(ctx, &storage.BlockDeviceWipeRequest{
			Devices: []*storage.BlockDeviceWipeDescriptor{
				{
					Device: filepath.Base(userDisks[0]),
					Method: storage.BlockDeviceWipeDescriptor_FAST,
				},
			},
		}))
	}, time.Minute, time.Second, "failed to wipe disk %s", userDisks[0])

	// wait for the discovered volume reflect wiped status
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), filepath.Base(userDisks[0]),
		func(dv *block.DiscoveredVolume, asrt *assert.Assertions) {
			asrt.Empty(dv.TypedSpec().Name, "expected discovered volume %s to be wiped", dv.Metadata().ID())
		})
}

// TestDeviceMapperPartitions creates a partition user volume on top of encrypted Raw Volume.
//
// This excercises the path where a partition is created on top of a device-mapper device.
func (suite *VolumesSuite) TestDeviceMapperPartitions() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	k8sNode, err := suite.GetK8sNodeByInternalIP(suite.ctx, node)
	suite.Require().NoError(err)

	nodeName := k8sNode.Name

	userDisks := suite.UserDisks(suite.ctx, node)

	if len(userDisks) < 1 {
		suite.T().Skipf("skipping test, not enough user disks available on node %s/%s: %q", node, nodeName, userDisks)
	}

	suite.T().Logf("verifying DM partitions node %s/%s with disk %s", node, nodeName, userDisks[0])

	ctx := client.WithNode(suite.ctx, node)

	disk, err := safe.StateGetByID[*block.Disk](ctx, suite.Client.State(), filepath.Base(userDisks[0]))
	suite.Require().NoError(err)

	rawVolumeName := fmt.Sprintf("%04x", rand.Int31())
	rawVolumeID := constants.RawVolumePrefix + rawVolumeName

	rawVolumeDoc := blockcfg.NewRawVolumeConfigV1Alpha1()
	rawVolumeDoc.MetaName = rawVolumeName
	rawVolumeDoc.ProvisioningSpec.DiskSelectorSpec.Match = cel.MustExpression(
		cel.ParseBooleanExpression(fmt.Sprintf("'%s' in disk.symlinks", disk.TypedSpec().Symlinks[0]), celenv.DiskLocator()),
	)
	rawVolumeDoc.ProvisioningSpec.ProvisioningMinSize = blockcfg.MustByteSize("100MiB")
	rawVolumeDoc.EncryptionSpec = blockcfg.EncryptionSpec{
		EncryptionProvider: block.EncryptionProviderLUKS2,
		EncryptionKeys: []blockcfg.EncryptionKey{
			{
				KeySlot: 0,
				KeyStatic: &blockcfg.EncryptionKeyStatic{
					KeyData: "topsecretpasspphrase",
				},
			},
		},
	}

	// create raw volume
	suite.PatchMachineConfig(ctx, rawVolumeDoc)

	rtestutils.AssertResource(
		ctx, suite.T(), suite.Client.State(), rawVolumeID,
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	// TODO: this will be refactored into a proper parent in https://github.com/siderolabs/talos/issues/14440
	vs, err := safe.StateGetByID[*block.VolumeStatus](ctx, suite.Client.State(), rawVolumeID)
	suite.Require().NoError(err)

	parentDevPath := vs.TypedSpec().MountLocation

	// now, create a couple of partition user volumes on top of the encrypted raw volume
	volumeName := fmt.Sprintf("%04x", rand.Int31()) + "-"

	const numVolumes = 2

	volumeIDs := make([]string, numVolumes)

	for i := range numVolumes {
		volumeIDs[i] = volumeName + strconv.Itoa(i)
	}

	userVolumeIDs := xslices.Map(volumeIDs, func(volumeID string) string { return constants.UserVolumePrefix + volumeID })

	configDocs := xslices.Map(volumeIDs, func(volumeID string) any {
		doc := blockcfg.NewUserVolumeConfigV1Alpha1()
		doc.MetaName = volumeID
		doc.ProvisioningSpec.DiskSelectorSpec.Match = cel.MustExpression(
			cel.ParseBooleanExpression(fmt.Sprintf("'%s' == disk.dev_path", parentDevPath), celenv.DiskLocator()),
		)
		doc.ProvisioningSpec.ProvisioningMinSize = blockcfg.MustByteSize("100MiB")
		doc.ProvisioningSpec.ProvisioningMaxSize = blockcfg.MustSize("1GiB")

		return doc
	})

	// apply user volumes
	suite.PatchMachineConfig(ctx, configDocs...)

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	// check that the volumes are mounted
	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(vs *block.MountStatus, _ *assert.Assertions) {})

	// create a pod using user volumes
	podDef, err := suite.NewPod("user-volume-test")
	suite.Require().NoError(err)

	// using subdirectory here to test that the hostPath mount is properly propagated into the kubelet
	podDef = podDef.WithNodeName(nodeName).
		WithNamespace("kube-system").
		WithHostVolumeMount(filepath.Join(constants.UserVolumeMountPoint, volumeIDs[0], "data"), "/mnt/data")

	suite.Require().NoError(podDef.Create(suite.ctx, 1*time.Minute))

	_, _, err = podDef.Exec(suite.ctx, "mkdir -p /mnt/data/test")
	suite.Require().NoError(err)

	suite.Require().NoError(podDef.Delete(suite.ctx))

	// verify that directory exists
	expectedPath := filepath.Join(constants.UserVolumeMountPoint, volumeIDs[0], "data", "test")

	stream, err := suite.Client.LS(ctx, &machineapi.ListRequest{
		Root:  expectedPath,
		Types: []machineapi.ListRequest_Type{machineapi.ListRequest_DIRECTORY},
	})

	suite.Require().NoError(err)

	suite.Require().NoError(helpers.ReadGRPCStream(stream, func(info *machineapi.FileInfo, _ string, _ bool) error {
		suite.T().Logf("found %s on node %s", info.Name, node)
		suite.Require().Equal(expectedPath, info.Name, "expected %s to exist", expectedPath)

		return nil
	}))

	// verify that volume labels are set properly
	//
	// discovery runs independently of the volumes becoming ready, so the partitions might not be discovered yet
	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		expectedLabels := xslices.ToSet(userVolumeIDs)

		dvs, err := safe.StateListAll[*block.DiscoveredVolume](ctx, suite.Client.State())
		if !assert.NoError(collect, err) {
			return
		}

		for dv := range dvs.All() {
			delete(expectedLabels, dv.TypedSpec().PartitionLabel)
		}

		assert.Empty(collect, expectedLabels, "expected labels %v to be set on discovered volumes", expectedLabels)
	}, time.Minute, time.Second)

	// now, remove one of the volumes, wipe the partition and re-create the volume
	vs, err = safe.ReaderGetByID[*block.VolumeStatus](ctx, suite.Client.State(), userVolumeIDs[0])
	suite.Require().NoError(err)

	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, volumeIDs[0])

	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), userVolumeIDs[0])

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		// a little retry loop, as the device might be considered busy for a little while after unmounting
		asrt := assert.New(collect)

		asrt.NoError(suite.Client.BlockDeviceWipe(ctx, &storage.BlockDeviceWipeRequest{
			Devices: []*storage.BlockDeviceWipeDescriptor{
				{
					Device:        filepath.Base(vs.TypedSpec().Location),
					Method:        storage.BlockDeviceWipeDescriptor_FAST,
					DropPartition: true,
				},
			},
		}))
	}, time.Minute, time.Second, "failed to wipe partition %s", vs.TypedSpec().Location)

	// wait for the discovered volume to disappear
	rtestutils.AssertNoResource[*block.DiscoveredVolume](ctx, suite.T(), suite.Client.State(), filepath.Base(vs.TypedSpec().Location))

	// re-create the volume
	suite.PatchMachineConfig(ctx, configDocs[0])

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), userVolumeIDs,
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	// clean up user volumes
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, volumeIDs...)

	for _, userVolumeID := range userVolumeIDs {
		rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), userVolumeID)
	}

	// clean up raw volume
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.RawVolumeConfigKind, rawVolumeName)

	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), rawVolumeID)

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		// a little retry loop, as the device might be considered busy for a little while after unmounting
		asrt := assert.New(collect)

		asrt.NoError(suite.Client.BlockDeviceWipe(ctx, &storage.BlockDeviceWipeRequest{
			Devices: []*storage.BlockDeviceWipeDescriptor{
				{
					Device: filepath.Base(userDisks[0]),
					Method: storage.BlockDeviceWipeDescriptor_FAST,
				},
			},
		}))
	}, time.Minute, time.Second, "failed to wipe disk %s", userDisks[0])

	// wait for the discovered volume reflect wiped status
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), filepath.Base(userDisks[0]),
		func(dv *block.DiscoveredVolume, asrt *assert.Assertions) {
			asrt.Empty(dv.TypedSpec().Name, "expected discovered volume %s to be wiped", dv.Metadata().ID())
		})
}

// TestDeviceMapperOnEncryptedVolume stacks a device-mapper device created outside of Talos
// on top of an encrypted Raw Volume, and verifies that the volume can still be closed.
//
// A concrete example is LVM set up on top of an encrypted Raw Volume: the logical volumes
// hold the decrypted device open, so the volume could never be closed.
func (suite *VolumesSuite) TestDeviceMapperOnEncryptedVolume() {
	if suite.SelinuxEnforcing {
		suite.T().Skip("skipping tests with nix debug container in SELinux enforcing mode")
	}

	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	userDisks := suite.UserDisks(suite.ctx, node)

	if len(userDisks) < 1 {
		suite.T().Skipf("skipping test, not enough user disks available on node %s: %q", node, userDisks)
	}

	suite.T().Logf("verifying device-mapper on top of encrypted volume on node %s with disk %s", node, userDisks[0])

	ctx := client.WithNode(suite.ctx, node)

	disk, err := safe.StateGetByID[*block.Disk](ctx, suite.Client.State(), filepath.Base(userDisks[0]))
	suite.Require().NoError(err)

	rawVolumeName := fmt.Sprintf("%04x", rand.Int31())
	rawVolumeID := constants.RawVolumePrefix + rawVolumeName

	rawVolumeDoc := blockcfg.NewRawVolumeConfigV1Alpha1()
	rawVolumeDoc.MetaName = rawVolumeName
	rawVolumeDoc.ProvisioningSpec.DiskSelectorSpec.Match = cel.MustExpression(
		cel.ParseBooleanExpression(fmt.Sprintf("'%s' in disk.symlinks", disk.TypedSpec().Symlinks[0]), celenv.DiskLocator()),
	)
	rawVolumeDoc.ProvisioningSpec.ProvisioningMinSize = blockcfg.MustByteSize("100MiB")
	rawVolumeDoc.ProvisioningSpec.ProvisioningMaxSize = blockcfg.MustSize("1GiB")
	rawVolumeDoc.EncryptionSpec = blockcfg.EncryptionSpec{
		EncryptionProvider: block.EncryptionProviderLUKS2,
		EncryptionKeys: []blockcfg.EncryptionKey{
			{
				KeySlot: 0,
				KeyStatic: &blockcfg.EncryptionKeyStatic{
					KeyData: "topsecretpasspphrase",
				},
			},
		},
	}

	suite.PatchMachineConfig(ctx, rawVolumeDoc)

	rtestutils.AssertResource(
		ctx, suite.T(), suite.Client.State(), rawVolumeID,
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	vs, err := safe.StateGetByID[*block.VolumeStatus](ctx, suite.Client.State(), rawVolumeID)
	suite.Require().NoError(err)

	decryptedDevPath := vs.TypedSpec().MountLocation

	// stack a device-mapper device on top of the decrypted device, like LVM would do
	holderName := "talos-test-holder-" + rawVolumeName

	// host binaries are available at their native paths in the debug container, the shell comes from the debug image
	const (
		busybox = "/nix/var/nix/profiles/default/bin/busybox"
		dmsetup = "/usr/bin/dmsetup"
	)

	out, code := suite.RunDebugContainer(suite.ctx, node, busybox, "sh", "-c",
		dmsetup+` create --noudevsync "$1" --table "0 2048 linear $2 0"`,
		"dmsetup", holderName, decryptedDevPath,
	)
	suite.Require().Zero(code, "failed to create device-mapper device on top of %s: %s", decryptedDevPath, out)

	// in case the volume fails to be closed, don't leave the device behind
	defer suite.RunDebugContainer(suite.ctx, node, busybox, "sh", "-c",
		dmsetup+` remove --noudevsync "$1" 2>/dev/null; true`,
		"dmsetup", holderName,
	)

	// wait for Talos to discover the device stacked on top of the volume
	var holderID string

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		disks, err := safe.StateListAll[*block.Disk](ctx, suite.Client.State())
		if !assert.NoError(collect, err) {
			return
		}

		holder, ok := disks.Find(func(d *block.Disk) bool { return d.TypedSpec().DeviceMapperName == holderName })
		if !assert.True(collect, ok, "device-mapper device %q not discovered yet", holderName) {
			return
		}

		holderID = holder.Metadata().ID()
	}, time.Minute, time.Second)

	suite.T().Logf("device-mapper device %q (%s) is stacked on top of %s", holderName, holderID, decryptedDevPath)

	// remove the raw volume: the device-mapper device on top should be torn down, and the volume closed
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.RawVolumeConfigKind, rawVolumeName)

	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), rawVolumeID)
	rtestutils.AssertNoResource[*block.Disk](ctx, suite.T(), suite.Client.State(), holderID)

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		// a little retry loop, as the device might be considered busy for a little while after closing
		asrt := assert.New(collect)

		asrt.NoError(suite.Client.BlockDeviceWipe(ctx, &storage.BlockDeviceWipeRequest{
			Devices: []*storage.BlockDeviceWipeDescriptor{
				{
					Device: filepath.Base(userDisks[0]),
					Method: storage.BlockDeviceWipeDescriptor_FAST,
				},
			},
		}))
	}, time.Minute, time.Second, "failed to wipe disk %s", userDisks[0])

	// wait for the discovered volume reflect wiped status
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), filepath.Base(userDisks[0]),
		func(dv *block.DiscoveredVolume, asrt *assert.Assertions) {
			asrt.Empty(dv.TypedSpec().Name, "expected discovered volume %s to be wiped", dv.Metadata().ID())
		})
}

// TestExistingVolumes performs a series of operations on existing volumes: mount/unmount, etc.
//
//nolint:gocyclo
func (suite *VolumesSuite) TestExistingVolumes() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	k8sNode, err := suite.GetK8sNodeByInternalIP(suite.ctx, node)
	suite.Require().NoError(err)

	nodeName := k8sNode.Name

	userDisks := suite.UserDisks(suite.ctx, node)

	if len(userDisks) < 1 {
		suite.T().Skipf("skipping test, not enough user disks available on node %s/%s: %q", node, nodeName, userDisks)
	}

	suite.T().Logf("verifying existing volumes on node %s/%s with disk %s", node, nodeName, userDisks[0])

	ctx := client.WithNode(suite.ctx, node)

	disk, err := safe.StateGetByID[*block.Disk](ctx, suite.Client.State(), filepath.Base(userDisks[0]))
	suite.Require().NoError(err)

	volumeID := fmt.Sprintf("%04x", rand.Int31())
	existingVolumeID := constants.ExistingVolumePrefix + volumeID

	// first, create a user volume config to get the volume created
	userVolumeID := constants.UserVolumePrefix + volumeID

	userVolumeDoc := blockcfg.NewUserVolumeConfigV1Alpha1()
	userVolumeDoc.MetaName = volumeID
	userVolumeDoc.ProvisioningSpec.DiskSelectorSpec.Match = cel.MustExpression(
		cel.ParseBooleanExpression(fmt.Sprintf("'%s' in disk.symlinks", disk.TypedSpec().Symlinks[0]), celenv.DiskLocator()),
	)
	userVolumeDoc.ProvisioningSpec.ProvisioningMinSize = blockcfg.MustByteSize("100MiB")
	userVolumeDoc.ProvisioningSpec.ProvisioningMaxSize = blockcfg.MustSize("1GiB")
	// the root of the filesystem keeps this ownership, so the existing volume finds it on mount
	userVolumeDoc.MountSpec.MountOwner = new(uint32(1000))
	userVolumeDoc.MountSpec.MountGroup = new(uint32(2000))
	userVolumeDoc.MountSpec.MountMode = new(blockcfg.UserVolumeMountMode(0o2770))

	// create user volumes
	suite.PatchMachineConfig(ctx, userVolumeDoc)

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), []resource.ID{userVolumeID},
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	// now destroy a user volume
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, volumeID)

	// wait for the user volume to be removed
	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), userVolumeID)

	// now, recreate the volume as an existing volume
	existingVolumeDoc := blockcfg.NewExistingVolumeConfigV1Alpha1()
	existingVolumeDoc.MetaName = volumeID
	existingVolumeDoc.VolumeDiscoverySpec.VolumeSelectorConfig.Match = cel.MustExpression(
		cel.ParseBooleanExpression(
			fmt.Sprintf("volume.partition_label == '%s' && '%s' in disk.symlinks", userVolumeID, disk.TypedSpec().Symlinks[0]),
			celenv.VolumeLocator(),
		),
	)

	// mount the existing volume read-only from the start
	existingVolumeDoc.MountSpec.MountReadOnly = new(true)
	suite.PatchMachineConfig(ctx, existingVolumeDoc)

	// wait for the existing volume to be discovered
	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), []resource.ID{existingVolumeID},
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
			asrt.Equal(userDisks[0], vs.TypedSpec().ParentLocation)
		},
	)

	// check that the volume is mounted read-only
	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), []resource.ID{existingVolumeID},
		func(vs *block.MountStatus, asrt *assert.Assertions) {
			asrt.True(vs.TypedSpec().ReadOnly)
		})

	existingMountPoint := filepath.Join(constants.UserVolumeMountPoint, volumeID)

	// a read-only mount keeps the metadata of the volume
	suite.assertMountPointOwnership(ctx, existingMountPoint, 1000, 2000, fs.ModeSetgid|0o770)

	// switch the existing volume to read-write
	existingVolumeDoc.MountSpec.MountReadOnly = new(false)
	suite.PatchMachineConfig(ctx, existingVolumeDoc)

	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), []resource.ID{existingVolumeID},
		func(vs *block.MountStatus, asrt *assert.Assertions) {
			asrt.False(vs.TypedSpec().ReadOnly)
		})

	// the settings skipped by the read-only mount are applied once the volume is remounted read-write
	suite.assertMountPointOwnership(ctx, existingMountPoint, 0, 0, 0o755)

	// create a pod using existing volumes
	podDef, err := suite.NewPod("existing-volume-test")
	suite.Require().NoError(err)

	// using subdirectory here to test that the hostPath mount is properly propagated into the kubelet
	podDef = podDef.WithNodeName(nodeName).
		WithNamespace("kube-system").
		WithHostVolumeMount(filepath.Join(constants.UserVolumeMountPoint, volumeID, "data"), "/mnt/data")

	suite.Require().NoError(podDef.Create(suite.ctx, 1*time.Minute))

	_, _, err = podDef.Exec(suite.ctx, "mkdir -p /mnt/data/test")
	suite.Require().NoError(err)

	suite.Require().NoError(podDef.Delete(suite.ctx))

	// verify that directory exists
	expectedPath := filepath.Join(constants.UserVolumeMountPoint, volumeID, "data", "test")

	stream, err := suite.Client.LS(ctx, &machineapi.ListRequest{
		Root:  expectedPath,
		Types: []machineapi.ListRequest_Type{machineapi.ListRequest_DIRECTORY},
	})

	suite.Require().NoError(err)

	suite.Require().NoError(helpers.ReadGRPCStream(stream, func(info *machineapi.FileInfo, _ string, _ bool) error {
		suite.T().Logf("found %s on node %s", info.Name, node)
		suite.Require().Equal(expectedPath, info.Name, "expected %s to exist", expectedPath)

		return nil
	}))

	// now, re-mount the existing volume as read-only
	existingVolumeDoc.MountSpec.MountReadOnly = new(true)
	suite.PatchMachineConfig(ctx, existingVolumeDoc)

	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), []resource.ID{existingVolumeID},
		func(vs *block.MountStatus, asrt *assert.Assertions) {
			asrt.True(vs.TypedSpec().ReadOnly)
		})

	// test disableAccessTime mount option
	existingVolumeDoc.MountSpec.MountReadOnly = nil
	existingVolumeDoc.MountSpec.MountDisableAccessTime = new(true)
	existingVolumeDoc.MountSpec.MountSecure = new(false)
	suite.PatchMachineConfig(ctx, existingVolumeDoc)

	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), []resource.ID{existingVolumeID},
		func(vs *block.MountStatus, asrt *assert.Assertions) {
			asrt.True(vs.TypedSpec().Spec.DisableAccessTime, "expected DisableAccessTime to be true")
		})

	// test secure mount option
	existingVolumeDoc.MountSpec.MountDisableAccessTime = new(false)
	existingVolumeDoc.MountSpec.MountSecure = new(true)
	suite.PatchMachineConfig(ctx, existingVolumeDoc)

	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), []resource.ID{existingVolumeID},
		func(vs *block.MountStatus, asrt *assert.Assertions) {
			asrt.True(vs.TypedSpec().Spec.Secure, "expected Secure to be true")
		})

	// clean up
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.ExistingVolumeConfigKind, volumeID)

	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), existingVolumeID)

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		// a little retry loop, as the device might be considered busy for a little while after unmounting
		asrt := assert.New(collect)

		asrt.NoError(suite.Client.BlockDeviceWipe(ctx, &storage.BlockDeviceWipeRequest{
			Devices: []*storage.BlockDeviceWipeDescriptor{
				{
					Device: filepath.Base(userDisks[0]),
					Method: storage.BlockDeviceWipeDescriptor_FAST,
				},
			},
		}))
	}, time.Minute, time.Second, "failed to wipe disk %s", userDisks[0])

	// wait for the discovered volume reflect wiped status
	rtestutils.AssertResource(ctx, suite.T(), suite.Client.State(), filepath.Base(userDisks[0]),
		func(dv *block.DiscoveredVolume, asrt *assert.Assertions) {
			asrt.Empty(dv.TypedSpec().Name, "expected discovered volume %s to be wiped", dv.Metadata().ID())
		})
}

// TestExternalVolumesVirtiofs performs a series of operations on external virtiofs volumes: mount/unmount, etc.
func (suite *VolumesSuite) TestExternalVolumesVirtiofs() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	if !suite.Virtiofsd {
		suite.T().Skip("skipping test without virtiofsd running")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	k8sNode, err := suite.GetK8sNodeByInternalIP(suite.ctx, node)
	suite.Require().NoError(err)

	nodeName := k8sNode.Name

	ctx := client.WithNode(suite.ctx, node)

	volumeID := fmt.Sprintf("%04x", rand.Int31())
	externalVolumeID := constants.ExternalVolumePrefix + volumeID

	// create the volume as an external volume
	externalVolumeDoc := blockcfg.NewExternalVolumeConfigV1Alpha1()
	externalVolumeDoc.MetaName = volumeID
	externalVolumeDoc.FilesystemType = block.FilesystemTypeVirtiofs
	externalVolumeDoc.MountSpec = blockcfg.ExternalMountSpec{
		MountVirtiofs: &blockcfg.VirtiofsMountSpec{
			VirtiofsTag: "disk0",
		},
	}

	// create external volume
	suite.PatchMachineConfig(ctx, externalVolumeDoc)

	// wait for the external volume to be discovered
	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), []resource.ID{externalVolumeID},
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	// check that the volume is mounted
	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), []resource.ID{externalVolumeID},
		func(vs *block.MountStatus, asrt *assert.Assertions) {
			asrt.False(vs.TypedSpec().ReadOnly)
		})

	// create a pod using external volumes
	podDef, err := suite.NewPod("external-volume-virtiofs-test")
	suite.Require().NoError(err)

	// using subdirectory here to test that the hostPath mount is properly propagated into the kubelet
	podDef = podDef.WithNodeName(nodeName).
		WithNamespace("kube-system").
		WithHostVolumeMount(filepath.Join(constants.UserVolumeMountPoint, volumeID, "data"), "/mnt/data")

	suite.Require().NoError(podDef.Create(suite.ctx, 1*time.Minute))

	_, _, err = podDef.Exec(suite.ctx, "mkdir -p /mnt/data/test")
	suite.Require().NoError(err)

	suite.Require().NoError(podDef.Delete(suite.ctx))

	// verify that directory exists
	expectedPath := filepath.Join(constants.UserVolumeMountPoint, volumeID, "data", "test")

	stream, err := suite.Client.LS(ctx, &machineapi.ListRequest{
		Root:  expectedPath,
		Types: []machineapi.ListRequest_Type{machineapi.ListRequest_DIRECTORY},
	})

	suite.Require().NoError(err)

	suite.Require().NoError(helpers.ReadGRPCStream(stream, func(info *machineapi.FileInfo, _ string, _ bool) error {
		suite.T().Logf("found %s on node %s", info.Name, node)
		suite.Require().Equal(expectedPath, info.Name, "expected %s to exist", expectedPath)

		return nil
	}))

	// now, re-mount the external volume as read-only
	externalVolumeDoc.MountSpec.MountReadOnly = new(true)
	suite.PatchMachineConfig(ctx, externalVolumeDoc)

	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), []resource.ID{externalVolumeID},
		func(vs *block.MountStatus, asrt *assert.Assertions) {
			asrt.True(vs.TypedSpec().ReadOnly)
		})

	// clean up
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.ExternalVolumeConfigKind, volumeID)

	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), externalVolumeID)
}

// TestVolumeProvisioningErrors verifies that volume provisioning fails correctly for invalid disk selectors.
func (suite *VolumesSuite) TestVolumeProvisioningErrors() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	k8sNode, err := suite.GetK8sNodeByInternalIP(suite.ctx, node)
	suite.Require().NoError(err)

	nodeName := k8sNode.Name

	ctx := client.WithNode(suite.ctx, node)

	suite.Run("NoDisksMatchedSelector", func() {
		volumeID := fmt.Sprintf("nodsks-%04x", rand.Int31())
		userVolumeID := constants.UserVolumePrefix + volumeID

		doc := blockcfg.NewUserVolumeConfigV1Alpha1()
		doc.MetaName = volumeID
		doc.ProvisioningSpec.DiskSelectorSpec.Match = cel.MustExpression(
			cel.ParseBooleanExpression(
				"disk.serial == 'nonexistent-serial-xyz-00000'",
				celenv.DiskLocator(),
			),
		)
		doc.ProvisioningSpec.ProvisioningMinSize = blockcfg.MustByteSize("100MiB")
		doc.ProvisioningSpec.ProvisioningMaxSize = blockcfg.MustSize("500MiB")

		suite.PatchMachineConfig(ctx, doc)

		suite.T().Logf("verifying volume %s on node %s/%s fails with no disks matched", userVolumeID, node, nodeName)

		rtestutils.AssertResources(
			ctx, suite.T(), suite.Client.State(), []string{userVolumeID},
			func(vs *block.VolumeStatus, asrt *assert.Assertions) {
				asrt.Equalf(block.VolumePhaseFailed, vs.TypedSpec().Phase,
					"Expected %q, but got %q (%s)", block.VolumePhaseFailed, vs.TypedSpec().Phase, vs.Metadata().ID())
				asrt.Contains(vs.TypedSpec().ErrorMessage, "no disks matched selector for volume",
					"expected error message to contain 'no disks matched selector for volume', got: %s", vs.TypedSpec().ErrorMessage)
			},
		)

		// clean up
		suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, volumeID)

		rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), userVolumeID)
	})

	suite.Run("MultipleDisksMatchedForDiskVolume", func() {
		userDisks := suite.UserDisks(suite.ctx, node)

		if len(userDisks) < 2 {
			suite.T().Skipf("skipping test, need at least 2 user disks on node %s/%s: %q", node, nodeName, userDisks)
		}

		volumeID := fmt.Sprintf("multi-%04x", rand.Int31())
		userVolumeID := constants.UserVolumePrefix + volumeID

		// build a selector that matches multiple user disks by using an OR of their symlinks
		disk0, err := safe.StateGetByID[*block.Disk](ctx, suite.Client.State(), filepath.Base(userDisks[0]))
		suite.Require().NoError(err)
		suite.Require().NotEmpty(disk0.TypedSpec().Symlinks, "expected disk0 to have at least one symlink")

		disk1, err := safe.StateGetByID[*block.Disk](ctx, suite.Client.State(), filepath.Base(userDisks[1]))
		suite.Require().NoError(err)
		suite.Require().NotEmpty(disk1.TypedSpec().Symlinks, "expected disk1 to have at least one symlink")

		matchExpr := fmt.Sprintf("'%s' in disk.symlinks || '%s' in disk.symlinks",
			disk0.TypedSpec().Symlinks[0], disk1.TypedSpec().Symlinks[0])

		doc := blockcfg.NewUserVolumeConfigV1Alpha1()
		doc.MetaName = volumeID
		doc.VolumeType = new(block.VolumeTypeDisk)
		doc.ProvisioningSpec.DiskSelectorSpec.Match = cel.MustExpression(
			cel.ParseBooleanExpression(matchExpr, celenv.DiskLocator()),
		)

		suite.PatchMachineConfig(ctx, doc)

		suite.T().Logf("verifying volume %s on node %s/%s fails with multiple disks matched", userVolumeID, node, nodeName)

		rtestutils.AssertResources(
			ctx, suite.T(), suite.Client.State(), []string{userVolumeID},
			func(vs *block.VolumeStatus, asrt *assert.Assertions) {
				asrt.Equalf(block.VolumePhaseFailed, vs.TypedSpec().Phase,
					"Expected %q, but got %q (%s)", block.VolumePhaseFailed, vs.TypedSpec().Phase, vs.Metadata().ID())
				asrt.Contains(vs.TypedSpec().ErrorMessage, "multiple disks matched locator for disk volume",
					"expected error message to contain 'multiple disks matched locator for disk volume', got: %s", vs.TypedSpec().ErrorMessage)
			},
		)

		// clean up
		suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.UserVolumeConfigKind, volumeID)

		rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), userVolumeID)
	})
}

// TestSwapStatus verifies that all swap volumes are successfully enabled.
func (suite *VolumesSuite) TestSwapStatus() {
	for _, node := range suite.DiscoverNodeInternalIPs(suite.ctx) {
		suite.Run(node, func() {
			ctx := client.WithNode(suite.ctx, node)

			swapVolumes, err := safe.StateListAll[*block.VolumeConfig](ctx, suite.Client.State(), state.WithLabelQuery(resource.LabelExists(block.SwapVolumeLabel)))
			suite.Require().NoError(err)

			if swapVolumes.Len() == 0 {
				suite.T().Skipf("skipping test, no swap volumes found on node %s", node)
			}

			rtestutils.AssertResources(
				ctx, suite.T(), suite.Client.State(),
				xslices.Map(slices.Collect(swapVolumes.All()), func(sv *block.VolumeConfig) string {
					return sv.Metadata().ID()
				}),
				func(vs *block.VolumeStatus, asrt *assert.Assertions) {
					asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
				},
			)

			swapVolumesStatus, err := safe.StateListAll[*block.VolumeStatus](ctx, suite.Client.State(), state.WithLabelQuery(resource.LabelExists(block.SwapVolumeLabel)))
			suite.Require().NoError(err)

			deviceNames := xslices.Map(slices.Collect(swapVolumesStatus.All()), func(sv *block.VolumeStatus) string {
				return sv.TypedSpec().MountLocation
			})

			rtestutils.AssertResources(
				ctx, suite.T(), suite.Client.State(),
				deviceNames,
				func(vs *block.SwapStatus, asrt *assert.Assertions) {},
			)

			suite.T().Logf("found swap volumes (%q) on node %s", deviceNames, node)
		})
	}
}

// TestSwapOnOff performs a series of operations on swap volume: creating, destroying, enabling, disabling, etc.
func (suite *VolumesSuite) TestSwapOnOff() {
	if testing.Short() {
		suite.T().Skip("skipping test in short mode.")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)

	k8sNode, err := suite.GetK8sNodeByInternalIP(suite.ctx, node)
	suite.Require().NoError(err)

	nodeName := k8sNode.Name

	userDisks := suite.UserDisks(suite.ctx, node)

	if len(userDisks) < 1 {
		suite.T().Skipf("skipping test, not enough user disks available on node %s/%s: %q", node, nodeName, userDisks)
	}

	suite.T().Logf("verifying swap on node %s/%s with disk %s", node, nodeName, userDisks[0])

	ctx := client.WithNode(suite.ctx, node)

	disk, err := safe.StateGetByID[*block.Disk](ctx, suite.Client.State(), filepath.Base(userDisks[0]))
	suite.Require().NoError(err)

	volumeName := fmt.Sprintf("%04x", rand.Int31())

	doc := blockcfg.NewSwapVolumeConfigV1Alpha1()
	doc.MetaName = volumeName
	doc.ProvisioningSpec.DiskSelectorSpec.Match = cel.MustExpression(
		cel.ParseBooleanExpression(fmt.Sprintf("'%s' in disk.symlinks", disk.TypedSpec().Symlinks[0]), celenv.DiskLocator()),
	)
	doc.EncryptionSpec = blockcfg.EncryptionSpec{
		EncryptionProvider: block.EncryptionProviderLUKS2,
		EncryptionKeys: []blockcfg.EncryptionKey{
			{
				KeySlot: 0,
				KeyStatic: &blockcfg.EncryptionKeyStatic{
					KeyData: "secretswap",
				},
			},
		},
	}
	doc.ProvisioningSpec.ProvisioningMinSize = blockcfg.MustByteSize("100MiB")
	doc.ProvisioningSpec.ProvisioningMaxSize = blockcfg.MustSize("500MiB")

	// create user volumes
	suite.PatchMachineConfig(ctx, doc)

	swapVolumeID := constants.SwapVolumePrefix + doc.MetaName

	rtestutils.AssertResources(
		ctx, suite.T(), suite.Client.State(), []string{swapVolumeID},
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equalf(block.VolumePhaseReady, vs.TypedSpec().Phase, "Expected %q, but got %q (%s)", block.VolumePhaseReady, vs.TypedSpec().Phase, vs.Metadata().ID())
		},
	)

	// check that the volumes are mounted
	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), []string{swapVolumeID},
		func(vs *block.MountStatus, _ *assert.Assertions) {})

	// check that the swap is enabled
	volumeStatus, err := safe.ReaderGetByID[*block.VolumeStatus](ctx, suite.Client.State(), swapVolumeID)
	suite.Require().NoError(err)

	rtestutils.AssertResources(ctx, suite.T(), suite.Client.State(), []string{volumeStatus.TypedSpec().MountLocation},
		func(vs *block.SwapStatus, asrt *assert.Assertions) {})

	// clean up
	suite.RemoveMachineConfigDocumentsByName(ctx, blockcfg.SwapVolumeConfigKind, volumeName)

	rtestutils.AssertNoResource[*block.VolumeStatus](ctx, suite.T(), suite.Client.State(), swapVolumeID)
	rtestutils.AssertNoResource[*block.SwapStatus](ctx, suite.T(), suite.Client.State(), volumeStatus.TypedSpec().MountLocation)
	rtestutils.AssertNoResource[*block.VolumeConfig](ctx, suite.T(), suite.Client.State(), swapVolumeID)

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		// a little retry loop, as the device might be considered busy for a little while after unmounting
		asrt := assert.New(collect)

		asrt.NoError(suite.Client.BlockDeviceWipe(ctx, &storage.BlockDeviceWipeRequest{
			Devices: []*storage.BlockDeviceWipeDescriptor{
				{
					Device: filepath.Base(userDisks[0]),
					Method: storage.BlockDeviceWipeDescriptor_FAST,
				},
			},
		}))
	}, time.Minute, time.Second, "failed to wipe disk %s", userDisks[0])
}

// TestZswapStatus verifies that all zswap-enabled machines have zswap running.
func (suite *VolumesSuite) TestZswapStatus() {
	for _, node := range suite.DiscoverNodeInternalIPs(suite.ctx) {
		suite.Run(node, func() {
			ctx := client.WithNode(suite.ctx, node)

			cfg, err := suite.ReadConfigFromNode(ctx)
			suite.Require().NoError(err)

			if cfg.ZswapConfig() == nil {
				suite.T().Skipf("skipping test, zswap is not enabled on node %s", node)
			}

			rtestutils.AssertResource(
				ctx, suite.T(), suite.Client.State(),
				block.ZswapStatusID,
				func(vs *block.ZswapStatus, asrt *assert.Assertions) {
					suite.T().Logf("zswap total size %s, stored pages %d", vs.TypedSpec().TotalSizeHuman, vs.TypedSpec().StoredPages)
				},
			)
		})
	}
}

// TestFSTrimDefaultSchedule verifies that the default schedule for filesystem trimming is applied.
func (suite *VolumesSuite) TestFSTrimDefaultSchedule() {
	// TODO: we can remove this skip clause once TF provider in contrib is updated
	// to Talos 1.14 machinery.
	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping test for non-qemu provisioner")
	}

	// confirm the defaults by reading the config from a single node
	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeControlPlane)
	cfg, err := suite.ReadConfigFromNode(client.WithNode(suite.ctx, node))
	suite.Require().NoError(err)

	if cfg.FilesystemTrimConfig() == nil {
		suite.T().Skipf("skipping test, filesystem trimming is not enabled by default")
	}

	for _, node := range suite.DiscoverNodeInternalIPs(suite.ctx) {
		suite.Run(node, func() {
			ctx := client.WithNode(suite.ctx, node)

			var shouldHaveSchedule, shouldNotHaveSchedule []string

			for _, name := range []string{constants.EphemeralPartitionLabel, constants.StatePartitionLabel} {
				vs, err := safe.StateGetByID[*block.VolumeStatus](ctx, suite.Client.State(), name)
				suite.Require().NoError(err)

				if vs.TypedSpec().EncryptionProvider == block.EncryptionProviderLUKS2 && !vs.TypedSpec().EncryptionAllowDiscards {
					shouldNotHaveSchedule = append(shouldNotHaveSchedule, name)
				} else {
					shouldHaveSchedule = append(shouldHaveSchedule, name)
				}
			}

			if len(shouldHaveSchedule) > 0 {
				rtestutils.AssertResources(
					ctx, suite.T(), suite.Client.State(),
					shouldHaveSchedule,
					func(schedule *block.VolumeTrimSchedule, asrt *assert.Assertions) {
						asrt.Equal(constants.DefaultFilesystemTrimInterval, schedule.TypedSpec().Interval)
						asrt.NotZero(schedule.TypedSpec().NextTrim)
					},
				)
			}

			for _, name := range shouldNotHaveSchedule {
				rtestutils.AssertNoResource[*block.VolumeTrimSchedule](ctx, suite.T(), suite.Client.State(), name)
			}
		})
	}
}

// TestImageCacheLocalEnabledWithoutCacheVolume verifies that enabling the local image cache on a node
// without a cache volume doesn't cause VolumeMountRequest create/delete churn.
func (suite *VolumesSuite) TestImageCacheLocalEnabledWithoutCacheVolume() {
	node := suite.RandomDiscoveredNodeInternalIP()
	ctx := client.WithNode(suite.ctx, node)

	suite.T().Logf("using node %s", node)

	cfg, err := suite.ReadConfigFromNode(ctx)
	suite.Require().NoError(err)

	originalImageCacheDocs := filterImageCacheConfigDocs(cfg.Documents())
	if cfg.ImageCacheConfig() != nil && len(originalImageCacheDocs) == 0 {
		suite.T().Skip("image cache is configured via v1alpha1 machine config")
	}

	defer func() {
		suite.RemoveMachineConfigDocuments(ctx, cricfg.ImageCacheConfig)

		if len(originalImageCacheDocs) > 0 {
			patches := make([]any, 0, len(originalImageCacheDocs))
			for _, doc := range originalImageCacheDocs {
				patches = append(patches, doc)
			}

			suite.PatchMachineConfig(ctx, patches...)
		}
	}()

	suite.RemoveMachineConfigDocuments(ctx, cricfg.ImageCacheConfig)

	imageCacheCfg := cricfg.NewImageCacheConfigV1Alpha1()
	imageCacheCfg.LocalConfig.ConfigEnabled = new(bool)
	*imageCacheCfg.LocalConfig.ConfigEnabled = true

	suite.PatchMachineConfig(ctx, imageCacheCfg)

	volumeIDs := []resource.ID{constants.ImageCacheISOLabel, constants.ImageCachePartitionLabel}
	rtestutils.AssertResources(
		ctx,
		suite.T(),
		suite.Client.State(),
		volumeIDs,
		func(*block.VolumeStatus, *assert.Assertions) {},
	)

	for _, id := range volumeIDs {
		volumeStatus, err := safe.StateGetByID[*block.VolumeStatus](ctx, suite.Client.State(), id)
		suite.Require().NoError(err)

		if volumeStatus.TypedSpec().Phase == block.VolumePhaseReady {
			suite.T().Skipf("node has ready image cache volume %q", id)
		}
	}

	rtestutils.AssertResources(
		ctx,
		suite.T(),
		suite.Client.State(),
		[]resource.ID{crires.ImageCacheConfigID},
		func(cfg *crires.ImageCacheConfig, asrt *assert.Assertions) {
			asrt.Equal(crires.ImageCacheStatusDisabled, cfg.TypedSpec().Status)
			asrt.Equal(crires.ImageCacheCopyStatusSkipped, cfg.TypedSpec().CopyStatus)
			asrt.Empty(cfg.TypedSpec().Roots)
		},
	)

	ctrlName := "cri.ImageCacheConfigController"
	mountRequestIDs := []resource.ID{
		ctrlName + "-" + constants.ImageCacheISOLabel,
		ctrlName + "-" + constants.ImageCachePartitionLabel,
	}

	rtestutils.AssertResources(
		ctx,
		suite.T(),
		suite.Client.State(),
		mountRequestIDs,
		func(vmr *block.VolumeMountRequest, asrt *assert.Assertions) {
			asrt.Equal(ctrlName, vmr.TypedSpec().Requester)
		},
	)

	suite.assertImageCacheMountRequestsStable(ctx, mountRequestIDs, 10*time.Second)
}

func filterImageCacheConfigDocs(docs []config.Document) []config.Document {
	result := make([]config.Document, 0, len(docs))

	for _, doc := range docs {
		if doc.Kind() == cricfg.ImageCacheConfig {
			result = append(result, doc)
		}
	}

	return result
}

func (suite *VolumesSuite) assertImageCacheMountRequestsStable(ctx context.Context, ids []resource.ID, duration time.Duration) {
	versions := make(map[resource.ID]resource.Version, len(ids))

	for _, id := range ids {
		vmr, err := safe.StateGetByID[*block.VolumeMountRequest](ctx, suite.Client.State(), id)
		suite.Require().NoError(err)

		versions[id] = vmr.Metadata().Version()
	}

	deadline := time.After(duration)

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			suite.Require().NoError(ctx.Err())
		case <-deadline:
			return
		case <-ticker.C:
			for _, id := range ids {
				vmr, err := safe.StateGetByID[*block.VolumeMountRequest](ctx, suite.Client.State(), id)
				suite.Require().NoError(err)
				suite.Require().True(
					versions[id].Equal(vmr.Metadata().Version()),
					"image cache mount request %q changed while cache was enabled without a backing volume",
					id,
				)
			}
		}
	}
}

func init() {
	allSuites = append(allSuites, new(VolumesSuite))
}
