// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_api

package api

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/siderolabs/gen/xslices"
	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/internal/integration/base"
	machineapi "github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/api/storage"
	"github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/machine"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

// ResetSuite ...
type ResetSuite struct {
	base.APISuite

	ctx       context.Context //nolint:containedctx
	ctxCancel context.CancelFunc
}

// SuiteName ...
func (suite *ResetSuite) SuiteName() string {
	return "api.ResetSuite"
}

// SetupTest ...
func (suite *ResetSuite) SetupTest() {
	if testing.Short() {
		suite.T().Skip("skipping in short mode")
	}

	if !suite.Capabilities().SupportsReboot {
		suite.T().Skip("cluster doesn't support reboot (and reset)")
	}

	if suite.Cluster == nil {
		suite.T().Skip("without full cluster state reset test is not reliable (can't wait for cluster readiness in between resets)")
	}

	// make sure we abort at some point in time, but give enough room for Resets
	suite.ctx, suite.ctxCancel = context.WithTimeout(context.Background(), 30*time.Minute)
}

// TearDownTest ...
func (suite *ResetSuite) TearDownTest() {
	if suite.ctxCancel != nil {
		suite.ctxCancel()
	}
}

// TestResetNodeByNode Resets cluster node by node, waiting for health between Resets.
func (suite *ResetSuite) TestResetNodeByNode() {
	if suite.Capabilities().SecureBooted {
		// this is because in secure boot mode, the machine config is only applied and cannot be passed as kernel args
		suite.T().Skip("skipping as talos is explicitly trusted booted")
	}

	nodes := suite.DiscoverNodeInternalIPs(suite.ctx)
	suite.Require().NotEmpty(nodes)

	slices.Sort(nodes)

	for _, node := range nodes {
		suite.ResetNode(suite.ctx, node, &machineapi.ResetRequest{
			Reboot:   true,
			Graceful: true,
		}, true)
	}
}

func (suite *ResetSuite) testResetNoGraceful(nodeType machine.Type) {
	if suite.Capabilities().SecureBooted {
		// this is because in secure boot mode, the machine config is only applied and cannot be passed as kernel args
		suite.T().Skip("skipping as talos is explicitly trusted booted")
	}

	node := suite.RandomDiscoveredNodeInternalIP(nodeType)

	suite.ResetNode(suite.ctx, node, &machineapi.ResetRequest{
		Reboot:   true,
		Graceful: false,
	}, true)
}

// TestResetNoGracefulWorker resets a worker in !graceful mode.
func (suite *ResetSuite) TestResetNoGracefulWorker() {
	suite.testResetNoGraceful(machine.TypeWorker)
}

// TestResetNoGracefulControlplane resets a control plane node in !graceful mode.
//
// As the node doesn't leave etcd, it relies on Talos to fix the problem on rejoin.
func (suite *ResetSuite) TestResetNoGracefulControlplane() {
	suite.testResetNoGraceful(machine.TypeControlPlane)
}

// TestResetClearsTPM resets a worker completely, which asks the firmware to clear the TPM.
//
// The node boots the ISO into maintenance mode afterwards, and the test applies its machine config
// again, as a trusted boot node can't take it from the kernel command line.
func (suite *ResetSuite) TestResetClearsTPM() {
	if !suite.TPM2PPI {
		suite.T().Skip("skipping as the cluster doesn't confirm TPM PPI requests")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)
	nodeCtx := client.WithNode(suite.ctx, node)

	cfg, err := suite.ReadConfigFromNode(nodeCtx)
	suite.Require().NoError(err)

	cfgBytes, err := cfg.Bytes()
	suite.Require().NoError(err)

	suite.T().Logf("resetting node %q completely", node)

	suite.Require().NoError(suite.Client.ResetGeneric(nodeCtx, &machineapi.ResetRequest{
		Reboot:   true,
		Graceful: false,
	}))

	maintenanceClient, err := client.New(suite.ctx, client.WithMaintenanceMode(node, nil))
	suite.Require().NoError(err)

	defer maintenanceClient.Close() //nolint:errcheck

	// until the reset is done, the node rejects the maintenance client
	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		_, err := maintenanceClient.ApplyConfiguration(suite.ctx, &machineapi.ApplyConfigurationRequest{
			Data: cfgBytes,
			Mode: machineapi.ApplyConfigurationRequest_AUTO,
		})
		assert.NoError(collect, err)
	}, 10*time.Minute, 10*time.Second, "node should boot into maintenance mode after the reset")

	suite.Require().EventuallyWithT(func(collect *assert.CollectT) {
		_, err := suite.Client.Version(nodeCtx)
		assert.NoError(collect, err)
	}, 10*time.Minute, 10*time.Second, "node should be installed and configured again")

	suite.AssertClusterHealthy(suite.ctx)

	// the kernel reports the last PPI operation as "<operation> <firmware response>: <description>"
	response := suite.ReadFile(nodeCtx, "/sys/class/tpm/tpm0/ppi/response")
	suite.Assert().True(strings.HasPrefix(response, "5 0:"), "firmware didn't clear the TPM: %q", response)
}

