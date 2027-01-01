// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package compatibility_test

import (
	"fmt"
	"testing"

	"github.com/blang/semver/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/cmd/talosctl/cmd/mgmt/compatibility"
	"github.com/siderolabs/talos/pkg/machinery/compatibility/talos114"
	"github.com/siderolabs/talos/pkg/machinery/constants"
)

func TestCheckKubernetesCompatibility(t *testing.T) {
	t.Parallel()

	talos114MinK8s := talos114.MinimumKubernetesVersion.String()
	talos114TooNewK8s := talos114.MaximumKubernetesVersion.String()

	defaultK8s, err := semver.ParseTolerant(constants.DefaultKubernetesVersion)
	require.NoError(t, err)

	prevMinorK8s := fmt.Sprintf("v%d.%d.0", defaultK8s.Major, defaultK8s.Minor-1)
	skipTwoMinorK8s := fmt.Sprintf("v%d.%d.0", defaultK8s.Major, defaultK8s.Minor-2)

	tests := []struct {
		name        string
		talosVer    string
		k8sVer      string
		fromK8sVer  string
		wantContain string
		wantErr     string
	}{
		{
			name:        "compatible pair without leading v",
			talosVer:    "1.14.0",
			k8sVer:      talos114MinK8s,
			wantContain: "compatible with Kubernetes",
		},
		{
			name:        "compatible pair with leading v",
			talosVer:    "v1.14.0",
			k8sVer:      "v" + talos114MinK8s,
			wantContain: "Talos 1.14.0 is compatible with Kubernetes " + talos114MinK8s,
		},
		{
			name:     "kubernetes too new for talos",
			talosVer: "v1.14.0",
			k8sVer:   "v" + talos114TooNewK8s,
			wantErr:  "too new to be used with Talos 1.14.0",
		},
		{
			name:     "kubernetes too old for talos",
			talosVer: "v1.14.0",
			k8sVer:   "v1.20.0",
			wantErr:  "too old to be used with Talos 1.14.0",
		},
		{
			name:     "talos version newer than compatibility matrix",
			talosVer: "v1.99.0",
			k8sVer:   "v1.35.0",
			wantErr:  "compatibility with version 1.99.0 is not supported",
		},
		{
			name:     "talos version older than compatibility matrix",
			talosVer: "v1.1.0",
			k8sVer:   "v1.24.0",
			wantErr:  "compatibility with version 1.1.0 is not supported",
		},
		{
			name:        "valid single-minor upgrade path",
			talosVer:    "v1.16.0",
			k8sVer:      constants.DefaultKubernetesVersion,
			fromK8sVer:  prevMinorK8s,
			wantContain: "upgrade path",
		},
		{
			name:       "unsupported multi-minor upgrade path",
			talosVer:   "v1.16.0",
			k8sVer:     constants.DefaultKubernetesVersion,
			fromK8sVer: skipTwoMinorK8s,
			wantErr:    "unsupported upgrade path",
		},
		{
			name:     "invalid talos version",
			talosVer: "not-a-version",
			k8sVer:   "v1.35.0",
			wantErr:  "failed to parse Talos version",
		},
		{
			name:     "invalid kubernetes version",
			talosVer: "v1.14.0",
			k8sVer:   "not-a-version",
			wantErr:  "failed to parse Kubernetes version",
		},
		{
			name:       "invalid source kubernetes version",
			talosVer:   "v1.16.0",
			k8sVer:     constants.DefaultKubernetesVersion,
			fromK8sVer: "not-a-version",
			wantErr:    "failed to parse source Kubernetes version",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := compatibility.CheckKubernetesCompatibilityForTest(tt.talosVer, tt.k8sVer, tt.fromK8sVer)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Contains(t, got, tt.wantContain)
		})
	}
}
