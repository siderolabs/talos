// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.
package runtime_test

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	runtimecontrollers "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/runtime"
	"github.com/siderolabs/talos/internal/pkg/selinux/selabel"
	"github.com/siderolabs/talos/pkg/machinery/config/container"
	blockcfg "github.com/siderolabs/talos/pkg/machinery/config/types/block"
	k8sconfig "github.com/siderolabs/talos/pkg/machinery/config/types/k8s"
	runtimeconfig "github.com/siderolabs/talos/pkg/machinery/config/types/runtime"
	"github.com/siderolabs/talos/pkg/machinery/config/types/v1alpha1"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/files"
	runtimeresource "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/storage"
)

type KernelModuleConfigSuite struct {
	ctest.DefaultSuite
}

func (suite *KernelModuleConfigSuite) TestReconcileLegacyConfig() {
	suite.Require().NoError(suite.Runtime().RegisterController(&runtimecontrollers.KernelModuleConfigController{}))

	cfg := config.NewMachineConfig(
		container.NewV1Alpha1(
			&v1alpha1.Config{
				ConfigVersion: "v1alpha1",
				MachineConfig: &v1alpha1.MachineConfig{
					MachineKernel: &v1alpha1.KernelConfig{ //nolint:staticcheck // legacy configuration
						KernelModules: []*v1alpha1.KernelModuleConfig{ //nolint:staticcheck // legacy configuration
							{
								ModuleName: "btrfs",
							},
							{
								ModuleName: "e1000",
							},
						},
					},
				},
				ClusterConfig: &v1alpha1.ClusterConfig{},
			},
		),
	)

	suite.Create(cfg)

	for _, name := range []string{"btrfs", "e1000"} {
		ctest.AssertResource(suite, name, func(r *runtimeresource.KernelModuleSpec, asrt *assert.Assertions) {
			asrt.Equal(name, r.TypedSpec().Name)
		})
	}

	ctest.UpdateWithConflicts(suite, cfg, func(r *config.MachineConfig) error {
		r.Container().RawV1Alpha1().MachineConfig.MachineKernel = nil //nolint:staticcheck // legacy configuration

		return nil
	})

	for _, name := range []string{"btrfs", "e1000"} {
		ctest.AssertNoResource[*runtimeresource.KernelModuleSpec](suite, name)
	}
}

func (suite *KernelModuleConfigSuite) TestReconcileMultiDocConfig() {
	suite.Require().NoError(suite.Runtime().RegisterController(&runtimecontrollers.KernelModuleConfigController{}))

	overlapping := runtimeconfig.NewKernelModuleConfigV1Alpha1("btrfs")
	overlapping.ModuleParameters = []string{"multi-doc-param"}

	standalone := runtimeconfig.NewKernelModuleConfigV1Alpha1("vrf")

	ctr, err := container.New(
		&v1alpha1.Config{
			ConfigVersion: "v1alpha1",
			MachineConfig: &v1alpha1.MachineConfig{
				MachineKernel: &v1alpha1.KernelConfig{ //nolint:staticcheck // legacy configuration
					KernelModules: []*v1alpha1.KernelModuleConfig{ //nolint:staticcheck // legacy configuration
						{
							ModuleName:       "btrfs",
							ModuleParameters: []string{"legacy-v1alpha1-param"},
						},
					},
				},
			},
			ClusterConfig: &v1alpha1.ClusterConfig{},
		},
		overlapping,
		standalone,
	)
	suite.Require().NoError(err)

	cfg := config.NewMachineConfig(ctr)

	suite.Create(cfg)

	// Module name conflict, multi-doc wins
	ctest.AssertResource(suite, "btrfs", func(r *runtimeresource.KernelModuleSpec, asrt *assert.Assertions) {
		asrt.Equal([]string{"multi-doc-param"}, r.TypedSpec().Parameters)
	})

	// No conflict
	ctest.AssertResource(suite, "vrf", func(r *runtimeresource.KernelModuleSpec, asrt *assert.Assertions) {
		asrt.Equal("vrf", r.TypedSpec().Name)
	})
}

