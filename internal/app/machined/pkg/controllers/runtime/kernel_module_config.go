// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package runtime

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/distribution/reference"
	"github.com/siderolabs/gen/optional"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/internal/app/modprobe"
	"github.com/siderolabs/talos/internal/pkg/selinux/selabel"
	configconfig "github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/files"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/storage"
)

// nfsClientModules are the modules loaded when Talos knows that the NFS client is going to be used.
//
// The kernel requests most of these modules by an alias (or by a symbol), which the Talos modprobe helper refuses,
// so they need to be loaded explicitly. The dependencies (sunrpc, lockd, etc.) are loaded automatically.
//
// Not on the list:
//   - nfsv2, rpcrdma: requested by the module name, so they are loaded on demand;
//   - rpcsec_gss_krb5: Kerberos requires rpc.gssd, which Talos doesn't run.
var nfsClientModules = []string{
	// requested as 'fs-nfs' and 'fs-nfs4'
	"nfs",
	// requested by the module name on mount, but the flexfiles layout driver looks up a symbol in nfsv3,
	// and the layout drivers depend on nfsv4
	"nfsv3",
	"nfsv4",
	// pNFS layout drivers, requested as 'nfs-layouttype4-*': if missing, the client silently falls back to
	// doing I/O via the metadata server
	"blocklayoutdriver",
	"nfs_layout_flexfiles",
	"nfs_layout_nfsv41_files",
}

// kubeletFatTagSuffix is the suffix of the tag of the kubelet image which ships the NFS mount helpers.
const kubeletFatTagSuffix = "-fat"

// KernelModuleConfigController watches v1alpha1.Config, creates/updates/deletes kernel module specs.
//
// It also renders the module parameters to the modprobe config in /etc, so that they are applied to the modules
// loaded on demand by the modprobe helper.
type KernelModuleConfigController struct{}

// Name implements controller.Controller interface.
func (ctrl *KernelModuleConfigController) Name() string {
	return "runtime.KernelModuleConfigController"
}

// Inputs implements controller.Controller interface.
func (ctrl *KernelModuleConfigController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: config.NamespaceName,
			Type:      config.MachineConfigType,
			ID:        optional.Some(config.ActiveID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: network.NamespaceName,
			Type:      network.LinkSpecType,
			Kind:      controller.InputWeak,
		},
		{
			Namespace: storage.NamespaceName,
			Type:      storage.MDArraySpecType,
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *KernelModuleConfigController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: runtime.KernelModuleSpecType,
			Kind: controller.OutputShared,
		},
		{
			Type: files.EtcFileSpecType,
			Kind: controller.OutputShared,
		},
	}
}

// Run implements controller.Controller interface.
//
//nolint:gocyclo,cyclop
func (ctrl *KernelModuleConfigController) Run(ctx context.Context, r controller.Runtime, _ *zap.Logger) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		cfg, err := safe.ReaderGetByID[*config.MachineConfig](ctx, r, config.ActiveID)
		if err != nil {
			if !state.IsNotFoundError(err) {
				return fmt.Errorf("error getting config: %w", err)
			}
		}

		linkSpecs, err := safe.ReaderListAll[*network.LinkSpec](ctx, r)
		if err != nil {
			return fmt.Errorf("error listing link specs: %w", err)
		}

		mdaSpecs, err := safe.ReaderListAll[*storage.MDArraySpec](ctx, r)
		if err != nil {
			return fmt.Errorf("error md array specs specs: %w", err)
		}

		var moduleConfigs []configconfig.KernelModuleConfig

		if cfg != nil {
			moduleConfigs = cfg.Config().KernelModuleConfigs()
		}

		// the file is always present, even if there are no parameters to set
		if err = safe.WriterModify(ctx, r, files.NewEtcFileSpec(files.NamespaceName, constants.ModprobeConfig), func(res *files.EtcFileSpec) error {
			res.TypedSpec().Contents = renderModprobeConfig(moduleConfigs)
			res.TypedSpec().Mode = 0o600
			res.TypedSpec().SelinuxLabel = selabel.Etc()

			return nil
		}); err != nil {
			return fmt.Errorf("error updating modprobe config: %w", err)
		}

		r.StartTrackingOutputs()

		for _, module := range moduleConfigs {
			item := runtime.NewKernelModuleSpec(runtime.NamespaceName, module.Name())

			if err = safe.WriterModify(ctx, r, item, func(res *runtime.KernelModuleSpec) error {
				res.TypedSpec().Name = module.Name()
				res.TypedSpec().Parameters = module.Parameters()

				return nil
			}); err != nil {
				return err
			}
		}

		modules := map[string]struct{}{}

		if cfg != nil && nfsClientRequired(cfg.Config()) {
			for _, module := range nfsClientModules {
				modules[module] = struct{}{}
			}
		}

		for linkSpec := range linkSpecs.All() {
			// TODO: we can move link drivers to use same logic
			// as long as they are created by Talos
			switch linkSpec.TypedSpec().Kind {
			case network.LinkKindVRF:
				modules["vrf"] = struct{}{}
			case network.LinkKindBond:
				modules["bonding"] = struct{}{}
			}
		}

		for mdaSpec := range mdaSpecs.All() {
			// TODO: add support for other RAID levels if needed
			if mdaSpec.TypedSpec().Level == storage.MDLevelRAID1 {
				modules["raid1"] = struct{}{}
			}
		}

		for module := range modules {
			if err = safe.WriterModify(
				ctx, r,
				runtime.NewKernelModuleSpec(runtime.NamespaceName, module),
				func(res *runtime.KernelModuleSpec) error {
					res.TypedSpec().Name = module

					return nil
				},
			); err != nil {
				return err
			}
		}

		if err = safe.CleanupOutputs[*runtime.KernelModuleSpec](ctx, r); err != nil {
			return err
		}
	}
}

// renderModprobeConfig renders the module parameters in the modprobe.conf format.
//
// If the module is listed more than once, the last entry wins (same as for the KernelModuleSpec resources).
func renderModprobeConfig(modules []configconfig.KernelModuleConfig) []byte {
	parameters := map[string][]string{}

	for _, module := range modules {
		// split by whitespace, so that a parameter can't break out of the line
		parameters[modprobe.NormalizeModuleName(module.Name())] = strings.Fields(strings.Join(module.Parameters(), " "))
	}

	var buf bytes.Buffer

	for _, name := range slices.Sorted(maps.Keys(parameters)) {
		if len(parameters[name]) == 0 {
			continue
		}

		fmt.Fprintf(&buf, "options %s %s\n", name, strings.Join(parameters[name], " "))
	}

	return buf.Bytes()
}

// nfsClientRequired reports whether the machine config implies that the NFS client is going to be used.
func nfsClientRequired(cfg configconfig.Config) bool {
	for _, volume := range cfg.ExternalVolumeConfigs() {
		if volume.Type() == block.FilesystemTypeNFS {
			return true
		}
	}

	kubeletConfig := cfg.K8sKubeletConfig()

	return kubeletConfig != nil && isFatKubeletImage(kubeletConfig.Image())
}

// isFatKubeletImage checks the tag of the image reference, which might be also pinned with a digest.
func isFatKubeletImage(image string) bool {
	ref, err := reference.ParseNormalizedNamed(image)
	if err != nil {
		return false
	}

	tagged, ok := ref.(reference.Tagged)

	return ok && strings.HasSuffix(tagged.Tag(), kubeletFatTagSuffix)
}
