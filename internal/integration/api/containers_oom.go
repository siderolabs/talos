// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_api

package api

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/siderolabs/talos/internal/integration/base"
	"github.com/siderolabs/talos/pkg/machinery/client"
	containercfg "github.com/siderolabs/talos/pkg/machinery/config/types/container"
)

// containerStressImage is the stress-ng image k8s.OomSuite runs as well.
const containerStressImage = "ghcr.io/siderolabs/stress-ng:v1"

// containerStressBytes is the memory each stress container holds.
const containerStressBytes = 512 << 20

// TestOOM verifies that a node without Kubernetes survives Talos containers asking for more memory than
// it has: the OOM handlers kill them, and the node is healthy once the containers are scaled down.
//
// k8s.OomSuite covers the same with pods when the cluster runs Kubernetes.
func (suite *ContainersSuite) TestOOM() {
	if testing.Short() {
		suite.T().Skip("skipping in short mode")
	}

	if suite.Race {
		suite.T().Skip("skipping as OOM tests are incompatible with race detector")
	}

	if suite.Cluster == nil || suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping OOM test since provisioner is not qemu")
	}

	if suite.Capabilities().SupportsKubernetes {
		suite.T().Skip("k8s.OomSuite covers clusters running Kubernetes")
	}

	node := suite.RandomDiscoveredNodeInternalIP()
	ctx := client.WithNode(suite.ctx, node)
	nodes := []string{node}

	memInfo, err := suite.Client.Memory(ctx)
	suite.Require().NoError(err)

	memoryBytes := memInfo.GetMessages()[0].GetMeminfo().GetMemtotal() * 1024

	// ask for 1.25 times the node memory, the same overcommit as k8s.OomSuite
	count := int((memoryBytes*5/4 + containerStressBytes - 1) / containerStressBytes)

	prefix := fmt.Sprintf("test-oom-%d", time.Now().UnixNano())
	names := make([]string, 0, count)
	docs := make([]*containercfg.ContainerConfigV1Alpha1, 0, count)

	for i := range count {
		name := fmt.Sprintf("%s-%d", prefix, i)

		doc := suite.newContainer(name, containerStressImage)
		doc.ContainerEntrypoint = []string{"/usr/bin/stress-ng"}
		// the root filesystem is read-only, and stress-ng needs a writable temporary directory
		doc.ContainerArgs = []string{
			"--temp-path", "/dev/shm", "--vm", "1", "--vm-bytes", fmt.Sprintf("%dM", containerStressBytes>>20), "--vm-hang", "0", "--vm-keep", "--page-in",
		}

		names = append(names, name)
		docs = append(docs, doc)
	}

	suite.T().Logf("node %s has %d MiB of memory => starting %d stress containers", node, memoryBytes>>20, count)

	suite.T().Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 2*time.Minute+base.MemoryPressureSettleTimeout)
		defer cleanupCancel()

		cleanupCtx = client.WithNode(cleanupCtx, node)

		suite.RemoveMachineConfigDocumentsByName(cleanupCtx, containercfg.ContainerConfigKind, names...)
		suite.assertNoContainerdContainer(cleanupCtx, prefix)

		// the next test must not inherit the pressure, or it becomes the next victim
		if !suite.WaitForMemoryPressureToSubside(cleanupCtx, nodes) {
			suite.Assert().Failf("memory pressure didn't subside", "node %s is still under memory pressure after the stress containers were removed", node)
		}
	})

	suite.applyContainers(ctx, docs...)

	// either the Talos OOM handler or the kernel one, within the taloscontainers root, acts first
	suite.Assert().True(suite.WaitForOOMKilled(ctx, nodes, 15*time.Second, 2*time.Minute, "stress-ng", 1, false))

	suite.RemoveMachineConfigDocumentsByName(ctx, containercfg.ContainerConfigKind, names[1:]...)
	suite.assertContainerRunning(ctx, names[0], "after scaling down")

	// kills other than stress-ng are only logged here, as the pressure takes a while to go away
	suite.Assert().True(suite.WaitForOOMKilled(ctx, nodes, 15*time.Second, 2*time.Minute, "stress-ng", 0, true))

	suite.AssertClusterHealthy(ctx)
}