func (suite *KernelModuleConfigSuite) TestReconcileMDArraySpecs() {
	suite.Require().NoError(suite.Runtime().RegisterController(&runtimecontrollers.KernelModuleConfigController{}))

	md0 := storage.NewMDArraySpec(storage.NamespaceName, "md0")
	md0.TypedSpec().Level = storage.MDLevelRAID1

	md1 := storage.NewMDArraySpec(storage.NamespaceName, "md1")
	md1.TypedSpec().Level = storage.MDLevelRAID1

	suite.Create(md0)
	suite.Create(md1)

	// both arrays collapse into a single raid1 module spec
	ctest.AssertResource(suite, "raid1", func(r *runtimeresource.KernelModuleSpec, asrt *assert.Assertions) {
		asrt.Equal("raid1", r.TypedSpec().Name)
		asrt.Empty(r.TypedSpec().Parameters)
	})

	// one array left, module is still required
	suite.Destroy(md0)

	ctest.AssertResource(suite, "raid1", func(r *runtimeresource.KernelModuleSpec, asrt *assert.Assertions) {
		asrt.Equal("raid1", r.TypedSpec().Name)
	})

	suite.Destroy(md1)

	ctest.AssertNoResource[*runtimeresource.KernelModuleSpec](suite, "raid1")
}

var nfsClientModules = []string{
	"nfs",
	"nfsv3",
	"nfsv4",
	"blocklayoutdriver",
	"nfs_layout_flexfiles",
	"nfs_layout_nfsv41_files",
}

func (suite *KernelModuleConfigSuite) TestNFSExternalVolume() {
	suite.Require().NoError(suite.Runtime().RegisterController(&runtimecontrollers.KernelModuleConfigController{}))

	virtiofsVolume := blockcfg.NewExternalVolumeConfigV1Alpha1()
	virtiofsVolume.MetaName = "virtiofs"
	virtiofsVolume.FilesystemType = block.FilesystemTypeVirtiofs

	nfsVolume := blockcfg.NewExternalVolumeConfigV1Alpha1()
	nfsVolume.MetaName = "nfs"
	nfsVolume.FilesystemType = block.FilesystemTypeNFS

	nfsModule := runtimeconfig.NewKernelModuleConfigV1Alpha1("nfs")
	nfsModule.ModuleParameters = []string{"max_session_slots=128"}

	ctr, err := container.New(virtiofsVolume, nfsVolume, nfsModule)
	suite.Require().NoError(err)

	cfg := config.NewMachineConfig(ctr)
	suite.Create(cfg)

	for _, name := range nfsClientModules {
		ctest.AssertResource(suite, name, func(r *runtimeresource.KernelModuleSpec, asrt *assert.Assertions) {
			asrt.Equal(name, r.TypedSpec().Name)

			if name == "nfs" {
				// parameters from the machine config are preserved
				asrt.Equal([]string{"max_session_slots=128"}, r.TypedSpec().Parameters)
			} else {
				asrt.Empty(r.TypedSpec().Parameters)
			}
		})
	}

	suite.Destroy(cfg)

	for _, name := range nfsClientModules {
		ctest.AssertNoResource[*runtimeresource.KernelModuleSpec](suite, name)
	}
}

