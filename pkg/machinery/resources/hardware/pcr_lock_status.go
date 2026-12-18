// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hardware

import (
	"context"
	"strconv"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/meta"
	"github.com/cosi-project/runtime/pkg/resource/protobuf"
	"github.com/cosi-project/runtime/pkg/resource/typed"
	"github.com/cosi-project/runtime/pkg/state"

	"github.com/siderolabs/talos/pkg/machinery/proto"
)

// PCRLockStatusType is type of PCRLockStatus resource.
const PCRLockStatusType = resource.Type("PCRLockStatuses.hardware.talos.dev")

// PCRLockStatus resource is created once the PCR is locked.
type PCRLockStatus = typed.Resource[PCRLockStatusSpec, PCRLockStatusExtension]

// PCRLockStatusSpec represents a locked PCR.
//
// The resource is created right after the PCR is extended to block any further access
// to the TPM-sealed disk encryption keys, and it is never removed until the next boot.
//
// It is the counterpart of the PCRStatus resource, which exists only while the PCR is not locked yet.
//
//gotagsrewrite:gen
type PCRLockStatusSpec struct{}

// NewPCRLockStatus initializes a PCRLockStatus resource.
func NewPCRLockStatus(pcr int) *PCRLockStatus {
	return typed.NewResource[PCRLockStatusSpec, PCRLockStatusExtension](
		resource.NewMetadata(NamespaceName, PCRLockStatusType, strconv.Itoa(pcr), resource.VersionUndefined),
		PCRLockStatusSpec{},
	)
}

// PCRLockStatusExtension provides auxiliary methods for PCRLockStatus info.
type PCRLockStatusExtension struct{}

// ResourceDefinition implements [typed.Extension] interface.
func (PCRLockStatusExtension) ResourceDefinition() meta.ResourceDefinitionSpec {
	return meta.ResourceDefinitionSpec{
		Type:             PCRLockStatusType,
		Aliases:          []resource.Type{},
		DefaultNamespace: NamespaceName,
	}
}

// PCRLockedCondition implements a condition which waits for the PCR to be locked.
type PCRLockedCondition struct {
	state state.State
	pcr   int
}

// NewPCRLockedCondition builds a condition which waits for the PCR to be locked.
func NewPCRLockedCondition(state state.State, pcr int) *PCRLockedCondition {
	return &PCRLockedCondition{
		state: state,
		pcr:   pcr,
	}
}

func (condition *PCRLockedCondition) String() string {
	return "TPM to be locked"
}

// Wait implements condition interface.
func (condition *PCRLockedCondition) Wait(ctx context.Context) error {
	_, err := condition.state.WatchFor(
		ctx,
		NewPCRLockStatus(condition.pcr).Metadata(),
		state.WithEventTypes(state.Created, state.Updated),
	)

	return err
}

func init() {
	proto.RegisterDefaultTypes()

	err := protobuf.RegisterDynamic(PCRLockStatusType, &PCRLockStatus{})
	if err != nil {
		panic(err)
	}
}
