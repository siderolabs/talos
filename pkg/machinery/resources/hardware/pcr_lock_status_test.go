// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hardware_test

import (
	"context"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/state"
	"github.com/cosi-project/runtime/pkg/state/impl/inmem"
	"github.com/cosi-project/runtime/pkg/state/impl/namespaced"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/hardware"
)

func TestPCRLockedCondition(t *testing.T) {
	t.Parallel()

	t.Run("not locked", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		t.Cleanup(cancel)

		st := state.WrapCore(namespaced.NewState(inmem.Build))

		// the PCR is not locked yet: PCRStatus exists, and a lock status for another PCR doesn't count
		require.NoError(t, st.Create(ctx, hardware.NewPCCRStatus(constants.UKIPCR)))
		require.NoError(t, st.Create(ctx, hardware.NewPCRLockStatus(constants.UKIPCR+1)))

		require.ErrorIs(t, hardware.NewPCRLockedCondition(st, constants.UKIPCR).Wait(ctx), context.DeadlineExceeded)
	})

	t.Run("already locked", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		t.Cleanup(cancel)

		st := state.WrapCore(namespaced.NewState(inmem.Build))

		require.NoError(t, st.Create(ctx, hardware.NewPCRLockStatus(constants.UKIPCR)))

		require.NoError(t, hardware.NewPCRLockedCondition(st, constants.UKIPCR).Wait(ctx))
	})

	t.Run("locked later", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		t.Cleanup(cancel)

		st := state.WrapCore(namespaced.NewState(inmem.Build))

		errCh := make(chan error, 1)

		go func() {
			errCh <- hardware.NewPCRLockedCondition(st, constants.UKIPCR).Wait(ctx)
		}()

		select {
		case err := <-errCh:
			require.FailNow(t, "condition should not be satisfied yet", "err: %v", err)
		case <-time.After(100 * time.Millisecond):
		}

		require.NoError(t, st.Create(ctx, hardware.NewPCRLockStatus(constants.UKIPCR)))

		require.NoError(t, <-errCh)
	})
}
