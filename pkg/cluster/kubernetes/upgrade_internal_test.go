// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package kubernetes

import (
	"testing"

	"github.com/siderolabs/go-kubernetes/kubernetes/upgrade"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/machinery/constants"
)

func TestStaticPodImageDigestChange(t *testing.T) {
	const (
		repo = "localhost:5000/kube-apiserver"
		tag  = repo + ":v1.35.0"
		pin  = tag + "@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		old  = tag + "@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	)

	path, err := upgrade.NewPath("1.35.0", "1.35.0")
	require.NoError(t, err)

	opts := UpgradeOptions{Path: path}
	logUpdate := func(string) {}

	image, err := staticPodImage(logUpdate, pin, old, opts)
	require.NoError(t, err)
	assert.Equal(t, pin, image)

	_, err = staticPodImage(logUpdate, pin, pin, opts)
	require.ErrorIs(t, err, errUpdateSkipped)

	image, err = staticPodImage(logUpdate, repo, old, opts)
	require.NoError(t, err)
	assert.Equal(t, tag, image)
}

func TestKubeletImagePinOverridesCurrentVariant(t *testing.T) {
	const (
		repo    = constants.KubeletImage
		digest  = "@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		current = repo + ":v1.34.0-slim" + digest
		pin     = repo + ":v1.35.0" + digest
	)

	path, err := upgrade.NewPath("1.34.0", "1.35.0")
	require.NoError(t, err)

	opts := UpgradeOptions{Path: path, KubeletImage: repo}
	assert.Equal(t, repo+":v1.35.0-slim", opts.targetKubeletImage(current))

	opts.KubeletImage = pin
	assert.Equal(t, pin, opts.targetKubeletImage(current))
}