// ephemeralWithSystemVolumesToWipe is the wipe spec resetting EPHEMERAL together with every
// promotable system volume, whatever the backing of each of them happens to be.
func ephemeralWithSystemVolumesToWipe() []*machineapi.ResetPartitionSpec {
	resetPartitionSpecs := make([]*machineapi.ResetPartitionSpec, 0, 1+len(config.PromotableSystemVolumeNames))
	resetPartitionSpecs = append(resetPartitionSpecs, &machineapi.ResetPartitionSpec{
		Label: constants.EphemeralPartitionLabel,
		Wipe:  true,
	})

	for _, volumeID := range config.PromotableSystemVolumeNames {
		resetPartitionSpecs = append(resetPartitionSpecs, &machineapi.ResetPartitionSpec{
			Label: volumeID,
			Wipe:  true,
		})
	}

	return resetPartitionSpecs
}

// assertSystemVolumeTypes asserts the backing of each promotable system volume on the node.
func (suite *ResetSuite) assertSystemVolumeTypes(node string, expected map[string]block.VolumeType) {
	nodeCtx := client.WithNode(suite.ctx, node)

	for _, volumeID := range config.PromotableSystemVolumeNames {
		volumeStatus, err := safe.StateGetByID[*block.VolumeStatus](nodeCtx, suite.Client.State(), volumeID)
		suite.Require().NoError(err)

		suite.Require().Equalf(
			expected[volumeID],
			volumeStatus.TypedSpec().Type,
			"unexpected backing of volume %q on node %s. Expected %q, got %q",
			volumeID,
			node,
			expected[volumeID],
			volumeStatus.TypedSpec().Type,
		)
	}
}

// TestResetEphemeralWithSystemVolumes resets the ephemeral partition together with the system
// volumes nested under it.
//
// This covers the default layout where every promotable system volume is a directory under
// EPHEMERAL: none of them has a wipe target of its own, and they are only wiped as a side effect of
// wiping EPHEMERAL.
func (suite *ResetSuite) TestResetEphemeralWithSystemVolumes() {
	if suite.DedicatedSystemVolumes {
		suite.T().Skip("cluster is running with dedicated system volumes")
	}

	node := suite.RandomDiscoveredNodeInternalIP()

	suite.assertSystemVolumeTypes(node, map[string]block.VolumeType{
		constants.EtcdDataVolumeID:      block.VolumeTypeDirectory,
		constants.CRIContainerdVolumeID: block.VolumeTypeDirectory,
		constants.KubeletDataVolumeID:   block.VolumeTypeDirectory,
		constants.LogVolumeID:           block.VolumeTypeDirectory,
	})

	suite.ResetNode(suite.ctx, node, &machineapi.ResetRequest{
		Reboot:                 true,
		Graceful:               true,
		SystemPartitionsToWipe: ephemeralWithSystemVolumesToWipe(),
	}, true)
}

