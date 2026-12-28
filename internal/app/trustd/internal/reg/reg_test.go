// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package reg_test

import (
	"context"
	"crypto/rsa"
	stdx509 "crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"math/big"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/state"
	"github.com/cosi-project/runtime/pkg/state/impl/inmem"
	"github.com/siderolabs/crypto/x509"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	"github.com/siderolabs/talos/internal/app/trustd/internal/reg"
	"github.com/siderolabs/talos/pkg/machinery/api/security"
	"github.com/siderolabs/talos/pkg/machinery/config"
	gensecrets "github.com/siderolabs/talos/pkg/machinery/config/generate/secrets"
	"github.com/siderolabs/talos/pkg/machinery/resources/secrets"
	"github.com/siderolabs/talos/pkg/machinery/role"
)

func TestCertificate(t *testing.T) {
	for _, caTest := range []struct {
		name    string
		caOpts  []x509.Option
		keyAlgo stdx509.PublicKeyAlgorithm
	}{
		{
			name:    "default",
			keyAlgo: stdx509.ECDSA,
		},
		{
			name:    "Ed25519",
			caOpts:  []x509.Option{x509.SignatureAlgorithm(stdx509.PureEd25519)},
			keyAlgo: stdx509.Ed25519,
		},
		{
			name:    "ML-DSA",
			caOpts:  []x509.Option{x509.MLDSA(true)},
			keyAlgo: stdx509.MLDSA,
		},
		{
			name:    "RSA",
			caOpts:  []x509.Option{x509.RSA(true)},
			keyAlgo: stdx509.RSA,
		},
	} {
		t.Run(caTest.name, func(t *testing.T) {
			testCertificate(t, caTest.caOpts, caTest.keyAlgo)
		})
	}
}

func testCertificate(t *testing.T, caOpts []x509.Option, keyAlgo stdx509.PublicKeyAlgorithm) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	resources := state.WrapCore(inmem.NewState())

	ca, err := gensecrets.NewTalosCA(time.Now(), config.TalosVersionCurrent, caOpts...)
	require.NoError(t, err)

	osRoot := secrets.NewOSRoot(secrets.OSRootID)
	osRoot.TypedSpec().IssuingCA = &x509.PEMEncodedCertificateAndKey{
		Crt: ca.CrtPEM,
		Key: ca.KeyPEM,
	}
	osRoot.TypedSpec().AcceptedCAs = []*x509.PEMEncodedCertificate{
		{
			Crt: ca.CrtPEM,
		},
	}
	require.NoError(t, resources.Create(ctx, osRoot))

	ctx = peer.NewContext(ctx, &peer.Peer{
		Addr: &net.TCPAddr{
			IP:   netip.MustParseAddr("127.0.0.1").AsSlice(),
			Port: 30000,
		},
	})

	r := &reg.Registrator{
		Resources: resources,
	}

	for _, tt := range []struct {
		name       string
		csrSetters []x509.Option
	}{
		{
			name: "server certificate",
			csrSetters: []x509.Option{
				x509.IPAddresses([]net.IP{netip.MustParseAddr("10.5.0.4").AsSlice()}),
				x509.DNSNames([]string{"talos-default-worker-1"}),
				x509.CommonName("talos-default-worker-1"),
			},
		},
		{
			name: "attempt at client certificate",
			csrSetters: []x509.Option{
				x509.CommonName("talos-default-worker-1"),
				x509.Organization(string(role.Impersonator)),
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var (
				serverCSR  *x509.CertificateSigningRequest
				serverCert *x509.PEMEncodedCertificateAndKey
			)

			// workers generate the CSR matching the key type of the accepted CA
			serverCSR, serverCert, err = x509.NewCSRAndIdentityFromCA(ca.Crt, tt.csrSetters...)
			require.NoError(t, err)

			resp, err := r.Certificate(ctx, &security.CertificateRequest{
				Csr: serverCSR.X509CertificateRequestPEM,
			})
			require.NoError(t, err)

			assert.Equal(t, resp.Ca, ca.CrtPEM)

			serverCert.Crt = resp.Crt

			cert, err := serverCert.GetCert()
			require.NoError(t, err)

			assert.Equal(t, keyAlgo, cert.PublicKeyAlgorithm)
			assert.NoError(t, cert.CheckSignatureFrom(ca.Crt))
			assert.Equal(t, stdx509.KeyUsageDigitalSignature, cert.KeyUsage)
			assert.Equal(t, []stdx509.ExtKeyUsage{stdx509.ExtKeyUsageServerAuth}, cert.ExtKeyUsage)
			assert.Equal(t, "talos-default-worker-1", cert.Subject.CommonName)
			assert.Equal(t, []string(nil), cert.Subject.Organization)
		})
	}
}

