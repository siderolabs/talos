// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package kubernetes

import (
	"bytes"
	"testing"

	"github.com/siderolabs/go-kubernetes/kubernetes/upgrade"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/machinery/config/configpatcher"
	"github.com/siderolabs/talos/pkg/machinery/config/container"
	k8sconfig "github.com/siderolabs/talos/pkg/machinery/config/types/k8s"
	"github.com/siderolabs/talos/pkg/machinery/config/types/v1alpha1"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
)

const imageDigest = "@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func testUpgradeOptions(t *testing.T) UpgradeOptions {
	t.Helper()

	path, err := upgrade.NewPath("1.35.0", "1.35.0")
	require.NoError(t, err)

	return UpgradeOptions{
		Path:                   path,
		LogOutput:              &bytes.Buffer{},
		KubeletImage:           constants.KubeletImage,
		APIServerImage:         constants.KubernetesAPIServerImage,
		ControllerManagerImage: constants.KubernetesControllerManagerImage,
		SchedulerImage:         constants.KubernetesSchedulerImage,
		ProxyImage:             constants.KubeProxyImage,
	}
}

func TestStaticPodImageDigestChange(t *testing.T) {
	const (
		repo = "localhost:5000/kube-apiserver"
		tag  = repo + ":v1.35.0"
		pin  = tag + imageDigest
		old  = tag + "@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	)

	doc := k8sconfig.NewKubeAPIServerConfigV1Alpha1()
	doc.PodImage = old
	cfg, err := container.New(doc)
	require.NoError(t, err)

	current := k8s.NewAPIServerConfig(k8s.FinalAPIServerConfigID)
	current.TypedSpec().Image = old

	var log bytes.Buffer

	opts := testUpgradeOptions(t)
	opts.LogOutput = &log
	opts.APIServerImage = ""
	opts.APIServerImageRef = pin
	require.NoError(t, opts.Validate())

	opts.DryRun = true
	_, err = upgradeStaticPodPatcher(opts, kubeAPIServer, current)(cfg)
	require.ErrorIs(t, err, errUpdateSkipped)
	assert.Contains(t, log.String(), old+" -> "+pin)

	opts.DryRun = false
	for _, ref := range []string{pin, tag} {
		opts.APIServerImageRef = ref
		require.NoError(t, opts.Validate())
		patch, err := upgradeStaticPodPatcher(opts, kubeAPIServer, current)(cfg)
		require.NoError(t, err)
		patched, err := configpatcher.Apply(configpatcher.WithConfig(cfg), []configpatcher.Patch{patch})
		require.NoError(t, err)
		result, err := patched.Config()
		require.NoError(t, err)
		assert.Equal(t, ref, result.K8sAPIServerConfig().Image())
	}
}

func TestKubeProxyImageFromNode(t *testing.T) {
	// No image is set in the machine config. The node and client have different defaults.
	cfg, err := container.New(&v1alpha1.Config{ConfigVersion: "v1alpha1"})
	require.NoError(t, err)

	opts := testUpgradeOptions(t)
	opts.Path, err = upgrade.NewPath("1.37.0", constants.DefaultKubernetesVersion)
	require.NoError(t, err)
	require.NoError(t, opts.Validate())

	_, err = patchKubeProxy(opts, constants.KubeProxyImage+":v1.37.0")(cfg)
	require.NoError(t, err)

	pin := constants.KubeProxyImage + ":v" + constants.DefaultKubernetesVersion + imageDigest
	_, err = patchKubeProxy(opts, pin)(cfg)
	require.ErrorIs(t, err, errUpdateSkipped)
}

func TestKubeletImageVariant(t *testing.T) {
	const (
		repo    = constants.KubeletImage
		current = repo + ":v1.35.0-slim" + imageDigest
		pin     = repo + ":v1.35.0-fat" + imageDigest
	)

	opts := testUpgradeOptions(t)
	require.NoError(t, opts.Validate())
	assert.Equal(t, current, opts.targetImage(kubelet, current))
	assert.Equal(t, repo+":v1.35.0-slim", opts.targetImage(kubelet, repo+":v1.34.0-slim"+imageDigest))
	assert.Equal(t, repo+":v1.35.0-slim", opts.targetImage(kubelet, "other/"+current))

	opts.KubeletImage = ""
	opts.KubeletImageRef = pin
	require.NoError(t, opts.Validate())
	assert.Equal(t, pin, opts.targetImage(kubelet, current))
}
