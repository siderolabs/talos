// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package block

import (
	"errors"
	"fmt"

	"github.com/siderolabs/gen/xslices"
	"github.com/siderolabs/go-pointer"

	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
)

//docgen:jsonschema

// EncryptionSpec represents volume encryption settings.
//
//	examples:
//	  - value: exampleEncryptionSpec()
type EncryptionSpec struct {
	//   description: >
	//     Encryption provider to use for the encryption.
	//   values:
	//     - luks2
	EncryptionProvider block.EncryptionProviderType `yaml:"provider"`
	//   description: >
	//     Defines the encryption keys generation and storage method.
	EncryptionKeys []EncryptionKey `yaml:"keys"`
	//   description: >
	//     Cipher to use for the encryption.
	//     Depends on the encryption provider.
	//   values:
	//     - aes-xts-plain64
	//     - xchacha12,aes-adiantum-plain64
	//     - xchacha20,aes-adiantum-plain64
	//   examples:
	//     - value: '"aes-xts-plain64"'
	EncryptionCipher string `yaml:"cipher,omitempty"`
	//   description: >
	//     Defines the encryption key length.
	EncryptionKeySize uint `yaml:"keySize,omitempty"`
	//   description: >
	//     Defines the encryption sector size.
	//   examples:
	//     - value: '4096'
	EncryptionBlockSize uint64 `yaml:"blockSize,omitempty"`
	//   description: >
	//     Additional --perf parameters for the LUKS2 encryption.
	//   examples:
	//     -  value: >
	//          []string{"no_read_workqueue","no_write_workqueue"}
	EncryptionPerfOptions []string `yaml:"options,omitempty"`
	//   description: >
	//     Allow TRIM/discard requests to be passed through to the underlying device
	//     when the encrypted volume is opened.
	//
	//     Defaults to false.
	EncryptionAllowDiscards *bool `yaml:"allowDiscards,omitempty"`
}

func exampleEncryptionSpec() *EncryptionSpec {
	return &EncryptionSpec{
		EncryptionProvider: block.EncryptionProviderLUKS2,
		EncryptionKeys: []EncryptionKey{
			{
				KeySlot: 0,
				KeyStatic: &EncryptionKeyStatic{
					KeyData: "exampleKey",
				},
			},
			{
				KeySlot: 1,
				KeyKMS: &EncryptionKeyKMS{
					KMSEndpoint: "https://example-kms-endpoint.com",
				},
			},
		},
		EncryptionCipher:    "aes-xts-plain64",
		EncryptionBlockSize: 4096,
	}
}

// IsZero checks if the encryption spec is zero.
func (s EncryptionSpec) IsZero() bool {
	return s.EncryptionProvider == block.EncryptionProviderNone && len(s.EncryptionKeys) == 0
}

// Redact replaces any embedded static passphrases with the given replacement.
func (s *EncryptionSpec) Redact(replacement string) {
	for i := range s.EncryptionKeys {
		if s.EncryptionKeys[i].KeyStatic == nil {
			continue
		}

		if s.EncryptionKeys[i].KeyStatic.KeyData != "" {
			s.EncryptionKeys[i].KeyStatic.KeyData = replacement
		}
	}
}

// EncryptionKey represents configuration for disk encryption key.
type EncryptionKey struct {
	//   description: >
	//     Key slot number for LUKS2 encryption.
	KeySlot int `yaml:"slot"`
	//   description: >
	//     Key which value is stored in the configuration file.
	KeyStatic *EncryptionKeyStatic `yaml:"static,omitempty"`
	//   description: >
	//     Deterministically generated key from the node UUID and PartitionLabel.
	KeyNodeID *EncryptionKeyNodeID `yaml:"nodeID,omitempty"`
	//   description: >
	//     KMS managed encryption key.
	KeyKMS *EncryptionKeyKMS `yaml:"kms,omitempty"`
	//   description: >
	//     Derive the key from a separate local block device. Supported only for STATE and EPHEMERAL.
	KeyVolumeSpec *EncryptionKeyVolume `yaml:"keyVolume,omitempty" json:",omitempty"`
	//   description: >
	//     Enable TPM based disk encryption.
	KeyTPM *EncryptionKeyTPM `yaml:"tpm,omitempty"`
	//   description: >
	//     Lock the disk encryption key to the random salt stored in the STATE partition.
	//     This is useful to prevent the volume from being unlocked if STATE partition is compromised
	//     or replaced. It is recommended to use this option with TPM disk encryption for
	//     non-STATE volumes.
	KeyLockToSTATE *bool `yaml:"lockToState,omitempty"`
}

// EncryptionKeyStatic represents throw away key type.
type EncryptionKeyStatic struct {
	//   description: >
	//     Defines the static passphrase value.
	KeyData string `yaml:"passphrase,omitempty"`
}

