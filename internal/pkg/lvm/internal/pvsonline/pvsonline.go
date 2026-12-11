// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package pvsonline manages the PV online records `pvscan --cache` keeps.
package pvsonline

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Dir is where `pvscan --cache` records each PV it has seen, one file per
// PVID whose first line is the device's major:minor. See lvmautoactivation(7).
const Dir = "/run/lvm/pvs_online"

// Forget removes every record in dir naming the device major:minor, as LVM
// itself does once a device is gone.
func Forget(dir string, major, minor uint32) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	devno := fmt.Sprintf("%d:%d", major, minor)

	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())

		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}

		if first, _, _ := strings.Cut(string(data), "\n"); first != devno {
			continue
		}

		if err = os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}

	return nil
}
