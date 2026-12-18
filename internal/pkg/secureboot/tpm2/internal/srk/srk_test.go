// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package srk_test

import (
	"encoding/binary"
	"net"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-tpm/tpm2"
	"github.com/google/go-tpm/tpm2/transport"
	"github.com/stretchr/testify/suite"

	"github.com/siderolabs/talos/internal/pkg/secureboot/tpm2/internal/srk"
)

var secret = []byte("secret")

// recorder records the commands sent to the TPM, and fails the ones listed in fail.
type recorder struct {
	tpm  transport.TPM
	fail map[tpm2.TPMCC]tpm2.TPMRC
	sent []tpm2.TPMCC
}

func (r *recorder) Send(cmd []byte) ([]byte, error) {
	cc := tpm2.TPMCC(binary.BigEndian.Uint32(cmd[6:10]))
	r.sent = append(r.sent, cc)

	if rc, ok := r.fail[cc]; ok {
		// TPM_ST_NO_SESSIONS response header carrying only the response code
		return binary.BigEndian.AppendUint32([]byte{0x80, 0x01, 0, 0, 0, 10}, uint32(rc)), nil
	}

	return r.tpm.Send(cmd)
}

type SRKSuite struct {
	suite.Suite

	tpm transport.TPM
}

func TestSRKSuite(t *testing.T) {
	if _, err := exec.LookPath("swtpm"); err != nil {
		t.Skip("swtpm not found")
	}

	suite.Run(t, new(SRKSuite))
}

func (s *SRKSuite) SetupTest() {
	dir := s.T().TempDir()
	sock := filepath.Join(dir, "swtpm.sock")

	cmd := exec.CommandContext(s.T().Context(), "swtpm", "socket", "--tpm2",
		"--tpmstate", "dir="+dir,
		"--server", "type=unixio,path="+sock,
		"--ctrl", "type=unixio,path="+filepath.Join(dir, "ctrl.sock"),
		"--flags", "not-need-init,startup-clear",
	)
	s.Require().NoError(cmd.Start())

	s.T().Cleanup(func() { cmd.Wait() }) //nolint:errcheck

	var conn net.Conn

	s.Require().Eventually(func() bool {
		var err error

		conn, err = (&net.Dialer{}).DialContext(s.T().Context(), "unix", sock)

		return err == nil
	}, 10*time.Second, 10*time.Millisecond)

	s.T().Cleanup(func() { conn.Close() }) //nolint:errcheck

	s.tpm = transport.FromReadWriter(conn)
}

// createPrimary creates a transient primary key, as Talos did before persisting the SRK.
func (s *SRKSuite) createPrimary(tmpl tpm2.TPMTPublic) *srk.Key {
	resp, err := tpm2.CreatePrimary{
		PrimaryHandle: tpm2.TPMRHOwner,
		InPublic:      tpm2.New2B(tmpl),
	}.Execute(s.tpm)
	s.Require().NoError(err)

	pub, err := resp.OutPublic.Contents()
	s.Require().NoError(err)

	return &srk.Key{
		Public: pub,
		Name:   resp.Name,
		Handle: resp.ObjectHandle,
	}
}

func (s *SRKSuite) flush(h tpm2.TPMHandle) {
	_, err := tpm2.FlushContext{FlushHandle: h}.Execute(s.tpm)
	s.Require().NoError(err)
}

func (s *SRKSuite) persist(key *srk.Key) {
	_, err := tpm2.EvictControl{
		Auth: tpm2.TPMRHOwner,
		ObjectHandle: tpm2.NamedHandle{
			Handle: key.Handle,
			Name:   key.Name,
		},
		PersistentHandle: srk.Handle,
	}.Execute(s.tpm)
	s.Require().NoError(err)
}

func (s *SRKSuite) persistedName() []byte {
	resp, err := tpm2.ReadPublic{ObjectHandle: srk.Handle}.Execute(s.tpm)
	s.Require().NoError(err)

	return resp.Name.Buffer
}