// TestResetDedicatedSystemVolumes resets the ephemeral partition together with the system volumes
// promoted onto dedicated partitions.
//
// The worker subtest also covers the mixed case: ETCD and CRI stay directories there, so they are
// only accepted in the request because EPHEMERAL, the volume they reside on, is wiped as well.
func (suite *ResetSuite) TestResetDedicatedSystemVolumes() {
	if !suite.DedicatedSystemVolumes {
		suite.T().Skip("cluster is not running with dedicated system volumes")
	}

	// these mirror hack/test/patches/dedicated-system-volumes-controlplane.yaml and
	// hack/test/patches/dedicated-system-volumes-worker.yaml, and must be kept in sync with them
	for _, test := range []struct {
		name     string
		nodeType machine.Type
		expected map[string]block.VolumeType
	}{
		{
			name:     "controlplane",
			nodeType: machine.TypeControlPlane,
			expected: map[string]block.VolumeType{
				constants.EtcdDataVolumeID:      block.VolumeTypePartition,
				constants.CRIContainerdVolumeID: block.VolumeTypePartition,
				constants.KubeletDataVolumeID:   block.VolumeTypePartition,
				constants.LogVolumeID:           block.VolumeTypePartition,
			},
		},
		{
			name:     "worker",
			nodeType: machine.TypeWorker,
			expected: map[string]block.VolumeType{
				constants.EtcdDataVolumeID:      block.VolumeTypeDirectory,
				constants.CRIContainerdVolumeID: block.VolumeTypeDirectory,
				constants.KubeletDataVolumeID:   block.VolumeTypePartition,
				constants.LogVolumeID:           block.VolumeTypePartition,
			},
		},
	} {
		suite.Run(test.name, func() {
			node := suite.RandomDiscoveredNodeInternalIP(test.nodeType)

			suite.assertSystemVolumeTypes(node, test.expected)

			suite.ResetNode(suite.ctx, node, &machineapi.ResetRequest{
				Reboot:                 true,
				Graceful:               true,
				SystemPartitionsToWipe: ephemeralWithSystemVolumesToWipe(),
			}, true)
		})
	}
}

// TestResetWithSpecStateAndUserDisks resets state partition and user disks on the node.
//
// As ephemeral partition is not reset, so kubelet cert shouldn't change.
//
//nolint:gocyclo
func (suite *ResetSuite) TestResetWithSpecStateAndUserDisks() {
	if suite.Capabilities().SecureBooted {
		// this is because in secure boot mode, the machine config is only applied and cannot be passed as kernel args
		suite.T().Skip("skipping as talos is explicitly trusted booted")
	}

	node := suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)
	nodeCtx := client.WithNode(suite.ctx, node)

	suite.T().Logf("resetting STATE + user disk on node %s", node)

	config, err := suite.ReadConfigFromNode(nodeCtx)
	suite.Require().NoError(err)

	// check if EPHEMERAL is encrypted locked to STATE
	var lockedToState bool

	if volume, ok := config.Volumes().ByName(constants.EphemeralPartitionLabel); ok && volume.Encryption() != nil {
		for _, key := range volume.Encryption().Keys() {
			if key.LockToSTATE() {
				lockedToState = true
			}
		}
	}

	disks, err := suite.Client.Disks(nodeCtx)
	suite.Require().NoError(err)
	suite.Require().NotEmpty(disks.Messages)

	userDisksToWipe := xslices.Map(
		xslices.Filter(disks.Messages[0].Disks, func(disk *storage.Disk) bool {
			switch {
			case disk.SystemDisk:
				return false
			case disk.Type == storage.Disk_UNKNOWN, disk.Type == storage.Disk_CD, disk.Type == storage.Disk_SD, disk.Type == storage.Disk_NVME:
				return false
			case disk.Readonly:
				return false
			case disk.BusPath == "/virtual":
				return false
			}

			return true
		}),
		func(disk *storage.Disk) string {
			return disk.DeviceName
		},
	)

	if !lockedToState {
		// if not locked to STATE, wipe will be successful
		suite.ResetNode(suite.ctx, node, &machineapi.ResetRequest{
			Reboot:   true,
			Graceful: true,
			SystemPartitionsToWipe: []*machineapi.ResetPartitionSpec{
				{
					Label: constants.StatePartitionLabel,
					Wipe:  true,
				},
			},
			UserDisksToWipe: userDisksToWipe,
		}, true)

		return
	}

	suite.T().Logf("verifying that EPHEMERAL partition would fail to unlock after reset, as it is locked to STATE")

	// if the EPHEMERAL partition is locked to STATE, it will fail to unlock after reset, so let's verify it
	suite.ResetNode(suite.ctx, node, &machineapi.ResetRequest{
		Reboot:   true,
		Graceful: true,
		SystemPartitionsToWipe: []*machineapi.ResetPartitionSpec{
			{
				Label: constants.StatePartitionLabel,
				Wipe:  true,
			},
		},
		UserDisksToWipe: userDisksToWipe,
	}, false)

	// wait for EPHEMERAL failure
	rtestutils.AssertResources(
		nodeCtx, suite.T(), suite.Client.State(),
		[]string{constants.EphemeralPartitionLabel},
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equal(block.VolumePhaseFailed, vs.TypedSpec().Phase)
			asrt.Contains(vs.TypedSpec().ErrorMessage, "encryption key rejected")
		},
	)

	// now reset EPHEMERAL
	suite.ResetNode(suite.ctx, node, &machineapi.ResetRequest{
		Reboot:   true,
		Graceful: false,
		SystemPartitionsToWipe: []*machineapi.ResetPartitionSpec{
			{
				Label: constants.EphemeralPartitionLabel,
				Wipe:  true,
			},
		},
	}, true)
}