// EncryptionKeyKMS represents a key that is generated and then sealed/unsealed by the KMS server.
//
//	examples:
//	  - value: exampleKMSKey()
type EncryptionKeyKMS struct {
	//   description: |
	//     KMS endpoint to Seal/Unseal the key.
	//
	//     The endpoint should be specified as a URL with an explicit scheme, e.g. `https://kms.example.com:4443`.
	//     With the `https://` scheme, the connection to the KMS server is established over TLS, and the server certificate
	//     is verified against the trusted root CAs.
	//
	//     WARNING: if the scheme is omitted (e.g. `kms.example.com:4443`) or set to `grpc://`, the connection
	//     to the KMS server is established without TLS, and the disk encryption key material is transmitted in plaintext.
	//     Use plaintext endpoints only on fully trusted networks.
	//
	//     Note: when encrypting the `STATE` volume, custom trusted root CAs from the machine configuration
	//     might not be available when unlocking the volume (as the machine configuration is stored on `STATE`),
	//     so the KMS server certificate should be signed by a CA trusted by default.
	KMSEndpoint string `yaml:"endpoint"`
}

// EncryptionKeyVolume references a separately initialized key volume.
type EncryptionKeyVolume struct {
	//   description: >
	//     Stable path to the dedicated key device under /dev/disk/by-id/. The device must contain an
	//     initialized key volume record and must be available before the encrypted volume is mounted.
	DevicePath string `yaml:"device"`
}

// EncryptionKeyTPM represents a key that is generated and then sealed/unsealed by the TPM.
type EncryptionKeyTPM struct {
	//   description: >
	//     TPM options for key protection.
	TPMOptions *EncryptionKeyTPMOptions `yaml:"options,omitempty"`

	//   description: >
	//     Check that Secureboot is enabled in the EFI firmware.
	//
	//     If Secureboot is not enabled, the enrollment of the key will fail.
	TPMCheckSecurebootStatusOnEnroll *bool `yaml:"checkSecurebootStatusOnEnroll,omitempty"`
}

// EncryptionKeyTPMOptions represents the options for TPM-based key protection.
type EncryptionKeyTPMOptions struct {
	//   description: >
	//     List of PCRs to bind the key to.
	//     If not set, defaults to PCR 7, can be disabled by passing an empty list.
	PCRs []int `yaml:"pcrs,omitempty"`
}

// EncryptionKeyNodeID represents deterministically generated key from the node UUID and PartitionLabel.
type EncryptionKeyNodeID struct{}

func exampleKMSKey() *EncryptionKeyKMS {
	return &EncryptionKeyKMS{
		KMSEndpoint: "https://192.168.88.21:4443",
	}
}

// Validate implements config.Validator interface.
func (s EncryptionSpec) Validate() ([]string, error) {
	return s.validate(false)
}

func (s EncryptionSpec) validate(allowKeyVolume bool) ([]string, error) {
	if s.IsZero() {
		return nil, nil
	}

	var errs error

	switch s.EncryptionProvider {
	case block.EncryptionProviderLUKS2:
	case block.EncryptionProviderNone:
		fallthrough
	default:
		errs = errors.Join(errs, fmt.Errorf("unsupported encryption provider: %s", s.EncryptionProvider))
	}

	if len(s.EncryptionKeys) == 0 {
		errs = errors.Join(errs, errors.New("encryption keys are required"))
	}

	slotsInUse := make(map[int]struct{}, len(s.EncryptionKeys))

	for _, key := range s.EncryptionKeys {
		if _, ok := slotsInUse[key.KeySlot]; ok {
			errs = errors.Join(errs, fmt.Errorf("duplicate key slot %d", key.KeySlot))
		}

		slotsInUse[key.KeySlot] = struct{}{}

		if err := key.validate(allowKeyVolume); err != nil {
			errs = errors.Join(errs, err)
		}
	}

	return nil, errs
}

func (key EncryptionKey) validate(allowKeyVolume bool) error {
	var errs error

	hasOtherKey := key.KeyStatic != nil || key.KeyNodeID != nil || key.KeyKMS != nil || key.KeyTPM != nil
	if !hasOtherKey && key.KeyVolumeSpec == nil {
		errs = errors.Join(errs, fmt.Errorf("at least one encryption key type must be specified for slot %d", key.KeySlot))
	}

	if key.KeyVolumeSpec != nil {
		if !allowKeyVolume {
			errs = errors.Join(errs, errors.New("keyVolume is supported only on STATE and EPHEMERAL VolumeConfig documents"))
		}

		if hasOtherKey {
			errs = errors.Join(errs, fmt.Errorf("keyVolume cannot be combined with another key type in slot %d", key.KeySlot))
		}

		if err := block.ValidateKeyVolumeDevice(key.KeyVolumeSpec.DevicePath); err != nil {
			errs = errors.Join(errs, fmt.Errorf("invalid keyVolume in slot %d: %w", key.KeySlot, err))
		}
	}

	return errors.Join(errs, key.KeyTPM.validateOptions())
}

