// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package storage

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/dustin/go-humanize"
	blockdevice "github.com/siderolabs/go-blockdevice/v2/block"
	"go.uber.org/zap"

	machineruntime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/pkg/lvm"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/storage"
)

// prettySize renders an LVM raw byte-size column (reported with `--units b
// --nosuffix`, so a base-10 integer string) as a human-readable size. LVM may
// emit non-numeric values for size-typed columns ("" when not applicable,
// "auto" for read-ahead, etc.); those yield an empty string so the raw field
// remains the source of truth.
func prettySize(raw string) string {
	v, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return ""
	}

	return humanize.Bytes(v)
}

// LVMScanner is the subset of internal/pkg/lvm.LVM used by LVMScanController.
// Splitting it out lets tests inject a fake without touching /sbin/lvm.
type LVMScanner interface {
	VGS(ctx context.Context, opts lvm.VGSOptions) ([]lvm.VG, error)
	PVS(ctx context.Context, opts lvm.PVSOptions) ([]lvm.PV, error)
	LVS(ctx context.Context, opts lvm.LVSOptions) ([]lvm.LV, error)
}

// LVMScanController owns LVMVolumeGroupStatus / LVMPhysicalVolumeStatus /
// LVMLogicalVolumeStatus.
//
// Driven by LVMRefreshRequest (no poll). Runs vgs/pvs/lvs once per counter
// increment and echoes observed value into LVMRefreshStatus.
type LVMScanController struct {
	V1Alpha1Mode machineruntime.Mode
	LVM          LVMScanner
	// CheckAvailability overrides the live block check for synthetic controller fixtures.
	CheckAvailability func(string) error
	RetryInterval     time.Duration
	deferred          bool
}

func (ctrl *LVMScanController) availability(path string) error {
	if ctrl.CheckAvailability != nil {
		return ctrl.CheckAvailability(path)
	}

	return blockdevice.CheckAvailability(path)
}

type lvmPVSelection struct {
	devices     []string
	unavailable map[string]bool
	deferred    bool
	pathPVs     map[string][]string
	mpathOf     map[string]string
	pending     map[string]struct{}
}

// selectLVMPhysicalVolumes keeps report and activation eligibility identical.
// A component path is never substituted for an assembled or pending map.
func selectLVMPhysicalVolumes(volumes safe.List[*block.DiscoveredVolume], disks safe.List[*block.Disk], check func(string) error) lvmPVSelection {
	mpathOf, pending := multipathPaths(disks)
	selection := lvmPVSelection{
		unavailable: map[string]bool{},
		pathPVs:     map[string][]string{},
		mpathOf:     mpathOf,
		pending:     pending,
	}

	for volume := range volumes.All() {
		spec := volume.TypedSpec()
		if spec.Name != lvmPVSignature || skipLVMDevice(spec) {
			continue
		}

		if mapID, component := mpathOf[diskOf(volume)]; component {
			selection.pathPVs[mapID] = append(selection.pathPVs[mapID], spec.DevPath)
			// The component is intentionally invisible to LVM; the map must
			// itself appear in discovered volumes before the scan is complete.
			if !multipathPVPresent(volumes, mapID) {
				selection.deferred = true
			}

			continue
		}

		if _, waiting := pending[diskOf(volume)]; waiting {
			selection.deferred = true

			continue
		}

		if err := check(spec.DevPath); err != nil {
			selection.unavailable[spec.DevPath] = true
			selection.deferred = true

			continue
		}

		if !containsDevice(selection.devices, spec.DevPath) {
			selection.devices = append(selection.devices, spec.DevPath)
		}
	}

	slices.Sort(selection.devices)

	return selection
}

func multipathPVPresent(volumes safe.List[*block.DiscoveredVolume], mapID string) bool {
	for candidate := range volumes.All() {
		if diskOf(candidate) == mapID && candidate.TypedSpec().Name == lvmPVSignature && !skipLVMDevice(candidate.TypedSpec()) {
			return true
		}
	}

	return false
}

