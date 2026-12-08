// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package secrets

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/hashicorp/go-multierror"
	"github.com/siderolabs/crypto/x509"
	"go.yaml.in/yaml/v4"

	"github.com/siderolabs/talos/pkg/machinery/config"
	"github.com/siderolabs/talos/pkg/machinery/config/internal/cis"
	"github.com/siderolabs/talos/pkg/machinery/config/types/cluster"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/role"
)

// Option is a functional option for NewBundle.
type Option func(*options)

type options struct {
	pqcPKIs                []PKI
	ecdsaServiceAccountKey bool
}

func newOptions(versionContract *config.VersionContract, opts ...Option) (options, error) {
	var o options

	for _, opt := range opts {
		opt(&o)
	}

	return o, o.validate(versionContract)
}

// WithECDSAServiceAccountKey generates an ECDSA key for the Kubernetes service accounts instead of the RSA key the version contract selects.
//
// RSA is the default since Talos 1.7, because some external systems (e.g., AWS IAM roles for service accounts) do not accept ECDSA signed tokens.
// Talos and Kubernetes work with both. An ECDSA key is generated in about a millisecond, an RSA key in hundreds of milliseconds.
// The ECDSA key uses the curve selected by the version contract (see config.VersionContract.ECDSACurve).
// This matters when many clusters are created, e.g., in tests.
func WithECDSAServiceAccountKey() Option {
	return func(o *options) {
		o.ecdsaServiceAccountKey = true
	}
}

// NewBundle creates secrets bundle generating all secrets.
func NewBundle(clock Clock, versionContract *config.VersionContract, opts ...Option) (*Bundle, error) {
	bundle := &Bundle{
		Clock: clock,
	}

	o, err := newOptions(versionContract, opts...)
	if err != nil {
		return nil, err
	}

	err = bundle.populate(versionContract, o)
	if err != nil {
		return nil, err
	}

	return bundle, nil
}

// LoadBundle loads secrets bundle from the given file.
func LoadBundle(path string) (*Bundle, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	defer f.Close() //nolint: errcheck

	bundle := &Bundle{
		Clock: NewClock(),
	}

	decoder := yaml.NewDecoder(f)
	if err = decoder.Decode(&bundle); err != nil {
		return nil, err
	}

	return bundle, nil
}

// NewBundleFromKubernetesPKI creates secrets bundle by reading the contents
// of a Kubernetes PKI directory (typically `/etc/kubernetes/pki`) and using the provided bootstrapToken as input.
//
// The options apply to the secrets which are not present in the Kubernetes PKI directory (e.g. the Talos CA).
//
//nolint:gocyclo,cyclop
func NewBundleFromKubernetesPKI(pkiDir, bootstrapToken string, versionContract *config.VersionContract, opts ...Option) (*Bundle, error) {
	o, err := newOptions(versionContract, opts...)
	if err != nil {
		return nil, err
	}

	dirStat, err := os.Stat(pkiDir)
	if err != nil {
		return nil, err
	}

	if !dirStat.IsDir() {
		return nil, fmt.Errorf("%q is not a directory", pkiDir)
	}

	var (
		ca           *x509.PEMEncodedCertificateAndKey
		etcdCA       *x509.PEMEncodedCertificateAndKey
		aggregatorCA *x509.PEMEncodedCertificateAndKey
		sa           *x509.PEMEncodedKey
	)

	ca, err = x509.NewCertificateAndKeyFromFiles(filepath.Join(pkiDir, "ca.crt"), filepath.Join(pkiDir, "ca.key"))
	if err != nil {
		return nil, err
	}

	err = validatePEMEncodedCertificateAndKey(ca)
	if err != nil {
		return nil, err
	}

	etcdDir := filepath.Join(pkiDir, "etcd")

	etcdCA, err = x509.NewCertificateAndKeyFromFiles(filepath.Join(etcdDir, "ca.crt"), filepath.Join(etcdDir, "ca.key"))
	if err != nil {
		return nil, err
	}

	err = validatePEMEncodedCertificateAndKey(etcdCA)
	if err != nil {
		return nil, err
	}

	aggregatorCACrtPath := filepath.Join(pkiDir, "front-proxy-ca.crt")

	aggregatorCA, err = x509.NewCertificateAndKeyFromFiles(aggregatorCACrtPath, filepath.Join(pkiDir, "front-proxy-ca.key"))
	if err != nil {
		return nil, err
	}

	err = validatePEMEncodedCertificateAndKey(aggregatorCA)
	if err != nil {
		return nil, err
	}

	saKeyPath := filepath.Join(pkiDir, "sa.key")

	var saBytes []byte

	saBytes, err = os.ReadFile(saKeyPath)
	if err != nil {
		return nil, err
	}

	sa = &x509.PEMEncodedKey{
		Key: saBytes,
	}

	_, err = sa.GetKey()
	if err != nil {
		return nil, err
	}

	bundle := &Bundle{
		Secrets: &Secrets{
			BootstrapToken: bootstrapToken,
		},
		Certs: &Certs{
			Etcd:              etcdCA,
			K8s:               ca,
			K8sAggregator:     aggregatorCA,
			K8sServiceAccount: sa,
		},
	}

	err = bundle.populate(versionContract, o)
	if err != nil {
		return nil, err
	}

	return bundle, nil
}

