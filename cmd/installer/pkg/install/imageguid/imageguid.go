// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package imageguid derives the namespace of the GUIDs and UUIDs of a Talos disk image.
//
// The GUIDs of a disk image (the disk GUID, the partition GUIDs and the filesystem UUIDs) are deterministic,
// so that the image is reproducible. But they shouldn't be the same in every Talos disk image: Talos finds the disk
// it was booted from by the boot partition GUID, and the disks created from different images should not share it
// (e.g. the disk of a Talos host and the disks of its Talos guests).
//
// So the GUIDs are derived (see makefs.GUIDFromLabel) in a namespace which is the digest of the UKI: it is specific
// to the Talos version, the kernel arguments and the set of system extensions.
package imageguid

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"

	"github.com/google/uuid"
)

// version is mixed into the digest, it should be bumped if the digest changes in an incompatible way.
const version = "talos-disk-image-guid-v1"

// Namespace returns the namespace of the GUIDs of the disk image built with the UKI at the given path.
func Namespace(ukiPath string) (uuid.UUID, error) {
	f, err := os.Open(ukiPath)
	if err != nil {
		return uuid.Nil, fmt.Errorf("error opening the UKI: %w", err)
	}

	defer f.Close() //nolint:errcheck

	h := sha256.New()

	h.Write([]byte(version)) //nolint:errcheck

	if _, err = io.Copy(h, f); err != nil {
		return uuid.Nil, fmt.Errorf("error hashing the UKI: %w", err)
	}

	// the namespace is a UUID itself (version 8, custom hashing)
	return uuid.NewHash(sha256.New(), uuid.Nil, h.Sum(nil), 8), nil
}
