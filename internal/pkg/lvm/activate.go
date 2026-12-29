// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package lvm

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/internal/pkg/lvm/internal/pvsonline"
)

// UdevKeyVGNameComplete is the udev key emitted by `pvscan ... --udevoutput`
// when every PV backing a VG is online; its value is the VG name ready for
// auto-activation. See lvmautoactivation(7).
const UdevKeyVGNameComplete = "LVM_VG_NAME_COMPLETE"

// VGChangeActivate activates the given volume group via
// `lvm vgchange -aay --autoactivation event <vg>`.
//
// The event auto-activation mode is what udev rules invoke; using it from a
// controller mirrors the udev path and keeps locking semantics consistent.
func (lvm *LVM) VGChangeActivate(ctx context.Context, vgName string, devices []string) error {
	if err := lvm.checkDevices(devices); err != nil {
		return err
	}

	if _, err := lvm.run(ctx, "vgchange", "-aay", "--autoactivation", "event", "--devices", strings.Join(devices, ","), vgName); err != nil {
		return fmt.Errorf("activate volume group %q: %w", vgName, err)
	}

	return nil
}

// PVScanAutoActivation runs `lvm pvscan --cache --listvg --checkcomplete
// --vgonline --autoactivation event --udevoutput <devicePath>` and returns the
// parsed udev-style key/value pairs.
//
// See lvmautoactivation(7) for the protocol. The caller typically looks for
// LVM_VG_NAME_COMPLETE to learn which VG (if any) is now fully assembled and
// ready for activation.
func (lvm *LVM) PVScanAutoActivation(ctx context.Context, devicePath string, devices []string) (map[string]string, error) {
	if !slices.Contains(devices, devicePath) {
		return nil, fmt.Errorf("pvscan device %q is not in approved device list", devicePath)
	}

	if err := lvm.checkDevices(devices); err != nil {
		return nil, err
	}

	out, err := lvm.run(
		ctx,
		"pvscan",
		"--cache",
		"--listvg",
		"--checkcomplete",
		"--vgonline",
		"--autoactivation", "event",
		"--udevoutput",
		"--devices", strings.Join(devices, ","),
		devicePath,
	)
	if err != nil {
		if checkErr := lvm.checkDevices(devices); checkErr != nil {
			return nil, fmt.Errorf("pvscan %q: %w", devicePath, checkErr)
		}
		// --udevoutput suppresses LVM's log messages, so the failure carries no
		// reason. A plain `pvscan --cache` repeats the same online-file update
		// with logging on, so its error says why (e.g. a duplicate PVID).
		if _, diagErr := lvm.run(ctx, "pvscan", "--cache", "--devices", strings.Join(devices, ","), devicePath); diagErr != nil {
			err = diagErr
		}

		return nil, fmt.Errorf("pvscan %q: %w", devicePath, err)
	}

	return parseUdevOutput(out), nil
}

func (lvm *LVM) checkDevices(devices []string) error {
	if len(devices) == 0 || lvm.checkAvailability == nil {
		return fmt.Errorf("LVM activation requires a nonempty validated device list")
	}

	for _, device := range devices {
		if err := lvm.checkAvailability(device); err != nil {
			return fmt.Errorf("LVM device %q unavailable: %w", device, err)
		}
	}

	return nil
}

// ForgetOnlinePV removes the pvscan online record naming the device, the way
// LVM does itself once a device is gone. pvscan keeps the record of a device
// it has since started to filter out, such as a multipath path device under an
// assembled map, and then rejects the map as a duplicate of that PV.
func (lvm *LVM) ForgetOnlinePV(devicePath string) error {
	var st unix.Stat_t

	if err := unix.Stat(devicePath, &st); err != nil {
		return fmt.Errorf("stat %q: %w", devicePath, err)
	}

	return pvsonline.Forget(pvsonline.Dir, unix.Major(st.Rdev), unix.Minor(st.Rdev))
}

// parseUdevOutput parses `KEY=VALUE` udev-style output into a map. Values may
// be quoted with single or double quotes; quotes are stripped. Lines without
// `=` are ignored.
func parseUdevOutput(out string) map[string]string {
	result := map[string]string{}

	for line := range strings.SplitSeq(out, "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		result[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), "'\"")
	}

	return result
}
