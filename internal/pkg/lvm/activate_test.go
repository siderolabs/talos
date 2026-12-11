// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package lvm_test

import (
	"os"
	"path/filepath"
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

	l, err := lvm.New(lvm.WithLVMPath(script), lvm.WithSELinuxLabel(""))
	require.NoError(t, err)

	_, err = l.PVScanAutoActivation(t.Context(), "/dev/dm-0")
	require.ErrorIs(t, err, lvm.ErrCommand)
	assert.ErrorContains(t, err, "is duplicate for PVID abc on 8:128")
}
