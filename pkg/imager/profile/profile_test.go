// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package profile_test

import (
	"errors"
	"io/fs"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/blang/semver/v4"
	"github.com/siderolabs/gen/maps"
	"github.com/siderolabs/gen/xerrors"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/imager/profile"
	"github.com/siderolabs/talos/pkg/machinery/config/merge"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/version"
)

func TestFillDefaults(t *testing.T) {
	t.Parallel()

	arches := []string{constants.ArchAmd64, constants.ArchArm64}
	versions := []string{"1.9.0", "1.10.0", "1.11.0", "1.12.0", "1.13.0", "1.14.0", "1.15.0", "1.16.0"}

	lastVersion := semver.MustParse(versions[len(versions)-1])

	currentVersion, err := semver.ParseTolerant(version.Tag)
	require.NoError(t, err)

	currentVersion.Patch = 0
	currentVersion.Pre = nil

	require.True(t, lastVersion.GTE(currentVersion), "last version %s should be greater or equal to current version %s", lastVersion, currentVersion)

	profiles := maps.Keys(profile.Default)

	sort.Strings(profiles)

	// flip this to true to generate missing testdata files
	const recordMissing = false

	if recordMissing {
		t.Logf("recording missing testdata files, failing the test")
		t.Fail()
	}

	for _, prof := range profiles {
		t.Run(prof, func(t *testing.T) {
			t.Parallel()

			var secureBoot bool

			if strings.HasPrefix(prof, "secureboot") {
				secureBoot = true
			}

			for _, arch := range arches {
				t.Run(arch, func(t *testing.T) {
					t.Parallel()

					for _, version := range versions {
						t.Run(version, func(t *testing.T) {
							t.Parallel()

							p := profile.Default[prof].DeepCopy()

							p.Arch = arch
							p.Version = version

							p.Input.FillDefaults(arch, version, secureBoot)
							p.Output.FillDefaults(arch, version, secureBoot)

							require.NoError(t, p.Validate())

							var profileData strings.Builder

							require.NoError(t, p.Dump(&profileData))

							expectedData, err := os.ReadFile("testdata/" + prof + "-" + arch + "-" + version + ".yaml")
							if errors.Is(err, fs.ErrNotExist) && recordMissing {
								require.NoError(t, os.WriteFile("testdata/"+prof+"-"+arch+"-"+version+".yaml", []byte(profileData.String()), 0o644))
							} else {
								require.NoError(t, err)

								require.Equal(t, string(expectedData), profileData.String(), "profile: %s, platform: %s, version: %s", prof, arch, version)
							}
						})
					}
				})
			}
		})
	}
}

// TestSDBootEnrollKeysMergePreservesImageOptions ensures that the override profile built by the
// imager's --secureboot-enroll-keys flag (carrying only the enroll mode) merges onto a base
// profile without wiping the other image options such as disk size and format.
func TestSDBootEnrollKeysMergePreservesImageOptions(t *testing.T) {
	t.Parallel()

	base := profile.Default["secureboot-metal"].DeepCopy()

	require.NotNil(t, base.Output.ImageOptions)

	origDiskSize := base.Output.ImageOptions.DiskSize
	origDiskFormat := base.Output.ImageOptions.DiskFormat

	require.NotZero(t, origDiskSize, "precondition: secureboot-metal base profile should have a non-zero disk size")

	// Mirror what the imager CLI builds: an override carrying only the enroll mode on both
	// image and ISO options.
	override := profile.Profile{
		Output: profile.Output{
			ImageOptions: &profile.ImageOptions{SDBootEnrollKeys: profile.SDBootEnrollKeysForce},
			ISOOptions:   &profile.ISOOptions{SDBootEnrollKeys: profile.SDBootEnrollKeysForce},
		},
	}

	require.NoError(t, merge.Merge(&base, &override))

	// The enroll mode is applied...
	require.Equal(t, profile.SDBootEnrollKeysForce, base.Output.ImageOptions.SDBootEnrollKeys)
	require.NotNil(t, base.Output.ISOOptions)
	require.Equal(t, profile.SDBootEnrollKeysForce, base.Output.ISOOptions.SDBootEnrollKeys)

	// ...without clobbering the other image options inherited from the base profile.
	require.Equal(t, origDiskSize, base.Output.ImageOptions.DiskSize)
	require.Equal(t, origDiskFormat, base.Output.ImageOptions.DiskFormat)
}

