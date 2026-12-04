// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package secrets_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	stdx509 "crypto/x509"
	"encoding/pem"
	"testing"
	"time"

	"github.com/siderolabs/crypto/x509"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/machinery/config/generate/secrets"
	"github.com/siderolabs/talos/pkg/machinery/role"
)

func TestNewAdminCertificateAndKey(t *testing.T) {
	t.Parallel()

	now := time.Now()

	ca, err := secrets.NewTalosCA(now)
	require.NoError(t, err)

	talosCA := &x509.PEMEncodedCertificateAndKey{
		Crt: ca.CrtPEM,
		Key: ca.KeyPEM,
	}

	t.Run("roles land in the Subject Organization", func(t *testing.T) {
		t.Parallel()

		cert, err := secrets.NewAdminCertificateAndKey(now, talosCA, role.MakeSet(role.Reader), time.Hour)
		require.NoError(t, err)

		block, _ := pem.Decode(cert.Crt)
		require.NotNil(t, block)

		parsed, err := stdx509.ParseCertificate(block.Bytes)
		require.NoError(t, err)

		assert.Equal(t, []string{"os:reader"}, parsed.Subject.Organization)
	})

	t.Run("not before is backdated to allow for clock skew", func(t *testing.T) {
		t.Parallel()

		cert, err := secrets.NewAdminCertificateAndKey(now, talosCA, role.MakeSet(role.Reader), time.Hour)
		require.NoError(t, err)

		block, _ := pem.Decode(cert.Crt)
		require.NotNil(t, block)

		parsed, err := stdx509.ParseCertificate(block.Bytes)
		require.NoError(t, err)

		assert.True(t, parsed.NotBefore.Before(now.Add(-30*time.Second)), "not before %s should be backdated from %s", parsed.NotBefore, now)
		assert.WithinDuration(t, now.Add(time.Hour), parsed.NotAfter, time.Second)
	})

	t.Run("an empty role set is refused", func(t *testing.T) {
		t.Parallel()

		_, err := secrets.NewAdminCertificateAndKey(now, talosCA, role.Zero, time.Hour)
		assert.ErrorContains(t, err, "at least one role is required")
	})
}

func TestKeyTypeOptions(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		caOpts []x509.Option

		expectedSignatureAlgorithm stdx509.SignatureAlgorithm
	}{
		{
			name:                       "Ed25519",
			expectedSignatureAlgorithm: stdx509.PureEd25519,
		},
		{
			name:                       "ECDSA",
			caOpts:                     []x509.Option{x509.ECDSA(true)},
			expectedSignatureAlgorithm: stdx509.ECDSAWithSHA256,
		},
		{
			name:                       "ECDSA P-384",
			caOpts:                     []x509.Option{x509.ECDSACurve(elliptic.P384())},
			expectedSignatureAlgorithm: stdx509.ECDSAWithSHA384,
		},
		{
			name:                       "ECDSA P-521",
			caOpts:                     []x509.Option{x509.ECDSACurve(elliptic.P521())},
			expectedSignatureAlgorithm: stdx509.ECDSAWithSHA512,
		},
		{
			name:                       "RSA",
			caOpts:                     []x509.Option{x509.RSA(true), x509.Bits(2048)},
			expectedSignatureAlgorithm: stdx509.SHA512WithRSA,
		},
		{
			name:                       "ML-DSA-44",
			caOpts:                     []x509.Option{x509.MLDSA(true)},
			expectedSignatureAlgorithm: stdx509.MLDSA44,
		},
		{
			name:                       "ML-DSA-65",
			caOpts:                     []x509.Option{x509.SignatureAlgorithm(stdx509.MLDSA65)},
			expectedSignatureAlgorithm: stdx509.MLDSA65,
		},
		{
			name:                       "ML-DSA-87",
			caOpts:                     []x509.Option{x509.SignatureAlgorithm(stdx509.MLDSA87)},
			expectedSignatureAlgorithm: stdx509.MLDSA87,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			currentCA, err := secrets.NewTalosCA(time.Now(), test.caOpts...)
			require.NoError(t, err)

			opts, err := secrets.KeyTypeOptions(currentCA.Crt)
			require.NoError(t, err)

			newCA, err := secrets.NewTalosCA(time.Now(), opts...)
			require.NoError(t, err)

			assert.Equal(t, currentCA.Crt.PublicKeyAlgorithm, newCA.Crt.PublicKeyAlgorithm)
			assert.Equal(t, test.expectedSignatureAlgorithm, newCA.Crt.SignatureAlgorithm)
			assert.NotEqual(t, currentCA.Crt.Raw, newCA.Crt.Raw)

			if pub, ok := newCA.Crt.PublicKey.(*rsa.PublicKey); ok {
				assert.Equal(t, 2048, pub.N.BitLen())
			}

			if pub, ok := newCA.Crt.PublicKey.(*ecdsa.PublicKey); ok {
				assert.Equal(t, currentCA.Crt.PublicKey.(*ecdsa.PublicKey).Curve, pub.Curve) //nolint:forcetypeassert,errcheck
			}
		})
	}
}

