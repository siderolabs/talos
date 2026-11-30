// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_k8s

package k8s

import (
	"context"
	_ "embed"
	"testing"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/siderolabs/talos/internal/integration/base"
	"github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/config/machine"
)

// OomSuite verifies that userspace OOM handler will kill excessive replicas of a heavy memory consumer deployment.
type OomSuite struct {
	base.K8sSuite
}

//go:embed testdata/oom.yaml
var oomPodSpec []byte

// SuiteName returns the name of the suite.
func (suite *OomSuite) SuiteName() string {
	return "k8s.OomSuite"
}

// TestOom verifies that system remains stable after handling an OOM event.
func (suite *OomSuite) TestOom() {
	if suite.Cluster == nil {
		suite.T().Skip("without full cluster state reaching out to the node IP is not reliable")
	}

	if testing.Short() {
		suite.T().Skip("skipping in short mode")
	}

	if suite.Race {
		suite.T().Skip("skipping as OOM tests are incompatible with race detector")
	}

	if suite.Cluster.Provisioner() != base.ProvisionerQEMU {
		suite.T().Skip("skipping OOM test since provisioner is not qemu")
	}

	// overarching timeout should be longer than the sum of all timeouts in the test,
	// with enough slack for the cluster health check at the end
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	suite.T().Cleanup(cancel)

	oomPodManifest := suite.ParseManifests(oomPodSpec)

	suite.T().Cleanup(func() {
		cleanUpCtx, cleanupCancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cleanupCancel()

		suite.DeleteManifests(cleanUpCtx, oomPodManifest)

		// Wait for all stress-mem pods to complete terminating
		if !suite.waitForStressPodsGone(cleanUpCtx) {
			suite.Require().Fail("Timed out waiting for cleanup")

			return
		}

		// Memory pressure on the worker nodes doesn't go away the moment the stress pods are gone:
		// the OOM handler trigger is based on a 10-second PSI average, and the kernel might still be
		// reclaiming memory. If the next test suite deploys something memory-hungry right away, the
		// OOM handler picks it as the next victim (see WaitForMemoryPressureToSubside), so wait for the
		// nodes to settle before handing over.
		settleCtx, settleCancel := context.WithTimeout(context.Background(), base.MemoryPressureSettleTimeout)
		defer settleCancel()

		if !suite.WaitForMemoryPressureToSubside(settleCtx, suite.DiscoverNodeInternalIPsByType(settleCtx, machine.TypeWorker)) {
			suite.Assert().Failf("memory pressure didn't subside", "worker nodes are still under memory pressure %s after the stress pods were removed", base.MemoryPressureSettleTimeout)
		}
	})

	suite.ApplyManifests(ctx, oomPodManifest)

	suite.Require().NoError(suite.WaitForDeploymentAvailable(ctx, time.Minute, "default", "stress-mem", 2))

	// Figure out number of replicas, this is ballpark estimation of 15 replicas per 2GB of memory (per worker node)
	workerNodes := suite.DiscoverNodeInternalIPsByType(ctx, machine.TypeWorker)
	numWorkers := len(workerNodes)
	suite.Require().Greaterf(numWorkers, 0, "at least one worker node is required for the test")

	memInfo, err := suite.Client.Memory(client.WithNode(ctx, suite.RandomDiscoveredNodeInternalIP(machine.TypeWorker)))
	suite.Require().NoError(err)

	memoryBytes := memInfo.GetMessages()[0].GetMeminfo().GetMemtotal() * 1024
	numReplicas := int((memoryBytes/1024/1024+2048-1)/2048) * numWorkers * 25

	suite.T().Logf("detected memory: %s, workers %d => scaling to %d replicas",
		humanize.IBytes(memoryBytes), numWorkers, numReplicas)

	// Scale to discovered number of replicas
	suite.PatchK8sObject(ctx, "default", "apps", "Deployment", "v1", "stress-mem", patchToReplicas(suite.T(), numReplicas))

	// Expect at least one OOM kill of stress-ng within 15 seconds, either by the Talos
	// userspace OOM handler, or by the kernel OOM killer
	suite.Assert().True(suite.WaitForOOMKilled(ctx, workerNodes, 15*time.Second, 2*time.Minute, "stress-ng", 1, false))

	// Scale to 1, wait for deployment to scale down, proving system is operational
	suite.PatchK8sObject(ctx, "default", "apps", "Deployment", "v1", "stress-mem", patchToReplicas(suite.T(), 1))
	suite.Require().NoError(suite.WaitForDeploymentAvailable(ctx, time.Minute, "default", "stress-mem", 1))

	// Monitor OOM kills for 15 seconds and log any kills other than stress-ng.
	// Allow 0 as well: ideally that'd be the case, but allow other than stress-ng kills as well,
	// as OOM pressure doesn't go down immediately, and some other processes might get killed in the meantime.
	// The main point is to make sure that the system is stable via AssertClusterHealthy.
	suite.Assert().True(suite.WaitForOOMKilled(ctx, workerNodes, 15*time.Second, 2*time.Minute, "stress-ng", 0, true))

	suite.APISuite.AssertClusterHealthy(ctx)
}

func patchToReplicas(t *testing.T, replicas int) []byte {
	spec := map[string]any{
		"spec": map[string]any{
			"replicas": replicas,
		},
	}

	patch, err := yaml.Marshal(spec)
	require.NoError(t, err)

	return patch
}

// waitForStressPodsGone polls until no stress-mem pods are left, returning false if ctx expires first.
func (suite *OomSuite) waitForStressPodsGone(ctx context.Context) bool {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			pods, err := suite.Clientset.CoreV1().Pods("default").List(ctx, metav1.ListOptions{
				LabelSelector: "app=stress-mem",
			})

			suite.Require().NoError(err)

			if len(pods.Items) == 0 {
				return true
			}
		case <-ctx.Done():
			return false
		}
	}
}

func init() {
	allSuites = append(allSuites, new(OomSuite))
}
