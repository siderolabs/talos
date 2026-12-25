// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/pmorjan/kmod"
	"go.uber.org/zap"

	v1alpha1runtime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

// KernelModuleSpecController watches KernelModuleSpecs, sets/resets kernel params.
type KernelModuleSpecController struct {
	V1Alpha1Mode v1alpha1runtime.Mode
}

// Name implements controller.Controller interface.
func (ctrl *KernelModuleSpecController) Name() string {
	return "runtime.KernelModuleSpecController"
}

// Inputs implements controller.Controller interface.
func (ctrl *KernelModuleSpecController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: runtime.NamespaceName,
			Type:      runtime.KernelModuleSpecType,
			Kind:      controller.InputStrong,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *KernelModuleSpecController) Outputs() []controller.Output {
	return nil
}

// Run implements controller.Controller interface.
func (ctrl *KernelModuleSpecController) Run(ctx context.Context, r controller.Runtime, _ *zap.Logger) error {
	if ctrl.V1Alpha1Mode == v1alpha1runtime.ModeContainer {
		// not supported in container mode
		return nil
	}

	manager, err := kmod.New()
	if err != nil {
		return fmt.Errorf("error initializing kmod manager: %w", err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		modules, err := safe.ReaderListAll[*runtime.KernelModuleSpec](ctx, r)
		if err != nil {
			return err
		}

		var multiErr error

		// note: this code doesn't support module unloading in any way for now
		for _, module := range SortKernelModuleSpecs(modules.All(), manager.Dependencies) {
			moduleSpec := module.TypedSpec()
			parameters := strings.Join(moduleSpec.Parameters, " ")

			if err = manager.Load(moduleSpec.Name, parameters, 0); err != nil {
				multiErr = errors.Join(multiErr, fmt.Errorf("error loading module %q: %w", moduleSpec.Name, err))
			}
		}

		if multiErr != nil {
			return multiErr
		}

		r.ResetRestartBackoff()
	}
}

// SortKernelModuleSpecs sorts the modules so that each module comes after the modules it depends on.
//
// Dependencies are loaded implicitly without any parameters, and the parameters can't be applied to a module
// which is already loaded, so a dependency with the parameters set should be loaded on its own first.
//
// The dependencies function should return the full (transitive) list of dependencies, so a module always has more
// of them than any of its dependencies.
func SortKernelModuleSpecs(
	modules iter.Seq[*runtime.KernelModuleSpec],
	dependencies func(name string) ([]string, error),
) []*runtime.KernelModuleSpec {
	counts := map[string]int{}

	for module := range modules {
		name := module.TypedSpec().Name

		// ignore the error (e.g. the module is built-in or not found), it is reported on loading the module
		if deps, err := dependencies(name); err == nil {
			counts[name] = len(deps)
		}
	}

	return slices.SortedStableFunc(modules, func(a, b *runtime.KernelModuleSpec) int {
		return cmp.Compare(counts[a.TypedSpec().Name], counts[b.TypedSpec().Name])
	})
}
