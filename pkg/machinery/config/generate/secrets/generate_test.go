// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package secrets_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/fips140"
	"crypto/tls"
	stdx509 "crypto/x509"
	"encoding/pem"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/siderolabs/crypto/x509"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/machinery/config"
	"github.com/siderolabs/talos/pkg/machinery/config/generate"
	"github.com/siderolabs/talos/pkg/machinery/config/generate/secrets"
	"github.com/siderolabs/talos/pkg/machinery/config/machine"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/role"
)

func TestNewBundle(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name            string
		versionContract *config.VersionContract
	}{
		{
			name:            "v1.0",
			versionContract: config.TalosVersion1_0,
		},
		{
			name:            "v1.3",
			versionContract: config.TalosVersion1_3,
		},
		{
			name:            "v1.7",
			versionContract: config.TalosVersion1_7,
		},
		{
			name:            "current",
			versionContract: config.TalosVersionCurrent,
		},
		{
			name:            "current + no k8s + no etcd",
			versionContract: config.TalosVersionCurrent.DisableKubernetes().DisableEtcd(),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			bundle, err := secrets.NewBundle(secrets.NewFixedClock(time.Now()), test.versionContract)
			require.NoError(t, err)

			require.NoError(t, bundle.Validate(test.versionContract))
		})
	}
}

func TestNewBundleServiceAccountKeyType(t *testing.T) {
	t.Parallel()

	bundle, err := secrets.NewBundle(secrets.NewFixedClock(time.Now()), config.TalosVersionCurrent)
	require.NoError(t, err)
	require.Contains(t, string(bundle.Certs.K8sServiceAccount.Key), "RSA PRIVATE KEY")

	bundle, err = secrets.NewBundle(secrets.NewFixedClock(time.Now()), config.TalosVersionCurrent, secrets.WithECDSAServiceAccountKey())
	require.NoError(t, err)
	require.Contains(t, string(bundle.Certs.K8sServiceAccount.Key), "EC PRIVATE KEY")
	require.NoError(t, bundle.Validate(config.TalosVersionCurrent))
}

func TestNewBundleECDSACurve(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name            string
		versionContract *config.VersionContract

		expectedCurve              elliptic.Curve
		expectedSignatureAlgorithm stdx509.SignatureAlgorithm
	}{
		{
			name:            "v1.14",
			versionContract: config.TalosVersion1_14,

			expectedCurve:              elliptic.P256(),
			expectedSignatureAlgorithm: stdx509.ECDSAWithSHA256,
		},
		{
			name:            "v1.15",
			versionContract: config.TalosVersion1_15,

			expectedCurve:              elliptic.P384(),
			expectedSignatureAlgorithm: stdx509.ECDSAWithSHA384,
		},
		{
			name:            "current",
			versionContract: config.TalosVersionCurrent,

			expectedCurve:              elliptic.P384(),
			expectedSignatureAlgorithm: stdx509.ECDSAWithSHA384,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			bundle, err := secrets.NewBundle(secrets.NewFixedClock(time.Now()), test.versionContract, secrets.WithECDSAServiceAccountKey())
			require.NoError(t, err)
			require.NoError(t, bundle.Validate(test.versionContract))

			pemCAs := map[string]*x509.PEMEncodedCertificateAndKey{
				"etcd":          bundle.Certs.Etcd,
				"k8s":           bundle.Certs.K8s,
				"k8saggregator": bundle.Certs.K8sAggregator,
			}

			if test.versionContract.ECDSATalosCA() {
				pemCAs["os"] = bundle.Certs.OS
			} else {
				osCA, err := bundle.Certs.OS.GetCert()
				require.NoError(t, err)

				assert.Equal(t, stdx509.Ed25519, osCA.PublicKeyAlgorithm, "os")
			}

			for name, pemCA := range pemCAs {
				ca, err := x509.NewCertificateAuthorityFromCertificateAndKey(pemCA)
				require.NoError(t, err, name)

				assertECDSACurve(t, ca.Crt.PublicKey, test.expectedCurve, name)
				assert.Equal(t, test.expectedSignatureAlgorithm, ca.Crt.SignatureAlgorithm, name)

				// the certificates issued from the CA follow the CA curve
				serverCert, err := x509.NewKeyPair(ca,
					x509.DNSNames([]string{"talos"}),
					x509.KeyUsage(stdx509.KeyUsageDigitalSignature),
					x509.ExtKeyUsage([]stdx509.ExtKeyUsage{stdx509.ExtKeyUsageServerAuth}),
				)
				require.NoError(t, err, name)

				clientCert, err := x509.NewKeyPair(ca,
					x509.CommonName("client"),
					x509.KeyUsage(stdx509.KeyUsageDigitalSignature),
					x509.ExtKeyUsage([]stdx509.ExtKeyUsage{stdx509.ExtKeyUsageClientAuth}),
				)
				require.NoError(t, err, name)

				for _, issued := range []*x509.KeyPair{serverCert, clientCert} {
					crt, err := x509.NewCertificateAndKeyFromKeyPair(issued).GetCert()
					require.NoError(t, err, name)

					assertECDSACurve(t, crt.PublicKey, test.expectedCurve, name)
					assert.Equal(t, test.expectedSignatureAlgorithm, crt.SignatureAlgorithm, name)
				}

				assertMutualTLS(t, pemCA.Crt,
					x509.NewCertificateAndKeyFromKeyPair(serverCert),
					x509.NewCertificateAndKeyFromKeyPair(clientCert),
					test.expectedSignatureAlgorithm,
				)
			}

			// the ECDSA service account key follows the version contract
			block, _ := pem.Decode(bundle.Certs.K8sServiceAccount.Key)
			require.NotNil(t, block)

			saKey, err := stdx509.ParseECPrivateKey(block.Bytes)
			require.NoError(t, err)

			assertECDSACurve(t, saKey.Public(), test.expectedCurve, "service account")
		})
	}
}

