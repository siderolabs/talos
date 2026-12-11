// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// talos-keyvolume-init initializes a new, dedicated key device from a Linux helper.
package main

import (
	"fmt"
	"io"
	"os"
	"syscall"

	"github.com/siderolabs/talos/internal/pkg/encryption/keyvolume"
)

func run(device string) error {
	f, err := keyvolume.OpenBlockDevice(device, os.O_RDWR|syscall.O_EXCL)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck

	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}

	return keyvolume.Initialize(f, size)
}

func main() {
	if len(os.Args) != 3 || os.Args[1] != "--initialize-blank-volume" {
		fmt.Fprintln(os.Stderr, "usage: talos-keyvolume-init --initialize-blank-volume /dev/disk/by-id/<id>")
		os.Exit(2)
	}

	if err := run(os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Println("Initialized dedicated key volume", os.Args[2])
}
