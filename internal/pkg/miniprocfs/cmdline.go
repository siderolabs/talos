// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package miniprocfs

import (
	"bytes"
	"io"
	"os"
	"strconv"
)

// ReadCmdline reads at most maxBytes of the command line of the process, with the NUL argument
// separators replaced by spaces.
func ReadCmdline(pid int32, maxBytes int) (string, error) {
	f, err := os.Open("/proc/" + strconv.Itoa(int(pid)) + "/cmdline")
	if err != nil {
		return "", err
	}

	defer f.Close() //nolint:errcheck

	cmdline, err := io.ReadAll(io.LimitReader(f, int64(maxBytes)))
	if err != nil {
		return "", err
	}

	return string(bytes.ReplaceAll(bytes.TrimRight(cmdline, "\x00"), []byte{0}, []byte{' '})), nil
}
