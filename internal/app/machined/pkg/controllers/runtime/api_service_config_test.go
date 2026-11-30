// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package runtime_test

import (
	"net/url"
	"testing"
	"time"

	"github.com/siderolabs/go-procfs/procfs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/runtime"
	"github.com/siderolabs/talos/pkg/machinery/config/container"
	"github.com/siderolabs/talos/pkg/machinery/config/types/meta"
	siderolinkcfg "github.com/siderolabs/talos/pkg/machinery/config/types/siderolink"
	configres "github.com/siderolabs/talos/pkg/machinery/resources/config"
	runtimeres "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
	"github.com/siderolabs/talos/pkg/machinery/resources/secrets"
)

type APIServiceConfigControllerSuite struct {
	ctest.DefaultSuite
}

func TestAPIServiceConfigControllerSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &APIServiceConfigControllerSuite{
		DefaultSuite: ctest.DefaultSuite{
			Timeout: 5 * time.Second,
			AfterSetup: func(s *ctest.DefaultSuite) {
				s.Require().NoError(s.Runtime().RegisterController(&runtime.APIServiceConfigController{}))
			},
		},
	})
}

func (suite *APIServiceConfigControllerSuite) TestMaintenanceMode() {
	request := runtimeres.NewMaintenanceServiceRequest()
	suite.Create(request)

	ctest.AssertResource(
		suite, runtimeres.MaintenanceServiceRequestID,
		func(req *runtimeres.MaintenanceServiceRequest, asrt *assert.Assertions) {
			asrt.False(req.Metadata().Finalizers().Empty())
		},
	)

	cfg := runtimeres.NewMaintenanceServiceConfig()
	cfg.TypedSpec().ListenAddress = ":1"
	suite.Create(cfg)

	ctest.AssertResource(
		suite, runtimeres.APIServiceConfigID,
		func(cfg *runtimeres.APIServiceConfig, asrt *assert.Assertions) {
			asrt.Equal(":1", cfg.TypedSpec().ListenAddress)
			asrt.True(cfg.TypedSpec().NodeRoutingDisabled)
			asrt.True(cfg.TypedSpec().ReadonlyRoleMode)
			asrt.True(cfg.TypedSpec().SkipVerifyingClientCert)
			asrt.Empty(cfg.TypedSpec().SideroLinkInterface)
			asrt.Zero(cfg.TypedSpec().SideroLinkInterfaceIndex)
		},
	)

	_, err := suite.State().Teardown(suite.Ctx(), request.Metadata())
	suite.Require().NoError(err)

	ctest.AssertNoResource[*runtimeres.APIServiceConfig](suite, runtimeres.APIServiceConfigID)

	ctest.AssertResource(
		suite, runtimeres.MaintenanceServiceRequestID,
		func(req *runtimeres.MaintenanceServiceRequest, asrt *assert.Assertions) {
			asrt.True(req.Metadata().Finalizers().Empty())
		},
	)

	suite.Destroy(request)
}

func (suite *APIServiceConfigControllerSuite) TestRegularMode() {
	cert := secrets.NewAPI()
	suite.Create(cert)

	ctest.AssertResource(
		suite, runtimeres.APIServiceConfigID,
		func(cfg *runtimeres.APIServiceConfig, asrt *assert.Assertions) {
			asrt.Equal(":50000", cfg.TypedSpec().ListenAddress)
			asrt.False(cfg.TypedSpec().NodeRoutingDisabled)
			asrt.False(cfg.TypedSpec().ReadonlyRoleMode)
			asrt.False(cfg.TypedSpec().SkipVerifyingClientCert)
			asrt.Empty(cfg.TypedSpec().SideroLinkInterface)
			asrt.Zero(cfg.TypedSpec().SideroLinkInterfaceIndex)
		},
	)
}

func (suite *APIServiceConfigControllerSuite) TestMaintenanceModeSideroLink() {
	// SideroLink is configured in the machine config, which is loaded before the maintenance service is requested
	apiURL, err := url.Parse("https://api.sidero.dev:334")
	suite.Require().NoError(err)

	cfgContainer, err := container.New(&siderolinkcfg.ConfigV1Alpha1{
		APIUrlConfig: meta.URL{
			URL: apiURL,
		},
	})
	suite.Require().NoError(err)

	machineConfig := configres.NewMachineConfig(cfgContainer)
	suite.Create(machineConfig)

	// the maintenance service config is stale: it doesn't know about SideroLink yet
	cfg := runtimeres.NewMaintenanceServiceConfig()
	cfg.TypedSpec().ListenAddress = ":50000"
	suite.Create(cfg)

	request := runtimeres.NewMaintenanceServiceRequest()
	suite.Create(request)

	// wait for the controller to process the request
	ctest.AssertResource(
		suite, runtimeres.MaintenanceServiceRequestID,
		func(req *runtimeres.MaintenanceServiceRequest, asrt *assert.Assertions) {
			asrt.False(req.Metadata().Finalizers().Empty())
		},
	)

	// the API should not be started on all addresses
	ctest.AssertNoResource[*runtimeres.APIServiceConfig](suite, runtimeres.APIServiceConfigID)

	// SideroLink is provisioned
	ctest.UpdateWithConflicts(suite, cfg, func(cfg *runtimeres.MaintenanceServiceConfig) error {
		cfg.TypedSpec().ListenAddress = "[fdae:41e4:649b:9303::2]:50000"
		cfg.TypedSpec().SideroLinkInterface = "siderolink"
		cfg.TypedSpec().SideroLinkInterfaceIndex = 5

		return nil
	})

	ctest.AssertResource(
		suite, runtimeres.APIServiceConfigID,
		func(cfg *runtimeres.APIServiceConfig, asrt *assert.Assertions) {
			asrt.Equal("[fdae:41e4:649b:9303::2]:50000", cfg.TypedSpec().ListenAddress)
			asrt.True(cfg.TypedSpec().ReadonlyRoleMode)
			asrt.Equal("siderolink", cfg.TypedSpec().SideroLinkInterface)
			asrt.EqualValues(5, cfg.TypedSpec().SideroLinkInterfaceIndex)
		},
	)

	// SideroLink is removed from the machine config, but the maintenance service config is still bound to SideroLink
	suite.Destroy(machineConfig)

	ctest.AssertNoResource[*runtimeres.APIServiceConfig](suite, runtimeres.APIServiceConfigID)
}

