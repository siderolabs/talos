// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package owners

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/siderolabs/talos/internal/pkg/libvirt/storage/copyowner"
)

func ValidName(name string) bool {
	return copyowner.ValidateName(name) == nil && len(name) <= 255 && utf8.ValidString(name) && !strings.ContainsAny(name, "\\\x00")
}

func Remove(root *os.Root, name string, info os.FileInfo) error {
	if !ValidName(name) || !info.Mode().IsRegular() {
		return fs.ErrInvalid
	}

	if err := removeImageWitness(root, ".cloud-init-owners", name, name, info); err != nil {
		return err
	}

	return removeImageWitness(root, copyowner.Dir, filepath.Base(copyowner.Witness(name, false)), name, info)
}

func removeImageWitness(root *os.Root, dir, witness, name string, info os.FileInfo) (err error) {
	before, err := root.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	if !before.IsDir() {
		return fmt.Errorf("%q is not an ownership directory", dir)
	}

	private, err := root.OpenRoot(dir)
	if err != nil {
		return err
	}

	defer func() { err = errors.Join(err, private.Close()) }()

	opened, err := private.Stat(".")
	if err != nil {
		return err
	}

	if !os.SameFile(before, opened) {
		return fmt.Errorf("ownership directory %q changed", dir)
	}

	return removeMatchingWitness(private, witness, name, info, dir == copyowner.Dir)
}

func removeMatchingWitness(private *os.Root, witness, name string, info os.FileInfo, removeRecords bool) (err error) {
	link, err := private.Lstat(witness)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil || !os.SameFile(info, link) {
		return err
	}

	defer func() { err = errors.Join(err, copyowner.Sync(private, ".")) }()

	if removeRecords {
		if err = copyowner.RemoveImageRecords(private, name, info); err != nil {
			return err
		}
	}

	return RemoveUnchanged(private, witness, link)
}

func RemoveUnchanged(root *os.Root, path string, before os.FileInfo) error {
	current, err := root.Lstat(path)
	if err != nil {
		return err
	}

	if !os.SameFile(before, current) {
		return fmt.Errorf("ownership entry %q changed", path)
	}

	return root.Remove(path)
}
