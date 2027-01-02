// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package srk manages the TPM2.0 Storage Root Key used as the sealing parent.
package srk

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/google/go-tpm/tpm2"
	"github.com/google/go-tpm/tpm2/transport"
)

// Handle is the persistent SRK handle reserved by the TCG TPM v2.0 Provisioning Guidance.
const Handle = tpm2.TPMHandle(0x81000001)

// Key is the SRK loaded in the TPM.
type Key struct {
	Public    *tpm2.TPMTPublic
	Name      tpm2.TPM2BName
	Handle    tpm2.TPMHandle
	transient bool
}

// Close flushes the key if it is transient.
func (k *Key) Close(t transport.TPM) error {
	if !k.transient {
		return nil
	}

	_, err := tpm2.FlushContext{FlushHandle: k.Handle}.Execute(t)

	return err
}

// Get returns the SRK created from [tpm2.ECCSRKTemplate].
//
// The key at [Handle] is used when its Name equals want, or, if want is not set, the Name of the
// key created from that template. The handle is shared with other TPM users (e.g. systemd), which
// create the SRK from a different template. Such a key is never evicted, and never sealed under;
// a transient primary key is used instead, as Talos always did before persisting the SRK, so blobs
// sealed by older Talos versions keep loading, and blobs sealed by this version can be unsealed by
// older Talos versions.
//
// If the handle is free, the SRK is persisted there.
//
// If want is set, Get fails unless the SRK Name equals want.
func Get(t transport.TPM, want *tpm2.TPM2BName) (*Key, error) {
	persisted, readErr := readPersisted(t)

	// fast path: the Name stored at seal time identifies the persisted key, skip CreatePrimary
	if want != nil && persisted != nil && bytes.Equal(persisted.Name.Buffer, want.Buffer) {
		return persisted, nil
	}

	primary, err := tpm2.CreatePrimary{
		PrimaryHandle: tpm2.TPMRHOwner,
		InPublic:      tpm2.New2B(tpm2.ECCSRKTemplate),
	}.Execute(t)
	if err != nil {
		return nil, err
	}

	outPub, err := primary.OutPublic.Contents()
	if err != nil {
		return nil, flushOnError(t, primary.ObjectHandle, err)
	}

	if want != nil && !bytes.Equal(primary.Name.Buffer, want.Buffer) {
		// this means the srk name does not match, possibly due to a different TPM or tpm was reset
		// could also mean the disk was used on a different machine
		return nil, flushOnError(t, primary.ObjectHandle, fmt.Errorf("srk name does not match, expected %x, got %x", want.Buffer, primary.Name.Buffer))
	}

	transient := &Key{
		Public:    outPub,
		Name:      primary.Name,
		Handle:    primary.ObjectHandle,
		transient: true,
	}

	return adopt(t, transient, persisted, readErr)
}

// adopt returns the persisted SRK if it is the transient one, persisting the transient one if the handle is free.
func adopt(t transport.TPM, transient, persisted *Key, readErr error) (*Key, error) {
	switch {
	case persisted != nil && bytes.Equal(persisted.Name.Buffer, transient.Name.Buffer):
		transient.Close(t) //nolint:errcheck

		return persisted, nil
	case persisted != nil:
		// foreign key at the SRK handle
		return transient, nil
	case !errors.Is(readErr, tpm2.TPMRCHandle):
		// the handle state is unknown, don't try to persist
		return transient, nil
	}

	if _, err := (tpm2.EvictControl{
		Auth: tpm2.TPMRHOwner,
		ObjectHandle: tpm2.NamedHandle{
			Handle: transient.Handle,
			Name:   transient.Name,
		},
		PersistentHandle: Handle,
	}).Execute(t); err != nil {
		// persisting is an optimization, the transient key is equivalent
		return transient, nil //nolint:nilerr
	}

	// the persisted copy is usable even if the transient one fails to flush
	transient.Close(t) //nolint:errcheck

	return &Key{
		Public: transient.Public,
		Name:   transient.Name,
		Handle: Handle,
	}, nil
}

// readPersisted reads the key at [Handle].
//
// The Name is computed from the public area rather than taken from the TPM response,
// so it can be compared with a Name stored at seal time.
func readPersisted(t transport.TPM) (*Key, error) {
	resp, err := tpm2.ReadPublic{ObjectHandle: Handle}.Execute(t)
	if err != nil {
		return nil, err
	}

	pub, err := resp.OutPublic.Contents()
	if err != nil {
		return nil, err
	}

	name, err := tpm2.ObjectName(pub)
	if err != nil {
		return nil, err
	}

	return &Key{
		Public: pub,
		Name:   *name,
		Handle: Handle,
	}, nil
}

func flushOnError(t transport.TPM, handle tpm2.TPMHandle, err error) error {
	_, flushErr := tpm2.FlushContext{FlushHandle: handle}.Execute(t)

	return errors.Join(err, flushErr)
}
