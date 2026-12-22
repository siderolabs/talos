// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package storagepool_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/cosi-project/runtime/pkg/state/impl/inmem"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/siderolabs/talos/internal/app/storagepool"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/resources/storage"
)

type listStream struct {
	grpc.ServerStream
	t     *testing.T
	files []*machine.StoragePoolServiceListResponse
}

func (stream *listStream) Context() context.Context { return stream.t.Context() }

func (stream *listStream) Send(file *machine.StoragePoolServiceListResponse) error {
	stream.files = append(stream.files, file)

	return nil
}

func TestList(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	st := state.WrapCore(inmem.NewState())
	svc := storagepool.NewService(st, zaptest.NewLogger(t))
	stream := &listStream{t: t}
	req := &machine.StoragePoolServiceListRequest{}
	require.Equal(t, codes.InvalidArgument, status.Code(svc.List(req, stream)))

	req.PoolId = "disks"
	require.Equal(t, codes.NotFound, status.Code(svc.List(req, stream)))

	pool := storage.NewStoragePoolStatus(storage.NamespaceName, req.PoolId)
	dir := t.TempDir()
	pool.TypedSpec().TargetPath = dir
	require.NoError(t, st.Create(ctx, pool))
	require.Equal(t, codes.FailedPrecondition, status.Code(svc.List(req, stream)))

	pool.TypedSpec().Phase = storage.StoragePoolPhaseReady
	require.NoError(t, st.Update(ctx, pool))
	require.NoError(t, svc.List(req, stream))
	require.Empty(t, stream.files)

	private := filepath.Join(dir, ".copy-on-use")
	require.NoError(t, os.Mkdir(private, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(private, "blob"), []byte("iso"), 0o600))
	require.NoError(t, os.Link(filepath.Join(private, "blob"), filepath.Join(dir, "install.raw")))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".stage"), nil, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "boot.qcow2"), []byte("disk"), 0o600))
	require.NoError(t, os.Symlink("boot.qcow2", filepath.Join(dir, "link")))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "nested"), 0o700))

	require.NoError(t, svc.List(req, stream))
	require.Len(t, stream.files, 2)
	require.Equal(t, "boot.qcow2", stream.files[0].Name)
	require.EqualValues(t, 4, stream.files[0].Size)
	require.Equal(t, "install.raw", stream.files[1].Name)
	require.EqualValues(t, 3, stream.files[1].Size)
}

