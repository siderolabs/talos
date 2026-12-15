// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package seccomp_test

import (
	"testing"

	specs "github.com/opencontainers/runtime-spec/specs-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/containers/seccomp"
	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
)

func TestDecodeSeccompProfile(t *testing.T) {
	t.Parallel()

	profile, err := seccomp.Decode(containers.ContainerSecuritySpec{})
	require.NoError(t, err)
	assert.Nil(t, profile, "no localhost profile keeps the default one")

	profile, err = seccomp.Decode(containers.ContainerSecuritySpec{
		SeccompLocalhostProfile:        "no-ns.json",
		SeccompLocalhostProfileContent: `{"defaultAction":"SCMP_ACT_ALLOW","syscalls":[{"names":["unshare"],"action":"SCMP_ACT_ERRNO"}]}`,
	})
	require.NoError(t, err)
	assert.Equal(t, &specs.LinuxSeccomp{
		DefaultAction: specs.ActAllow,
		Syscalls:      []specs.LinuxSyscall{{Names: []string{"unshare"}, Action: specs.ActErrno}},
	}, profile)

	_, err = seccomp.Decode(containers.ContainerSecuritySpec{
		SeccompLocalhostProfile:        "broken.json",
		SeccompLocalhostProfileContent: `{`,
	})
	assert.ErrorContains(t, err, `failed to decode seccomp profile "broken.json"`)
}
