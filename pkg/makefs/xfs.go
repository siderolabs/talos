// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package makefs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/siderolabs/gen/optional"
	"github.com/siderolabs/go-cmd/pkg/cmd"
	"golang.org/x/sys/unix"
)

const (
	// FilesystemTypeXFS is the filesystem type for XFS.
	FilesystemTypeXFS = "xfs"
)

// XFSConcurrency computes the value for the mkfs.xfs `concurrency=` option which keeps the
// allocation groups at or above minAGSize bytes.
//
// On non-rotational devices mkfs.xfs sizes the allocation group count to the number of CPUs,
// bounding the allocation group size from below at 4 GiB only. On a machine with many cores and a
// modest disk that produces hundreds of tiny allocation groups, which squeezes the AG-local
// reflink/rmap metadata and inflates the journal at the same time. Capping the concurrency level
// restores a sane geometry.
//
// The zero optional means that the option should not be passed at all (mkfs.xfs defaults apply).
// A value of 0 forces the classic geometry. 1 is never returned, as mkfs.xfs reads it as the magic
// "number of CPUs" value rather than as a literal count.
func XFSConcurrency(deviceSize, minAGSize uint64, numCPU int) optional.Optional[int] {
	if minAGSize == 0 || deviceSize == 0 || numCPU <= 0 {
		return optional.None[int]()
	}

	concurrency := min(uint64(numCPU), deviceSize/minAGSize)

	if concurrency < 2 {
		return optional.Some(0)
	}

	return optional.Some(int(concurrency))
}

// XFSGrow expands a XFS filesystem to the maximum possible. The partition
// MUST be mounted, or this will fail.
func XFSGrow(ctx context.Context, partname string) error {
	_, err := cmd.RunWithOptions(ctx, "xfs_growfs", []string{"-d", partname})
	if err != nil {
		return fmt.Errorf("failed to grow XFS filesystem: %w", err)
	}

	return err
}

// XFSRepair repairs a XFS filesystem on the specified partition.
func XFSRepair(ctx context.Context, partname string) error {
	_, err := cmd.RunWithOptions(ctx, "xfs_repair", []string{partname})
	if err != nil {
		return fmt.Errorf("error repairing XFS filesystem: %w", err)
	}

	return nil
}

// XFS creates a XFS filesystem on the specified partition.
//
//nolint:gocyclo
func XFS(ctx context.Context, partname string, setters ...Option) error {
	if partname == "" {
		return errors.New("missing path to disk")
	}

	opts := NewDefaultOptions(setters...)

	// -K: don't discard the device contents (see the package description).
	args := []string{"-K"}

	if opts.ConfigFile != "" {
		// The ftype=1 naming option (required by overlayfs) is not passed with a config file:
		// all LTS config files enable V5 format (crc=1), which forces ftype=1, and newer configs
		// (lts_7.3.conf and up) set ftype=1 explicitly, so mkfs.xfs rejects it being respecified.
		args = append(args, "-c", fmt.Sprintf("options=%s", opts.ConfigFile))
	} else {
		// The ftype=1 naming option is required by overlayfs.
		args = append(args, "-n", "ftype=1")
	}

	if opts.Force {
		args = append(args, "-f")
	}

	if opts.Label != "" {
		args = append(args, "-L", opts.Label)
	}

	if opts.UnsupportedFSOption {
		args = append(args, "--unsupported")
	}

	if opts.SectorSize > 0 {
		args = append(args, "-s", fmt.Sprintf("size=%d", opts.SectorSize))
	}

	// bound both the allocation group geometry and the journal, as mkfs.xfs scales both by the
	// number of CPUs on non-rotational devices
	if concurrency, ok := XFSConcurrency(opts.DeviceSize, opts.MinAllocationGroupSize, runtime.NumCPU()).Get(); ok {
		args = append(
			args,
			"-d", fmt.Sprintf("concurrency=%d", concurrency),
			"-l", fmt.Sprintf("concurrency=%d", concurrency),
		)
	}

	if opts.SourceDirectory != "" {
		r, err := GenerateProtofile(opts.SourceDirectory)
		if err != nil {
			return fmt.Errorf("failed to generate protofile: %w", err)
		}

		fd, err := unix.MemfdCreate("protofile", 0)
		if err != nil {
			return fmt.Errorf("error creating memfd for protofile: %w", err)
		}

		protoMemfd := os.NewFile(uintptr(fd), "protofile")
		defer protoMemfd.Close() //nolint:errcheck

		_, err = io.Copy(protoMemfd, r)
		if err != nil {
			return fmt.Errorf("failed to write protofile to memfd: %w", err)
		}

		// Seek back to the beginning so mkfs.xfs can read from start
		if _, err := protoMemfd.Seek(0, 0); err != nil {
			return fmt.Errorf("failed to seek protofile: %w", err)
		}

		args = append(args, "-p", fmt.Sprintf("file=/proc/self/fd/%d", protoMemfd.Fd()))
	}

	if opts.Reproducible {
		if opts.Label == "" {
			return errors.New("label must be set for reproducible XFS filesystem")
		}

		partitionGUID := GUIDFromLabel(opts.GUIDNamespace, opts.Label)

		args = append(args, "-m", fmt.Sprintf("uuid=%s", partitionGUID.String()))
	}

	args = append(args, partname)

	opts.Printf("creating xfs filesystem on %s with args: %v", partname, args)

	_, err := cmd.RunWithOptions(ctx, "mkfs.xfs", args)

	return err
}
