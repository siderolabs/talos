// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package resources_test

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/tls"
	"flag"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/meta"
	"github.com/siderolabs/crypto/x509"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/machinery/redactable"
	"github.com/siderolabs/talos/pkg/machinery/resources"
)

var update = flag.Bool("update", false, "update the golden files")

// readableGolden is the inventory of the spec fields an os:reader gets to read in a redacted resource,
// see TestRedactionRoundTrip.
const readableGolden = "testdata/redaction_readable.txt"

// sentinel is the value planted into a spec field to see whether it makes it through the redaction.
const sentinel = "s3ntinel-c0ffee"

// privateKeyFields lists the fields which carry a private key, by the type which declares them.
//
// A private key is a secret whatever the field holding it is named, and none of these names matches
// [secretKeywords], which is how GHSA-4mmx-xqw3-3368 got through: the registry TLS client key is
// PEMEncodedCertificateAndKey.Key.
var privateKeyFields = map[reflect.Type][]string{
	reflect.TypeFor[x509.PEMEncodedCertificateAndKey](): {"Key"},
	reflect.TypeFor[x509.PEMEncodedKey]():               {"Key"},
	reflect.TypeFor[x509.CertificateAuthority]():        {"Key", "KeyPEM"},
	reflect.TypeFor[x509.KeyPair]():                     {"KeyPEM"},
	reflect.TypeFor[x509.Ed25519Key]():                  {"PrivateKey", "PrivateKeyPEM"},
	reflect.TypeFor[x509.RSAKey]():                      {"KeyPEM"},
	reflect.TypeFor[x509.ECDSAKey]():                    {"KeyPEM"},
	reflect.TypeFor[tls.Certificate]():                  {"PrivateKey"},
}

// privateKeyTypes lists the types which are a private key, whatever the field holding them.
var privateKeyTypes = []reflect.Type{
	reflect.TypeFor[ed25519.PrivateKey](),
	reflect.TypeFor[*rsa.PrivateKey](),
	reflect.TypeFor[*ecdsa.PrivateKey](),
	reflect.TypeFor[*ecdh.PrivateKey](),
}

// TestRedactionRoundTrip checks what redaction actually does to every field of every redactable
// resource, rather than what the struct tags or the field names say it should do.
//
// Each string, byte slice and free-form (any) value a spec can hold is planted with a sentinel on its
// own, with everything else left empty, and the spec is put through what the API does to it for an
// os:reader: HasSecrets, then RedactSecrets on a deep copy. A sentinel which comes out the other end is
// a field the reader gets to read.
//
// Planting one field at a time is what catches a HasSecrets which forgets a field: with every field
// filled in, any other secret would have the spec redacted anyway.
//
// The fields which come through are listed in [readableGolden], so that every field which becomes
// readable shows up in review as a line added to that file, whether it was added to a generated
// redaction or a hand-written one, and whatever it is named. Re-run with -update to regenerate it, and
// review the diff for what it is: the list of what an os:reader can read.
//
// A few things are not up to review: a private key ([privateKeyFields], [privateKeyTypes]) or a field
// named like a secret ([secretKeywords]) coming through fails the test, whatever the golden file says.
//
// The values planted are shaped so that the hand-written redaction recognizes them where it looks at
// the value: a string reads "name=<sentinel>", so that a redaction keeping the name of a name=value
// pair and taking out the value counts as having redacted it, and a URL carries the sentinel as its
// password. The free-form maps, with nothing in them the redaction knows to look for, come out as they
// went in, which is what the redaction does to the parts of them it doesn't know either.
func TestRedactionRoundTrip(t *testing.T) {
	t.Parallel()

	var readable []string

	for _, r := range resources.All() {
		rd := r.ResourceDefinition()

		if !redactable.IsRedactable(rd.Type) {
			continue
		}

		specType := specStructType(r.Spec())
		md := resource.NewMetadata(rd.DefaultNamespace, rd.Type, "sentinel", resource.VersionUndefined)

		leaves := (&planter{target: -1}).collect(specType)
		require.NotEmpty(t, leaves, "%s has nothing which could carry a secret, why is it redactable?", rd.Type)

		for i, leaf := range leaves {
			if !leaf.plantable {
				t.Errorf("%s: %s is a private key which can't be planted, so its redaction can't be checked: carry it PEM-encoded",
					rd.Type, leaf.path)

				continue
			}

			original := reflect.New(specType)
			(&planter{target: i}).plant(original.Elem(), specType.Name(), leafContext{}, map[reflect.Type]struct{}{})

			require.True(t, containsSentinel(original.Elem()), "%s: %s was not planted", rd.Type, leaf.path)

			served := redactForReader(t, original, md)

			assert.True(t, containsSentinel(original.Elem()),
				"%s: redacting %s mutated the spec it was copied from, which is the one kept in the state", rd.Type, leaf.path)

			if !containsSentinel(served.Elem()) {
				continue
			}

			readable = append(readable, rd.Type+" "+leaf.path)

			assert.False(t, leaf.privateKey, "%s: %s is a private key, and it is served to an os:reader", rd.Type, leaf.path)

			if leaf.secretName && !slices.Contains(secretLookingExceptions[rd.Type], leaf.path) {
				t.Errorf("%s: %s is named like a secret, and it is served to an os:reader: redact it, "+
					"or say in secretLookingExceptions what it holds", rd.Type, leaf.path)
			}
		}
	}

	slices.Sort(readable)

	actual := readableGoldenHeader + strings.Join(readable, "\n") + "\n"

	if *update {
		require.NoError(t, os.WriteFile(readableGolden, []byte(actual), 0o644))

		return
	}

	expected, err := os.ReadFile(readableGolden)
	require.NoError(t, err)

	assert.Equal(t, string(expected), actual,
		"the fields an os:reader reads in the redacted resources changed: if that is intended, "+
			"re-run with -update and review %s", readableGolden)
}