// Name implements controller.Controller interface.
func (ctrl *LVMScanController) Name() string {
	return "storage.LVMScanController"
}

// Inputs implements controller.Controller interface.
func (ctrl *LVMScanController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: block.NamespaceName,
			Type:      block.DiscoveredVolumeType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: block.NamespaceName,
			Type:      block.DiskType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: storage.NamespaceName,
			Type:      storage.LVMRefreshRequestType,
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *LVMScanController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: storage.LVMVolumeGroupStatusType,
			Kind: controller.OutputExclusive,
		},
		{
			Type: storage.LVMPhysicalVolumeStatusType,
			Kind: controller.OutputExclusive,
		},
		{
			Type: storage.LVMLogicalVolumeStatusType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
func (ctrl *LVMScanController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	// in container mode, no devices, nothing to scan
	if ctrl.V1Alpha1Mode == machineruntime.ModeContainer {
		return nil
	}

	var lastObserved int

	retryInterval := ctrl.RetryInterval
	if retryInterval <= 0 {
		retryInterval = 5 * time.Second
	}

	for {
		var retry <-chan time.Time
		if ctrl.deferred {
			retry = time.After(retryInterval)
		}

		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		case <-retry:
		}

		observed, attempted, err := ctrl.scanIfRequested(ctx, r, logger, lastObserved)
		if err != nil {
			return err
		}

		if attempted {
			lastObserved = observed
		}
	}
}

func (ctrl *LVMScanController) scanIfRequested(ctx context.Context, r controller.Runtime, logger *zap.Logger, lastObserved int) (int, bool, error) {
	req, err := safe.ReaderGetByID[*storage.LVMRefreshRequest](ctx, r, storage.RefreshID)
	if err != nil && !state.IsNotFoundError(err) {
		return 0, false, fmt.Errorf("get LVM refresh request: %w", err)
	}

	if req == nil || req.TypedSpec().Request == lastObserved && !ctrl.deferred {
		return 0, false, nil
	}

	observed := req.TypedSpec().Request

	if err := ctrl.scan(ctx, r, logger); err != nil {
		return 0, false, err
	}

	return observed, true, nil
}

var excludedLVMDevice = regexp.MustCompile(`^/dev/(drbd|nbd|rbd|zd)[0-9]+(p[0-9]+)?$`)

const lvmPVSignature = "lvm2-pv"

func skipLVMDevice(spec *block.DiscoveredVolumeSpec) bool {
	return spec.DevPath == "" || excludedLVMDevice.MatchString(spec.DevPath)
}

const lvmScanTimeout = time.Minute

func (ctrl *LVMScanController) scan(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	ctrl.deferred = false

	volumes, err := safe.ReaderListAll[*block.DiscoveredVolume](ctx, r)
	if err != nil {
		return fmt.Errorf("list discovered volumes: %w", err)
	}

	disks, err := safe.ReaderListAll[*block.Disk](ctx, r)
	if err != nil {
		return fmt.Errorf("list disks for LVM scan: %w", err)
	}

	selection := selectLVMPhysicalVolumes(volumes, disks, ctrl.availability)
	devices := selection.devices
	incomplete := selection.deferred
	ctrl.deferred = incomplete

	for path := range selection.unavailable {
		logger.Warn("deferring unavailable LVM physical volume", zap.String("device", path))
	}

	if len(devices) == 0 {
		if incomplete {
			return ctrl.protectPreviousVGs(ctx, r)
		}

		return ctrl.applyReports(ctx, r, nil, nil, nil)
	}

	if incomplete {
		return ctrl.scanPartial(ctx, r, logger, devices)
	}

	return ctrl.scanEligible(ctx, r, logger, devices, false)
}

