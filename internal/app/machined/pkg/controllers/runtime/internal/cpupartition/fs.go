// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cpupartition

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/containerd/cgroups/v3/cgroup2"
	"k8s.io/utils/cpuset"

	"github.com/siderolabs/talos/internal/pkg/cgroups"
)

// cpuset interface files read and written by CPU partitioning.
const (
	FileCPUs               = "cpuset.cpus"
	FileEffective          = "cpuset.cpus.effective"
	FileExclusive          = "cpuset.cpus.exclusive"
	FileExclusiveEffective = "cpuset.cpus.exclusive.effective"
	FilePartition          = "cpuset.cpus.partition"
)

// CgroupFS is the view of the cgroup v2 hierarchy CPU partitioning operates on.
//
// Paths are relative to the cgroup root, e.g. "kubepods" or "virtualmachines.partition/shared.partition".
type CgroupFS interface {
	// Ensure creates the cgroup if missing, with the cpu and cpuset controllers delegated to it.
	Ensure(path string) error
	// Populated reports the populated flag of cgroup.events.
	Populated(path string) (bool, error)
	// Read reads an interface file verbatim, so an invalid partition keeps the kernel's reason,
	// e.g. "root invalid (Parent is not a partition root)".
	Read(path, file string) (string, error)
	// Write writes an interface file; it never creates it, as a missing file means the controller is
	// not delegated to the cgroup or the kernel does not support it.
	Write(path, file, value string) error
}

// ReadCPUs reads a CPU list interface file.
func ReadCPUs(fs CgroupFS, path, file string) (cpuset.CPUSet, error) {
	value, err := fs.Read(path, file)
	if err != nil {
		return cpuset.New(), err
	}

	return cpuset.Parse(value)
}

var _ CgroupFS = HostFS{}

// HostFS is the CgroupFS of the running host.
type HostFS struct {
	// CgroupRoot is the cgroup v2 mount point, e.g. /sys/fs/cgroup.
	CgroupRoot string
}

// Ensure implements CgroupFS.
//
// Controllers are delegated top-down, and each parent delegates before its child is created or
// reused: a cgroup created under a parent which never enabled cpuset has no cpuset.cpus, and
// cgroup2.NewManager only enables cpuset when it writes a mask itself.
func (h HostFS) Ensure(path string) error {
	if path == "" {
		return errors.New("cgroup path is empty")
	}

	if err := cgroup2.VerifyGroupPath("/" + path); err != nil {
		return fmt.Errorf("invalid cgroup path %q: %w", path, err)
	}

	dir := h.CgroupRoot

	for component := range strings.SplitSeq(path, "/") {
		if err := delegate(dir); err != nil {
			return err
		}

		dir = filepath.Join(dir, component)

		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	return nil
}

// delegatedControllers are enabled for the children of every parent of a bounded cgroup. The masks
// need cpu and cpuset. libvirt only enables in a pool what the pool was delegated, so io, memory and
// pids keep the domains in a pool accounted as they are directly under the virtual machine root.
var delegatedControllers = []string{"cpu", "cpuset", "io", "memory", "pids"}

// delegate enables the delegated controllers dir offers for its children; cpu and cpuset are required.
func delegate(dir string) error {
	available, err := os.ReadFile(filepath.Join(dir, "cgroup.controllers"))
	if err != nil {
		return fmt.Errorf("error reading the controllers of %q: %w", dir, err)
	}

	offered := strings.Fields(string(available))

	var enable []string

	for _, controller := range delegatedControllers {
		switch {
		case slices.Contains(offered, controller):
			enable = append(enable, "+"+controller)
		case controller == "cpu" || controller == "cpuset":
			return fmt.Errorf("controller %s is not available in %q", controller, dir)
		}
	}

	f, err := os.OpenFile(filepath.Join(dir, "cgroup.subtree_control"), os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("error delegating controllers in %q: %w", dir, err)
	}

	_, err = f.WriteString(strings.Join(enable, " "))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		return fmt.Errorf("error delegating controllers in %q: %w", dir, err)
	}

	return nil
}

// Read implements CgroupFS.
func (h HostFS) Read(path, file string) (string, error) {
	data, err := os.ReadFile(filepath.Join(h.CgroupRoot, path, file))
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(data)), nil
}

// Write implements CgroupFS.
func (h HostFS) Write(path, file, value string) error {
	f, err := os.OpenFile(filepath.Join(h.CgroupRoot, path, file), os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}

	_, err = f.WriteString(value + "\n")
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}

	return err
}

// Populated implements CgroupFS.
func (h HostFS) Populated(path string) (bool, error) {
	node, err := cgroups.GetCgroupProperty(filepath.Join(h.CgroupRoot, path), "cgroup.events")
	if err != nil {
		return false, err
	}

	populated, ok := node.CgroupEvents["populated"]
	if !ok {
		return false, fmt.Errorf("cgroup.events of %q has no populated entry", path)
	}

	return populated.Val == 1, nil
}
