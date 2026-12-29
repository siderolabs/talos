// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package block

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/xerrors"
	"github.com/siderolabs/go-blockdevice/v2/blkid"
	blockdev "github.com/siderolabs/go-blockdevice/v2/block"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/block/internal/deviceprobe"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

const (
	// defaultProbeTimeout is long enough for a slow device (e.g. a disk spinning up, or a command retried by the
	// kernel) to respond, as a device which exceeds it is considered to have no volumes.
	defaultProbeTimeout = time.Minute

	// maxActiveProbes limits the probes running in parallel, the probes which timed out are not counted.
	maxActiveProbes = 32

	// failedProbeRetryInterval is the interval to probe a device again after an unexpected failure.
	failedProbeRetryInterval = 10 * time.Second

	// unavailableRetryInterval is the interval to check again a device which can't be safely opened right now.
	unavailableRetryInterval = 2 * time.Second
)

// DiscoveryController provides a filesystem/partition discovery for blockdevices.
//
// Every device is probed in a goroutine of its own, as a probe of a device which doesn't respond might block
// forever: such a device should affect neither the discovery of other devices nor the boot.
type DiscoveryController struct {
	// Probe probes a device, defaults to deviceprobe.Probe.
	Probe func(logger *zap.Logger, id string) (*deviceprobe.Result, error)

	// ProbeTimeout is the time after which the discovery refresh doesn't wait for a probe, defaults to a minute.
	ProbeTimeout time.Duration

	// CheckAvailability overrides the live pre-open check of the default probe when provided.
	CheckAvailability func(string) error
}

// Name implements controller.Controller interface.
func (ctrl *DiscoveryController) Name() string {
	return "block.DiscoveryController"
}