func (s *SRKSuite) transients() []tpm2.TPMHandle {
	caps, err := tpm2.GetCapability{
		Capability:    tpm2.TPMCapHandles,
		Property:      uint32(tpm2.TPMHTTransient) << 24,
		PropertyCount: 16,
	}.Execute(s.tpm)
	s.Require().NoError(err)

	handles, err := caps.CapabilityData.Data.Handles()
	s.Require().NoError(err)

	return handles.Handle
}

func (s *SRKSuite) salted(parent *srk.Key, opts ...tpm2.AuthOption) tpm2.Session {
	return tpm2.HMAC(tpm2.TPMAlgSHA256, 32, append([]tpm2.AuthOption{tpm2.Salted(parent.Handle, *parent.Public)}, opts...)...)
}

// seal seals the secret under parent through a salted session, as Seal does.
func (s *SRKSuite) seal(parent *srk.Key) *tpm2.CreateResponse {
	resp, err := tpm2.Create{
		ParentHandle: tpm2.AuthHandle{
			Handle: parent.Handle,
			Name:   parent.Name,
			Auth:   s.salted(parent, tpm2.AESEncryption(128, tpm2.EncryptInOut)),
		},
		InSensitive: tpm2.TPM2BSensitiveCreate{
			Sensitive: &tpm2.TPMSSensitiveCreate{
				Data: tpm2.NewTPMUSensitiveCreate(&tpm2.TPM2BSensitiveData{Buffer: secret}),
			},
		},
		InPublic: tpm2.New2B(tpm2.TPMTPublic{
			Type:             tpm2.TPMAlgKeyedHash,
			NameAlg:          tpm2.TPMAlgSHA256,
			ObjectAttributes: tpm2.TPMAObject{FixedTPM: true, FixedParent: true, UserWithAuth: true, NoDA: true},
		}),
	}.Execute(s.tpm)
	s.Require().NoError(err)

	return resp
}

// unseal loads the blob under parent and unseals it through a salted session, as Unseal does.
func (s *SRKSuite) unseal(parent *srk.Key, blob *tpm2.CreateResponse) {
	loaded, err := tpm2.Load{
		ParentHandle: tpm2.NamedHandle{
			Handle: parent.Handle,
			Name:   parent.Name,
		},
		InPrivate: blob.OutPrivate,
		InPublic:  blob.OutPublic,
	}.Execute(s.tpm)
	s.Require().NoError(err)

	defer s.flush(loaded.ObjectHandle)

	resp, err := tpm2.Unseal{
		ItemHandle: tpm2.NamedHandle{
			Handle: loaded.ObjectHandle,
			Name:   loaded.Name,
		},
	}.Execute(s.tpm, s.salted(parent, tpm2.AESEncryption(128, tpm2.EncryptOut), tpm2.Bound(loaded.ObjectHandle, loaded.Name, nil)))
	s.Require().NoError(err)

	s.Assert().Equal(secret, resp.OutData.Buffer)
}

func (s *SRKSuite) TestPersistsOnFreeHandle() {
	key, err := srk.Get(s.tpm, nil)
	s.Require().NoError(err)
	s.Require().NoError(key.Close(s.tpm))

	s.Assert().Equal(srk.Handle, key.Handle)
	s.Assert().Equal(key.Name.Buffer, s.persistedName())
	s.Assert().Empty(s.transients())

	rec := &recorder{tpm: s.tpm}

	again, err := srk.Get(rec, &key.Name)
	s.Require().NoError(err)

	s.Assert().Equal(srk.Handle, again.Handle)
	s.Assert().Equal([]tpm2.TPMCC{tpm2.TPMCCReadPublic}, rec.sent, "unseal must reuse the persisted SRK without CreatePrimary")
}

// TestUpgrade covers blobs sealed by Talos versions which never persisted the SRK.
func (s *SRKSuite) TestUpgrade() {
	primary := s.createPrimary(tpm2.ECCSRKTemplate)
	blob := s.seal(primary)
	s.flush(primary.Handle)

	key, err := srk.Get(s.tpm, &primary.Name)
	s.Require().NoError(err)

	s.Require().Equal(srk.Handle, key.Handle, "the SRK must be persisted on first unseal")
	s.Assert().Empty(s.transients())

	s.unseal(key, blob)
}