func (tpm *EncryptionKeyTPM) validateOptions() error {
	if tpm == nil || tpm.TPMOptions == nil {
		return nil
	}

	var errs error

	for _, pcr := range tpm.TPMOptions.PCRs {
		if pcr < 0 || pcr > 23 {
			errs = errors.Join(errs, fmt.Errorf("TPM PCR %d is out of range (0-23)", pcr))
		}
	}

	return errs
}

// Provider implements the config.Provider interface.
func (s EncryptionSpec) Provider() block.EncryptionProviderType {
	return s.EncryptionProvider
}

// Cipher implements the config.Provider interface.
func (s EncryptionSpec) Cipher() string {
	return s.EncryptionCipher
}

// KeySize implements the config.Provider interface.
func (s EncryptionSpec) KeySize() uint {
	return s.EncryptionKeySize
}

// BlockSize implements the config.Provider interface.
func (s EncryptionSpec) BlockSize() uint64 {
	return s.EncryptionBlockSize
}

// Options implements the config.Provider interface.
func (s EncryptionSpec) Options() []string {
	return s.EncryptionPerfOptions
}

// AllowDiscards implements the config.Provider interface.
func (s EncryptionSpec) AllowDiscards() bool {
	return pointer.SafeDeref(s.EncryptionAllowDiscards)
}

// Keys implements the config.Provider interface.
func (s EncryptionSpec) Keys() []config.EncryptionKey {
	return xslices.Map(s.EncryptionKeys, func(k EncryptionKey) config.EncryptionKey { return k })
}

// Slot implements the config.Provider interface.
func (k EncryptionKey) Slot() int {
	return k.KeySlot
}

// LockToSTATE implements the config.Provider interface.
func (k EncryptionKey) LockToSTATE() bool {
	return pointer.SafeDeref(k.KeyLockToSTATE)
}

// Static implements the config.Provider interface.
func (k EncryptionKey) Static() config.EncryptionKeyStatic {
	if k.KeyStatic == nil {
		return nil
	}

	return k.KeyStatic
}

// NodeID implements the config.Provider interface.
func (k EncryptionKey) NodeID() config.EncryptionKeyNodeID {
	if k.KeyNodeID == nil {
		return nil
	}

	return k.KeyNodeID
}

// KMS implements the config.Provider interface.
func (k EncryptionKey) KMS() config.EncryptionKeyKMS {
	if k.KeyKMS == nil {
		return nil
	}

	return k.KeyKMS
}

// KeyVolume implements the config.EncryptionKey interface.
func (k EncryptionKey) KeyVolume() config.EncryptionKeyVolume {
	if k.KeyVolumeSpec == nil {
		return nil
	}

	return k.KeyVolumeSpec
}

// Device implements the config.EncryptionKeyVolume interface.
func (e *EncryptionKeyVolume) Device() string {
	return e.DevicePath
}

// TPM implements the config.Provider interface.
func (k EncryptionKey) TPM() config.EncryptionKeyTPM {
	if k.KeyTPM == nil {
		return nil
	}

	return k.KeyTPM
}

// String implements the config.Provider interface.
func (e *EncryptionKeyNodeID) String() string {
	return "nodeid"
}

// String implements the config.Provider interface.
func (e *EncryptionKeyTPM) String() string {
	return "tpm"
}

// CheckSecurebootOnEnroll implements the config.Provider interface.
func (e *EncryptionKeyTPM) CheckSecurebootOnEnroll() bool {
	if e == nil {
		return false
	}

	return pointer.SafeDeref(e.TPMCheckSecurebootStatusOnEnroll)
}

// PCRs implements the config.Provider interface.
func (e *EncryptionKeyTPM) PCRs() []int {
	if e == nil {
		return []int{}
	}

	if e.TPMOptions == nil {
		return []int{constants.SecureBootStatePCR}
	}

	return e.TPMOptions.PCRs
}

// PubKeyPCRs implements the config.Provider interface.
func (e *EncryptionKeyTPM) PubKeyPCRs() []int {
	// we always lock to PCR 11
	return []int{constants.UKIPCR}
}

// Key implements the config.Provider interface.
func (e *EncryptionKeyStatic) Key() []byte {
	return []byte(e.KeyData)
}

// String implements the config.Provider interface.
func (e *EncryptionKeyStatic) String() string {
	return "static"
}

// Endpoint implements the config.Provider interface.
func (e *EncryptionKeyKMS) Endpoint() string {
	return e.KMSEndpoint
}

// String implements the config.Provider interface.
func (e *EncryptionKeyKMS) String() string {
	return "kms"
}