// Inputs implements controller.Controller interface.
func (ctrl *DiscoveryController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: block.NamespaceName,
			Type:      block.DeviceType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: block.NamespaceName,
			Type:      block.DiscoveryRefreshRequestType,
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *DiscoveryController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: block.DiscoveredVolumeType,
			Kind: controller.OutputExclusive,
		},
		{
			Type: block.DiscoveryRefreshStatusType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
func (ctrl *DiscoveryController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	// release the probes which finish after the controller is done
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	d := &discovery{
		ctrl:     ctrl,
		observed: map[string]deviceIdentity{},
		pending:  map[string]time.Time{},
		running:  map[string]*runningProbe{},
		refresh:  map[string]struct{}{},
		outcomes: make(chan probeOutcome),
	}

	rescanTicker := time.NewTicker(100 * time.Millisecond)
	defer rescanTicker.Stop()

	for {
		var err error

		select {
		case <-ctx.Done():
			return nil
		case <-rescanTicker.C:
			err = d.startProbes(ctx, r, logger)
		case outcome := <-d.outcomes:
			err = d.finishProbe(ctx, r, logger, outcome)
		case <-r.EventCh():
			err = d.observeDevices(ctx, r)
		}

		if err != nil {
			return err
		}

		if err = d.publishRefreshStatus(ctx, r); err != nil {
			return err
		}
	}
}

// discovery is the state of a controller run, it is only accessed from the controller loop.
type discovery struct {
	ctrl *DiscoveryController

	// observed holds the last observed generation and major of each device.
	//
	// when either of them changes, the device might have changed and might need to be re-probed.
	observed map[string]deviceIdentity

	// pending holds the devices to be probed, with the earliest time to do that.
	pending map[string]time.Time

	// running holds the probe running for each device.
	running map[string]*runningProbe

	// outcomes delivers the outcomes of the running probes.
	outcomes chan probeOutcome

	// refresh holds the devices which are still to be probed to complete the refresh request.
	refresh map[string]struct{}

	// whenever new DiscoveryRefresh requests are received, the devices are re-probed.
	refreshRequested, refreshCompleted int
}

// runningProbe is a probe which has not finished yet.
type runningProbe struct {
	device   *block.Device
	started  time.Time
	timedOut bool
}

// probeOutcome is what a finished probe reports.
type probeOutcome struct {
	probe  *runningProbe
	result *deviceprobe.Result
	err    error
}

// observeDevices schedules the probes for new, changed and removed devices.
//
//nolint:gocyclo,cyclop
func (d *discovery) observeDevices(ctx context.Context, r controller.Reader) error {
	refreshRequest, err := safe.ReaderGetByID[*block.DiscoveryRefreshRequest](ctx, r, block.RefreshID)
	if err != nil && !state.IsNotFoundError(err) {
		return fmt.Errorf("failed to get refresh request: %w", err)
	}

	devices, err := safe.ReaderListAll[*block.Device](ctx, r)
	if err != nil {
		return fmt.Errorf("failed to list devices: %w", err)
	}

	// a new refresh request forces re-probe of all devices
	refresh := refreshRequest != nil && refreshRequest.TypedSpec().Request != d.refreshRequested
	if refresh {
		d.refreshRequested = refreshRequest.TypedSpec().Request
	}

	parents := map[string]string{}
	allDevices := map[string]struct{}{}

	for device := range devices.All() {
		if device.TypedSpec().Major == 1 {
			// ignore ram disks (/dev/ramX), major number is 1
			// ref: https://www.kernel.org/doc/Documentation/admin-guide/devices.txt
			// ref: https://github.com/util-linux/util-linux/blob/c0207d354ee47fb56acfa64b03b5b559bb301280/misc-utils/lsblk.c#L2697-L2699
			continue
		}

		id := device.Metadata().ID()
		allDevices[id] = struct{}{}

		// DRBD devices are never probed, not even on behalf of their parent
		if device.TypedSpec().Parent != "" && device.TypedSpec().Major != blockdev.DRBDMajor {
			parents[id] = device.TypedSpec().Parent
		}

		identity := deviceIdentity{generation: device.TypedSpec().Generation, major: device.TypedSpec().Major}

		previous, observed := d.observed[id]
		if !refresh && observed && previous == identity {
			continue
		}

		if observed && previous.major != identity.major {
			// this is another device with the same name, so the probe of the old one doesn't matter anymore
			delete(d.running, id)
		}

		d.pending[id] = time.Time{}
		d.observed[id] = identity

		if refresh {
			d.refresh[id] = struct{}{}
		}
	}

	// remove child devices if the parent is marked for rescan
	for id := range d.pending {
		parent, ok := parents[id]
		if !ok {
			continue
		}

		if _, ok = d.pending[parent]; !ok {
			continue
		}

		// the parent is probed on behalf of the child, so it can't be delayed anymore
		d.pending[parent] = time.Time{}
		delete(d.pending, id)

		if _, ok = d.refresh[id]; ok {
			d.refresh[parent] = struct{}{}
			delete(d.refresh, id)
		}
	}

	// if the device is removed, schedule it to clean up its volumes
	for id := range d.observed {
		if _, ok := allDevices[id]; !ok {
			d.pending[id] = time.Time{}
			delete(d.observed, id)

			// the probe might never finish, and there might be another device with the same name later
			delete(d.running, id)
		}
	}

	return nil
}

// checkTimeouts gives up waiting for the probes which take too long, and returns the number of other running probes.
func (d *discovery) checkTimeouts(now time.Time, logger *zap.Logger) int {
	active := 0

	for id, probe := range d.running {
		if !probe.timedOut && now.Sub(probe.started) >= d.probeTimeout() {
			probe.timedOut = true

			logger.Warn("device doesn't respond, continuing the discovery without it", zap.String("device", id))
		}

		if !probe.timedOut {
			active++
		} else {
			delete(d.refresh, id)
		}
	}

	return active
}

// startProbes starts the probes of pending devices.
//
//nolint:gocyclo
func (d *discovery) startProbes(ctx context.Context, r controller.ReaderWriter, logger *zap.Logger) error {
	now := time.Now()
	active := d.checkTimeouts(now, logger)

	for id, notBefore := range d.pending {
		if now.Before(notBefore) {
			continue
		}

		device, err := safe.ReaderGetByID[*block.Device](ctx, r, id)
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("failed to get device: %w", err)
		}

		// a read from a suspended DRBD device might block forever in the kernel, so DRBD devices are never opened,
		// and their volumes are dropped the same way as the volumes of the removed devices (and of the RAM disks)
		if err != nil || device.TypedSpec().Major == blockdev.DRBDMajor || device.TypedSpec().Major == 1 {
			delete(d.pending, id)
			delete(d.refresh, id)

			if err = d.cleanupVolumes(ctx, r, id, nil, true); err != nil {
				return err
			}

			continue
		}

		if conflict := d.conflictingProbe(device); conflict != nil {
			if conflict.timedOut {
				delete(d.refresh, id)
			}

			continue
		}

		if active >= maxActiveProbes {
			continue
		}

		active++

		delete(d.pending, id)
		d.startProbe(ctx, logger, device)
	}

	return nil
}

