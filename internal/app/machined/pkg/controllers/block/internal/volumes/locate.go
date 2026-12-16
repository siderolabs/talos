// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package volumes

import (
	"context"
	"fmt"
	"os"

	celgo "cel.dev/cel-go/cel"
	"github.com/siderolabs/gen/value"
	"github.com/siderolabs/gen/xerrors"
	"go.uber.org/zap"

	blockpb "github.com/siderolabs/talos/pkg/machinery/api/resource/definitions/block"
	"github.com/siderolabs/talos/pkg/machinery/cel"
	"github.com/siderolabs/talos/pkg/machinery/cel/celenv"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

// LocateAndProvision locates and provisions a volume.
func LocateAndProvision(ctx context.Context, logger *zap.Logger, vc ManagerContext) error {
	// 1. Setup common status fields
	vc.Status.MountSpec = vc.Cfg.TypedSpec().Mount
	vc.Status.SymlinkSpec = vc.Cfg.TypedSpec().Symlink

	// A tmpfs is mounted from its parameters alone, so invalid ones fail the volume before it is ready.
	if vc.Cfg.TypedSpec().Type == block.VolumeTypeTmpfs {
		if err := block.ValidateTmpfsParameters(vc.Cfg.TypedSpec().Mount.Parameters); err != nil {
			return fmt.Errorf("invalid tmpfs volume: %w", err)
		}
	}

	// 2. Handle simple types (Tmpfs, Overlay, External, etc.)
	// If handled, we return early.
	if done := handleSimpleVolumeTypes(vc); done {
		return nil
	}

	// 3. Validation for Disk/Partition types
	if value.IsZero(vc.Cfg.TypedSpec().Locator) {
		return fmt.Errorf("volume locator is not set")
	}

	// 4. Attempt to locate an existing volume
	located, err := locateExistingVolume(vc)
	if err != nil {
		return err
	}

	switch located {
	case locateFound:
		return nil
	case locatePending:
		// the locator depends on something not known yet (e.g. the boot disk): wait
		vc.Status.Phase = block.VolumePhaseWaiting

		return nil
	case locateNotFound:
	}

	// 5. Handle Waiting State
	// If not found and devices aren't ready, we must wait.
	if !vc.DevicesReady {
		vc.Status.Phase = block.VolumePhaseWaiting

		return nil
	}

	// 6. Provision new volume
	return provisionNewVolume(ctx, logger, vc)
}

// handleSimpleVolumeTypes handles non-provisionable types.
// Returns true if the volume type was handled.
func handleSimpleVolumeTypes(vc ManagerContext) bool {
	spec := vc.Cfg.TypedSpec()

	switch spec.Type {
	case block.VolumeTypeTmpfs:
		vc.Status.Phase = block.VolumePhaseReady
		vc.Status.Filesystem = block.FilesystemTypeTmpfs

		// The parameters are only applied on mount, so the size is set once the volume is ready.
		// A size which can't be resolved (a percentage of the memory) is reported as unknown.
		if size, ok := block.TmpfsSize(spec.Mount.Parameters, uint64(os.Getpagesize())); ok {
			vc.Status.SetSize(size)
		} else {
			vc.Status.Size = 0
			vc.Status.PrettySize = ""
		}

		return true

	case block.VolumeTypeDirectory, block.VolumeTypeSymlink, block.VolumeTypeOverlay:
		vc.Status.Phase = block.VolumePhaseReady

		return true

	case block.VolumeTypeExternal:
		vc.Status.Phase = block.VolumePhaseReady
		vc.Status.Filesystem = spec.Provisioning.FilesystemSpec.Type
		vc.Status.Location = spec.Provisioning.DiskSelector.External
		vc.Status.MountLocation = spec.Provisioning.DiskSelector.External

		return true

	case block.VolumeTypeDisk, block.VolumeTypePartition:
		fallthrough

	default:
		return false
	}
}

// locateResult is the result of locating an existing volume.
type locateResult int

const (
	// locateNotFound means that no volume matches the locator.
	locateNotFound locateResult = iota
	// locateFound means that the volume was located.
	locateFound
	// locatePending means that the locator can't be evaluated yet, as it depends on something not known yet
	// (e.g. the boot disk, or the system disk).
	locatePending
)

// evalPartial evaluates a locator which might depend on unknown variables.
//
// It returns whether the expression matches, or false and pending set if the result depends on the unknown variables.
func evalPartial(expr cel.Expression, env *celgo.Env, values map[string]any, unknowns []string) (matches, pending bool, err error) {
	result, err := expr.EvalBoolPartial(env, values, unknowns...)
	if err != nil {
		return false, false, err
	}

	val, ok := result.Get()

	return val, !ok, nil
}

// locateExistingVolume iterates through discovered volumes or disks to find a match.
//
// For disk volumes with a DiskMatch locator the function iterates over disks
// (each disk is evaluated exactly once) and then picks the best discovered
// volume for the matched disk.  For all other volume types it iterates over
// discovered volumes and returns on the first match.
func locateExistingVolume(vc ManagerContext) (locateResult, error) {
	spec := vc.Cfg.TypedSpec()

	switch {
	case !spec.Locator.DiskMatch.IsZero():
		if spec.Type != block.VolumeTypeDisk {
			return locateNotFound, fmt.Errorf("DiskMatch locator is only valid for disk volumes")
		}

		return locateDiskByDiskMatch(vc)
	case !spec.Locator.Match.IsZero():
		return locateVolumeByMatch(vc)
	default:
		return locateNotFound, fmt.Errorf("no locator expression set for volume")
	}
}

// locateDiskByDiskMatch handles VolumeTypeDisk with Locator.DiskMatch.
//
// It iterates over disks (not discovered volumes), so each physical disk is
// evaluated exactly once. If more than one disk matches, an error is returned.
// The best discovered volume for the matched disk is then selected, preferring
// whole-disk entries over partition entries.
//
//nolint:gocyclo
func locateDiskByDiskMatch(vc ManagerContext) (locateResult, error) {
	spec := vc.Cfg.TypedSpec()
	env := celenv.DiskLocator()

	var (
		matchedDisks []string
		anyPending   bool
	)

	for _, diskCtx := range vc.Disks {
		values, unknowns := vc.diskCELContext(diskCtx.Disk)

		matches, pending, err := evalPartial(spec.Locator.DiskMatch, env, values, unknowns)
		if err != nil {
			return locateNotFound, fmt.Errorf("error evaluating disk locator: %w", err)
		}

		anyPending = anyPending || pending

		if matches {
			matchedDisks = append(matchedDisks, diskCtx.Disk.DevPath)
		}
	}

	if anyPending {
		return locatePending, nil
	}

	if len(matchedDisks) > 1 {
		return locateNotFound, fmt.Errorf("multiple disks matched locator for disk volume; matched disks: %v", matchedDisks)
	}

	if len(matchedDisks) == 0 {
		return locateNotFound, nil
	}

	diskDev := matchedDisks[0]

	// Find the best discovered volume for this disk, preferring whole-disk
	// entries (ParentDevPath == "") over partition entries.
	var matchedVol *blockpb.DiscoveredVolumeSpec

	for _, dv := range vc.DiscoveredVolumes {
		if dv.DevPath != diskDev && dv.ParentDevPath != diskDev {
			continue
		}

		// a partition without a device (e.g. of an ISO image on a CD-ROM) can't be used
		if dv.DevPath == "" {
			continue
		}

		if matchedVol == nil || (matchedVol.ParentDevPath != "" && dv.ParentDevPath == "") {
			matchedVol = dv
		}
	}

	if matchedVol != nil {
		applyLocatedStatus(vc, matchedVol)

		return locateFound, nil
	}

	return locateNotFound, nil
}

// locateVolumeByMatch handles volumes with Locator.Match (a CEL expression
// evaluated against each discovered volume).
//
// If several volumes match, the one on the system disk (if it's known) is preferred, otherwise the first one is located.
//
// The volume is not located while the locator can't be evaluated for some volume yet: it might be the one which
// should be located.
func locateVolumeByMatch(vc ManagerContext) (locateResult, error) {
	spec := vc.Cfg.TypedSpec()
	env := celenv.VolumeLocator()

	var (
		matchedVol   *blockpb.DiscoveredVolumeSpec
		onSystemDisk bool
	)

	for _, dv := range vc.DiscoveredVolumes {
		// a partition without a device (e.g. of an ISO image on a CD-ROM) can't be used
		if dv.DevPath == "" {
			continue
		}

		values, unknowns := vc.volumeCELContext(dv)

		matches, pending, err := evalPartial(spec.Locator.Match, env, values, unknowns)
		if err != nil {
			return locateNotFound, fmt.Errorf("error evaluating volume locator: %w", err)
		}

		if pending {
			return locatePending, nil
		}

		if !matches {
			continue
		}

		dvOnSystemDisk := vc.SystemDisk.is(volumeDiskDevPath(dv))

		if matchedVol == nil || (dvOnSystemDisk && !onSystemDisk) {
			matchedVol, onSystemDisk = dv, dvOnSystemDisk
		}
	}

	if matchedVol == nil {
		return locateNotFound, nil
	}

	applyLocatedStatus(vc, matchedVol)

	return locateFound, nil
}

// applyLocatedStatus updates the status when a volume is found.
func applyLocatedStatus(vc ManagerContext, vol *blockpb.DiscoveredVolumeSpec) {
	vc.Status.Phase = block.VolumePhaseLocated
	vc.Status.Location = vol.DevPath
	vc.Status.PartitionIndex = int(vol.PartitionIndex)
	vc.Status.ParentLocation = vol.ParentDevPath
	vc.Status.UUID = vol.Uuid
	vc.Status.PartitionUUID = vol.PartitionUuid
	vc.Status.SetSize(vol.Size)
}

// provisionNewVolume handles the creation/provisioning of missing volumes.
func provisionNewVolume(ctx context.Context, logger *zap.Logger, vc ManagerContext) error {
	spec := vc.Cfg.TypedSpec()

	// Pre-checks
	if value.IsZero(spec.Provisioning) {
		vc.Status.Phase = block.VolumePhaseMissing

		return nil
	}

	if !vc.PreviousWaveProvisioned {
		vc.Status.Phase = block.VolumePhaseWaiting

		return nil
	}

	// 1. Find candidate disks
	candidates, pending, err := findCandidateDisks(vc)
	if err != nil {
		return err
	}

	if pending {
		// the selector depends on something not known yet (e.g. the system disk): wait
		vc.Status.Phase = block.VolumePhaseWaiting

		return nil
	}

	logger.Debug("matched disks", zap.Strings("disks", candidates))

	// 2. Select the best fit
	pickedDisk, diskRes, err := selectBestDisk(logger, candidates, vc.Cfg)
	if err != nil {
		return err
	}

	logger.Debug("picked disk", zap.String("disk", pickedDisk))

	// 3. Apply Provisioning (Update status or Create Partition)
	return applyProvisioning(ctx, logger, vc, pickedDisk, diskRes)
}

// findCandidateDisks filters available disks based on the selector.
//
// If the selector can't be evaluated yet for some disk, pending is returned.
func findCandidateDisks(vc ManagerContext) (candidates []string, pending bool, err error) {
	var matchedDisks []string

	spec := vc.Cfg.TypedSpec()

	for _, diskCtx := range vc.Disks {
		if diskCtx.Disk.Readonly {
			continue
		}

		values, unknowns := vc.diskCELContext(diskCtx.Disk)

		matches, diskPending, err := evalPartial(spec.Provisioning.DiskSelector.Match, celenv.DiskLocator(), values, unknowns)
		if err != nil {
			return nil, false, fmt.Errorf("error evaluating disk locator: %w", err)
		}

		if diskPending {
			return nil, true, nil
		}

		if matches {
			matchedDisks = append(matchedDisks, diskCtx.Disk.DevPath)
		}
	}

	if len(matchedDisks) == 0 {
		return nil, false, fmt.Errorf("no disks matched selector for volume")
	}

	if spec.Type == block.VolumeTypeDisk && len(matchedDisks) > 1 {
		return nil, false, fmt.Errorf("multiple disks matched locator for disk volume; matched disks: %v", matchedDisks)
	}

	return matchedDisks, false, nil
}

// selectBestDisk analyzes candidates and picks the one that satisfies constraints.
func selectBestDisk(logger *zap.Logger, candidates []string, cfg *block.VolumeConfig) (string, CheckDiskResult, error) {
	var (
		pickedDisk      string
		finalResult     CheckDiskResult
		rejectedReasons = map[DiskRejectedReason]int{}
	)

	for _, disk := range candidates {
		res := CheckDiskForProvisioning(logger, disk, cfg)
		if res.CanProvision {
			pickedDisk = disk
			finalResult = res

			break
		}

		rejectedReasons[res.RejectedReason]++
	}

	if pickedDisk == "" {
		err := xerrors.NewTaggedf[Retryable](
			"no disks matched for volume (%d matched selector): %d have not enough space, %d have wrong format, %d have other issues",
			len(candidates),
			rejectedReasons[NotEnoughSpace],
			rejectedReasons[WrongFormat],
			rejectedReasons[GeneralError],
		)

		return "", CheckDiskResult{}, err
	}

	return pickedDisk, finalResult, nil
}

// applyProvisioning performs the final provisioning step.
func applyProvisioning(ctx context.Context, logger *zap.Logger, vc ManagerContext, disk string, res CheckDiskResult) error {
	switch vc.Cfg.TypedSpec().Type {
	case block.VolumeTypeDisk:
		vc.Status.Phase = block.VolumePhaseProvisioned
		vc.Status.Location = disk
		vc.Status.ParentLocation = ""
		vc.Status.SetSize(res.DiskSize)

	case block.VolumeTypePartition:
		partRes, err := CreatePartition(ctx, logger, disk, vc.Cfg, res.HasGPT)
		if err != nil {
			return fmt.Errorf("error creating partition: %w", err)
		}

		vc.Status.Phase = block.VolumePhaseProvisioned
		vc.Status.Location = partRes.PartitionDevName
		vc.Status.PartitionIndex = partRes.PartitionIdx
		vc.Status.ParentLocation = disk
		vc.Status.PartitionUUID = partRes.Partition.PartGUID.String()
		vc.Status.SetSize(partRes.Size)

	case block.VolumeTypeTmpfs, block.VolumeTypeDirectory, block.VolumeTypeSymlink, block.VolumeTypeOverlay, block.VolumeTypeExternal:
		fallthrough

	default:
		panic(fmt.Sprintf("unexpected volume type: %s", vc.Cfg.TypedSpec().Type))
	}

	return nil
}
