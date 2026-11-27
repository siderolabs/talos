// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package imageref provides canonical normalization of container image references.
//
// Talos parses an image reference in several places on a single pull: to match it against the
// image verification policy, to look up the registry mirror, auth and TLS configuration, and to
// hand it to containerd for the actual pull. All of those have to agree on a single spelling of
// the reference, otherwise the policy decision can be made about one image while a different one
// is pulled.
package imageref

import (
	"fmt"
	"strings"

	"github.com/distribution/reference"
)

const (
	// dockerHubDomain is the canonical Docker Hub domain as produced by
	// github.com/distribution/reference and understood by containerd.
	dockerHubDomain = "docker.io"

	// legacyDockerHubDomain is the legacy Docker Hub domain. It is also the spelling
	// github.com/google/go-containerregistry canonicalizes Docker Hub to, so references and
	// patterns do show up written this way.
	legacyDockerHubDomain = "index.docker.io"

	// endpointDockerHubDomain is the Docker Hub registry endpoint, the host `docker.io` is an
	// alias for (see containerd's docker.DefaultHost). A reference written this way points at
	// the very same image as one written against `docker.io`.
	endpointDockerHubDomain = "registry-1.docker.io"

	// hubDockerHubDomain is one more name the Docker Hub registry endpoint is served under.
	hubDockerHubDomain = "registry.hub.docker.com"

	// defaultPort is the port a registry is reached on when the reference carries none: an
	// image is always pulled over HTTPS unless a registry mirror is configured to do otherwise.
	defaultPort = "443"

	// officialRepoPrefix is the implicit namespace of the official Docker Hub images.
	officialRepoPrefix = "library/"

	// localhostDomain is always a registry domain, never a repository namespace.
	localhostDomain = "localhost"
)

// Parse parses a container image reference and returns it in the canonical form used throughout
// Talos.
//
// On top of the normalization done by github.com/distribution/reference (defaulting the domain,
// adding the implicit `library/` namespace on Docker Hub, defaulting the tag to `latest` and
// dropping the tag from a reference carrying both a tag and a digest), the registry domain is
// lower-cased, as registry domains are DNS names and DNS is case-insensitive, the port is reduced to
// its canonical decimal spelling and dropped when it is the default one (`registry:443/image` and
// `registry:0443/image` are both `registry/image`), and the alternative spellings of the Docker Hub
// domain, `index.docker.io`, `registry-1.docker.io` and `registry.hub.docker.com`, are folded into
// `docker.io`.
//
// Normalization is idempotent: parsing the result again yields the same reference.
func Parse(imageRef string) (reference.Named, error) {
	namedRef, err := reference.ParseDockerRef(imageRef)
	if err != nil {
		return nil, err
	}

	domain := reference.Domain(namedRef)

	normalizedDomain := normalizeDomain(domain)
	if normalizedDomain == domain {
		return namedRef, nil
	}

	if !isExplicitDomain(normalizedDomain) {
		// A single-label component is taken for a registry domain only because it is not
		// lower-case: lower-casing it would turn the registry into a Docker Hub namespace and
		// point the reference at a completely different image, so reject it instead.
		return nil, fmt.Errorf("invalid reference format: registry domain %q must be lowercase", domain)
	}

	path := reference.Path(namedRef)

	// the implicit `library/` namespace applies once the domain is folded into `docker.io`,
	// e.g. `INDEX.DOCKER.IO/alpine` is `docker.io/library/alpine`
	if normalizedDomain == dockerHubDomain && !strings.ContainsRune(path, '/') {
		path = officialRepoPrefix + path
	}

	// build the reference explicitly rather than re-parsing the normalized string: re-parsing
	// would re-run the domain/repository heuristics, which are case-sensitive
	trimmedRef, err := reference.WithName(normalizedDomain + "/" + path)
	if err != nil {
		return nil, err
	}

	switch ref := namedRef.(type) {
	case reference.Canonical:
		return reference.WithDigest(trimmedRef, ref.Digest())
	case reference.NamedTagged:
		return reference.WithTag(trimmedRef, ref.Tag())
	default:
		return trimmedRef, nil
	}
}

