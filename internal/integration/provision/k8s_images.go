// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_provision

package provision

import (
	"errors"
	"io"

	"github.com/cosi-project/runtime/pkg/safe"

	"github.com/siderolabs/talos/pkg/cluster/kubernetes"
	"github.com/siderolabs/talos/pkg/machinery/api/common"
	machineapi "github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/config"
	"github.com/siderolabs/talos/pkg/machinery/config/machine"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	configres "github.com/siderolabs/talos/pkg/machinery/resources/config"
)

// k8sComponentImage describes an image managed by `upgrade-k8s`.
type k8sComponentImage struct {
	repository       string
	controlPlaneOnly bool
	ref              func(*kubernetes.UpgradeOptions) *string
	active           func(config.Config) string
}

var k8sComponentImages = []k8sComponentImage{
	{
		repository: constants.KubeletImage,
		ref:        func(o *kubernetes.UpgradeOptions) *string { return &o.KubeletImageRef },
		active:     func(c config.Config) string { return c.K8sKubeletConfig().Image() },
	},
	{
		repository:       constants.KubernetesAPIServerImage,
		controlPlaneOnly: true,
		ref:              func(o *kubernetes.UpgradeOptions) *string { return &o.APIServerImageRef },
		active:           func(c config.Config) string { return c.K8sAPIServerConfig().Image() },
	},
	{
		repository:       constants.KubernetesControllerManagerImage,
		controlPlaneOnly: true,
		ref:              func(o *kubernetes.UpgradeOptions) *string { return &o.ControllerManagerImageRef },
		active:           func(c config.Config) string { return c.K8sControllerManagerConfig().Image() },
	},
	{
		repository:       constants.KubernetesSchedulerImage,
		controlPlaneOnly: true,
		ref:              func(o *kubernetes.UpgradeOptions) *string { return &o.SchedulerImageRef },
		active:           func(c config.Config) string { return c.K8sSchedulerConfig().Image() },
	},
	{
		repository:       constants.KubeProxyImage,
		controlPlaneOnly: true,
		ref:              func(o *kubernetes.UpgradeOptions) *string { return &o.ProxyImageRef },
		active:           func(c config.Config) string { return c.K8sProxyConfig().Image() },
	},
}

// upgradeKubernetesPinned re-runs the upgrade to the current Kubernetes version with every
// component image pinned to the digest already pulled on a control plane node, then verifies
// that all nodes run with the pinned references.
func (suite *BaseSuite) upgradeKubernetesPinned(k8sVersion string) {
	node := suite.clusterAccess.NodesByType(machine.TypeControlPlane)[0].InternalIP.String()
	digests := suite.imageDigests(node)

	options := kubernetes.UpgradeOptions{UpgradeKubelet: true}

	for _, img := range k8sComponentImages {
		tagged := img.repository + ":v" + k8sVersion

		digest, ok := digests[tagged]
		suite.Require().Truef(ok, "image %q not found on node %s", tagged, node)

		*img.ref(&options) = tagged + "@" + digest
	}

	suite.runKubernetesUpgrade(k8sVersion, k8sVersion, options)
	suite.waitForClusterHealth()
	suite.assertKubernetesImages(options)
}

// imageDigests returns image name -> digest for images in the CRI and system containerd namespaces of the node.
func (suite *BaseSuite) imageDigests(node string) map[string]string {
	c, err := suite.clusterAccess.Client()
	suite.Require().NoError(err)

	ctx := talosclient.WithNode(suite.ctx, node)
	digests := map[string]string{}

	for _, ns := range []common.ContainerdNamespace{common.ContainerdNamespace_NS_CRI, common.ContainerdNamespace_NS_SYSTEM} {
		stream, err := c.ImageService().List(ctx, &machineapi.ImageServiceListRequest{
			Containerd: &common.ContainerdInstance{Driver: common.ContainerDriver_CRI, Namespace: ns},
		})
		suite.Require().NoError(err)

		for {
			image, err := stream.Recv()
			if errors.Is(err, io.EOF) {
				break
			}

			suite.Require().NoError(err)

			digests[image.Name] = image.Digest
		}
	}

	return digests
}

// assertKubernetesImages checks that the active machine config on every node references the image refs from options.
func (suite *BaseSuite) assertKubernetesImages(options kubernetes.UpgradeOptions) {
	c, err := suite.clusterAccess.Client()
	suite.Require().NoError(err)

	for _, node := range suite.Cluster.Info().Nodes {
		ctx := talosclient.WithNode(suite.ctx, node.IPs[0].String())

		cfg, err := safe.StateGetByID[*configres.MachineConfig](ctx, c.State(), configres.ActiveID)
		suite.Require().NoError(err)

		for _, img := range k8sComponentImages {
			if img.controlPlaneOnly && !node.Type.IsControlPlane() {
				continue
			}

			suite.Assert().Equalf(*img.ref(&options), img.active(cfg.Config()), "node %s: %s", node.Name, img.repository)
		}
	}
}