func TestValidate(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string

		mutate func(p *profile.Profile)

		expectedError string
	}{
		{
			name:   "default",
			mutate: func(*profile.Profile) {},
		},
		{
			name: "sector size 512",
			mutate: func(p *profile.Profile) {
				p.Output.ImageOptions.DiskSectorSize = 512
			},
		},
		{
			name: "sector size 4096",
			mutate: func(p *profile.Profile) {
				p.Output.ImageOptions.DiskSectorSize = 4096
			},
		},
		{
			name: "sector size too small",
			mutate: func(p *profile.Profile) {
				p.Output.ImageOptions.DiskSectorSize = 1
			},
			expectedError: "invalid disk sector size 1: must be 512 or 4096",
		},
		{
			name: "sector size unsupported",
			mutate: func(p *profile.Profile) {
				p.Output.ImageOptions.DiskSectorSize = 2048
			},
			expectedError: "invalid disk sector size 2048: must be 512 or 4096",
		},
		{
			name: "distinct extensions",
			mutate: func(p *profile.Profile) {
				p.Input.SystemExtensions = []profile.ContainerAsset{
					{ImageRef: "ghcr.io/siderolabs/amd-ucode:20240101"},
					{ImageRef: "ghcr.io/siderolabs/gvisor:20240101"},
					{ImageRef: "ghcr.io/siderolabs/gvisor:20240101", OCIPath: "/tmp/one"},
					{ImageRef: "ghcr.io/siderolabs/gvisor:20240101", TarballPath: "/tmp/two.tar"},
				}
			},
		},
		{
			name: "duplicate extension image",
			mutate: func(p *profile.Profile) {
				p.Input.SystemExtensions = []profile.ContainerAsset{
					{ImageRef: "ghcr.io/siderolabs/amd-ucode:20240101"},
					{ImageRef: "ghcr.io/siderolabs/gvisor:20240101"},
					{ImageRef: "ghcr.io/siderolabs/amd-ucode:20240101"},
				}
			},
			expectedError: `duplicate system extension "ghcr.io/siderolabs/amd-ucode:20240101"`,
		},
		{
			name: "duplicate extension OCI path",
			mutate: func(p *profile.Profile) {
				p.Input.SystemExtensions = []profile.ContainerAsset{
					{ImageRef: "one", OCIPath: "/tmp/ext"},
					{ImageRef: "two", OCIPath: "/tmp/ext"},
				}
			},
			expectedError: `duplicate system extension "/tmp/ext"`,
		},
		{
			name: "embedded config",
			mutate: func(p *profile.Profile) {
				p.Customization.EmbeddedMachineConfiguration = "version: v1alpha1\nmachine:\n  type: worker\n---\napiVersion: v1alpha1\nkind: HostnameConfig\n"
			},
		},
		{
			name: "embedded config malformed",
			mutate: func(p *profile.Profile) {
				p.Customization.EmbeddedMachineConfiguration = "version: v1alpha1\nmachine: [\n"
			},
			expectedError: "invalid embedded machine configuration",
		},
		{
			name: "embedded config malformed second document",
			mutate: func(p *profile.Profile) {
				p.Customization.EmbeddedMachineConfiguration = "version: v1alpha1\n---\n\tkind: foo\n"
			},
			expectedError: "invalid embedded machine configuration",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			p := profile.Default["metal"].DeepCopy()

			p.Arch = constants.ArchAmd64
			p.Version = "1.15.0"

			p.Input.FillDefaults(p.Arch, p.Version, false)
			p.Output.FillDefaults(p.Arch, p.Version, false)

			test.mutate(&p)

			err := p.Validate()

			if test.expectedError == "" {
				require.NoError(t, err)

				return
			}

			require.ErrorContains(t, err, test.expectedError)
			require.True(t, xerrors.TagIs[profile.InvalidInputTag](err))
		})
	}
}