func (ctrl *LVMScanController) scanPartial(ctx context.Context, r controller.Runtime, logger *zap.Logger, devices []string) error {
	// Revoke affected readiness before any LVM command can block on this list.
	if err := ctrl.protectOmittedPVs(ctx, r, devices); err != nil {
		return err
	}

	return ctrl.scanEligible(ctx, r, logger, devices, true)
}

func (ctrl *LVMScanController) scanEligible(ctx context.Context, r controller.Runtime, logger *zap.Logger, devices []string, incomplete bool) error {
	scanCtx, cancel := context.WithTimeout(ctx, lvmScanTimeout)
	defer cancel()

	vgs, pvs, lvs, complete, err := ctrl.scanReports(scanCtx, r, logger, devices)
	if err != nil {
		return err
	}

	if !complete {
		return nil
	}

	if incomplete {
		return ctrl.applyPartialReports(ctx, r, devices, vgs, pvs, lvs)
	}

	return ctrl.applyReports(ctx, r, vgs, pvs, lvs)
}

func (ctrl *LVMScanController) scanReports(ctx context.Context, r controller.Runtime, logger *zap.Logger, devices []string) ([]lvm.VG, []lvm.PV, []lvm.LV, bool, error) {
	vgs, err := ctrl.LVM.VGS(ctx, lvm.VGSOptions{Devices: devices})
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			logger.Debug("lvm binary not found; skipping LVM scan")

			return nil, nil, nil, false, nil
		}

		return nil, nil, nil, false, fmt.Errorf("vgs: %w", err)
	}

	if !ctrl.recheckScanDevices(devices) {
		ctrl.deferred = true

		return nil, nil, nil, false, ctrl.protectPreviousVGs(ctx, r)
	}

	pvs, err := ctrl.LVM.PVS(ctx, lvm.PVSOptions{Devices: devices})
	if err != nil {
		return nil, nil, nil, false, fmt.Errorf("pvs: %w", err)
	}

	if !ctrl.recheckScanDevices(devices) {
		ctrl.deferred = true

		return nil, nil, nil, false, ctrl.protectPreviousVGs(ctx, r)
	}

	lvs, err := ctrl.LVM.LVS(ctx, lvm.LVSOptions{Devices: devices})
	if err != nil {
		return nil, nil, nil, false, fmt.Errorf("lvs: %w", err)
	}

	if !ctrl.recheckScanDevices(devices) {
		ctrl.deferred = true

		return nil, nil, nil, false, ctrl.protectPreviousVGs(ctx, r)
	}

	return vgs, pvs, lvs, true, nil
}

func (ctrl *LVMScanController) applyPartialReports(ctx context.Context, r controller.Runtime, devices []string, vgs []lvm.VG, pvs []lvm.PV, lvs []lvm.LV) error {
	// An incomplete list cannot authorize cleanup or publication of a partially
	// observed VG. Retain the old rows but mark affected groups non-ready.
	oldPVs, err := safe.ReaderListAll[*storage.LVMPhysicalVolumeStatus](ctx, r)
	if err != nil {
		return fmt.Errorf("list previous LVM physical volumes: %w", err)
	}

	protected := map[string]bool{}

	for old := range oldPVs.All() {
		name := old.TypedSpec().VGName
		if name != "" && !containsDevice(devices, old.TypedSpec().Device) {
			protected[name] = true
		}
	}

	filteredVGs := completeVGReports(vgs, pvs, protected)
	for name := range protected {
		if err := ctrl.markVGPartial(ctx, r, name); err != nil {
			return err
		}
	}

	return ctrl.applyReportsWithoutCleanup(ctx, r, filteredVGs, filterProtectedPVs(pvs, protected), filterProtectedLVs(lvs, protected))
}

func filterProtectedPVs(pvs []lvm.PV, protected map[string]bool) []lvm.PV {
	filtered := pvs[:0]
	for _, pv := range pvs {
		if !protected[pv.VGName] {
			filtered = append(filtered, pv)
		}
	}

	return filtered
}