func (d *discovery) startProbe(ctx context.Context, logger *zap.Logger, device *block.Device) {
	id := device.Metadata().ID()
	logger = logger.With(zap.String("device", id))

	probeFunc := d.ctrl.Probe
	if probeFunc == nil {
		probeFunc = d.ctrl.probeAvailable
	}

	probe := &runningProbe{
		device:  device,
		started: time.Now(),
	}

	d.running[id] = probe

	logger.Debug("probing device")

	go func() {
		result, err := probeFunc(logger, id)

		select {
		case d.outcomes <- probeOutcome{probe: probe, result: result, err: err}:
		case <-ctx.Done():
		}
	}()
}

// probeAvailable probes the device unless it is known to be unable to serve reads.
func (ctrl *DiscoveryController) probeAvailable(logger *zap.Logger, id string) (*deviceprobe.Result, error) {
	devPath := filepath.Join("/dev", id)

	checkAvailability := ctrl.CheckAvailability
	if checkAvailability == nil {
		checkAvailability = blockdev.CheckReadAvailability
	}

	if err := checkAvailability(devPath); err != nil {
		if deviceMissing(devPath, err) {
			return nil, xerrors.NewTaggedf[deviceprobe.GoneTag]("blockdevice %s is gone: %w", devPath, err)
		}

		return nil, xerrors.NewTaggedf[deviceprobe.UnavailableTag]("blockdevice %s is unavailable: %w", devPath, err)
	}

	return deviceprobe.Probe(logger, id)
}

func (d *discovery) probeTimeout() time.Duration {
	if d.ctrl.ProbeTimeout != 0 {
		return d.ctrl.ProbeTimeout
	}

	return defaultProbeTimeout
}

// conflictingProbe returns a running probe which has to finish before the device can be probed.
//
// A probe of a disk covers its partitions, so they are never probed at the same time: otherwise, an older state
// of a partition might overwrite a newer one. This also doesn't let the blocked probes pile up.
func (d *discovery) conflictingProbe(device *block.Device) *runningProbe {
	id := device.Metadata().ID()

	if probe, ok := d.running[id]; ok {
		return probe
	}

	if probe, ok := d.running[device.TypedSpec().Parent]; ok {
		return probe
	}

	var conflict *runningProbe

	for _, probe := range d.running {
		if probe.device.TypedSpec().Parent != id {
			continue
		}

		// prefer the one which timed out, as it is not known if it ever finishes
		if conflict == nil || probe.timedOut {
			conflict = probe
		}
	}

	return conflict
}

