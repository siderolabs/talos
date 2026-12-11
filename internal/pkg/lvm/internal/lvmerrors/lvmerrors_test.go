// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package lvmerrors_test

import (
	"errors"
	"testing"

	"github.com/siderolabs/talos/internal/pkg/lvm/internal/lvmerrors"
)

func TestMatch(t *testing.T) {
	for _, test := range []struct {
		name string
		out  string
		want error
	}{
		{
			name: "device partitioned",
			out:  "  Cannot use /dev/vda: device is partitioned",
			want: lvmerrors.ErrDevicePartitioned,
		},
		{
			name: "vg already exists",
			out:  "  A volume group called vg-pool already exists.",
			want: lvmerrors.ErrExists,
		},
		{
			name: "lv already exists",
			out:  "  Logical volume lv-data already exists in Volume group vg-pool.",
			want: lvmerrors.ErrExists,
		},
		{
			name: "pv already in vg",
			out:  "  Physical volume '/dev/sda1' is already in volume group 'vg-pool'",
			want: lvmerrors.ErrExists,
		},
		{
			name: "pv already initialized",
			out:  "  Can't initialize PV '/dev/sda1' without -ff.",
			want: lvmerrors.ErrExists,
		},
		{
			name: "vg not empty",
			out:  `Volume group "vg0" still contains 2 logical volume(s)`,
			want: lvmerrors.ErrNotEmpty,
		},
		{
			name: "pv in use",
			out:  "PV /dev/sda1 is used by VG vg0 so please use vgreduce first.",
			want: lvmerrors.ErrInUse,
		},
		{
			name: "not found",
			out:  `Volume group "vg0" not found`,
			want: lvmerrors.ErrNotFound,
		},
		{
			name: "unmatched",
			out:  "some other failure",
			want: nil,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := lvmerrors.Match([]byte(test.out))
			if !errors.Is(got, test.want) {
				t.Fatalf("Match(%q) = %v, want %v", test.out, got, test.want)
			}
		})
	}
}
