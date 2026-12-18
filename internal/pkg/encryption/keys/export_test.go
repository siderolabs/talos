// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package keys

// KeyVolumeReaderForTest lets external tests supply a substitute for the block device.
type KeyVolumeReaderForTest = keyVolumeReader

// SetKeyVolumeOpenerForTest installs an opener on a key volume handler.
func SetKeyVolumeOpenerForTest(handler Handler, open func() (KeyVolumeReaderForTest, error)) bool {
	h, ok := handler.(*keyVolumeHandler)
	if ok {
		h.open = open
	}

	return ok
}