func assertECDSACurve(t *testing.T, pub any, expectedCurve elliptic.Curve, msg string) {
	t.Helper()

	ecdsaPub, ok := pub.(*ecdsa.PublicKey)
	require.True(t, ok, "%s: expected ECDSA public key, got %T", msg, pub)

	assert.Equal(t, expectedCurve.Params().Name, ecdsaPub.Curve.Params().Name, msg)
}

func TestNewBundleFromConfig(t *testing.T) {
	t.Parallel()

	bundle, err := secrets.NewBundle(secrets.NewFixedClock(time.Now()), config.TalosVersionCurrent)
	require.NoError(t, err)

	osCA, err := x509.NewCertificateAuthorityFromCertificateAndKey(bundle.Certs.OS)
	require.NoError(t, err)

	assert.Equal(t, stdx509.ECDSA, osCA.Crt.PublicKeyAlgorithm, "expected ECDSA public key algorithm")

	input, err := generate.NewInput("test", "https://localhost:6443", constants.DefaultKubernetesVersion, generate.WithSecretsBundle(bundle))
	require.NoError(t, err)

	cfg, err := input.Config(machine.TypeControlPlane)
	require.NoError(t, err)

	bundle2, err := secrets.NewBundleFromConfig(bundle.Clock, cfg)
	require.NoError(t, err)

	assert.Equal(t, bundle, bundle2)
}

func TestNewBundlePQC(t *testing.T) {
	t.Parallel()

	bundle, err := secrets.NewBundle(
		secrets.NewFixedClock(time.Now()),
		config.TalosVersionCurrent,
		secrets.WithPQC(secrets.PQCSupportedPKIs()...),
		secrets.WithECDSAServiceAccountKey(),
	)
	require.NoError(t, err)
	require.NoError(t, bundle.Validate(config.TalosVersionCurrent))

	osCA, err := x509.NewCertificateAuthorityFromCertificateAndKey(bundle.Certs.OS)
	require.NoError(t, err)

	// ML-DSA-87 in FIPS mode (e.g. unit-tests-fips), ML-DSA-65 otherwise
	expectedSignatureAlgorithm := stdx509.MLDSA65
	if fips140.Enabled() {
		expectedSignatureAlgorithm = stdx509.MLDSA87
	}

	assert.Equal(t, expectedSignatureAlgorithm, secrets.PQCSignatureAlgorithm())

	assert.Equal(t, stdx509.MLDSA, osCA.Crt.PublicKeyAlgorithm)
	assert.Equal(t, expectedSignatureAlgorithm, osCA.Crt.SignatureAlgorithm)

	// PKIs which don't support PQC are not affected
	for name, ca := range map[string]*x509.PEMEncodedCertificateAndKey{
		"etcd":          bundle.Certs.Etcd,
		"k8s":           bundle.Certs.K8s,
		"k8saggregator": bundle.Certs.K8sAggregator,
	} {
		crt, err := ca.GetCert()
		require.NoError(t, err)

		assert.Equal(t, stdx509.ECDSA, crt.PublicKeyAlgorithm, name)
	}

	// the certificates issued from the CA follow the CA key type
	adminCert, err := bundle.GenerateTalosAPIClientCertificate(role.MakeSet(role.Admin))
	require.NoError(t, err)

	adminCrt, err := adminCert.GetCert()
	require.NoError(t, err)

	assert.Equal(t, stdx509.MLDSA, adminCrt.PublicKeyAlgorithm)
	assert.Equal(t, expectedSignatureAlgorithm, adminCrt.SignatureAlgorithm)

	serverCert, err := x509.NewKeyPair(osCA,
		x509.DNSNames([]string{"talos"}),
		x509.KeyUsage(stdx509.KeyUsageDigitalSignature),
		x509.ExtKeyUsage([]stdx509.ExtKeyUsage{stdx509.ExtKeyUsageServerAuth}),
	)
	require.NoError(t, err)

	assertMutualTLS(t, bundle.Certs.OS.Crt, x509.NewCertificateAndKeyFromKeyPair(serverCert), adminCert, expectedSignatureAlgorithm)

	// the ML-DSA CA survives the round-trip through the machine config
	input, err := generate.NewInput("test", "https://localhost:6443", constants.DefaultKubernetesVersion, generate.WithSecretsBundle(bundle))
	require.NoError(t, err)

	cfg, err := input.Config(machine.TypeControlPlane)
	require.NoError(t, err)

	bundle2, err := secrets.NewBundleFromConfig(bundle.Clock, cfg)
	require.NoError(t, err)

	assert.Equal(t, bundle, bundle2)
}

