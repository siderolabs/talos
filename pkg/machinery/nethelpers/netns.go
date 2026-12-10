// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package nethelpers

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// NetNSDefaultLinkNames are created by the kernel in every new network namespace: lo always, the rest
// for each tunnel module loaded. These fallback devices cannot be renamed away or deleted, so no
// other interface can be given their names.
var NetNSDefaultLinkNames = []string{
	"lo", "tunl0", "sit0", "ip6tnl0", "erspan0", "gre0", "gretap0", "ip_vti0", "ip6_vti0", "ip6gre0",
}

// ValidateLinkName checks a non-empty link name against the kernel's rules (dev_valid_name).
//
// The error is a predicate to prefix with the field, e.g. "must not exceed 15 bytes".
func ValidateLinkName(name string) error {
	switch {
	case len(name) > 15:
		return errors.New("must not exceed 15 bytes")
	case name == "." || name == "..":
		return fmt.Errorf("must not be %q", name)
	case strings.ContainsAny(name, "/:"):
		return errors.New("must not contain '/' or ':'")
	}

	for _, r := range name {
		if !unicode.IsPrint(r) || unicode.IsSpace(r) {
			return errors.New("must not contain whitespace or non-printable characters")
		}
	}

	return nil
}
