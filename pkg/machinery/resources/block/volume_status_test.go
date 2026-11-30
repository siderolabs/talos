// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package block_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

func TestVolumeStatusSpecPhase(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		phase       block.VolumePhase
		wantReady   bool
		wantPending bool
	}{
		{phase: block.VolumePhaseWaiting, wantPending: true},
		{phase: block.VolumePhaseFailed, wantPending: true},
		{phase: block.VolumePhaseMissing},
		{phase: block.VolumePhaseLocated, wantPending: true},
		{phase: block.VolumePhaseProvisioned, wantPending: true},
		{phase: block.VolumePhasePrepared, wantPending: true},
		{phase: block.VolumePhaseReady, wantReady: true},
		{phase: block.VolumePhaseClosed},
		{phase: block.VolumePhase(255), wantPending: true},
	} {
		t.Run(test.phase.String(), func(t *testing.T) {
			t.Parallel()

			spec := block.VolumeStatusSpec{Phase: test.phase}

			assert.Equal(t, test.wantReady, spec.IsReady())
			assert.Equal(t, test.wantPending, spec.IsPending())
		})
	}
}