// finishProbe publishes the outcome of the probe.
//
//nolint:gocyclo
func (d *discovery) finishProbe(ctx context.Context, r controller.ReaderWriter, logger *zap.Logger, outcome probeOutcome) error {
	id := outcome.probe.device.Metadata().ID()
	logger = logger.With(zap.String("device", id))

	if d.running[id] != outcome.probe {
		// the device was removed while it was being probed
		return nil
	}

	delete(d.running, id)

	if outcome.probe.timedOut {
		logger.Info("device responded", zap.Duration("elapsed", time.Since(outcome.probe.started)))
	}

	if _, ok := d.pending[id]; ok {
		// the device has changed since the probe was started, and it is going to be probed again
		return nil
	}

	failed := false

	switch err := outcome.err; {
	case err == nil:
		delete(d.refresh, id)
	case xerrors.TagIs[deviceprobe.LockedTag](err):
		// the refresh is complete only when the device was probed, so it stays in the refresh while it is
		// locked: otherwise its volumes might be declared missing
		d.pending[id] = time.Time{}
	case xerrors.TagIs[deviceprobe.PartitionPendingTag](err):
		// a transient condition which is expected to clear on its own, so scan the device again shortly
		d.pending[id] = time.Time{}
		delete(d.refresh, id)
	case xerrors.TagIs[deviceprobe.UnavailableTag](err):
		logger.Debug("device unavailable, deferring discovery", zap.Error(err))

		// the device must not hold up the refresh (and the boot), and what is known about it is kept
		d.pending[id] = time.Now().Add(unavailableRetryInterval)
		delete(d.refresh, id)

		return nil
	case xerrors.TagIs[deviceprobe.FailureTag](err), xerrors.TagIs[deviceprobe.GoneTag](err):
		failed = true

		delete(d.refresh, id)
	default:
		logger.Warn("failed to probe device, retrying later", zap.Error(err), zap.Duration("interval", failedProbeRetryInterval))

		d.pending[id] = time.Now().Add(failedProbeRetryInterval)
		delete(d.refresh, id)

		// the failure says nothing about the contents of the device, so keep what is known about it
		return nil
	}

	touchedIDs := map[string]struct{}{}

	if outcome.result != nil {
		if err := d.ctrl.writeVolumes(ctx, r, outcome.probe.device, outcome.result, touchedIDs); err != nil {
			return err
		}
	}

	return d.cleanupVolumes(ctx, r, id, touchedIDs, failed)
}

// cleanupVolumes removes the volumes of the device (and its partitions) which are not there anymore.
func (d *discovery) cleanupVolumes(ctx context.Context, r controller.ReaderWriter, id string, touchedIDs map[string]struct{}, failed bool) error {
	_, touched := touchedIDs[id]

	if !touched && !failed {
		return nil
	}

	discoveredVolumes, err := safe.ReaderListAll[*block.DiscoveredVolume](ctx, r)
	if err != nil {
		return fmt.Errorf("failed to list discovered volumes: %w", err)
	}

	for dv := range discoveredVolumes.All() {
		if _, ok := touchedIDs[dv.Metadata().ID()]; ok {
			continue
		}

		// if the probe failed, or if the parent was touched/failed, while this device was not, remove it
		if dv.Metadata().ID() == id || dv.TypedSpec().Parent == id {
			if err = r.Destroy(ctx, dv.Metadata()); err != nil {
				return fmt.Errorf("failed to destroy discovered volume: %w", err)
			}
		}
	}

	return nil
}

// publishRefreshStatus reports the refresh request as completed once all devices were probed.
func (d *discovery) publishRefreshStatus(ctx context.Context, r controller.Writer) error {
	if len(d.refresh) > 0 || d.refreshCompleted == d.refreshRequested {
		return nil
	}

	// the devices are not enumerated yet
	if len(d.observed) == 0 {
		return nil
	}

	if err := safe.WriterModify(ctx, r, block.NewDiscoveryRefreshStatus(block.NamespaceName, block.RefreshID), func(status *block.DiscoveryRefreshStatus) error {
		status.TypedSpec().Request = d.refreshRequested

		return nil
	}); err != nil {
		return fmt.Errorf("failed to write discovery refresh status: %w", err)
	}

	d.refreshCompleted = d.refreshRequested

	return nil
}