// TestResetDuringBoot resets the node while it is in boot sequence.
func (suite *ResetSuite) TestResetDuringBoot() {
	if !suite.Capabilities().SupportsKubernetes {
		suite.T().Skip("cluster doesn't run Kubernetes, so there is no kubelet cert to compare across the reset")
	}

	node := suite.RandomDiscoveredNodeInternalIP()
	nodeCtx := client.WithNode(suite.ctx, node)

	// The reset below is requested while the node is still booting, and the KUBELET volume is only
	// mounted once the kubelet service starts, so ResetNode can't read the cert at that point.
	// Capture it here instead, while the node is fully booted: the reboot doesn't touch the volume.
	kubeletCertBefore, err := suite.HashKubeletCert(suite.ctx, node)
	suite.Require().NoError(err)
	suite.Require().NotEmpty(kubeletCertBefore, "kubelet cert should be readable on a booted node")

	// EPHEMERAL is the only volume wiped below, so the kubelet PKI only survives the reset if
	// KUBELET has a partition of its own.
	kubeletSurvivesReset := !suite.KubeletVolumeIsDirectory(suite.ctx, node)

	suite.T().Log("rebooting node", node)

	bootIDBefore, err := suite.ReadBootID(nodeCtx)
	suite.Require().NoError(err)

	suite.Require().NoError(suite.Client.Reboot(nodeCtx))

	suite.AssertBootIDChanged(nodeCtx, bootIDBefore, node, 3*time.Minute)

	suite.ClearConnectionRefused(suite.ctx, node)

	// make sure EPHEMERAL is ready
	rtestutils.AssertResources(
		client.WithNode(suite.ctx, node), suite.T(), suite.Client.State(),
		[]string{constants.EphemeralPartitionLabel},
		func(vs *block.VolumeStatus, asrt *assert.Assertions) {
			asrt.Equal(block.VolumePhaseReady, vs.TypedSpec().Phase)
		},
	)

	suite.ResetNode(suite.ctx, node, &machineapi.ResetRequest{
		Reboot:   true,
		Graceful: true,
		SystemPartitionsToWipe: []*machineapi.ResetPartitionSpec{
			{
				Label: constants.EphemeralPartitionLabel,
				Wipe:  true,
			},
		},
	}, true)

	kubeletCertAfter, err := suite.HashKubeletCert(suite.ctx, node)
	suite.Require().NoError(err)

	if kubeletSurvivesReset {
		suite.Assert().Equal(kubeletCertBefore, kubeletCertAfter, "kubelet cert should be unchanged (KUBELET volume was not wiped)")
	} else {
		suite.Assert().NotEqual(kubeletCertBefore, kubeletCertAfter, "reset should lead to new kubelet cert being generated")
	}
}

func init() {
	allSuites = append(allSuites, new(ResetSuite))
}
