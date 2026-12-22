// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package owners_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/app/storagepool/internal/owners"
	"github.com/siderolabs/talos/internal/pkg/libvirt/storage/copyowner"
)

func TestRemoveImageOwners(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	require.NoError(t, err)

	t.Cleanup(func() { require.NoError(t, root.Close()) })

	const (
		name  = "seed.iso"
		cloud = ".cloud-init-owners/" + name
	)

	require.NoError(t, root.WriteFile(name, []byte("seed"), 0o600))
	info, err := root.Lstat(name)
	require.NoError(t, err)
	require.NoError(t, owners.Remove(root, name, info))

	require.NoError(t, root.Mkdir(".cloud-init-owners", 0o700))
	require.NoError(t, root.Link(name, cloud))
	require.NoError(t, root.Link(name, ".cloud-init-owners/other.iso"))
	require.NoError(t, root.Mkdir(copyowner.Dir, 0o700))

	key := strings.Repeat("a", 64)
	witness := copyowner.Witness(name, false)
	stage := copyowner.OwnerStage{Root: root, Name: name, Staged: name, Witness: witness, Key: key}
	require.NoError(t, stage.PublishOwner())
	require.NoError(t, root.Link(name, witness))

	binding, err := copyowner.BindingPath(key)
	require.NoError(t, err)
	other, err := copyowner.BindingPath(strings.Repeat("b", 64))
	require.NoError(t, err)
	require.NoError(t, root.WriteFile(binding, []byte(name), 0o600))
	require.NoError(t, root.WriteFile(other, []byte("other.iso"), 0o600))
	require.NoError(t, root.WriteFile(".copy-on-use/binding-invalid", []byte(name), 0o600))
	require.NoError(t, root.WriteFile(copyowner.Witness(name, true), []byte("marker"), 0o600))

	require.NoError(t, owners.Remove(root, name, info))
	require.NoError(t, owners.Remove(root, name, info))

	for _, path := range []string{cloud, witness, copyowner.OwnerPath(name), binding} {
		_, err = root.Lstat(path)
		require.ErrorIs(t, err, os.ErrNotExist, path)
	}

	for _, path := range []string{name, ".cloud-init-owners/other.iso", other, ".copy-on-use/binding-invalid", copyowner.Witness(name, true)} {
		_, err = root.Lstat(path)
		require.NoError(t, err, path)
	}
}

func TestRemoveImageOwnersPreservesForeignEntries(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	require.NoError(t, err)

	t.Cleanup(func() { require.NoError(t, root.Close()) })

	const name = "disk.iso"
	require.NoError(t, root.WriteFile(name, []byte("disk"), 0o600))
	info, err := root.Lstat(name)
	require.NoError(t, err)
	require.NoError(t, root.Symlink(".", ".cloud-init-owners"))
	require.Error(t, owners.Remove(root, name, info))
	require.NoError(t, root.Remove(".cloud-init-owners"))
	require.NoError(t, root.Mkdir(".cloud-init-owners", 0o700))
	require.NoError(t, root.Symlink("../"+name, ".cloud-init-owners/"+name))
	require.NoError(t, root.Mkdir(copyowner.Dir, 0o700))

	witness := copyowner.Witness(name, false)
	require.NoError(t, root.WriteFile(witness, []byte("disk"), 0o600))

	key := strings.Repeat("c", 64)
	binding, err := copyowner.BindingPath(key)
	require.NoError(t, err)
	require.NoError(t, root.WriteFile(binding, []byte(name), 0o600))
	stage := copyowner.OwnerStage{Root: root, Name: name, Staged: witness, Witness: witness, Key: key}
	require.NoError(t, stage.PublishOwner())
	require.NoError(t, owners.Remove(root, name, info))
	_, err = root.Lstat(binding)
	require.NoError(t, err)

	require.NoError(t, root.Remove(witness))
	require.NoError(t, root.Link(name, witness))
	require.NoError(t, root.Rename(binding, ".copy-on-use/foreign"))
	require.NoError(t, root.Symlink("foreign", binding))
	require.NoError(t, owners.Remove(root, name, info))

	for _, path := range []string{name, ".cloud-init-owners/" + name, binding, copyowner.OwnerPath(name)} {
		_, err = root.Lstat(path)
		require.NoError(t, err, path)
	}
}