// writeVolumes publishes the device and its partitions as discovered volumes.
func (ctrl *DiscoveryController) writeVolumes(
	ctx context.Context, r controller.ReaderWriter,
	device *block.Device, result *deviceprobe.Result, touchedIDs map[string]struct{},
) error {
	id := device.Metadata().ID()
	devPath := filepath.Join("/dev", id)
	info := result.Info

	if err := safe.WriterModify(ctx, r, block.NewDiscoveredVolume(block.NamespaceName, id), func(dv *block.DiscoveredVolume) error {
		dv.TypedSpec().DevPath = devPath
		dv.TypedSpec().Type = device.TypedSpec().Type
		dv.TypedSpec().DevicePath = device.TypedSpec().DevicePath
		dv.TypedSpec().Parent = device.TypedSpec().Parent

		if device.TypedSpec().Parent != "" {
			dv.TypedSpec().ParentDevPath = filepath.Join("/dev", device.TypedSpec().Parent)
		} else {
			// the offset of a partition is only known from the partition table of its parent, so it is
			// written when the parent is probed (see writeNestedVolume), and a partition probed on its own
			// (e.g. after a change event for the partition only) keeps the offset it already has
			dv.TypedSpec().Offset = 0
		}

		dv.TypedSpec().SetSize(info.Size)
		dv.TypedSpec().SectorSize = info.SectorSize
		dv.TypedSpec().IOSize = info.IOSize

		ctrl.fillDiscoveredVolumeFromInfo(dv, info.ProbeResult)

		return nil
	}); err != nil {
		return fmt.Errorf("failed to write discovered volume: %w", err)
	}

	touchedIDs[id] = struct{}{}

	for _, part := range result.Partitions {
		if err := ctrl.writeNestedVolume(ctx, r, part.ID, part.DevPath, part.DevicePath, id, devPath, info, part.NestedProbeResult); err != nil {
			return err
		}

		touchedIDs[part.ID] = struct{}{}
	}

	return nil
}

// writeNestedVolume publishes a partition of the disk as a discovered volume.
//
// The partition device path is empty for a partition which never gets a device of its own (see HasPartitionDevices).
func (ctrl *DiscoveryController) writeNestedVolume(
	ctx context.Context, r controller.ReaderWriter,
	partID, partDevPath, partDevicePath, parentID, parentDevPath string,
	info *blkid.Info, nested blkid.NestedProbeResult,
) error {
	if err := safe.WriterModify(ctx, r, block.NewDiscoveredVolume(block.NamespaceName, partID), func(dv *block.DiscoveredVolume) error {
		dv.TypedSpec().Type = "partition"
		dv.TypedSpec().DevPath = partDevPath
		dv.TypedSpec().DevicePath = partDevicePath
		dv.TypedSpec().Parent = parentID
		dv.TypedSpec().ParentDevPath = parentDevPath

		dv.TypedSpec().Offset = nested.PartitionOffset
		dv.TypedSpec().SetSize(nested.PartitionSize)

		dv.TypedSpec().SectorSize = info.SectorSize
		dv.TypedSpec().IOSize = info.IOSize

		ctrl.fillDiscoveredVolumeFromInfo(dv, nested.ProbeResult)

		if nested.PartitionUUID != nil {
			dv.TypedSpec().PartitionUUID = nested.PartitionUUID.String()
		} else {
			dv.TypedSpec().PartitionUUID = ""
		}

		if nested.PartitionType != nil {
			dv.TypedSpec().PartitionType = nested.PartitionType.String()
		} else {
			dv.TypedSpec().PartitionType = ""
		}

		if nested.PartitionLabel != nil {
			dv.TypedSpec().PartitionLabel = *nested.PartitionLabel
		} else {
			dv.TypedSpec().PartitionLabel = ""
		}

		dv.TypedSpec().PartitionIndex = nested.PartitionIndex

		return nil
	}); err != nil {
		return fmt.Errorf("failed to write discovered volume: %w", err)
	}

	return nil
}

func (ctrl *DiscoveryController) fillDiscoveredVolumeFromInfo(dv *block.DiscoveredVolume, info blkid.ProbeResult) {
	dv.TypedSpec().Name = info.Name

	if info.UUID != nil {
		dv.TypedSpec().UUID = info.UUID.String()
	} else {
		dv.TypedSpec().UUID = ""
	}

	if info.Label != nil {
		dv.TypedSpec().Label = *info.Label
	} else {
		dv.TypedSpec().Label = ""
	}

	dv.TypedSpec().BlockSize = info.BlockSize
	dv.TypedSpec().FilesystemBlockSize = info.FilesystemBlockSize
	dv.TypedSpec().ProbedSize = info.ProbedSize
}
