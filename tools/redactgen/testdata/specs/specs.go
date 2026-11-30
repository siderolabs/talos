// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package specs is the input for the redactgen tests.
package specs

import (
	"net/url"

	"github.com/siderolabs/crypto/x509"
)

// SecretKey is a named string type.
type SecretKey string

// SecretBytes is a named byte slice type.
type SecretBytes []byte

// ConfigSpec exercises all supported ways to reach a sensitive field.
//
//redactgen:gen
type ConfigSpec struct {
	Name     string
	Count    int
	Token    string      `redact:"replace"`
	Key      SecretKey   `redact:"replace"`
	Raw      []byte      `redact:"zero"`
	Blob     []byte      `redact:"replace"`
	Sealed   SecretBytes `redact:"replace"`
	Endpoint *url.URL    `redact:"replace"`
	Location url.URL     `redact:"replace"`

	Identity    *x509.PEMEncodedCertificateAndKey `redact:"replace"`
	Certificate x509.PEMEncodedCertificateAndKey  `redact:"replace"`
	Signing     *x509.PEMEncodedKey               `redact:"replace"`

	Nested   NestedSpec
	Optional *NestedSpec
	Plain    PlainSpec

	Items    []ItemSpec
	Pointers []*ItemSpec
	ByName   map[string]ItemSpec
	ByID     map[string]*ItemSpec
}

// DeepCopy is a stub: redactgen only checks that the method is there.
func (spec ConfigSpec) DeepCopy() ConfigSpec {
	return spec
}

// PlainSpec carries no sensitive data at all.
//
//redactgen:gen
type PlainSpec struct {
	Name string
	Path string
}

// NestedSpec is reached both by value and by pointer.
type NestedSpec struct {
	Password string `redact:"replace"`
	Comment  string
}

// ItemSpec is reached through slices and maps.
type ItemSpec struct {
	Name   string
	Secret string `redact:"replace"`
}
