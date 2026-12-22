// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package storagepool implements implements machine.StoragePoolService.
package storagepool

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/siderolabs/talos/internal/app/storagepool/internal/owners"
	"github.com/siderolabs/talos/internal/pkg/libvirt/storage/copyowner"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/resources/storage"
)

type Service struct {
	machine.UnimplementedStoragePoolServiceServer

	state  state.State
	logger *zap.Logger
}

func NewService(st state.State, logger *zap.Logger) *Service {
	return &Service{state: st, logger: logger}
}

func (svc *Service) List(req *machine.StoragePoolServiceListRequest, stream grpc.ServerStreamingServer[machine.StoragePoolServiceListResponse]) error {
	pool, err := svc.getPool(stream.Context(), req.GetPoolId())
	if err != nil {
		return err
	}

	root, err := os.OpenRoot(pool.TypedSpec().TargetPath)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to open storage pool %q: %v", req.GetPoolId(), err)
	}

	defer svc.closePool(root)

	return listImages(root, req.GetPoolId(), stream)
}

func (svc *Service) closePool(root *os.Root) {
	if err := root.Close(); err != nil {
		svc.logger.Error("failed to close storage pool", zap.String("path", root.Name()), zap.Error(err))
	}
}

func listImages(root *os.Root, poolID string, stream grpc.ServerStreamingServer[machine.StoragePoolServiceListResponse]) error {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return status.Errorf(codes.Internal, "failed to list storage pool %q: %v", poolID, err)
	}

	for _, entry := range entries {
		if !owners.ValidName(entry.Name()) || !entry.Type().IsRegular() {
			continue
		}

		info, err := root.Lstat(entry.Name())
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			return status.Errorf(codes.Internal, "failed to inspect storage pool image %q: %v", entry.Name(), err)
		}

		if !info.Mode().IsRegular() {
			continue
		}

		if err = stream.Send(&machine.StoragePoolServiceListResponse{Name: entry.Name(), Size: uint64(info.Size())}); err != nil {
			return err
		}
	}

	return nil
}

func (svc *Service) Delete(ctx context.Context, req *machine.StoragePoolServiceDeleteRequest) (*machine.StoragePoolServiceDeleteResponse, error) {
	poolID, name := req.GetPoolId(), req.GetName()
	if !owners.ValidName(name) {
		return nil, status.Errorf(codes.InvalidArgument, "invalid storage pool image name %q", name)
	}

	marker := storage.StoragePoolVolumeDeleteFinalizer(name)

	pool, err := svc.claim(ctx, poolID, name)
	if err != nil {
		return nil, err
	}

	defer func() {
		if err := svc.state.RemoveFinalizer(context.WithoutCancel(ctx), pool.Metadata(), marker); err != nil {
			svc.logger.Error("failed to release storage pool image", zap.String("pool", poolID), zap.String("name", name), zap.Error(err))
		}
	}()

	if err = svc.checkUnused(ctx, poolID, name); err != nil {
		return nil, err
	}

	root, err := os.OpenRoot(pool.TypedSpec().TargetPath)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to open storage pool %q: %v", poolID, err)
	}

	defer svc.closePool(root)

	if err = deleteImage(root, poolID, name); err != nil {
		return nil, err
	}

	svc.logger.Info("deleted storage pool image", zap.String("pool", poolID), zap.String("name", name))

	return &machine.StoragePoolServiceDeleteResponse{}, nil
}

func deleteImage(root *os.Root, poolID, name string) error {
	id := storage.StoragePoolVolumeID(poolID, name)

	info, err := root.Lstat(name)
	if err == nil {
		if !info.Mode().IsRegular() {
			return status.Errorf(codes.FailedPrecondition, "storage pool image %q is not a regular file", id)
		}

		if err = owners.Remove(root, name, info); err != nil {
			return status.Errorf(codes.Internal, "failed to remove ownership records for %q: %v", id, err)
		}

		err = owners.RemoveUnchanged(root, name, info)
	}

	if errors.Is(err, fs.ErrNotExist) {
		return status.Errorf(codes.NotFound, "storage pool image %q not found", id)
	}

	if err != nil {
		return status.Errorf(codes.Internal, "failed to delete storage pool image %q: %v", id, err)
	}

	if err = copyowner.Sync(root, "."); err != nil {
		return status.Errorf(codes.Internal, "failed to sync storage pool %q: %v", poolID, err)
	}

	return nil
}

