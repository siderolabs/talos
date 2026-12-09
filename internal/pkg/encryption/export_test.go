// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package encryption

import (
	"context"

	"github.com/siderolabs/go-blockdevice/v2/encryption"
	"github.com/siderolabs/go-blockdevice/v2/encryption/token"

	"github.com/siderolabs/talos/internal/pkg/encryption/keys"
)

// NewHandlerWithProviderForTest constructs a handler with a fake encryption provider.
func NewHandlerWithProviderForTest(provider encryption.Provider) *Handler {
	return &Handler{encryptionProvider: provider}
}

// ReadTokenForTest calls the internal token decoder from external tests.
func (h *Handler) ReadTokenForTest(ctx context.Context, path string, slot int) (token.Token, error) {
	return h.readToken(ctx, path, slot)
}

// UpdateKeyForTest calls the internal key synchronization method from external tests.
func (h *Handler) UpdateKeyForTest(ctx context.Context, path string, existingKey *encryption.Key, keyHandler keys.Handler) error {
	return h.updateKey(ctx, path, existingKey, keyHandler)
}