// etcdEncryptionConfigReduced is a simplified version of kube-apiserver encryption config.
//
// We don't want to import k8s modules into machinery, and we only need to extract secrets
// from some fixed set of data.
type etcdEncryptionConfigReduced struct {
	Resources []etcdEncryptionConfigResource `yaml:"resources"`
}

type etcdEncryptionConfigResource struct {
	Resources []string                       `yaml:"resources"`
	Providers []etcdEncryptionConfigProvider `yaml:"providers"`
}

type etcdEncryptionConfigProvider struct {
	Secretbox *struct {
		Keys []struct {
			Name   string `yaml:"name"`
			Secret string `yaml:"secret"`
		} `yaml:"keys"`
	} `yaml:"secretbox,omitempty"`
}

// NewBundleFromConfig creates secrets bundle using existing config.
//
//nolint:gocyclo
func NewBundleFromConfig(clock Clock, c config.Config) (*Bundle, error) {
	// the secrets might be missing from the config (e.g. a worker config, or a config
	// which keeps them in the multi-doc documents which are not present), so each accessor is
	// checked for nil before use
	certs := &Certs{}

	if etcdCA := c.EtcdCAConfig(); etcdCA != nil {
		certs.Etcd = etcdCA.IssuingCA()
	}

	if machineConfig := c.Machine(); machineConfig != nil {
		certs.OS = machineConfig.Security().IssuingCA()
	}

	if apiServerCA := c.K8sAPIServerCAConfig(); apiServerCA != nil {
		certs.K8s = apiServerCA.IssuingCA()
	}

	if aggregatorCA := c.K8sAggregatorCAConfig(); aggregatorCA != nil {
		certs.K8sAggregator = aggregatorCA.IssuingCA()
	}

	if serviceAccount := c.K8sServiceAccountConfig(); serviceAccount != nil {
		certs.K8sServiceAccount = serviceAccount.IssuingKey()
	}

	cluster := &Cluster{}

	if identity := c.DiscoveryIdentityConfig(); identity != nil {
		cluster.ID = identity.ClusterID()
		cluster.Secret = identity.ClusterSecret()
	}

	trustd := &TrustdInfo{
		Token: c.Machine().Security().Token(),
	}

	bootstrapToken := fmt.Sprintf(
		"%s.%s",
		c.Cluster().Token().ID(),
		c.Cluster().Token().Secret(),
	)

	secrets := &Secrets{
		AESCBCEncryptionSecret:    c.Cluster().AESCBCEncryptionSecret(),
		SecretboxEncryptionSecret: c.Cluster().SecretboxEncryptionSecret(),
		BootstrapToken:            bootstrapToken,
	}

	if encryptionConfig := c.K8sEtcdEncryptionConfig(); encryptionConfig != nil {
		// encryption config is free-form, so we do our best to extract secrets back, but we can't do that
		// with 100% depending on the structure of the config
		root := encryptionConfig.EtcdEncryptionConfig()

		marshaled, err := yaml.Marshal(root)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal encryption config: %w", err)
		}

		var reduced etcdEncryptionConfigReduced

		err = yaml.Unmarshal(marshaled, &reduced)
		if err != nil {
			return nil, fmt.Errorf("failed to unmarshal encryption config: %w", err)
		}

		// we look for the first block which encrypts secrets, and the first secretbox provider in it
	outerLoop:
		for _, resource := range reduced.Resources {
			if !slices.Contains(resource.Resources, "secrets") {
				continue
			}

			for _, provider := range resource.Providers {
				if provider.Secretbox != nil {
					for _, key := range provider.Secretbox.Keys {
						secrets.SecretboxEncryptionSecret = key.Secret

						break outerLoop
					}
				}

				// if it's not the first provider, ignore it
				break
			}
		}
	}

	return &Bundle{
		Clock:      clock,
		Cluster:    cluster,
		Secrets:    secrets,
		TrustdInfo: trustd,
		Certs:      certs,
	}, nil
}

