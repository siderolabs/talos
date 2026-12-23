// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package tpm_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/tpm"
)

func TestParsePPIOperationStatus(t *testing.T) {
	t.Parallel()

	// operations 15 and 51 are listed first to check that 5 only matches itself
	operations := []byte(`15 4: User not required
51 2: Blocked for OS by system firmware
0 4: User not required
5 3: User required
`)

	for _, tt := range []struct {
		name      string
		input     []byte
		operation int
		expected  tpm.PPIStatus
		wantErr   bool
	}{
		{
			name:      "user required",
			input:     operations,
			operation: tpm.PPIOperationClear,
			expected:  tpm.PPIStatusUserRequired,
		},
		{
			name:      "user not required",
			input:     operations,
			operation: 15,
			expected:  tpm.PPIStatusUserNotRequired,
		},
		{
			name:      "not listed",
			input:     operations,
			operation: 7,
			expected:  tpm.PPIStatusNotImplemented,
		},
		{
			name:      "empty",
			operation: tpm.PPIOperationClear,
			expected:  tpm.PPIStatusNotImplemented,
		},
		{
			name:      "malformed",
			input:     []byte("5 x: garbage\n"),
			operation: tpm.PPIOperationClear,
			wantErr:   true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			status, err := tpm.ParsePPIOperationStatus(tt.input, tt.operation)
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			require.Equal(t, tt.expected, status)
		})
	}
}
