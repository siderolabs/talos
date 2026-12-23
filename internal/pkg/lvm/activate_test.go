// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package lvm_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/lvm"
)

func TestPVScanAutoActivationReportsSuppressedReason(t *testing.T) {
	t.Parallel()

	// Like LVM, the fake says nothing on stderr when --udevoutput is set.
	script := filepath.Join(t.TempDir(), "lvm")
	require.NoError(t, os.WriteFile(script, []byte(`#!/bin/sh
case "$*" in
*--udevoutput*) exit 5 ;;
*) echo "PV /dev/dm-0 252:0 is duplicate for PVID abc on 8:128 /dev/sdi." >&2; exit 5 ;;
esac
`), 0o700))

	l, err := lvm.New(lvm.WithLVMPath(script), lvm.WithSELinuxLabel(""), lvm.WithAvailabilityCheck(func(string) error { return nil }))
	require.NoError(t, err)

	_, err = l.PVScanAutoActivation(t.Context(), "/dev/dm-0", []string{"/dev/dm-0"})
	require.ErrorIs(t, err, lvm.ErrCommand)
	assert.ErrorContains(t, err, "is duplicate for PVID abc on 8:128")
}

func TestPVScanDiagnosticRechecksAvailability(t *testing.T) {
	t.Parallel()
	log := filepath.Join(t.TempDir(), "calls")
	script := filepath.Join(t.TempDir(), "lvm")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> \""+log+"\"\nexit 5\n"), 0o700))

	checks := 0
	l, err := lvm.New(lvm.WithLVMPath(script), lvm.WithSELinuxLabel(""), lvm.WithAvailabilityCheck(func(string) error {
		checks++
		if checks == 2 {
			return errors.New("lost path")
		}

		return nil
	}))
	require.NoError(t, err)
	_, err = l.PVScanAutoActivation(t.Context(), "/dev/dm-0", []string{"/dev/dm-0"})
	require.ErrorContains(t, err, "lost path")
	data, err := os.ReadFile(log)
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(data), "\n"), "diagnostic must not run after path loss")
	assert.Contains(t, string(data), "--devices /dev/dm-0")
}

func TestActivationCommandsRequireScopedAvailableDevices(t *testing.T) {
	t.Parallel()
	log := filepath.Join(t.TempDir(), "calls")
	script := filepath.Join(t.TempDir(), "lvm")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> \""+log+"\"\n"), 0o700))

	available := true
	l, err := lvm.New(lvm.WithLVMPath(script), lvm.WithSELinuxLabel(""), lvm.WithAvailabilityCheck(func(string) error {
		if !available {
			return errors.New("lost route")
		}

		return nil
	}))
	require.NoError(t, err)
	require.Error(t, l.VGChangeActivate(t.Context(), "vg0", nil))

	available = false

	require.ErrorContains(t, l.VGChangeActivate(t.Context(), "vg0", []string{"/dev/dm-0"}), "lost route")
	require.ErrorContains(t, func() error {
		_, scanErr := l.PVScanAutoActivation(t.Context(), "/dev/dm-0", []string{"/dev/dm-0"})

		return scanErr
	}(), "lost route")

	_, err = os.Stat(log)
	require.ErrorIs(t, err, os.ErrNotExist)

	available = true

	require.NoError(t, l.VGChangeActivate(t.Context(), "vg0", []string{"/dev/dm-0"}))
	_, err = l.PVScanAutoActivation(t.Context(), "/dev/dm-0", []string{"/dev/dm-0"})
	require.NoError(t, err)
	data, err := os.ReadFile(log)
	require.NoError(t, err)
	assert.Equal(t, 2, strings.Count(string(data), "\n"))
	assert.Contains(t, string(data), "vgchange -aay --autoactivation event --devices /dev/dm-0 vg0")
	assert.Contains(t, string(data), "pvscan --cache --listvg --checkcomplete --vgonline --autoactivation event --udevoutput --devices /dev/dm-0 /dev/dm-0")
}