func TestNewBundlePQCUnsupported(t *testing.T) {
	t.Parallel()

	for _, pki := range []secrets.PKI{secrets.PKIEtcd, secrets.PKIKubernetes, secrets.PKIKubernetesAggregator} {
		_, err := secrets.NewBundle(secrets.NewFixedClock(time.Now()), config.TalosVersionCurrent, secrets.WithPQC(pki))
		require.EqualError(t, err, fmt.Sprintf("post-quantum CA is not supported for the %s PKI", pki))
	}
}

func TestNewBundlePQCVersionContract(t *testing.T) {
	t.Parallel()

	const expectedErr = "post-quantum CA is not supported for Talos v1.14, it requires Talos v1.15+"

	_, err := secrets.NewBundle(secrets.NewFixedClock(time.Now()), config.TalosVersion1_14, secrets.WithPQC(secrets.PKITalos), secrets.WithECDSAServiceAccountKey())
	require.EqualError(t, err, expectedErr)

	// the options are validated before the PKI directory is read
	_, err = secrets.NewBundleFromKubernetesPKI(t.TempDir(), "", config.TalosVersion1_14, secrets.WithPQC(secrets.PKITalos))
	require.EqualError(t, err, expectedErr)

	bundle, err := secrets.NewBundle(secrets.NewFixedClock(time.Now()), config.TalosVersion1_15, secrets.WithPQC(secrets.PKITalos), secrets.WithECDSAServiceAccountKey())
	require.NoError(t, err)

	// a bundle with a post-quantum CA (e.g. loaded from a file) can't be used with the older versions
	require.NoError(t, bundle.Validate(config.TalosVersion1_15))
	require.ErrorContains(t, bundle.Validate(config.TalosVersion1_14),
		"certs.os is a post-quantum (ML-DSA) CA, which is not supported for Talos v1.14, it requires Talos v1.15+")
}

// assertMutualTLS performs a mutual TLS handshake with the default TLS settings of Talos API.
func assertMutualTLS(t *testing.T, caPEM []byte, server, client *x509.PEMEncodedCertificateAndKey, expectedSignatureAlgorithm stdx509.SignatureAlgorithm) {
	t.Helper()

	pool := stdx509.NewCertPool()
	require.True(t, pool.AppendCertsFromPEM(caPEM))

	serverCert, err := tls.X509KeyPair(server.Crt, server.Key)
	require.NoError(t, err)

	clientCert, err := tls.X509KeyPair(client.Crt, client.Key)
	require.NoError(t, err)

	serverConn, clientConn := net.Pipe()

	tlsServer := tls.Server(serverConn, &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{serverCert},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    pool,
	})
	tlsClient := tls.Client(clientConn, &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{clientCert},
		RootCAs:      pool,
		ServerName:   "talos",
	})

	t.Cleanup(func() {
		tlsServer.Close() //nolint:errcheck
		tlsClient.Close() //nolint:errcheck
	})

	errCh := make(chan error, 1)

	go func() {
		errCh <- tlsServer.HandshakeContext(t.Context())
	}()

	require.NoError(t, tlsClient.HandshakeContext(t.Context()))
	require.NoError(t, <-errCh)

	assert.Equal(t, expectedSignatureAlgorithm, tlsClient.ConnectionState().PeerCertificates[0].SignatureAlgorithm)
}