// populate fills all the missing fields in the secrets bundle.
//
//nolint:gocyclo,cyclop
func (bundle *Bundle) populate(versionContract *config.VersionContract, o options) error {
	if bundle.Clock == nil {
		bundle.Clock = NewClock()
	}

	if bundle.Certs == nil {
		bundle.Certs = &Certs{}
	}

	if bundle.Certs.Etcd == nil && !versionContract.EtcdDisabled() {
		etcd, err := NewEtcdCA(bundle.Clock.Now(), versionContract)
		if err != nil {
			return err
		}

		bundle.Certs.Etcd = &x509.PEMEncodedCertificateAndKey{
			Crt: etcd.CrtPEM,
			Key: etcd.KeyPEM,
		}
	}

	if !versionContract.KubernetesDisabled() {
		if bundle.Certs.K8s == nil {
			kubernetesCA, err := NewKubernetesCA(bundle.Clock.Now(), versionContract)
			if err != nil {
				return err
			}

			bundle.Certs.K8s = &x509.PEMEncodedCertificateAndKey{
				Crt: kubernetesCA.CrtPEM,
				Key: kubernetesCA.KeyPEM,
			}
		}

		if bundle.Certs.K8sAggregator == nil {
			aggregatorCA, err := NewAggregatorCA(bundle.Clock.Now(), versionContract)
			if err != nil {
				return err
			}

			bundle.Certs.K8sAggregator = &x509.PEMEncodedCertificateAndKey{
				Crt: aggregatorCA.CrtPEM,
				Key: aggregatorCA.KeyPEM,
			}
		}

		if bundle.Certs.K8sServiceAccount == nil {
			if versionContract.UseRSAServiceAccountKey() && !o.ecdsaServiceAccountKey {
				serviceAccount, err := x509.NewRSAKey()
				if err != nil {
					return err
				}

				bundle.Certs.K8sServiceAccount = &x509.PEMEncodedKey{
					Key: serviceAccount.KeyPEM,
				}
			} else {
				serviceAccount, err := x509.NewECDSAKey(x509.ECDSACurve(versionContract.ECDSACurve()))
				if err != nil {
					return err
				}

				bundle.Certs.K8sServiceAccount = &x509.PEMEncodedKey{
					Key: serviceAccount.KeyPEM,
				}
			}
		}
	}

	if bundle.Certs.OS == nil {
		var caOpts []x509.Option

		if o.pqc(PKITalos) {
			caOpts = append(caOpts, x509.SignatureAlgorithm(PQCSignatureAlgorithm()))
		}

		talosCA, err := NewTalosCA(bundle.Clock.Now(), versionContract, caOpts...)
		if err != nil {
			return err
		}

		bundle.Certs.OS = &x509.PEMEncodedCertificateAndKey{
			Crt: talosCA.CrtPEM,
			Key: talosCA.KeyPEM,
		}
	}

	if bundle.Secrets == nil {
		bundle.Secrets = &Secrets{}
	}

	if !versionContract.KubernetesDisabled() {
		if bundle.Secrets.BootstrapToken == "" {
			token, err := genToken(6, 16)
			if err != nil {
				return err
			}

			bundle.Secrets.BootstrapToken = token
		}

		if versionContract.Greater(config.TalosVersion1_2) {
			if bundle.Secrets.SecretboxEncryptionSecret == "" {
				secretboxEncryptionSecret, err := cis.CreateEncryptionToken()
				if err != nil {
					return err
				}

				bundle.Secrets.SecretboxEncryptionSecret = secretboxEncryptionSecret
			}
		} else {
			if bundle.Secrets.AESCBCEncryptionSecret == "" {
				aesCBCEncryptionSecret, err := cis.CreateEncryptionToken()
				if err != nil {
					return err
				}

				bundle.Secrets.AESCBCEncryptionSecret = aesCBCEncryptionSecret
			}
		}
	}

	if bundle.TrustdInfo == nil {
		bundle.TrustdInfo = &TrustdInfo{}
	}

	if bundle.TrustdInfo.Token == "" {
		token, err := genToken(6, 16)
		if err != nil {
			return err
		}

		bundle.TrustdInfo.Token = token
	}

	if bundle.Cluster == nil {
		bundle.Cluster = &Cluster{}
	}

	if bundle.Cluster.ID == "" {
		clusterID, err := randBytes(constants.DefaultClusterIDSize)
		if err != nil {
			return fmt.Errorf("failed to generate cluster ID: %w", err)
		}

		bundle.Cluster.ID = cluster.ClusterIDEncoding.EncodeToString(clusterID)
	}

	if bundle.Cluster.Secret == "" {
		clusterSecret, err := randBytes(constants.DefaultClusterSecretSize)
		if err != nil {
			return fmt.Errorf("failed to generate cluster secret: %w", err)
		}

		bundle.Cluster.Secret = cluster.ClusterSecretEncoding.EncodeToString(clusterSecret)
	}

	return nil
}

