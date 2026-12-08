// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package secrets

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rsa"
	stdx509 "crypto/x509"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/siderolabs/crypto/x509"

	"github.com/siderolabs/talos/pkg/machinery/config"
	"github.com/siderolabs/talos/pkg/machinery/role"
)

// NewEtcdCA generates a CA for the Etcd PKI.
func NewEtcdCA(currentTime time.Time, contract *config.VersionContract) (ca *x509.CertificateAuthority, err error) {
	opts := []x509.Option{
		x509.Organization("etcd"),
		x509.NotAfter(currentTime.Add(CAValidityTime)),
		x509.NotBefore(currentTime),
		x509.ECDSACurve(contract.ECDSACurve()),
	}

	return x509.NewSelfSignedCertificateAuthority(opts...)
}

// NewKubernetesCA generates a CA for the Kubernetes PKI.
func NewKubernetesCA(currentTime time.Time, contract *config.VersionContract) (ca *x509.CertificateAuthority, err error) {
	opts := []x509.Option{
		x509.Organization("kubernetes"),
		x509.NotAfter(currentTime.Add(CAValidityTime)),
		x509.NotBefore(currentTime),
		x509.ECDSACurve(contract.ECDSACurve()),
	}

	return x509.NewSelfSignedCertificateAuthority(opts...)
}

// NewAggregatorCA generates a CA for the Kubernetes aggregator/front-proxy.
func NewAggregatorCA(currentTime time.Time, contract *config.VersionContract) (ca *x509.CertificateAuthority, err error) {
	opts := []x509.Option{
		x509.CommonName("front-proxy"),
		x509.NotAfter(currentTime.Add(CAValidityTime)),
		x509.NotBefore(currentTime),
		x509.ECDSACurve(contract.ECDSACurve()),
	}

	return x509.NewSelfSignedCertificateAuthority(opts...)
}

// NewTalosCA generates a CA for the Talos PKI.
//
// The key type of the CA is selected by the version contract (see TalosCAKeyTypeOptions),
// extra options are applied on top of the defaults, so they might override it
// (e.g. x509.MLDSA(true) generates a post-quantum ML-DSA CA).
func NewTalosCA(currentTime time.Time, contract *config.VersionContract, extraOpts ...x509.Option) (ca *x509.CertificateAuthority, err error) {
	opts := slices.Concat([]x509.Option{
		x509.Organization("talos"),
		x509.NotAfter(currentTime.Add(CAValidityTime)),
		x509.NotBefore(currentTime),
	}, TalosCAKeyTypeOptions(contract), extraOpts)

	return x509.NewSelfSignedCertificateAuthority(opts...)
}

// TalosCAKeyTypeOptions returns the options which select the default key type of the Talos CA for the version contract.
//
// Talos 1.15+ uses ECDSA on the curve selected by the version contract (P-384, see config.VersionContract.ECDSACurve),
// older versions use Ed25519.
// The certificates issued from the CA (apid, trustd, and talosconfig client certificates) follow the CA key type.
func TalosCAKeyTypeOptions(contract *config.VersionContract) []x509.Option {
	if contract.ECDSATalosCA() {
		return []x509.Option{x509.ECDSACurve(contract.ECDSACurve())}
	}

	return []x509.Option{x509.SignatureAlgorithm(stdx509.PureEd25519)}
}

// KeyTypeOptions returns the options which generate a CA with the same key type as the given certificate.
//
// It is used to keep the key type of a PKI when its CA is replaced (e.g. on CA rotation):
// an ML-DSA CA is replaced with a CA of the same ML-DSA parameter set, an RSA CA with a CA of the same key size,
// and an ECDSA CA with a CA on the same curve (P-256, P-384 or P-521; any other curve is replaced with P-256).
func KeyTypeOptions(crt *stdx509.Certificate) ([]x509.Option, error) {
	switch pub := crt.PublicKey.(type) {
	case ed25519.PublicKey:
		return []x509.Option{x509.SignatureAlgorithm(stdx509.PureEd25519)}, nil
	case *ecdsa.PublicKey:
		switch pub.Curve {
		case elliptic.P384(), elliptic.P521():
			return []x509.Option{x509.ECDSACurve(pub.Curve)}, nil
		default:
			return []x509.Option{x509.ECDSA(true)}, nil
		}
	case *rsa.PublicKey:
		return []x509.Option{x509.RSA(true), x509.Bits(pub.N.BitLen())}, nil
	case *mldsa.PublicKey:
		switch pub.Parameters() {
		case mldsa.MLDSA44():
			return []x509.Option{x509.SignatureAlgorithm(stdx509.MLDSA44)}, nil
		case mldsa.MLDSA65():
			return []x509.Option{x509.SignatureAlgorithm(stdx509.MLDSA65)}, nil
		case mldsa.MLDSA87():
			return []x509.Option{x509.SignatureAlgorithm(stdx509.MLDSA87)}, nil
		}
	}

	return nil, fmt.Errorf("unsupported CA key type: %s", crt.PublicKeyAlgorithm)
}

// adminCertificateClockSkew is the backdating applied to the NotBefore of the admin certificate.
//
// The certificate is usually generated on a different machine than the one verifying it,
// so allow for the verifying machine's clock to be slightly behind.
const adminCertificateClockSkew = time.Minute

// NewAdminCertificateAndKey generates the admin Talos certificate and key.
func NewAdminCertificateAndKey(currentTime time.Time, ca *x509.PEMEncodedCertificateAndKey, roles role.Set, ttl time.Duration) (p *x509.PEMEncodedCertificateAndKey, err error) {
	// A client certificate without any roles is no longer valid, as RBAC is now enabled by default (but it was valid in pre-RBAC days).
	if roles.Empty() {
		return nil, errors.New("at least one role is required to generate a Talos API certificate")
	}

	opts := []x509.Option{
		x509.Organization(roles.Strings()...),
		x509.NotAfter(currentTime.Add(ttl)),
		x509.NotBefore(currentTime.Add(-adminCertificateClockSkew)),
		x509.KeyUsage(stdx509.KeyUsageDigitalSignature),
		x509.ExtKeyUsage([]stdx509.ExtKeyUsage{stdx509.ExtKeyUsageClientAuth}),
	}

	talosCA, err := x509.NewCertificateAuthorityFromCertificateAndKey(ca)
	if err != nil {
		return nil, err
	}

	keyPair, err := x509.NewKeyPair(talosCA, opts...)
	if err != nil {
		return nil, err
	}

	return x509.NewCertificateAndKeyFromKeyPair(keyPair), nil
}