// RepositoryKey returns the canonical `<registry>/<repository>` form of the reference, with the
// tag and the digest stripped.
//
// This is the key image verification rules are matched against.
func RepositoryKey(namedRef reference.Named) string {
	return reference.TrimNamed(namedRef).String()
}

// NormalizePattern normalizes an image reference glob pattern, so that the pattern is matched in
// the same namespace the output of [RepositoryKey] is in.
//
// The pattern is lower-cased as a whole: a repository key is always lower-case, so a pattern
// written in any other case would match nothing at all. The registry domain of the pattern is then
// normalized the way the domain of a reference is.
func NormalizePattern(pattern string) string {
	domain, repository, hasRepository := strings.Cut(strings.ToLower(pattern), "/")

	// a pattern which carries no `/` yet is still a pattern on the domain: the domain is the
	// first thing the normalized reference starts with, so `index.docker.io*` has to be folded
	// just like `index.docker.io/*` is
	normalizedDomain := normalizeDomainPattern(domain)

	if !hasRepository {
		return normalizedDomain
	}

	return normalizedDomain + "/" + repository
}

// normalizeDomainPattern normalizes the (lower-case) glob pattern matched against a registry domain.
func normalizeDomainPattern(domain string) string {
	globIdx := strings.IndexByte(domain, '*')
	if globIdx < 0 {
		return normalizeDomain(domain)
	}

	// a port spelled out behind the glob is normalized just as the port of a reference is: a
	// reference never carries the default port, so `*.example.com:443/*` would match nothing.
	//
	// A port is all digits, so the glob is always in the host part, and globIdx stays valid.
	if host, port, hasPort := splitPort(domain); hasPort {
		domain = host

		if port = canonicalPort(port); port != defaultPort {
			domain += ":" + port
		}
	}

	// the glob matcher anchors the literal in front of the first `*` at the start of the
	// reference, so the Docker Hub spellings are folded in that literal, while whatever the glob
	// itself covers is matched as written
	return foldDockerHubDomain(domain[:globIdx]) + domain[globIdx:]
}

// normalizeDomain normalizes a registry domain to its canonical spelling.
func normalizeDomain(domain string) string {
	domain = strings.ToLower(domain)

	host, port, hasPort := splitPort(domain)
	if !hasPort {
		return foldDockerHubDomain(domain)
	}

	port = canonicalPort(port)

	// A single-label host is taken for a registry domain only because of its port: without the
	// port it would turn into a Docker Hub namespace, so the port is kept there.
	if port == defaultPort && isExplicitDomain(host) {
		return foldDockerHubDomain(host)
	}

	return host + ":" + port
}

// foldDockerHubDomain folds the alternative spellings of the Docker Hub domain into the canonical one.
func foldDockerHubDomain(domain string) string {
	switch domain {
	case legacyDockerHubDomain, endpointDockerHubDomain, hubDockerHubDomain:
		return dockerHubDomain
	default:
		return domain
	}
}

func cutLast(s, sep string) (before, after string, found bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}

	return s, "", false
}

// splitPort splits a registry domain into the host and the port.
//
// The host of an IPv6 registry is left in its brackets.
func splitPort(domain string) (host, port string, ok bool) {
	host, port, ok = cutLast(domain, ":")

	// with no port, the last colon of an IPv6 address is inside of the brackets
	if !ok || port == "" || strings.ContainsFunc(port, func(r rune) bool { return r < '0' || r > '9' }) {
		return domain, "", false
	}

	return host, port, true
}

// canonicalPort returns the canonical decimal spelling of a port.
//
// Leading zeros are accepted both by the reference grammar and by the dialer, so `0443` is the
// very same port as `443`.
func canonicalPort(port string) string {
	if port = strings.TrimLeft(port, "0"); port != "" {
		return port
	}

	return "0"
}

// isExplicitDomain reports whether the component is recognized as a registry domain by
// github.com/distribution/reference independently of its case.
func isExplicitDomain(domain string) bool {
	return strings.ContainsAny(domain, ".:") || domain == localhostDomain
}
