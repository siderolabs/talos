// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package mgmt //nolint:testpackage

import (
	"io"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestKubernetesCompatibility(t *testing.T) {
	tests := []struct {
		name string
		args []string
		err  string
	}{
		{
			name: "supported pair",
			args: []string{"--talos-version=v1.14.8", "--kubernetes-version=v1.37.4"},
		},
		{
			name: "unsupported pair",
			args: []string{"--talos-version=v1.14.8", "--kubernetes-version=1.38.0"},
			err:  "version of Kubernetes 1.38.0 is too new to be used with Talos 1.14.8",
		},
		{
			name: "newer Talos patch with a supported Kubernetes version",
			args: []string{"--talos-version=v1.14.9", "--kubernetes-version=1.37.4"},
			err:  "Talos version v1.14.9 is newer than talosctl version v1.14.8",
		},
		{
			name: "supported upgrade path",
			args: []string{"--talos-version=1.14.8", "--kubernetes-version=v1.37.4", "--from-kubernetes-version=v1.36.0"},
		},
		{
			name: "unsupported upgrade path",
			args: []string{"--talos-version=1.14.8", "--kubernetes-version=v1.37.4", "--from-kubernetes-version=v1.35.0"},
			err:  `unsupported upgrade path 1.35->1.37 (from "1.35.0" to "1.37.4")`,
		},
		{
			name: "invalid source version",
			args: []string{"--talos-version=1.14.8", "--kubernetes-version=v1.37.4", "--from-kubernetes-version="},
			err:  "error creating upgrade path error parsing from version",
		},
		{
			name: "missing required flag",
			args: []string{"--talos-version=v1.14.8"},
			err:  `required flag(s) "kubernetes-version" not set`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := newCompatibilityCmd("v1.14.8")
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)
			cmd.SetArgs(append([]string{"kubernetes"}, tt.args...))

			err := cmd.ExecuteContext(t.Context())
			if tt.err == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tt.err)
			}
		})
	}
}
