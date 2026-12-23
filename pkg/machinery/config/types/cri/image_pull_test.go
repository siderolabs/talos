// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cri_test

import (
	_ "embed"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/machinery/config/configloader"
	"github.com/siderolabs/talos/pkg/machinery/config/encoder"
	"github.com/siderolabs/talos/pkg/machinery/config/types/cri"
)

//go:embed testdata/imagepullconfig.yaml
var expectedImagePullConfigDocument []byte

func TestImagePullConfigMarshalStability(t *testing.T) {
	t.Parallel()

	cfg := cri.NewImagePullConfigV1Alpha1()
	cfg.ConfigEnforceDestinationPolicy = new(false)

	marshaled, err := encoder.NewEncoder(cfg, encoder.WithComments(encoder.CommentsDisabled)).Encode()
	require.NoError(t, err)

	t.Log(string(marshaled))

	assert.Equal(t, expectedImagePullConfigDocument, marshaled)
}

func TestImagePullConfigUnmarshal(t *testing.T) {
	t.Parallel()

	provider, err := configloader.NewFromBytes(expectedImagePullConfigDocument)
	require.NoError(t, err)

	docs := provider.Documents()
	require.Len(t, docs, 1)

	assert.Equal(t, &cri.ImagePullConfigV1Alpha1{
		MetaAPIVersion:                 "v1alpha1",
		MetaKind:                       cri.ImagePullConfigKind,
		ConfigEnforceDestinationPolicy: new(false),
	}, docs[0])

	require.NotNil(t, provider.ImagePullConfig())
	assert.False(t, provider.ImagePullConfig().EnforceDestinationPolicy())
}

func TestImagePullConfigDefaults(t *testing.T) {
	t.Parallel()

	cfg := cri.NewImagePullConfigV1Alpha1()
	assert.True(t, cfg.EnforceDestinationPolicy())

	cfg.ConfigEnforceDestinationPolicy = new(true)
	assert.True(t, cfg.EnforceDestinationPolicy())
}
