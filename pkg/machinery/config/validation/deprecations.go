// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package validation

import (
	"fmt"
	"slices"
	"strings"

	"github.com/blang/semver/v4"

	"github.com/siderolabs/talos/pkg/machinery/config/encoder"
)

// DeprecationWarnings returns a warning for each field set in the given value
// whose documentation marks it deprecated in opts.TalosVersion or earlier.
// A field inside one that already warns does not warn again. Without
// opts.TalosVersion it returns none, since a configuration for an older Talos
// may still need fields that a later version has replaced.
func DeprecationWarnings(in any, opts *Options) ([]string, error) {
	if opts.TalosVersion == "" {
		return nil, nil
	}

	target, err := parseVersion(opts.TalosVersion)
	if err != nil {
		return nil, err
	}

	var warned, warnings []string

	for _, d := range encoder.Deprecations(in) {
		since, err := parseVersion(d.Since)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", d.Path, err)
		}

		if target.LT(since) || inside(d.Path, warned) {
			continue
		}

		warned = append(warned, d.Path)
		warnings = append(warnings,
			fmt.Sprintf("%s is deprecated since Talos %s: %s", d.Path, d.Since, d.Message))
	}

	return warnings, nil
}

// inside reports whether path is the path of a field inside one of parents.
func inside(path string, parents []string) bool {
	return slices.ContainsFunc(parents, func(parent string) bool {
		return strings.HasPrefix(path, parent+".") || strings.HasPrefix(path, parent+"[")
	})
}

// parseVersion returns the major and minor version of a Talos version, such as
// v1.14, 1.14.2 or v1.15.0-rc.0.
func parseVersion(version string) (semver.Version, error) {
	v, err := semver.ParseTolerant(version)
	if err != nil {
		return semver.Version{}, fmt.Errorf("%q is not a Talos version, such as v1.14", version)
	}

	return semver.Version{Major: v.Major, Minor: v.Minor}, nil
}