const readableGoldenHeader = `# Code generated by TestRedactionRoundTrip with -update; DO NOT EDIT.
#
# The fields of the redactable resources an os:reader reads as they are, one per line: everything else
# is redacted. A line added here is a field which became readable; make sure it is meant to be.

`

// redactForReader returns the spec the way the API serves it to a client which gets the redacted
// resources, see redactResource in internal/app/resources.
func redactForReader(t *testing.T, spec reflect.Value, md resource.Metadata) reflect.Value {
	t.Helper()

	if !spec.Interface().(redactable.Spec).HasSecrets(md) { //nolint:forcetypeassert
		return spec
	}

	deepCopy := spec.MethodByName("DeepCopy")
	require.True(t, deepCopy.IsValid(), "%s has no DeepCopy method", spec.Type())

	served := reflect.New(spec.Type().Elem())
	served.Elem().Set(deepCopy.Call(nil)[0])

	served.Interface().(redactable.Spec).RedactSecrets(md) //nolint:forcetypeassert

	return served
}

// TestNonSensitiveResourcesCarryNoPrivateKeys asserts that a resource type readable with any role
// can't hold a private key.
//
// It is the check by type which TestNonSensitiveResourcesCarryNoSecrets can't make: that one looks for
// the redact tags, and a private key needs neither a tag nor a secret-looking name to be one.
func TestNonSensitiveResourcesCarryNoPrivateKeys(t *testing.T) {
	t.Parallel()

	for _, r := range resources.All() {
		rd := r.ResourceDefinition()

		if rd.Sensitivity != meta.NonSensitive {
			continue
		}

		t.Run(rd.Type, func(t *testing.T) {
			t.Parallel()

			for _, leaf := range (&planter{target: -1}).collect(specStructType(r.Spec())) {
				assert.False(t, leaf.privateKey, "%s is readable with any role, but %s is a private key: mark the resource sensitive",
					rd.Type, leaf.path)
			}
		})
	}
}

// TestRedactionRoundTripPlanter is a sanity check on the walk the tests above are built on: it has to
// find the fields which are known to be there, and tell the private keys apart.
func TestRedactionRoundTripPlanter(t *testing.T) {
	t.Parallel()

	type nested struct {
		Name     string
		Identity *x509.PEMEncodedCertificateAndKey
		Signer   *rsa.PrivateKey
		Values   map[string][]byte
	}

	type spec struct {
		Password string
		Any      any
		Endpoint url.URL
		Nested   []nested
		Count    int
	}

	type node struct {
		Name string
		Next *node
	}

	leaves := (&planter{target: -1}).collect(reflect.TypeFor[spec]())

	assert.Equal(t, []leaf{
		{path: "spec.Password", secretName: true, plantable: true},
		{path: "spec.Any", plantable: true},
		{path: "spec.Endpoint", plantable: true},
		{path: "spec.Nested[].Name", plantable: true},
		{path: "spec.Nested[].Identity.Crt", plantable: true},
		{path: "spec.Nested[].Identity.Key", privateKey: true, plantable: true},
		{path: "spec.Nested[].Signer", privateKey: true},
		{path: "spec.Nested[].Values[]", plantable: true},
	}, leaves)

	// a recursive type is walked once around the cycle
	assert.Equal(t, []leaf{
		{path: "node.Name", plantable: true},
		{path: "node.Next.Name", plantable: true},
	}, (&planter{target: -1}).collect(reflect.TypeFor[node]()))
}

// leaf is a single value of a spec which can carry a secret.
type leaf struct {
	path string
	// privateKey is set for a private key, see [privateKeyFields].
	privateKey bool
	// secretName is set when the field holding the value is named like a secret, see [secretKeywords].
	secretName bool
	// plantable is cleared for a private key which is not a string or a byte slice, and so can't be
	// planted with the sentinel.
	plantable bool
}

// leafContext is what the planter knows about the field it is in.
type leafContext struct {
	privateKey bool
	secretName bool
}

// planter walks a spec, allocating whatever it takes to reach every leaf, and plants the sentinel into
// the leaf with the index target.
//
// The walk is deterministic, so the leaf indexes stay the same from one walk to the next, and the
// paths are reported in the same format as by [secretLookingFields]. It goes into the types of the
// other packages too: x509.PEMEncodedCertificateAndKey is one of them.
type planter struct {
	leaves  []leaf
	counter int
	target  int
}

