// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package gen

import (
	"errors"
	"fmt"

	"github.com/spf13/pflag"

	"github.com/siderolabs/talos/pkg/machinery/config"
)

const (
	withKubernetesFlagName = "with-kubernetes"
	withEtcdFlagName       = "with-etcd"
)

// componentFlags selects the optional cluster components (Kubernetes and etcd) to generate configuration and secrets for.
type componentFlags struct {
	withKubernetes bool
	withEtcd       bool
}

func (c *componentFlags) addFlags(flags *pflag.FlagSet, what string) {
	flags.BoolVar(&c.withKubernetes, withKubernetesFlagName, true,
		fmt.Sprintf("generate Kubernetes %s; disable to run Talos without Kubernetes (e.g. for containers or virtual machines only)", what))
	flags.BoolVar(&c.withEtcd, withEtcdFlagName, true,
		fmt.Sprintf("generate etcd %s; follows --%s unless set", what, withKubernetesFlagName))
}

// resolve applies the defaults and checks the combination of flags against the version contract.
//
// It returns the version contract with the disabled components applied.
func (c *componentFlags) resolve(flags *pflag.FlagSet, versionContract *config.VersionContract) (*config.VersionContract, error) {
	if !flags.Changed(withEtcdFlagName) {
		c.withEtcd = c.withKubernetes
	}

	if c.withKubernetes && !c.withEtcd {
		return nil, fmt.Errorf("--%s=false requires --%s=false: Kubernetes on Talos needs etcd", withEtcdFlagName, withKubernetesFlagName)
	}

	if c.withKubernetes {
		return versionContract, nil
	}

	if versionContract != nil && !versionContract.Greater(config.TalosVersion1_13) {
		return nil, errors.New("--with-kubernetes=false requires --talos-version v1.14 or later")
	}

	versionContract = versionContract.DisableKubernetes()

	if !c.withEtcd {
		versionContract = versionContract.DisableEtcd()
	}

	return versionContract, nil
}

// kubernetesOnlyFlags returns an error if any of the flags is set explicitly while Kubernetes is disabled.
func (c *componentFlags) kubernetesOnlyFlags(flags *pflag.FlagSet, names ...string) error {
	if c.withKubernetes {
		return nil
	}

	for _, name := range names {
		if flags.Changed(name) {
			return fmt.Errorf("--%s can't be used with --%s=false", name, withKubernetesFlagName)
		}
	}

	return nil
}
