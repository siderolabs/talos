// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package lvm_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/lvm"
)

// These tests cover argument validation in the provisioning wrappers
// (PVCreate / VGCreate / VGExtend / VGReduce). Execution against the actual
// lvm binary is exercised by the integration suite; the unit tests here only
// check guards that don't shell out.

func newLVM(t *testing.T) *lvm.LVM {
	t.Helper()

	l, err := lvm.New(lvm.WithSELinuxLabel(""))
	require.NoError(t, err)

	return l
}

func TestProvisioningCommandsConstrainDevices(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lvm")
	log := filepath.Join(t.TempDir(), "arguments")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$LVM_TEST_LOG\"\n"), 0o700))
	t.Setenv("LVM_TEST_LOG", log)

	l, err := lvm.New(lvm.WithLVMPath(path), lvm.WithSELinuxLabel(""))
	require.NoError(t, err)

	ctx := context.Background()
	require.NoError(t, l.PVCreate(ctx, "/dev/a"))
	require.NoError(t, l.VGCreate(ctx, "data", "/dev/a", "/dev/b"))
	require.NoError(t, l.VGExtend(ctx, "data", []string{"/dev/a", "/dev/b"}, "/dev/b"))
	require.NoError(t, l.LVCreate(ctx, "data", "vol", lvm.LVCreateOptions{
		Devices:   []string{"/dev/a", "/dev/b"},
		SizeBytes: 1024,
	}))
	require.NoError(t, l.LVExtend(ctx, "data", "vol", lvm.LVExtendOptions{
		Devices:   []string{"/dev/a", "/dev/b"},
		SizeBytes: 2048,
	}))

	data, err := os.ReadFile(log)
	require.NoError(t, err)

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	require.Equal(t, []string{
		"pvcreate --devices /dev/a /dev/a",
		"vgcreate --yes --devices /dev/a,/dev/b data /dev/a /dev/b",
		"vgextend --yes --devices /dev/a,/dev/b data /dev/b",
		"lvcreate --devices /dev/a,/dev/b -n vol -L 1024b data",
		"lvextend --devices /dev/a,/dev/b -L 2048b data/vol",
	}, lines)
}

func TestPVCreateRejectsEmptyDevice(t *testing.T) {
	l := newLVM(t)

	err := l.PVCreate(context.Background(), "")
	require.Error(t, err)
	require.Contains(t, err.Error(), "device must be non-empty")
}

func TestVGCreateRejectsEmptyVG(t *testing.T) {
	l := newLVM(t)

	err := l.VGCreate(context.Background(), "", "/dev/sda")
	require.Error(t, err)
	require.Contains(t, err.Error(), "vg must be non-empty")
}

func TestVGCreateRejectsNoPVs(t *testing.T) {
	l := newLVM(t)

	err := l.VGCreate(context.Background(), "vg0")
	require.Error(t, err)
	require.Contains(t, err.Error(), "at least one physical volume is required")
}

func TestVGExtendRejectsEmptyVG(t *testing.T) {
	l := newLVM(t)

	err := l.VGExtend(context.Background(), "", []string{"/dev/sda"}, "/dev/sda")
	require.Error(t, err)
	require.Contains(t, err.Error(), "vg must be non-empty")
}

func TestVGExtendRejectsNoPVs(t *testing.T) {
	l := newLVM(t)

	err := l.VGExtend(context.Background(), "vg0", []string{"/dev/sda"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "at least one physical volume is required")
}

func TestVGReduceRejectsEmptyVG(t *testing.T) {
	l := newLVM(t)

	err := l.VGReduce(context.Background(), "", "/dev/sda")
	require.Error(t, err)
	require.Contains(t, err.Error(), "vg must be non-empty")
}

func TestVGReduceRejectsNoPVs(t *testing.T) {
	l := newLVM(t)

	err := l.VGReduce(context.Background(), "vg0")
	require.Error(t, err)
	require.Contains(t, err.Error(), "at least one physical volume is required")
}

func TestLVCreateRejectsEmptyVGorLV(t *testing.T) {
	l := newLVM(t)

	err := l.LVCreate(context.Background(), "", "lv0", lvm.LVCreateOptions{SizeBytes: 1})
	require.Error(t, err)
	require.Contains(t, err.Error(), "vg and lv must be non-empty")

	err = l.LVCreate(context.Background(), "vg0", "", lvm.LVCreateOptions{SizeBytes: 1})
	require.Error(t, err)
	require.Contains(t, err.Error(), "vg and lv must be non-empty")
}

func TestLVCreateRejectsUnknownType(t *testing.T) {
	l := newLVM(t)

	err := l.LVCreate(context.Background(), "vg0", "lv0", lvm.LVCreateOptions{Type: "thin", SizeBytes: 1})
	require.Error(t, err)
	require.Contains(t, err.Error(), "unsupported logical volume type")
}

func TestLVCreateRejectsNoSize(t *testing.T) {
	l := newLVM(t)

	err := l.LVCreate(context.Background(), "vg0", "lv0", lvm.LVCreateOptions{Type: "linear"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "either SizeBytes or SizePercentVG must be set")
}

func TestLVCreateRejectsBadRAIDParams(t *testing.T) {
	l := newLVM(t)

	err := l.LVCreate(context.Background(), "vg0", "lv0", lvm.LVCreateOptions{Type: "raid0", Stripes: 1, SizeBytes: 1})
	require.Error(t, err)
	require.Contains(t, err.Error(), "raid0 requires at least 2 stripes")

	err = l.LVCreate(context.Background(), "vg0", "lv0", lvm.LVCreateOptions{Type: "raid1", SizeBytes: 1})
	require.Error(t, err)
	require.Contains(t, err.Error(), "raid1 requires at least 1 mirror")

	err = l.LVCreate(context.Background(), "vg0", "lv0", lvm.LVCreateOptions{Type: "raid10", Mirrors: 1, Stripes: 1, SizeBytes: 1})
	require.Error(t, err)
	require.Contains(t, err.Error(), "raid10 requires at least 2 stripes")
}

func TestLVExtendRejectsEmptyVGorLV(t *testing.T) {
	l := newLVM(t)

	err := l.LVExtend(context.Background(), "", "lv0", lvm.LVExtendOptions{SizeBytes: 1})
	require.Error(t, err)
	require.Contains(t, err.Error(), "vg and lv must be non-empty")
}

func TestLVExtendRejectsNoSize(t *testing.T) {
	l := newLVM(t)

	err := l.LVExtend(context.Background(), "vg0", "lv0", lvm.LVExtendOptions{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "either SizeBytes or SizePercentVG must be set")
}