func TestRotationKeyTypeOptions(t *testing.T) {
	t.Parallel()

	rsa2048 := []x509.Option{x509.RSA(true), x509.Bits(2048)}
	mldsa87 := []x509.Option{x509.SignatureAlgorithm(stdx509.MLDSA87)}

	for _, test := range []struct {
		name   string
		caOpts []x509.Option
		pqc    *bool

		expectedSignatureAlgorithm stdx509.SignatureAlgorithm
	}{
		{
			name:                       "Ed25519 kept",
			expectedSignatureAlgorithm: stdx509.PureEd25519,
		},
		{
			name:                       "Ed25519 kept with PQC disabled",
			pqc:                        new(false),
			expectedSignatureAlgorithm: stdx509.PureEd25519,
		},
		{
			name:                       "Ed25519 to ML-DSA",
			pqc:                        new(true),
			expectedSignatureAlgorithm: secrets.PQCSignatureAlgorithm(),
		},
		{
			name:                       "RSA kept with PQC disabled",
			caOpts:                     rsa2048,
			pqc:                        new(false),
			expectedSignatureAlgorithm: stdx509.SHA512WithRSA,
		},
		{
			name:                       "RSA to ML-DSA",
			caOpts:                     rsa2048,
			pqc:                        new(true),
			expectedSignatureAlgorithm: secrets.PQCSignatureAlgorithm(),
		},
		{
			name:                       "ML-DSA-87 kept",
			caOpts:                     mldsa87,
			expectedSignatureAlgorithm: stdx509.MLDSA87,
		},
		{
			name:                       "ML-DSA-87 kept with PQC enabled",
			caOpts:                     mldsa87,
			pqc:                        new(true),
			expectedSignatureAlgorithm: stdx509.MLDSA87,
		},
		{
			name:                       "ML-DSA to Ed25519",
			caOpts:                     mldsa87,
			pqc:                        new(false),
			expectedSignatureAlgorithm: stdx509.PureEd25519,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			currentCA, err := secrets.NewTalosCA(time.Now(), test.caOpts...)
			require.NoError(t, err)

			opts, err := secrets.RotationKeyTypeOptions(currentCA.Crt, test.pqc)
			require.NoError(t, err)

			newCA, err := secrets.NewTalosCA(time.Now(), opts...)
			require.NoError(t, err)

			assert.Equal(t, test.expectedSignatureAlgorithm, newCA.Crt.SignatureAlgorithm)
			assert.Equal(t, test.pqc != nil && *test.pqc || test.pqc == nil && secrets.IsPQC(currentCA.Crt), secrets.IsPQC(newCA.Crt))
			assert.NotEqual(t, currentCA.Crt.Raw, newCA.Crt.Raw)
		})
	}
}
