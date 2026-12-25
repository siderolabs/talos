// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package runtime_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/siderolabs/gen/xslices"
	"github.com/stretchr/testify/assert"

	runtimecontrollers "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/runtime"
	runtimeresource "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

func TestSortKernelModuleSpecs(t *testing.T) {
	t.Parallel()

	// as in modules.dep: the lists are transitive
	dependencies := map[string][]string{
		"sunrpc": {"sunrpc"},
		"lockd":  {"sunrpc", "grace", "lockd"},
		"nfs":    {"sunrpc", "grace", "lockd", "nfs"},
		"nfsv4":  {"sunrpc", "grace", "lockd", "nfs", "nfsv4"},
	}

	specs := xslices.Map([]string{"nfsv4", "nfs", "missing", "lockd", "sunrpc"}, func(name string) *runtimeresource.KernelModuleSpec {
		spec := runtimeresource.NewKernelModuleSpec(runtimeresource.NamespaceName, name)
		spec.TypedSpec().Name = name

		return spec
	})

	sorted := runtimecontrollers.SortKernelModuleSpecs(slices.Values(specs), func(name string) ([]string, error) {
		deps, ok := dependencies[name]
		if !ok {
			return nil, errors.New("module not found")
		}

		return deps, nil
	})

	assert.Equal(
		t,
		[]string{"missing", "sunrpc", "lockd", "nfs", "nfsv4"},
		xslices.Map(sorted, func(spec *runtimeresource.KernelModuleSpec) string { return spec.TypedSpec().Name }),
	)
}
