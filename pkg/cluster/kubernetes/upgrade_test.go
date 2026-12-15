// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package kubernetes_test

import (
	"testing"

	"github.com/siderolabs/go-kubernetes/kubernetes/upgrade"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/cluster/kubernetes"
	"github.com/siderolabs/talos/pkg/machinery/constants"
)

func TestValidateImageReference(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
		errMsg  string
	}{
		{
			name:    "valid simple image",
			ref:     "k8s.gcr.io/kube-apiserver:v1.23.0",
			wantErr: false,
		},
		{
			name:    "valid image with digest",
			ref:     "k8s.gcr.io/kube-apiserver@sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
			wantErr: false,
		},
		{
			name:    "valid image with port",
			ref:     "localhost:5000/kube-apiserver:latest",
			wantErr: false,
		},
		{
			name:    "invalid image reference",
			ref:     "invalid/image@sha256:invalid",
			wantErr: true,
			errMsg:  "invalid image reference",
		},
		{
			name:    "invalid image reference v2",
			ref:     ":v1.32.1",
			wantErr: true,
			errMsg:  "invalid image reference",
		},
		{
			name:    "empty image reference",
			ref:     "",
			wantErr: true,
			errMsg:  "invalid image reference",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := kubernetes.ValidateImageReference(tt.ref)
			if tt.wantErr {
				assert.Error(t, err)

				if tt.errMsg != "" {
					assert.Contains(t, err.Error(), tt.errMsg)
				}
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestUpgradeOptionsValidate(t *testing.T) {
	const (
		repo   = "localhost:5000/kubelet"
		tag    = repo + ":v1.35.0"
		digest = "@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	)

	path, err := upgrade.NewPath("1.34.0", "1.35.0")
	require.NoError(t, err)

	for _, tt := range []struct {
		name, repository, ref string
		valid                 bool
	}{
		{"registry with port", repo, "", true},
		{"explicit tag", "", tag, true},
		{"pinned variant", "", tag + "-slim" + digest, true},
		{"both options", repo, tag, false},
		{"tag in repository", tag, "", false},
		{"digest in repository", repo + digest, "", false},
		{"missing tag", "", repo + digest, false},
		{"wrong version", "", repo + ":v1.34.0" + digest, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts := kubernetes.UpgradeOptions{
				Path:                   path,
				KubeletImage:           tt.repository,
				KubeletImageRef:        tt.ref,
				APIServerImage:         constants.KubernetesAPIServerImage,
				ControllerManagerImage: constants.KubernetesControllerManagerImage,
				SchedulerImage:         constants.KubernetesSchedulerImage,
				ProxyImage:             constants.KubeProxyImage,
			}
			assert.Equal(t, tt.valid, opts.Validate() == nil)
		})
	}
}
