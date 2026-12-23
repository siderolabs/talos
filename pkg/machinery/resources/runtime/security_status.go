// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package runtime

import (
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/meta"
	"github.com/cosi-project/runtime/pkg/resource/protobuf"
	"github.com/cosi-project/runtime/pkg/resource/typed"

	"github.com/siderolabs/talos/pkg/machinery/proto"
)

// SecurityStateType is the type of the security state resource.
const SecurityStateType = resource.Type("SecurityStates.talos.dev")

// SecurityStateID is the ID of the security state resource.
const SecurityStateID = resource.ID("securitystate")

// SecurityState is the security state resource.
type SecurityState = typed.Resource[SecurityStateSpec, SecurityStateExtension]

// SELinuxState describes the current SELinux status.
type SELinuxState int

// SELinux state.
//
//structprotogen:gen_enum
const (
	SELinuxStateDisabled   SELinuxState = iota // disabled
	SELinuxStatePermissive                     // enabled, permissive
	SELinuxStateEnforcing                      // enabled, enforcing
)

// LockdownState describes the current kernel lockdown level.
type LockdownState int

// Kernel lockdown level.
//
//structprotogen:gen_enum
const (
	LockdownStateNone            LockdownState = iota // none
	LockdownStateIntegrity                            // integrity
	LockdownStateConfidentiality                      // confidentiality
)

// FIPSState describes the current FIPS status.
type FIPSState int

// FIPS state.
//
//structprotogen:gen_enum
const (
	FIPSStateDisabled FIPSState = iota // disabled
	FIPSStateEnabled                   // enabled
	FIPSStateStrict                    // enabled, strict
)

// TPMClearState describes whether a reset which wipes the whole system disk clears the TPM.
type TPMClearState int

// TPM clear on reset.
//
//structprotogen:gen_enum
const (
	TPMClearStateNone       TPMClearState = iota // none
	TPMClearStateConfirm                         // confirm
	TPMClearStateUnattended                      // unattended
)

// SecurityStateSpec describes the security state resource properties.
//
//gotagsrewrite:gen
type SecurityStateSpec struct {
	SecureBoot               bool          `yaml:"secureBoot" protobuf:"1"`
	UKISigningKeyFingerprint string        `yaml:"ukiSigningKeyFingerprint,omitempty" protobuf:"2"`
	PCRSigningKeyFingerprint string        `yaml:"pcrSigningKeyFingerprint,omitempty" protobuf:"3"`
	SELinuxState             SELinuxState  `yaml:"selinuxState,omitempty" protobuf:"4"`
	FIPSState                FIPSState     `yaml:"fipsState,omitempty" protobuf:"6"`
	BootedWithUKI            bool          `yaml:"bootedWithUKI,omitempty" protobuf:"5"`
	ModuleSignatureEnforced  bool          `yaml:"moduleSignatureEnforced,omitempty" protobuf:"7"`
	LockdownState            LockdownState `yaml:"lockdownState,omitempty" protobuf:"8"`
	// SecureBootAuthorityFingerprints are the fingerprints of the `db` certificates which the
	// firmware used to authorize the images loaded in this boot, as recorded in PCR 7.
	SecureBootAuthorityFingerprints []string `yaml:"secureBootAuthorityFingerprints,omitempty" protobuf:"9"`
	// SELinuxCategories is set when SELinux is enabled and workloads are labeled with MCS categories.
	SELinuxCategories bool `yaml:"selinuxCategories,omitempty" protobuf:"10"`
	// TPMClearUserAction is set when a reset which wipes the whole system disk asks the firmware to clear the TPM,
	// and says whether the firmware asks for confirmation at the console before clearing it.
	TPMClearUserAction TPMClearState `yaml:"tpmClearUserAction,omitempty" protobuf:"11"`
}

// NewSecurityStateSpec initializes a security state resource.
func NewSecurityStateSpec(namespace resource.Namespace) *SecurityState {
	return typed.NewResource[SecurityStateSpec, SecurityStateExtension](
		resource.NewMetadata(namespace, SecurityStateType, SecurityStateID, resource.VersionUndefined),
		SecurityStateSpec{},
	)
}

// SecurityStateExtension provides auxiliary methods for SecurityState.
type SecurityStateExtension struct{}

// ResourceDefinition implements [typed.Extension] interface.
func (SecurityStateExtension) ResourceDefinition() meta.ResourceDefinitionSpec {
	return meta.ResourceDefinitionSpec{
		Type:             SecurityStateType,
		DefaultNamespace: NamespaceName,
		PrintColumns: []meta.PrintColumn{
			{
				Name:     "SecureBoot",
				JSONPath: `{.secureBoot}`,
			},
			{
				Name:     "PCRSigningKeyFingerprint",
				JSONPath: `{.pcrSigningKeyFingerprint}`,
			},
			{
				Name:     "SELinuxState",
				JSONPath: `{.selinuxState}`,
			},
			{
				Name:     "SELinuxCategories",
				JSONPath: `{.selinuxCategories}`,
			},
			{
				Name:     "ModuleSignatureEnforced",
				JSONPath: `{.moduleSignatureEnforced}`,
			},
			{
				Name:     "Lockdown",
				JSONPath: `{.lockdownState}`,
			},
		},
	}
}

func init() {
	proto.RegisterDefaultTypes()

	err := protobuf.RegisterDynamic[SecurityStateSpec](SecurityStateType, &SecurityState{})
	if err != nil {
		panic(err)
	}
}
