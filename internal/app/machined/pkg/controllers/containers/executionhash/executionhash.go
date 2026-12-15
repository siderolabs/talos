// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package executionhash caches the execution hashes of container specs.
package executionhash

import (
	"time"

	"github.com/cosi-project/runtime/pkg/resource"

	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
)

// Cache keeps the execution hash of each ContainerSpec, so that it is computed once per
// version of the spec rather than on every pass.
//
// It is only used from the controller's own goroutine.
type Cache map[resource.ID]entry

type entry struct {
	created time.Time
	version resource.Version
	hash    string
}

// Get returns the execution hash of the spec.
func (c *Cache) Get(containerSpec *containers.ContainerSpec) string {
	md := containerSpec.Metadata()

	// a spec removed and created again starts over with its version, but not with its creation time
	if entry, ok := (*c)[md.ID()]; ok && entry.version.Equal(md.Version()) && entry.created.Equal(md.Created()) {
		return entry.hash
	}

	if *c == nil {
		*c = Cache{}
	}

	hash := containerSpec.TypedSpec().ExecutionHash()

	(*c)[md.ID()] = entry{created: md.Created(), version: md.Version(), hash: hash}

	return hash
}

// Retain forgets the specs which are gone.
func (c Cache) Retain(ids map[string]struct{}) {
	for id := range c {
		if _, ok := ids[id]; !ok {
			delete(c, id)
		}
	}
}
