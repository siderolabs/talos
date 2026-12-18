// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package keyvolume

import (
	"errors"
	"os"

	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

// OpenBlockDevice opens a stable device link and rejects non-block devices.
func OpenBlockDevice(path string, flags int) (*os.File, error) {
	if err := block.ValidateKeyVolumeDevice(path); err != nil {
		return nil, err
	}

	// Reject special files before opening them (e.g. a link to a FIFO).
	if err := checkBlockDevice(os.Stat(path)); err != nil {
		return nil, err
	}

	f, err := os.OpenFile(path, flags, 0)
	if err != nil {
		return nil, err
	}

	if err := checkBlockDevice(f.Stat()); err != nil {
		f.Close() //nolint:errcheck

		return nil, err
	}

	return f, nil
}

func checkBlockDevice(info os.FileInfo, err error) error {
	if err != nil {
		return err
	}

	if info.Mode()&(os.ModeDevice|os.ModeCharDevice) != os.ModeDevice {
		return errors.New("key volume is not a block device")
	}

	return nil
}