func TestDelete(t *testing.T) {
	t.Parallel()

	const poolID, image = "disks", "test__boot.qcow2"

	id := storage.StoragePoolVolumeID(poolID, image)
	seed := hypervisor.NewCloudInitStatus(hypervisor.NamespaceName, "vm")
	seed.TypedSpec().Pool = poolID
	seed.TypedSpec().Name = image

	for _, tc := range []struct {
		test    string
		name    string
		marker  string
		ref     resource.Resource
		unready bool
		code    codes.Code
	}{
		{test: "unused", name: image, code: codes.OK},
		{test: "cloud-init", name: image, ref: seed, code: codes.FailedPrecondition},
		{test: "deleting", name: image, marker: storage.StoragePoolVolumeDeleteFinalizer(image), code: codes.FailedPrecondition},
		{test: "missing", name: "unknown.raw", code: codes.NotFound},
		{test: "empty", code: codes.InvalidArgument},
		{test: "traversal", name: "../disk", code: codes.InvalidArgument},
		{test: "private", name: ".copy-on-use", code: codes.InvalidArgument},
		{test: "symlink", name: "link", code: codes.FailedPrecondition},
		{test: "directory", name: "dir", code: codes.FailedPrecondition},
		{test: "unready", name: image, unready: true, code: codes.FailedPrecondition},
		{test: "busy", name: image, marker: storage.StoragePoolVolumeMutationFinalizer(image), code: codes.FailedPrecondition},
		{test: "retarget", name: image, marker: "storage.StoragePoolController/mutating/backing", code: codes.FailedPrecondition},
		{test: "requested", name: image, ref: storage.NewStoragePoolVolumeSpec(storage.NamespaceName, id), code: codes.FailedPrecondition},
		{test: "attached", name: image, ref: storage.NewStoragePoolVolumeStatus(storage.NamespaceName, id), code: codes.FailedPrecondition},
	} {
		t.Run(tc.test, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			dir := t.TempDir()
			path := filepath.Join(dir, image)
			require.NoError(t, os.WriteFile(path, []byte("disk"), 0o600))
			require.NoError(t, os.Symlink(image, filepath.Join(dir, "link")))
			require.NoError(t, os.Mkdir(filepath.Join(dir, "dir"), 0o700))

			st := state.WrapCore(inmem.NewState())
			pool := storage.NewStoragePoolStatus(storage.NamespaceName, poolID)

			pool.TypedSpec().TargetPath = dir
			if !tc.unready {
				pool.TypedSpec().Phase = storage.StoragePoolPhaseReady
			}

			if tc.marker != "" {
				pool.Metadata().Finalizers().Add(tc.marker)
			}

			require.NoError(t, st.Create(ctx, pool, state.WithCreateOwner("controller")))

			if tc.ref != nil {
				require.NoError(t, st.Create(ctx, tc.ref))
			}

			svc := storagepool.NewService(st, zaptest.NewLogger(t))
			_, err := svc.Delete(ctx, &machine.StoragePoolServiceDeleteRequest{PoolId: poolID, Name: tc.name})
			require.Equal(t, tc.code, status.Code(err), "%v", err)

			if tc.code == codes.OK {
				require.NoFileExists(t, path)
			} else {
				require.FileExists(t, path)
			}

			_, err = os.Readlink(filepath.Join(dir, "link"))
			require.NoError(t, err)
			require.DirExists(t, filepath.Join(dir, "dir"))

			current, err := st.Get(ctx, pool.Metadata())
			require.NoError(t, err)
			require.ElementsMatch(t, *pool.Metadata().Finalizers(), *current.Metadata().Finalizers())

			if tc.ref != nil {
				require.Equal(t, pool.Metadata().Version(), current.Metadata().Version())
			}
		})
	}
}

type claimObserver struct {
	state.CoreState
	onClaim func()
}

func (observer *claimObserver) Update(ctx context.Context, res resource.Resource, opts ...state.UpdateOption) error {
	if err := observer.CoreState.Update(ctx, res, opts...); err != nil {
		return err
	}

	if observer.onClaim != nil {
		after := observer.onClaim
		observer.onClaim = nil

		after()
	}

	return nil
}

func TestDeleteRechecksUsersAfterClaim(t *testing.T) {
	t.Parallel()

	const poolID, image = "disks", "boot.raw"

	ctx := t.Context()
	observer := &claimObserver{CoreState: inmem.NewState()}
	st := state.WrapCore(observer)
	pool := storage.NewStoragePoolStatus(storage.NamespaceName, poolID)
	pool.TypedSpec().Phase = storage.StoragePoolPhaseReady
	pool.TypedSpec().TargetPath = t.TempDir()
	path := filepath.Join(pool.TypedSpec().TargetPath, image)
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	require.NoError(t, st.Create(ctx, pool))

	resize := storage.StoragePoolVolumeMutationFinalizer(image)
	observer.onClaim = func() {
		ref := storage.NewStoragePoolVolumeSpec(storage.NamespaceName, storage.StoragePoolVolumeID(poolID, image))
		require.NoError(t, st.Create(ctx, ref))
		require.NoError(t, st.AddFinalizer(ctx, pool.Metadata(), resize))
	}

	svc := storagepool.NewService(st, zaptest.NewLogger(t))
	_, err := svc.Delete(ctx, &machine.StoragePoolServiceDeleteRequest{PoolId: poolID, Name: image})
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	require.FileExists(t, path)

	current, err := st.Get(ctx, pool.Metadata())
	require.NoError(t, err)
	require.ElementsMatch(t, []string{resize}, *current.Metadata().Finalizers())
}