// TestDowngrade covers blobs sealed under the persisted SRK and unsealed by older Talos versions.
func (s *SRKSuite) TestDowngrade() {
	key, err := srk.Get(s.tpm, nil)
	s.Require().NoError(err)
	s.Require().Equal(srk.Handle, key.Handle)

	blob := s.seal(key)

	primary := s.createPrimary(tpm2.ECCSRKTemplate)
	defer s.flush(primary.Handle)

	s.Require().Equal(key.Name.Buffer, primary.Name.Buffer)

	s.unseal(primary, blob)
}

func (s *SRKSuite) TestRepersistsAfterEvict() {
	key, err := srk.Get(s.tpm, nil)
	s.Require().NoError(err)

	s.persist(key) // evicts, as the handle is persistent

	_, err = tpm2.ReadPublic{ObjectHandle: srk.Handle}.Execute(s.tpm)
	s.Require().ErrorIs(err, tpm2.TPMRCHandle)

	again, err := srk.Get(s.tpm, &key.Name)
	s.Require().NoError(err)

	s.Assert().Equal(srk.Handle, again.Handle)
	s.Assert().Equal(key.Name.Buffer, s.persistedName())
	s.Assert().Empty(s.transients())
}

func (s *SRKSuite) TestKeepsForeignECCSRK() {
	// systemd's SRK template leaves unique empty
	tmpl := tpm2.ECCSRKTemplate
	tmpl.Unique = tpm2.NewTPMUPublicID(tpm2.TPMAlgECC, &tpm2.TPMSECCPoint{})

	s.testKeepsForeignSRK(tmpl)
}

func (s *SRKSuite) TestKeepsForeignRSASRK() {
	s.testKeepsForeignSRK(tpm2.RSASRKTemplate)
}

func (s *SRKSuite) testKeepsForeignSRK(tmpl tpm2.TPMTPublic) {
	foreign := s.createPrimary(tmpl)
	s.persist(foreign)
	s.flush(foreign.Handle)

	key, err := srk.Get(s.tpm, nil)
	s.Require().NoError(err)

	s.Assert().NotEqual(srk.Handle, key.Handle, "sealing under a foreign SRK breaks unseal on older Talos")

	blob := s.seal(key)
	s.Require().NoError(key.Close(s.tpm))
	s.Assert().Empty(s.transients())

	again, err := srk.Get(s.tpm, &key.Name)
	s.Require().NoError(err)

	s.unseal(again, blob)
	s.Require().NoError(again.Close(s.tpm))

	s.Assert().Empty(s.transients())
	s.Assert().Equal(foreign.Name.Buffer, s.persistedName(), "the foreign SRK must not be evicted")
}

func (s *SRKSuite) TestNameMismatch() {
	_, err := srk.Get(s.tpm, &tpm2.TPM2BName{Buffer: []byte("bogus")})
	s.Require().ErrorContains(err, "srk name does not match")

	s.Assert().Empty(s.transients(), "the transient primary must be flushed on error")
}

func (s *SRKSuite) TestUnknownHandleStateDoesNotPersist() {
	rec := &recorder{
		tpm:  s.tpm,
		fail: map[tpm2.TPMCC]tpm2.TPMRC{tpm2.TPMCCReadPublic: tpm2.TPMRCFailure},
	}

	key, err := srk.Get(rec, nil)
	s.Require().NoError(err)
	s.Require().NoError(key.Close(s.tpm))

	s.Assert().NotContains(rec.sent, tpm2.TPMCCEvictControl)
	s.Assert().NotEqual(srk.Handle, key.Handle)
	s.Assert().Empty(s.transients())
}

func (s *SRKSuite) TestPersistFailureFallsBack() {
	rec := &recorder{
		tpm:  s.tpm,
		fail: map[tpm2.TPMCC]tpm2.TPMRC{tpm2.TPMCCEvictControl: tpm2.TPMRCNVSpace},
	}

	key, err := srk.Get(rec, nil)
	s.Require().NoError(err)

	s.Assert().Contains(rec.sent, tpm2.TPMCCEvictControl)
	s.Assert().NotEqual(srk.Handle, key.Handle)

	s.unseal(key, s.seal(key))
	s.Require().NoError(key.Close(s.tpm))

	s.Assert().Empty(s.transients())
}
