// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package dmholders tears down the device-mapper devices stacked on top of a block device.
package dmholders

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/siderolabs/go-blockdevice/v2/devicemapper"
	"golang.org/x/sys/unix"
)

// Control is the subset of the device-mapper control used to remove the devices.
type Control interface {
	RemoveDevice(id devicemapper.DeviceID) error
}

// Remover removes the device-mapper devices stacked on top of a block device.
type Remover struct {
	// SysFsRoot is the root of sysfs, defaults to /sys.
	SysFsRoot string

	// Control is the device-mapper control, by default a new one is opened for each removal.
	Control Control

	// OnRemove, if set, is called for each device-mapper device right before it is removed.
	OnRemove func(device, name string)
}

// RemoveHolders removes the device-mapper devices stacked on top of the block device at the path, topmost first.
//
// A device stacked on top of another one holds it open, so the device at the bottom can't be closed
// until everything above it is gone. This covers the partition maps of a device-mapper device, but also
// the devices set up outside of Talos, e.g. LVM logical volumes on top of an encrypted volume.
//
// The device itself is not removed. A device which doesn't exist (anymore) has nothing stacked on it.
//
// Removal stops on the first device which can't be removed: e.g. a device which is in use (mounted) fails with EBUSY,
// and a holder which is not a device-mapper device (e.g. a software RAID array) can't be removed here.
func (r *Remover) RemoveHolders(devPath string) error {
	if devPath == "" {
		return nil
	}

	resolved, err := filepath.EvalSymlinks(devPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}

		return fmt.Errorf("error resolving %q: %w", devPath, err)
	}

	return r.RemoveHoldersByName(filepath.Base(resolved))
}

// RemoveHoldersByName is RemoveHolders for the block device with the kernel name, e.g. dm-0.
func (r *Remover) RemoveHoldersByName(device string) error {
	order, err := r.removalOrder(device)
	if err != nil || len(order) == 0 {
		return err
	}

	control := r.Control

	if control == nil {
		dmControl, err := devicemapper.NewControl()
		if err != nil {
			return fmt.Errorf("error opening device-mapper control: %w", err)
		}

		defer dmControl.Close() //nolint:errcheck

		control = dmControl
	}

	for _, holder := range order {
		if r.OnRemove != nil {
			r.OnRemove(holder.device, holder.name)
		}

		if err = control.RemoveDevice(devicemapper.ByName(holder.name)); err != nil {
			// ENXIO: gone already
			if errors.Is(err, unix.ENXIO) {
				continue
			}

			return fmt.Errorf("error removing device-mapper device %q (%s) stacked on %q: %w", holder.name, holder.device, device, err)
		}
	}

	return nil
}

type holder struct {
	device string
	name   string
}

// removalOrder walks the devices stacked on the device, returning them topmost first.
func (r *Remover) removalOrder(device string) ([]holder, error) {
	var (
		order []holder
		visit func(device string) error
	)

	visited := map[string]struct{}{}

	visit = func(device string) error {
		entries, err := os.ReadDir(r.sysFsPath(device, "holders"))
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				// device is gone, or it doesn't support holders
				return nil
			}

			return fmt.Errorf("error reading holders of %q: %w", device, err)
		}

		for _, entry := range entries {
			holderDevice := entry.Name()

			if _, ok := visited[holderDevice]; ok {
				continue
			}

			visited[holderDevice] = struct{}{}

			name := r.readAttr(holderDevice, "dm", "name")
			if name == "" {
				return fmt.Errorf("device %q stacked on %q is not a device-mapper device", holderDevice, device)
			}

			if err = visit(holderDevice); err != nil {
				return err
			}

			order = append(order, holder{device: holderDevice, name: name})
		}

		return nil
	}

	return order, visit(device)
}

func (r *Remover) sysFsPath(device string, path ...string) string {
	root := r.SysFsRoot
	if root == "" {
		root = "/sys"
	}

	return filepath.Join(append([]string{root, "class", "block", device}, path...)...)
}

// readAttr reads a sysfs attribute of the device, returning "" if it can't be read.
func (r *Remover) readAttr(device string, path ...string) string {
	contents, err := os.ReadFile(r.sysFsPath(device, path...))
	if err != nil {
		return ""
	}

	return string(bytes.TrimSpace(contents))
}