// GenerateTalosAPIClientCertificate generates the admin certificate.
func (bundle *Bundle) GenerateTalosAPIClientCertificate(roles role.Set) (*x509.PEMEncodedCertificateAndKey, error) {
	return bundle.GenerateTalosAPIClientCertificateWithTTL(roles, constants.TalosAPIDefaultCertificateValidityDuration)
}

// GenerateTalosAPIClientCertificateWithTTL generates the admin certificate with specified TTL.
func (bundle *Bundle) GenerateTalosAPIClientCertificateWithTTL(roles role.Set, crtTTL time.Duration) (*x509.PEMEncodedCertificateAndKey, error) {
	return NewAdminCertificateAndKey(
		bundle.Clock.Now(),
		bundle.Certs.OS,
		roles,
		crtTTL,
	)
}

// Validate the bundle.
//
//nolint:gocyclo,cyclop
func (bundle *Bundle) Validate(versionContract *config.VersionContract) error {
	var multiErr error

	if bundle.Cluster == nil {
		multiErr = multierror.Append(multiErr, fmt.Errorf("cluster is required"))
	} else {
		if bundle.Cluster.ID == "" {
			multiErr = multierror.Append(multiErr, fmt.Errorf("cluster.id is required"))
		}

		if bundle.Cluster.Secret == "" {
			multiErr = multierror.Append(multiErr, fmt.Errorf("cluster.secret is required"))
		}
	}

	if !versionContract.KubernetesDisabled() {
		if bundle.Secrets == nil {
			multiErr = multierror.Append(multiErr, fmt.Errorf("secrets is required"))
		} else {
			if bundle.Secrets.BootstrapToken == "" {
				multiErr = multierror.Append(multiErr, fmt.Errorf("secrets.bootstraptoken is required"))
			}

			if bundle.Secrets.AESCBCEncryptionSecret == "" && bundle.Secrets.SecretboxEncryptionSecret == "" {
				multiErr = multierror.Append(multiErr, fmt.Errorf("one of [secrets.secretboxencryptionsecret, secrets.aescbcencryptionsecret] is required"))
			}

			if bundle.Secrets.AESCBCEncryptionSecret != "" && bundle.Secrets.SecretboxEncryptionSecret != "" {
				multiErr = multierror.Append(multiErr, fmt.Errorf("only one of [secrets.secretboxencryptionsecret, secrets.aescbcencryptionsecret] is allowed"))
			}
		}
	}

	if bundle.TrustdInfo == nil {
		multiErr = multierror.Append(multiErr, fmt.Errorf("trustdinfo is required"))
	} else if bundle.TrustdInfo.Token == "" {
		multiErr = multierror.Append(multiErr, fmt.Errorf("trustdinfo.token is required"))
	}

	if err := bundle.validateCerts(versionContract); err != nil {
		multiErr = multierror.Append(multiErr, err)
	}

	return multiErr
}