var urlType = reflect.TypeFor[url.URL]()

// collect returns the leaves of the type.
func (p *planter) collect(typ reflect.Type) []leaf {
	p.plant(reflect.New(typ).Elem(), typ.Name(), leafContext{}, map[reflect.Type]struct{}{})

	return p.leaves
}

// leaf records a leaf, and reports whether the sentinel goes into it.
func (p *planter) leaf(path string, ctx leafContext, plantable bool) bool {
	p.leaves = append(p.leaves, leaf{path: path, privateKey: ctx.privateKey, secretName: ctx.secretName, plantable: plantable})

	hit := p.counter == p.target
	p.counter++

	return hit
}

//nolint:gocyclo,cyclop
func (p *planter) plant(v reflect.Value, path string, ctx leafContext, seen map[reflect.Type]struct{}) {
	typ := v.Type()

	if slices.Contains(privateKeyTypes, typ) {
		ctx.privateKey = true
	}

	if typ == urlType {
		if p.leaf(path, ctx, true) {
			v.Set(reflect.ValueOf(url.URL{Scheme: "https", Host: "example.com", User: url.UserPassword("user", sentinel)}))
		}

		return
	}

	switch typ.Kind() { //nolint:exhaustive // the rest of the kinds can't carry a secret
	case reflect.String:
		if p.leaf(path, ctx, true) {
			v.SetString("name=" + sentinel)
		}

		return
	case reflect.Slice, reflect.Array:
		if typ.Elem().Kind() == reflect.Uint8 {
			// a byte array is a hash or an address, while a key comes as a slice
			if typ.Kind() == reflect.Slice && p.leaf(path, ctx, true) {
				v.SetBytes([]byte(sentinel))
			}

			return
		}
	case reflect.Interface:
		if typ.NumMethod() == 0 && p.leaf(path, ctx, true) {
			v.Set(reflect.ValueOf("name=" + sentinel))
		}

		return
	}

	if ctx.privateKey {
		// a private key which is not a string or a byte slice: report it rather than walk its internals
		p.leaf(path, ctx, false)

		return
	}

	switch typ.Kind() { //nolint:exhaustive // the rest of the kinds have no leaves
	case reflect.Pointer, reflect.Slice, reflect.Map:
		// a recursive type: going around the cycle can't reach any new field
		if _, ok := seen[typ]; ok {
			return
		}

		seen[typ] = struct{}{}
		defer delete(seen, typ)
	}

	switch typ.Kind() { //nolint:exhaustive // the rest of the kinds have no leaves
	case reflect.Pointer:
		v.Set(reflect.New(typ.Elem()))
		p.plant(v.Elem(), path, ctx, seen)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(typ, 1, 1))
		p.plant(v.Index(0), path+"[]", ctx, seen)
	case reflect.Array:
		if typ.Len() > 0 {
			p.plant(v.Index(0), path+"[]", ctx, seen)
		}
	case reflect.Map:
		// the keys are names, it is the values which carry the secrets
		key := reflect.New(typ.Key()).Elem()
		if key.Kind() == reflect.String {
			key.SetString("name")
		}

		// a map value is not addressable: fill in a copy and put it into the map
		elem := reflect.New(typ.Elem()).Elem()
		p.plant(elem, path+"[]", ctx, seen)

		v.Set(reflect.MakeMap(typ))
		v.SetMapIndex(key, elem)
	case reflect.Struct:
		for field := range typ.Fields() {
			if !field.IsExported() {
				continue
			}

			fieldCtx := leafContext{
				privateKey: slices.Contains(privateKeyFields[typ], field.Name),
				secretName: namesASecret(field),
			}

			p.plant(v.FieldByIndex(field.Index), path+"."+field.Name, fieldCtx, seen)
		}
	}
}

// containsSentinel reports whether the sentinel is anywhere in the value.
//
// It reads the unexported fields too: the password of a url.URL is kept in one.
//
//nolint:gocyclo
func containsSentinel(v reflect.Value) bool {
	switch v.Kind() { //nolint:exhaustive // the rest of the kinds can't carry the sentinel
	case reflect.String:
		return strings.Contains(v.String(), sentinel)
	case reflect.Slice, reflect.Array, reflect.Map:
		if v.Kind() != reflect.Map && v.Type().Elem().Kind() == reflect.Uint8 {
			// the sentinel goes into the byte slices alone, see planter.plant
			return v.Kind() == reflect.Slice && strings.Contains(string(v.Bytes()), sentinel)
		}

		// the key is the index of a slice, which can't carry the sentinel, or the key of a map, which might
		for key, elem := range v.Seq2() {
			if containsSentinel(key) || containsSentinel(elem) {
				return true
			}
		}
	case reflect.Interface, reflect.Pointer:
		return !v.IsNil() && containsSentinel(v.Elem())
	case reflect.Struct:
		for _, field := range v.Fields() {
			if containsSentinel(field) {
				return true
			}
		}
	}

	return false
}
