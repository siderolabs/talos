// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package pvsonline_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/lvm/internal/pvsonline"
)

func TestForget(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	write := func(name, content string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}

	write("pvidpath", "8:128\nvg:vg0\ndev:/dev/sdi\n")
	write("pvidother", "8:16\nvg:vg1\ndev:/dev/sdb\n")
	write("pvidprefix", "8:1280\nvg:vg2\n")

	require.NoError(t, pvsonline.Forget(dir, 8, 128))

	assert.NoFileExists(t, filepath.Join(dir, "pvidpath"))
	assert.FileExists(t, filepath.Join(dir, "pvidother"))
	assert.FileExists(t, filepath.Join(dir, "pvidprefix"))

	require.NoError(t, pvsonline.Forget(filepath.Join(dir, "missing"), 8, 128))
}
