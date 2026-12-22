// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/client/multiplex"
)

func TestContentLibraryDeleteRequest(t *testing.T) {
	t.Parallel()

	hash := "sha256:" + strings.Repeat("a", 64)

	for _, tc := range []struct {
		name    string
		target  string
		force   bool
		object  bool
		wantErr bool
	}{
		{name: "alias", target: "image.iso"},
		{name: "object", target: hash, object: true},
		{name: "force object", target: hash, force: true, object: true},
		{name: "force alias", target: "image.iso", force: true, wantErr: true},
		{name: "invalid digest", target: "sha256:../escape", wantErr: true},
		{name: "reserved alias", target: "sha256:notes.iso", wantErr: true},
		{name: "uppercase digest", target: "sha256:" + strings.Repeat("A", 64), wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req, err := contentLibraryDeleteRequest("images", tc.target, tc.force)
			if tc.wantErr {
				require.Error(t, err)
				require.Nil(t, req)

				return
			}

			require.NoError(t, err)
			require.Equal(t, "images", req.GetLibraryId())
			require.Equal(t, tc.force, req.GetForce())

			encoded, err := req.MarshalVT()
			require.NoError(t, err)

			var decoded machine.ContentLibraryServiceDeleteRequest

			require.NoError(t, decoded.UnmarshalVT(encoded))
			require.Equal(t, req, &decoded)

			if tc.object {
				require.Equal(t, tc.target, req.GetSha256())
				require.Empty(t, req.GetName())
			} else {
				require.Equal(t, tc.target, req.GetName())
				require.Empty(t, req.GetSha256())
			}
		})
	}
}

func TestStoragePoolDeleteCommand(t *testing.T) {
	for _, path := range [][]string{
		{"storage-pool", "delete"},
		{"storage-pools", "d"},
		{"storage-pool", "rm"},
	} {
		cmd, args, err := hypervisorCmd.Find(append(path, "fast", "root.qcow2"))
		require.NoError(t, err)
		require.Same(t, storagePoolDeleteCmd, cmd)
		require.NoError(t, cmd.ValidateArgs(args))
	}

	require.Error(t, storagePoolDeleteCmd.ValidateArgs([]string{"fast"}))
	require.Error(t, storagePoolDeleteCmd.ValidateArgs([]string{"fast", "root.qcow2", "extra"}))
	require.Nil(t, storagePoolDeleteCmd.Flags().Lookup("force"))
}

func TestStoragePoolDeleteRequest(t *testing.T) {
	t.Parallel()

	req := storagePoolDeleteRequest("fast", "root.qcow2")
	require.Equal(t, "fast", req.GetPoolId())
	require.Equal(t, "root.qcow2", req.GetName())
}

func TestStoragePoolListCommand(t *testing.T) {
	for _, verb := range []string{"list", "l", "ls"} {
		cmd, args, err := hypervisorCmd.Find([]string{"storage-pool", verb, "fast"})
		require.NoError(t, err)
		require.Same(t, storagePoolListCmd, cmd)
		require.NoError(t, cmd.ValidateArgs(args))
	}

	require.Error(t, storagePoolListCmd.ValidateArgs(nil))
	require.Error(t, storagePoolListCmd.ValidateArgs([]string{"fast", "extra"}))
}

func TestWriteStoragePoolList(t *testing.T) {
	t.Parallel()

	type response = multiplex.Response[*machine.StoragePoolServiceListResponse]

	failure := errors.New("pool not found")
	failed := response{Node: "node1", Err: failure}
	volume := response{Node: "node2", Payload: &machine.StoragePoolServiceListResponse{Name: "root.qcow2", Size: 1500}}

	for _, tc := range []struct {
		name      string
		responses []response
		want      string
		wantErr   bool
	}{
		{
			name: "multiple volumes",
			responses: []response{
				volume,
				{Node: "node3", Payload: &machine.StoragePoolServiceListResponse{Name: "data.raw", Size: 512}},
			},
			want: "NODE NAME SIZE node2 root.qcow2 1.5 kB node3 data.raw 512 B",
		},
		{name: "empty", want: "NODE NAME SIZE"},
		{name: "failed", responses: []response{failed}, wantErr: true},
		{name: "partial", responses: []response{failed, volume}, want: "NODE NAME SIZE node2 root.qcow2 1.5 kB", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			responses := make(chan response, len(tc.responses))
			for _, resp := range tc.responses {
				responses <- resp
			}

			close(responses)

			var out strings.Builder

			err := writeStoragePoolList(&out, responses)
			if tc.wantErr {
				require.ErrorIs(t, err, failure)
				require.ErrorContains(t, err, "node1")
			} else {
				require.NoError(t, err)
			}

			require.Equal(t, tc.want, strings.Join(strings.Fields(out.String()), " "))
		})
	}
}
