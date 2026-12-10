// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package md_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/md"
)

func TestRAID1RebuildKernel(scope *testing.T) {
	scope.Run("replace-member", func(t *testing.T) {
		m, device, _, _ := kernelArray(t)

		// Stop the array in the subtest before the replacement's outer scope detaches it.
		replacement, _ := attachLoop(t, scope, 64*mib)

		detail, err := m.DetailDevice(t.Context(), device)
		require.NoError(t, err)
		require.Len(t, detail.Members, 2)

		survivor, failed := detail.Members[0], detail.Members[1]
		data := bytes.Repeat([]byte{0xa5}, 4096)
		writeAt(t, device, mib, data)

		waitHealthy := func(want ...string) {
			t.Helper()

			require.EventuallyWithT(t, func(c *assert.CollectT) {
				members, err := m.InSyncMembers(device)
				assert.NoError(c, err)
				assert.ElementsMatch(c, want, members)

				action, err := m.SyncActionForDevice(device)
				assert.NoError(c, err)
				assert.Equal(c, md.SyncActionIdle, action)
			}, time.Minute, 100*time.Millisecond)
		}

		waitHealthy(survivor, failed)
		require.NoError(t, m.Fail(t.Context(), device, failed))
		require.NoError(t, m.Remove(t.Context(), device, failed))

		detail, err = m.DetailDevice(t.Context(), device)
		require.NoError(t, err)
		require.Equal(t, 2, detail.RaidDevices)

		members, err := m.InSyncMembers(device)
		require.NoError(t, err)
		require.Equal(t, []string{survivor}, members)

		require.NoError(t, m.Add(t.Context(), device, replacement))
		waitHealthy(survivor, replacement)

		// Metadata 1.0 leaves the payload at the same offset in the replacement device.
		require.Equal(t, data, readAt(t, replacement, mib, len(data)))
		t.Logf("rebuilt %s; verified %d bytes on %s", device, len(data), replacement)
	})
}
