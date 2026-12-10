// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package kernel provides the utilities to interact with the kernel.
package kernel

import (
	"fmt"
	"os"

	"github.com/siderolabs/talos/pkg/kernel/internal/hugepages"
	"github.com/siderolabs/talos/pkg/machinery/kernel"
)

// WriteParam writes a value to a key under /proc/sys.
//
// Hugepage pool sizes are verified after the write, and written again if the kernel
// allocated fewer pages than requested.
func WriteParam(prop *kernel.Param) error {
	path := prop.Path()

	if hugepages.IsPoolSize(path) {
		if err := hugepages.Resize(hugepages.FileKnob(path), prop.Value); err != nil {
			return fmt.Errorf("error resizing hugepages pool %q: %w", path, err)
		}

		return nil
	}

	return os.WriteFile(path, []byte(prop.Value), 0o644)
}

// ReadParam reads a value from a key under /proc/sys.
func ReadParam(prop *kernel.Param) ([]byte, error) {
	return os.ReadFile(prop.Path())
}

// DeleteParam deletes a value from a key under /proc/sys.
func DeleteParam(prop *kernel.Param) error {
	return os.Remove(prop.Path())
}