func filterProtectedLVs(lvs []lvm.LV, protected map[string]bool) []lvm.LV {
	filtered := lvs[:0]
	for _, lv := range lvs {
		if !protected[lv.VGName] {
			filtered = append(filtered, lv)
		}
	}

	return filtered
}

func completeVGReports(vgs []lvm.VG, pvs []lvm.PV, protected map[string]bool) []lvm.VG {
	counts := uniqueVGMemberCounts(pvs)

	filteredVGs := vgs[:0]
	for _, vg := range vgs {
		n, countErr := strconv.Atoi(vg.PVCount)
		if protected[vg.Name] || vg.Partial != "" || vg.MissingPVCount != "" && vg.MissingPVCount != "0" || countErr != nil || n != counts[vg.Name] {
			protected[vg.Name] = true

			continue
		}

		filteredVGs = append(filteredVGs, vg)
	}

	return filteredVGs
}

func uniqueVGMemberCounts(pvs []lvm.PV) map[string]int {
	counts := map[string]int{}
	seen := map[string]bool{}

	for _, pv := range pvs {
		key := pv.VGName + "\x00" + devKey(pv.Device)
		if pv.UUID != "" && !seen[key] {
			seen[key] = true
			counts[pv.VGName]++
		}
	}

	return counts
}

func (ctrl *LVMScanController) markVGPartial(ctx context.Context, r controller.Runtime, name string) error {
	old, err := safe.ReaderGetByID[*storage.LVMVolumeGroupStatus](ctx, r, name)
	if err != nil {
		if state.IsNotFoundError(err) {
			return nil
		}

		return fmt.Errorf("get protected VG %q: %w", name, err)
	}

	if err := safe.WriterModify(ctx, r, old, func(status *storage.LVMVolumeGroupStatus) error {
		status.TypedSpec().Partial = "partial"

		return nil
	}); err != nil {
		return fmt.Errorf("mark VG %q partial: %w", name, err)
	}

	return nil
}

func (ctrl *LVMScanController) protectOmittedPVs(ctx context.Context, r controller.Runtime, devices []string) error {
	oldPVs, err := safe.ReaderListAll[*storage.LVMPhysicalVolumeStatus](ctx, r)
	if err != nil {
		return fmt.Errorf("list previous LVM physical volumes: %w", err)
	}

	for old := range oldPVs.All() {
		if old.TypedSpec().VGName != "" && !containsDevice(devices, old.TypedSpec().Device) {
			if err := ctrl.markVGPartial(ctx, r, old.TypedSpec().VGName); err != nil {
				return err
			}
		}
	}

	return nil
}

func (ctrl *LVMScanController) protectPreviousVGs(ctx context.Context, r controller.Runtime) error {
	oldVGs, err := safe.ReaderListAll[*storage.LVMVolumeGroupStatus](ctx, r)
	if err != nil {
		return fmt.Errorf("list previous LVM volume groups: %w", err)
	}

	for vg := range oldVGs.All() {
		if err := ctrl.markVGPartial(ctx, r, vg.Metadata().ID()); err != nil {
			return err
		}
	}

	return nil
}

func (ctrl *LVMScanController) recheckScanDevices(devices []string) bool {
	for _, device := range devices {
		if ctrl.availability(device) != nil {
			return false
		}
	}

	return true
}

func (ctrl *LVMScanController) applyReportsWithoutCleanup(ctx context.Context, r controller.Runtime, vgs []lvm.VG, pvs []lvm.PV, lvs []lvm.LV) error {
	if err := ctrl.applyVGs(ctx, r, vgs, false); err != nil {
		return err
	}

	if err := ctrl.applyPVs(ctx, r, pvs, false); err != nil {
		return err
	}

	return ctrl.applyLVs(ctx, r, lvs, false)
}