func TestCertificateRSAKeySize(t *testing.T) {
	ctx := t.Context()

	resources := state.WrapCore(inmem.NewState())

	ca, err := gensecrets.NewTalosCA(time.Now(), config.TalosVersionCurrent)
	require.NoError(t, err)

	osRoot := secrets.NewOSRoot(secrets.OSRootID)
	osRoot.TypedSpec().IssuingCA = &x509.PEMEncodedCertificateAndKey{
		Crt: ca.CrtPEM,
		Key: ca.KeyPEM,
	}
	require.NoError(t, resources.Create(ctx, osRoot))

	ctx = peer.NewContext(ctx, &peer.Peer{
		Addr: &net.TCPAddr{
			IP:   netip.MustParseAddr("127.0.0.1").AsSlice(),
			Port: 30000,
		},
	})

	r := &reg.Registrator{
		Resources: resources,
	}

	for _, tt := range []struct {
		name         string
		bits         int
		expectedCode codes.Code
	}{
		{
			// a key of this size gets past the size limit, and the request only fails once the bogus signature is checked
			name:         "largest accepted",
			bits:         8192,
			expectedCode: codes.Internal,
		},
		{
			name:         "too large",
			bits:         8193,
			expectedCode: codes.InvalidArgument,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := r.Certificate(ctx, &security.CertificateRequest{
				Csr: unsignedRSACSR(t, tt.bits),
			})
			require.Error(t, err)
			assert.Equal(t, tt.expectedCode, status.Code(err), "%s", err)
		})
	}
}

// unsignedRSACSR assembles a CSR carrying an RSA public key of exactly the requested size, with no private key involved:
// the modulus is an arbitrary odd number of that length, and the signature is one that never verifies.
func unsignedRSACSR(t *testing.T, bits int) []byte {
	t.Helper()

	// the PKCS #10 structures, which crypto/x509 keeps unexported
	type tbsCertificateRequest struct {
		Version       int
		Subject       pkix.RDNSequence
		PublicKey     asn1.RawValue
		RawAttributes []asn1.RawValue `asn1:"tag:0"`
	}

	type certificateRequest struct {
		TBSCSR             tbsCertificateRequest
		SignatureAlgorithm pkix.AlgorithmIdentifier
		SignatureValue     asn1.BitString
	}

	modulus := big.NewInt(1)
	modulus.SetBit(modulus, bits-1, 1)

	publicKey, err := stdx509.MarshalPKIXPublicKey(&rsa.PublicKey{N: modulus, E: 65537})
	require.NoError(t, err)

	signature := make([]byte, (bits+7)/8)

	der, err := asn1.Marshal(certificateRequest{
		TBSCSR: tbsCertificateRequest{
			Subject:   pkix.Name{CommonName: "talos-default-worker-1"}.ToRDNSequence(),
			PublicKey: asn1.RawValue{FullBytes: publicKey},
		},
		SignatureAlgorithm: pkix.AlgorithmIdentifier{
			Algorithm:  asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 11}, // sha256WithRSAEncryption
			Parameters: asn1.NullRawValue,
		},
		SignatureValue: asn1.BitString{Bytes: signature, BitLength: 8 * len(signature)},
	})
	require.NoError(t, err)

	request, err := stdx509.ParseCertificateRequest(der)
	require.NoError(t, err)
	require.Equal(t, bits, request.PublicKey.(*rsa.PublicKey).N.BitLen())

	return pem.EncodeToMemory(&pem.Block{Type: x509.PEMTypeCertificateRequest, Bytes: der})
}
