// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package keyvolume reads and initializes the record on a dedicated boot key device.
package keyvolume

import (
	"bytes"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"

	"github.com/siderolabs/talos/pkg/machinery/constants"
)

const (
	magic       = "TALOS-KEYVOLUME-1\x00"
	seedSize    = 32
	recordSize  = 4096
	seedEnd     = len(magic) + seedSize
	checksumEnd = seedEnd + sha256.Size
	probeSize   = 1024 * 1024
)

// SupportsVolume reports whether the target is one of the supported system volumes.
func SupportsVolume(id string) bool {
	return id == constants.StatePartitionLabel || id == constants.EphemeralPartitionLabel
}

// Passphrase reads the record and derives a distinct key for each system volume.
func Passphrase(r io.ReaderAt, volumeID string) ([]byte, error) {
	if !SupportsVolume(volumeID) {
		return nil, errors.New("key volume slots are limited to STATE and EPHEMERAL")
	}

	var record [recordSize]byte
	defer clear(record[:])

	if _, err := r.ReadAt(record[:], 0); err != nil {
		return nil, fmt.Errorf("read key volume record: %w", err)
	}

	seed := record[len(magic):seedEnd]
	checksum := sha256.Sum256(record[:seedEnd])

	if string(record[:len(magic)]) != magic || allZero(seed) ||
		!bytes.Equal(checksum[:], record[seedEnd:checksumEnd]) || !allZero(record[checksumEnd:]) {
		return nil, errors.New("missing or corrupt key volume record")
	}

	return hkdf.Key(sha256.New, seed, nil, "talos-keyvolume-v1/"+volumeID, seedSize)
}

type deviceWriter interface {
	io.ReaderAt
	io.WriterAt
	Sync() error
}

// Initialize writes a fresh record after checking the first and last MiB are zero.
// The caller must exclusively open a newly provisioned block device with no existing data.
func Initialize(w deviceWriter, size int64) error {
	if size < 2*probeSize {
		return errors.New("key volume is too small")
	}

	probe := make([]byte, probeSize)
	defer clear(probe)

	for _, offset := range []int64{0, size - probeSize} {
		if _, err := w.ReadAt(probe, offset); err != nil {
			return fmt.Errorf("check blank volume: %w", err)
		}

		if !allZero(probe) {
			return errors.New("key volume is not blank; refusing to overwrite it")
		}
	}

	var record [recordSize]byte
	defer clear(record[:])

	copy(record[:], magic)
	rand.Read(record[len(magic):seedEnd])
	checksum := sha256.Sum256(record[:seedEnd])
	copy(record[seedEnd:], checksum[:])

	if _, err := w.WriteAt(record[:], 0); err != nil {
		return fmt.Errorf("write key volume record: %w", err)
	}

	return w.Sync()
}

func allZero(data []byte) bool {
	for _, b := range data {
		if b != 0 {
			return false
		}
	}

	return true
}