func (ctrl *LVMScanController) applyReports(ctx context.Context, r controller.Runtime, vgs []lvm.VG, pvs []lvm.PV, lvs []lvm.LV) error {
	if err := ctrl.applyVGs(ctx, r, vgs, true); err != nil {
		return err
	}

	if err := ctrl.applyPVs(ctx, r, pvs, true); err != nil {
		return err
	}

	if err := ctrl.applyLVs(ctx, r, lvs, true); err != nil {
		return err
	}

	return nil
}

func (ctrl *LVMScanController) applyVGs(ctx context.Context, r controller.Runtime, vgs []lvm.VG, cleanup bool) error {
	if cleanup {
		r.StartTrackingOutputs()
	}

	for _, vg := range vgs {
		if err := safe.WriterModify(
			ctx, r,
			storage.NewLVMVolumeGroupStatus(storage.NamespaceName, vg.Name),
			func(s *storage.LVMVolumeGroupStatus) error {
				spec := s.TypedSpec()
				spec.Name = vg.Name
				spec.UUID = vg.UUID
				spec.Format = vg.Format
				spec.Permissions = vg.Permissions
				spec.Extendable = vg.Extendable
				spec.Exported = vg.Exported
				spec.Partial = vg.Partial
				spec.AllocationPolicy = vg.AllocationPolicy
				spec.Clustered = vg.Clustered
				spec.Shared = vg.Shared
				spec.Size = vg.Size
				spec.PrettySize = prettySize(vg.Size)
				spec.Free = vg.Free
				spec.PrettyFree = prettySize(vg.Free)
				spec.ExtentSize = vg.ExtentSize
				spec.ExtentCount = vg.ExtentCount
				spec.FreeExtentCount = vg.FreeExtentCount
				spec.MaxLV = vg.MaxLV
				spec.MaxPV = vg.MaxPV
				spec.LVCount = vg.LVCount
				spec.PVCount = vg.PVCount
				spec.SnapCount = vg.SnapCount
				spec.MissingPVCount = vg.MissingPVCount
				spec.SeqNo = vg.SeqNo
				spec.LockType = vg.LockType
				spec.SystemID = vg.SystemID
				spec.Tags = []string(vg.Tags)

				return nil
			},
		); err != nil {
			return fmt.Errorf("modify vg %q: %w", vg.Name, err)
		}
	}

	if cleanup {
		if err := safe.CleanupOutputs[*storage.LVMVolumeGroupStatus](ctx, r); err != nil {
			return fmt.Errorf("cleanup vg outputs: %w", err)
		}
	}

	return nil
}

func (ctrl *LVMScanController) applyPVs(ctx context.Context, r controller.Runtime, pvs []lvm.PV, cleanup bool) error {
	if cleanup {
		r.StartTrackingOutputs()
	}

	for _, pv := range pvs {
		// `pvs -a` enumerates every block device on the host; rows that are
		// not actual LVM PVs come back with an empty UUID. Skip them so we
		// don't publish a resource per loop/disk-partition device.
		if pv.UUID == "" {
			continue
		}

		if err := safe.WriterModify(
			ctx, r,
			storage.NewLVMPhysicalVolumeStatus(storage.NamespaceName, pvID(pv.Device)),
			func(s *storage.LVMPhysicalVolumeStatus) error {
				spec := s.TypedSpec()
				spec.Device = pv.Device
				spec.VGName = pv.VGName
				spec.UUID = pv.UUID
				spec.Format = pv.Format
				spec.Allocatable = pv.Allocatable
				spec.Exported = pv.Exported
				spec.Missing = pv.Missing
				spec.InUse = pv.InUse
				spec.Size = pv.Size
				spec.PrettySize = prettySize(pv.Size)
				spec.DeviceSize = pv.DeviceSize
				spec.PrettyDeviceSize = prettySize(pv.DeviceSize)
				spec.Free = pv.Free
				spec.PrettyFree = prettySize(pv.Free)
				spec.Used = pv.Used
				spec.PECount = pv.PECount
				spec.PEAllocCount = pv.PEAllocCount
				spec.Major = pv.Major
				spec.Minor = pv.Minor
				spec.Tags = []string(pv.Tags)

				return nil
			},
		); err != nil {
			return fmt.Errorf("modify pv %q: %w", pv.Device, err)
		}
	}

	if cleanup {
		if err := safe.CleanupOutputs[*storage.LVMPhysicalVolumeStatus](ctx, r); err != nil {
			return fmt.Errorf("cleanup pv outputs: %w", err)
		}
	}

	return nil
}