type APIServiceConfigControllerCmdlineSuite struct {
	ctest.DefaultSuite
}

func TestAPIServiceConfigControllerCmdlineSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &APIServiceConfigControllerCmdlineSuite{
		DefaultSuite: ctest.DefaultSuite{
			Timeout: 5 * time.Second,
			AfterSetup: func(s *ctest.DefaultSuite) {
				s.Require().NoError(s.Runtime().RegisterController(&runtime.APIServiceConfigController{
					Cmdline: procfs.NewCmdline("console=ttyS0 siderolink.api=https://api.sidero.dev:334"),
				}))
			},
		},
	})
}

func (suite *APIServiceConfigControllerCmdlineSuite) TestMaintenanceModeSideroLink() {
	// the maintenance service config is stale: it doesn't know about SideroLink yet
	cfg := runtimeres.NewMaintenanceServiceConfig()
	cfg.TypedSpec().ListenAddress = ":50000"
	suite.Create(cfg)

	request := runtimeres.NewMaintenanceServiceRequest()
	suite.Create(request)

	// wait for the controller to process the request
	ctest.AssertResource(
		suite, runtimeres.MaintenanceServiceRequestID,
		func(req *runtimeres.MaintenanceServiceRequest, asrt *assert.Assertions) {
			asrt.False(req.Metadata().Finalizers().Empty())
		},
	)

	// the API should not be started on all addresses
	ctest.AssertNoResource[*runtimeres.APIServiceConfig](suite, runtimeres.APIServiceConfigID)

	// SideroLink is provisioned
	ctest.UpdateWithConflicts(suite, cfg, func(cfg *runtimeres.MaintenanceServiceConfig) error {
		cfg.TypedSpec().ListenAddress = "[fdae:41e4:649b:9303::2]:50000"
		cfg.TypedSpec().SideroLinkInterface = "siderolink"
		cfg.TypedSpec().SideroLinkInterfaceIndex = 5

		return nil
	})

	ctest.AssertResource(
		suite, runtimeres.APIServiceConfigID,
		func(cfg *runtimeres.APIServiceConfig, asrt *assert.Assertions) {
			asrt.Equal("[fdae:41e4:649b:9303::2]:50000", cfg.TypedSpec().ListenAddress)
			asrt.EqualValues(5, cfg.TypedSpec().SideroLinkInterfaceIndex)
		},
	)
}

type APIServiceConfigControllerInvalidCmdlineSuite struct {
	ctest.DefaultSuite
}

func TestAPIServiceConfigControllerInvalidCmdlineSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &APIServiceConfigControllerInvalidCmdlineSuite{
		DefaultSuite: ctest.DefaultSuite{
			Timeout: 5 * time.Second,
			AfterSetup: func(s *ctest.DefaultSuite) {
				s.Require().NoError(s.Runtime().RegisterController(&runtime.APIServiceConfigController{
					Cmdline: procfs.NewCmdline("console=ttyS0 siderolink.api=grpc://api.sidero.dev:port"),
				}))
			},
		},
	})
}

func (suite *APIServiceConfigControllerInvalidCmdlineSuite) TestMaintenanceModeInvalidSideroLink() {
	// SideroLink endpoint is invalid, so SideroLink is never provisioned
	cfg := runtimeres.NewMaintenanceServiceConfig()
	cfg.TypedSpec().ListenAddress = ":50000"
	suite.Create(cfg)

	request := runtimeres.NewMaintenanceServiceRequest()
	suite.Create(request)

	// the API should still be started on all addresses, so that the configuration can be fixed
	ctest.AssertResource(
		suite, runtimeres.APIServiceConfigID,
		func(cfg *runtimeres.APIServiceConfig, asrt *assert.Assertions) {
			asrt.Equal(":50000", cfg.TypedSpec().ListenAddress)
			asrt.Empty(cfg.TypedSpec().SideroLinkInterface)
			asrt.Zero(cfg.TypedSpec().SideroLinkInterfaceIndex)
		},
	)
}