func (suite *KernelModuleConfigSuite) TestNFSKubeletImage() {
	suite.Require().NoError(suite.Runtime().RegisterController(&runtimecontrollers.KernelModuleConfigController{}))

	const digest = "@sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

	// the module is always listed, so that there's a resource to wait for even if the NFS client is not required
	marker := runtimeconfig.NewKernelModuleConfigV1Alpha1("btrfs")

	for _, test := range []struct {
		name  string
		image string

		expected bool
	}{
		{name: "fat", image: "ghcr.io/siderolabs/kubelet:v1.38.0-fat", expected: true},
		{name: "fat with digest", image: "ghcr.io/siderolabs/kubelet:v1.38.0-fat" + digest, expected: true},
		{name: "default", image: "ghcr.io/siderolabs/kubelet:v1.38.0"},
		{name: "slim", image: "ghcr.io/siderolabs/kubelet:v1.38.0-slim"},
		{name: "digest only", image: "ghcr.io/siderolabs/kubelet" + digest},
		{name: "fat in the repository name", image: "registry.example.com:5000/kubelet-fat:v1.38.0"},
		{name: "not set", image: ""},
	} {
		suite.Run(test.name, func() {
			kubeletConfig := k8sconfig.NewKubeletConfigV1Alpha1()
			kubeletConfig.KubeletImage = test.image

			ctr, err := container.New(kubeletConfig, marker)
			suite.Require().NoError(err)

			cfg := config.NewMachineConfig(ctr)
			suite.Create(cfg)

			ctest.AssertResource(suite, "btrfs", func(*runtimeresource.KernelModuleSpec, *assert.Assertions) {})

			for _, name := range nfsClientModules {
				if test.expected {
					ctest.AssertResource(suite, name, func(*runtimeresource.KernelModuleSpec, *assert.Assertions) {})
				} else {
					ctest.AssertNoResource[*runtimeresource.KernelModuleSpec](suite, name)
				}
			}

			suite.Destroy(cfg)

			ctest.AssertNoResource[*runtimeresource.KernelModuleSpec](suite, "btrfs")
		})
	}
}

func (suite *KernelModuleConfigSuite) TestModprobeConfig() {
	suite.Require().NoError(suite.Runtime().RegisterController(&runtimecontrollers.KernelModuleConfigController{}))

	assertConfig := func(expected string) {
		suite.T().Helper()

		ctest.AssertResource(suite, constants.ModprobeConfig, func(res *files.EtcFileSpec, asrt *assert.Assertions) {
			asrt.Equal(expected, string(res.TypedSpec().Contents))
			asrt.Equal(os.FileMode(0o600), res.TypedSpec().Mode)
			asrt.Equal(selabel.Etc(), res.TypedSpec().SelinuxLabel)
		})
	}

	// no machine config yet
	assertConfig("")

	overriding := runtimeconfig.NewKernelModuleConfigV1Alpha1("dm_thin_pool")
	overriding.ModuleParameters = []string{"foo=bar", "baz=1\noptions btrfs injected=1"}

	noParameters := runtimeconfig.NewKernelModuleConfigV1Alpha1("vrf")

	ctr, err := container.New(
		&v1alpha1.Config{
			ConfigVersion: "v1alpha1",
			MachineConfig: &v1alpha1.MachineConfig{
				MachineKernel: &v1alpha1.KernelConfig{ //nolint:staticcheck // legacy configuration
					KernelModules: []*v1alpha1.KernelModuleConfig{ //nolint:staticcheck // legacy configuration
						{
							ModuleName:       "sunrpc",
							ModuleParameters: []string{"tcp_slot_table_entries=7"},
						},
						{
							ModuleName:       "dm-thin-pool",
							ModuleParameters: []string{"legacy=1"},
						},
					},
				},
			},
			ClusterConfig: &v1alpha1.ClusterConfig{},
		},
		overriding,
		noParameters,
	)
	suite.Require().NoError(err)

	cfg := config.NewMachineConfig(ctr)

	suite.Create(cfg)

	assertConfig("options dm_thin_pool foo=bar baz=1 options btrfs injected=1\noptions sunrpc tcp_slot_table_entries=7\n")

	suite.Destroy(cfg)

	assertConfig("")
}

func TestKernelModuleConfigSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &KernelModuleConfigSuite{
		Timeout: 5 * time.Second,
	})
}
