// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package dmholders_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/siderolabs/go-blockdevice/v2/devicemapper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/block/internal/dmholders"
)

// fakeSysFs builds /sys/class/block for a set of devices.
type fakeSysFs struct {
	t    *testing.T
	root string
}

func newFakeSysFs(t *testing.T) *fakeSysFs {
	t.Helper()

	return &fakeSysFs{t: t, root: t.TempDir()}
}

func (f *fakeSysFs) path(device string, path ...string) string {
	return filepath.Join(append([]string{f.root, "class", "block", device}, path...)...)
}

// device adds a device, dmName is empty for a device which is not device-mapper.
func (f *fakeSysFs) device(device, dmName string) {
	require.NoError(f.t, os.MkdirAll(f.path(device, "holders"), 0o755))

	if dmName != "" {
		require.NoError(f.t, os.MkdirAll(f.path(device, "dm"), 0o755))
		require.NoError(f.t, os.WriteFile(f.path(device, "dm", "name"), []byte(dmName+"\n"), 0o644))
	}
}

// stack records holder as stacked on top of device.
func (f *fakeSysFs) stack(holder, device string) {
	require.NoError(f.t, os.WriteFile(f.path(device, "holders", holder), nil, 0o644))
}

// fakeControl records the removed devices, failing the ones listed in errs.
type fakeControl struct {
	errs    map[string]error
	removed []string
}

func (f *fakeControl) RemoveDevice(id devicemapper.DeviceID) error {
	if err := f.errs[id.Name]; err != nil {
		return err
	}

	f.removed = append(f.removed, id.Name)

	return nil
}

func TestRemoveHolders(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name  string
		setup func(*fakeSysFs)
		errs  map[string]error

		expectedRemoved []string
		expectedError   string
	}{
		{
			name: "no holders",
			setup: func(f *fakeSysFs) {
				f.device("dm-0", "luks2-r-data")
			},
		},
		{
			name:  "device is gone",
			setup: func(*fakeSysFs) {},
		},
		{
			name: "partition maps",
			setup: func(f *fakeSysFs) {
				f.device("dm-0", "luks2-r-data")
				f.device("dm-1", "luks2-r-data-part1")
				f.device("dm-2", "luks2-r-data-part2")
				f.stack("dm-1", "dm-0")
				f.stack("dm-2", "dm-0")
			},
			expectedRemoved: []string{"luks2-r-data-part1", "luks2-r-data-part2"},
		},
		{
			name: "lvm on partition maps",
			setup: func(f *fakeSysFs) {
				f.device("dm-0", "luks2-r-data")
				f.device("dm-1", "luks2-r-data-part1")
				f.device("dm-2", "luks2-r-data-part2")
				f.device("dm-3", "vg0-lv0")
				f.device("dm-4", "vg0-lv1")
				f.stack("dm-1", "dm-0")
				f.stack("dm-2", "dm-0")
				// lv0 spans both partitions
				f.stack("dm-3", "dm-1")
				f.stack("dm-3", "dm-2")
				f.stack("dm-4", "dm-2")
			},
			expectedRemoved: []string{"vg0-lv0", "luks2-r-data-part1", "vg0-lv1", "luks2-r-data-part2"},
		},
		{
			name: "holder which is not device-mapper",
			setup: func(f *fakeSysFs) {
				f.device("dm-0", "luks2-r-data")
				f.device("dm-1", "vg0-lv0")
				f.device("md0", "")
				f.stack("dm-1", "dm-0")
				f.stack("md0", "dm-1")
			},
			expectedError: `device "md0" stacked on "dm-1" is not a device-mapper device`,
		},
		{
			name: "holder is busy",
			setup: func(f *fakeSysFs) {
				f.device("dm-0", "luks2-r-data")
				f.device("dm-1", "vg0-lv0")
				f.device("dm-2", "vg0-lv1")
				f.stack("dm-1", "dm-0")
				f.stack("dm-2", "dm-0")
			},
			errs:            map[string]error{"vg0-lv0": unix.EBUSY},
			expectedRemoved: nil,
			expectedError:   `error removing device-mapper device "vg0-lv0" (dm-1) stacked on "dm-0": device or resource busy`,
		},
		{
			name: "holder is gone",
			setup: func(f *fakeSysFs) {
				f.device("dm-0", "luks2-r-data")
				f.device("dm-1", "vg0-lv0")
				f.device("dm-2", "vg0-lv1")
				f.stack("dm-1", "dm-0")
				f.stack("dm-2", "dm-0")
			},
			errs:            map[string]error{"vg0-lv0": unix.ENXIO},
			expectedRemoved: []string{"vg0-lv1"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			sysfs := newFakeSysFs(t)
			test.setup(sysfs)

			control := &fakeControl{errs: test.errs}

			remover := dmholders.Remover{
				SysFsRoot: sysfs.root,
				Control:   control,
			}

			err := remover.RemoveHoldersByName("dm-0")

			if test.expectedError != "" {
				assert.EqualError(t, err, test.expectedError)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, test.expectedRemoved, control.removed)
		})
	}
}

func TestRemoveHoldersPath(t *testing.T) {
	t.Parallel()

	sysfs := newFakeSysFs(t)
	sysfs.device("dm-0", "luks2-r-data")
	sysfs.device("dm-1", "vg0-lv0")
	sysfs.stack("dm-1", "dm-0")

	// stand-ins for /dev/dm-0 and the /dev/mapper symlink to it
	dev := t.TempDir()

	require.NoError(t, os.WriteFile(filepath.Join(dev, "dm-0"), nil, 0o644))
	require.NoError(t, os.Symlink(filepath.Join(dev, "dm-0"), filepath.Join(dev, "luks2-r-data")))

	control := &fakeControl{}

	var notified []string

	remover := dmholders.Remover{
		SysFsRoot: sysfs.root,
		Control:   control,
		OnRemove: func(device, name string) {
			notified = append(notified, device+"="+name)
		},
	}

	require.NoError(t, remover.RemoveHolders(filepath.Join(dev, "luks2-r-data")))
	assert.Equal(t, []string{"vg0-lv0"}, control.removed)
	assert.Equal(t, []string{"dm-1=vg0-lv0"}, notified)

	// a device which is gone has nothing stacked on it
	control.removed = nil

	require.NoError(t, remover.RemoveHolders(filepath.Join(dev, "missing")))
	require.NoError(t, remover.RemoveHolders(""))
	assert.Empty(t, control.removed)
}