//nolint:gocyclo,cyclop
func (bundle *Bundle) validateCerts(versionContract *config.VersionContract) error {
	if bundle.Certs == nil {
		return errors.New("certs is required")
	}

	var multiErr error

	if !versionContract.EtcdDisabled() {
		if bundle.Certs.Etcd == nil {
			multiErr = multierror.Append(multiErr, fmt.Errorf("certs.etcd is required"))
		} else if err := validatePEMEncodedCertificateAndKey(bundle.Certs.Etcd); err != nil {
			multiErr = multierror.Append(multiErr, fmt.Errorf("certs.etcd is invalid: %w", err))
		}
	}

	if !versionContract.KubernetesDisabled() {
		if bundle.Certs.K8s == nil {
			multiErr = multierror.Append(multiErr, fmt.Errorf("certs.k8s is required"))
		} else if err := validatePEMEncodedCertificateAndKey(bundle.Certs.K8s); err != nil {
			multiErr = multierror.Append(multiErr, fmt.Errorf("certs.k8s is invalid: %w", err))
		}

		if bundle.Certs.K8sAggregator == nil {
			multiErr = multierror.Append(multiErr, fmt.Errorf("certs.k8saggregator is required"))
		} else if err := validatePEMEncodedCertificateAndKey(bundle.Certs.K8sAggregator); err != nil {
			multiErr = multierror.Append(multiErr, fmt.Errorf("certs.k8saggregator is invalid: %w", err))
		}

		if bundle.Certs.K8sServiceAccount == nil {
			multiErr = multierror.Append(multiErr, fmt.Errorf("certs.k8sserviceaccount is required"))
		} else if _, err := bundle.Certs.K8sServiceAccount.GetKey(); err != nil {
			multiErr = multierror.Append(multiErr, fmt.Errorf("certs.k8sserviceaccount.key is invalid: %w", err))
		}
	}

	if bundle.Certs.OS == nil {
		multiErr = multierror.Append(multiErr, fmt.Errorf("certs.os is required"))
	} else if err := validatePEMEncodedCertificateAndKey(bundle.Certs.OS); err != nil {
		multiErr = multierror.Append(multiErr, fmt.Errorf("certs.os is invalid: %w", err))
	} else if crt, err := bundle.Certs.OS.GetCert(); err == nil && IsPQC(crt) && !versionContract.PQCSupported() {
		multiErr = multierror.Append(multiErr, fmt.Errorf("certs.os is a post-quantum (ML-DSA) CA, which is not supported for Talos %s, it requires Talos v1.15+", versionContract))
	}

	return multiErr
}
