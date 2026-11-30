// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package logfile opens container log files confined to a log directory.
package logfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/pkg/xfs"
	"github.com/siderolabs/talos/pkg/xfs/opendir"
)

// Open opens the log file at path for reading, resolving it beneath root.
//
// The log directory may be writable by workloads (e.g. via hostPath volumes),
// so the path is resolved without leaving root, the file itself must not be a symlink,
// and it must be a regular file (not a FIFO or a device node).
func Open(root, path string) (*os.File, error) {
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("log file %q is not under %q", path, root)
	}

	dir := &xfs.UnixRoot{FS: opendir.NewFromPath(root)}

	if err = dir.OpenFS(); err != nil {
		return nil, err
	}

	defer dir.Close() //nolint:errcheck

	// O_NONBLOCK keeps a FIFO from blocking the open, it is rejected below.
	f, err := dir.OpenFile(rel, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("error opening log file %q: %w", path, err)
	}

	file, ok := f.(*os.File)
	if !ok {
		return nil, errors.Join(fmt.Errorf("unexpected file type %T", f), f.Close())
	}

	info, err := file.Stat()
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}

	if !info.Mode().IsRegular() {
		return nil, errors.Join(fmt.Errorf("log file %q is not a regular file", path), file.Close())
	}

	return file, nil
}