func (svc *Service) getPool(ctx context.Context, poolID string) (*storage.StoragePoolStatus, error) {
	if poolID == "" {
		return nil, status.Error(codes.InvalidArgument, "pool_id is required")
	}

	pool, err := safe.StateGetByID[*storage.StoragePoolStatus](ctx, svc.state, poolID)
	if state.IsNotFoundError(err) {
		return nil, status.Errorf(codes.NotFound, "storage pool %q is not configured", poolID)
	}

	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get storage pool %q: %v", poolID, err)
	}

	return pool, checkPool(pool)
}

func checkPool(pool *storage.StoragePoolStatus) error {
	if pool.Metadata().Phase() != resource.PhaseRunning || pool.TypedSpec().Phase != storage.StoragePoolPhaseReady ||
		pool.TypedSpec().TargetPath == "" || pool.Metadata().Finalizers().Has("storage.StoragePoolController/mutating/backing") {
		return status.Errorf(codes.FailedPrecondition, "storage pool %q is not ready", pool.Metadata().ID())
	}

	return nil
}

func (svc *Service) checkUnused(ctx context.Context, poolID, name string) error {
	id := storage.StoragePoolVolumeID(poolID, name)
	for _, kind := range []resource.Type{storage.StoragePoolVolumeSpecType, storage.StoragePoolVolumeStatusType} {
		md := resource.NewMetadata(storage.NamespaceName, kind, id, resource.VersionUndefined)
		if _, err := svc.state.Get(ctx, md); err == nil {
			return status.Errorf(codes.FailedPrecondition, "storage pool image %q is still in use", id)
		} else if !state.IsNotFoundError(err) {
			return status.Errorf(codes.Internal, "failed to check storage pool image %q: %v", id, err)
		}
	}

	seeds, err := safe.StateListAll[*hypervisor.CloudInitStatus](ctx, svc.state)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to check cloud-init images: %v", err)
	}

	for seed := range seeds.All() {
		if seed.TypedSpec().Pool == poolID && seed.TypedSpec().Name == name {
			return status.Errorf(codes.FailedPrecondition, "storage pool image %q is still in use", id)
		}
	}

	return nil
}

func (svc *Service) claim(ctx context.Context, poolID, name string) (*storage.StoragePoolStatus, error) {
	pool, err := svc.getPool(ctx, poolID)
	if err != nil {
		return nil, err
	}

	if err = svc.checkUnused(ctx, poolID, name); err != nil {
		return nil, err
	}

	pool, err = safe.StateUpdateWithConflicts(ctx, svc.state, pool.Metadata(), func(current *storage.StoragePoolStatus) error {
		if err := checkPool(current); err != nil {
			return err
		}

		if storage.StoragePoolVolumeBusy(current, name) {
			return status.Errorf(codes.FailedPrecondition, "storage pool %q is busy", poolID)
		}

		current.Metadata().Finalizers().Add(storage.StoragePoolVolumeDeleteFinalizer(name))

		return nil
	}, state.WithUpdateOwner(pool.Metadata().Owner()), state.WithExpectedPhase(resource.PhaseRunning))
	if state.IsPhaseConflictError(err) {
		return nil, status.Errorf(codes.FailedPrecondition, "storage pool %q is going away", poolID)
	}

	if err != nil && status.Code(err) != codes.FailedPrecondition {
		return nil, status.Errorf(codes.Internal, "failed to claim storage pool %q: %v", poolID, err)
	}

	return pool, err
}
