// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package imageguid_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/cmd/installer/pkg/install/imageguid"
)

func writeUKI(t *testing.T, contents string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "vmlinuz.efi")

	require.NoError(t, os.WriteFile(path, []byte(contents), 0o644))

	return path
}

func namespace(t *testing.T, ukiPath string) uuid.UUID {
	t.Helper()

	ns, err := imageguid.Namespace(ukiPath)
	require.NoError(t, err)

	return ns
}

func TestNamespace(t *testing.T) {
	t.Parallel()

	reference := namespace(t, writeUKI(t, "uki"))

	assert.NotEqual(t, uuid.Nil, reference)
	assert.EqualValues(t, 8, reference.Version())

	// the same UKI (at another path) gives the same namespace
	assert.Equal(t, reference, namespace(t, writeUKI(t, "uki")))

	// another UKI (Talos version, kernel arguments, extensions) gives another namespace
	assert.NotEqual(t, reference, namespace(t, writeUKI(t, "another uki")))
}

func TestNamespaceNoUKI(t *testing.T) {
	t.Parallel()

	_, err := imageguid.Namespace(filepath.Join(t.TempDir(), "vmlinuz.efi"))
	require.ErrorIs(t, err, fs.ErrNotExist)
}