func (ctrl *LVMScanController) applyLVs(ctx context.Context, r controller.Runtime, lvs []lvm.LV, cleanup bool) error {
	if cleanup {
		r.StartTrackingOutputs()
	}

	for _, lv := range lvs {
		key := lv.FullName
		if key == "" {
			key = lv.Path
		}

		if err := safe.WriterModify(
			ctx, r,
			storage.NewLVMLogicalVolumeStatus(storage.NamespaceName, lvID(key)),
			func(s *storage.LVMLogicalVolumeStatus) error {
				spec := s.TypedSpec()
				spec.Path = lv.Path
				spec.DMPath = lv.DMPath
				spec.Name = lv.Name
				spec.FullName = lv.FullName
				spec.VGName = lv.VGName
				spec.UUID = lv.UUID
				spec.Layout = lv.Layout
				spec.Role = lv.Role
				spec.Permissions = lv.Permissions
				spec.AllocationPolicy = lv.AllocationPolicy
				spec.AllocationLocked = lv.AllocationLocked
				spec.FixedMinor = lv.FixedMinor
				spec.Active = lv.Active
				spec.ActiveLocally = lv.ActiveLocally
				spec.ActiveRemotely = lv.ActiveRemotely
				spec.ActiveExclusively = lv.ActiveExclusively
				spec.Suspended = lv.Suspended
				spec.DeviceOpen = lv.DeviceOpen
				spec.SkipActivation = lv.SkipActivation
				spec.Merging = lv.Merging
				spec.Converting = lv.Converting
				spec.Size = lv.Size
				spec.PrettySize = prettySize(lv.Size)
				spec.MetadataSize = lv.MetadataSize
				spec.ReadAhead = lv.ReadAhead
				spec.KernelMajor = lv.KernelMajor
				spec.KernelMinor = lv.KernelMinor
				spec.Origin = lv.Origin
				spec.OriginSize = lv.OriginSize
				spec.PoolLV = lv.PoolLV
				spec.DataLV = lv.DataLV
				spec.MetadataLV = lv.MetadataLV
				spec.MovePV = lv.MovePV
				spec.ConvertLV = lv.ConvertLV
				spec.WhenFull = lv.WhenFull
				spec.Tags = []string(lv.Tags)
				spec.CopyPercent = lv.CopyPercent
				spec.HealthStatus = lv.HealthStatus
				spec.Attr = lv.Attr
				spec.RaidSyncAction = lv.RaidSyncAction
				spec.RaidMismatchCount = lv.RaidMismatchCount

				return nil
			},
		); err != nil {
			return fmt.Errorf("modify lv %q: %w", key, err)
		}
	}

	if cleanup {
		if err := safe.CleanupOutputs[*storage.LVMLogicalVolumeStatus](ctx, r); err != nil {
			return fmt.Errorf("cleanup lv outputs: %w", err)
		}
	}

	return nil
}

// pvID derives a resource ID from a PV device path. /dev/sda1 → sda1.
// Slashes can't appear in COSI resource IDs.
func pvID(device string) string {
	return strings.TrimPrefix(strings.ReplaceAll(device, "/", "-"), "-dev-")
}

// lvID derives a resource ID from an LV path or full name.
// "/dev/vg0/data" → "vg0-data"; "vg0/data" → "vg0-data".
func lvID(key string) string {
	return strings.TrimPrefix(strings.ReplaceAll(key, "/", "-"), "-dev-")
}
