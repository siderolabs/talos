// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package block

import (
	"errors"
	"path"
	"strings"
	"unicode"
)

// ValidateKeyVolumeDevice requires a canonical, stable Linux block device link.
func ValidateKeyVolumeDevice(device string) error {
	if path.Dir(device) != "/dev/disk/by-id" || path.Clean(device) != device || strings.ContainsFunc(device, unicode.IsControl) {
		return errors.New("key volume device must be a path of the form /dev/disk/by-id/<id>")
	}

	return nil
}
