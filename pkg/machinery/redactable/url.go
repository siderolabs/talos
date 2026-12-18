// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package redactable

import (
	"errors"
	"net/url"
	"strings"

	"github.com/siderolabs/talos/pkg/machinery/constants"
)

// RedactURL replaces the credentials a URL may carry with [constants.Redacted], and reports whether it
// changed anything.
//
// A download configured in the machine configuration carries its credentials in the URL often enough:
// in the userinfo (https://user:password@host, or a token passed as the user name), in the query string
// of a pre-signed URL (?X-Amz-Signature=...) or of a token parameter (?token=...). So the userinfo is
// replaced whole, the query parameters keep their names but lose their values, and the fragment is
// replaced too. The scheme, the host and the path stay, as they tell what is downloaded from where.
//
// A secret in the path itself can't be told apart from the rest of it, and stays: credentials should be
// passed in the headers of the download instead.
//
// A URL which doesn't parse, or which is opaque (scheme:opaque), is replaced whole, as there is no
// telling which part of it is safe to show. The go-getter forced getter prefix (https::https://...) is
// kept, and the URL after it is redacted.
//
// A URL with nothing to redact is returned as it is, without being normalized.
func RedactURL(rawURL string) (string, bool) {
	if forced, rest, found := strings.Cut(rawURL, "::"); found && forced != "" && !strings.Contains(forced, "/") {
		redacted, changed := redactURL(rest)

		return forced + "::" + redacted, changed
	}

	return redactURL(rawURL)
}

func redactURL(rawURL string) (string, bool) {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Opaque != "" {
		return constants.Redacted, true
	}

	if parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == "" {
		return rawURL, false
	}

	if parsed.User != nil {
		parsed.User = url.User(constants.Redacted)
	}

	if parsed.RawQuery != "" {
		parsed.RawQuery = redactQuery(parsed.RawQuery)
	}

	if parsed.Fragment != "" {
		parsed.Fragment = constants.Redacted
		parsed.RawFragment = ""
	}

	return parsed.String(), true
}

// RedactURLError redacts the URL a [*url.Error] carries with [RedactURL], as the URL might carry credentials.
//
// url.Parse and the net/http client return a [*url.Error], which repeats the whole URL in its message: the client
// only hides the userinfo password, not a token passed as the user name or in the query string. A URL which
// doesn't parse (as in a url.Parse error) is replaced whole.
//
// The [*url.Error] is updated in place, so the error keeps its type, and the same error is returned for convenience.
// Other errors are returned as they are.
//
// It has to be called before the error is wrapped with fmt.Errorf: the wrapping formats the message right away, so
// it would keep the URL from before the redaction.
func RedactURLError(err error) error {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		urlErr.URL, _ = RedactURL(urlErr.URL)
	}

	return err
}

// redactQuery replaces the value of every query parameter, keeping the names and their order.
//
// A parameter with no "=" in it is replaced whole: it may as well be a bare token.
func redactQuery(rawQuery string) string {
	params := strings.Split(rawQuery, "&")

	for i, param := range params {
		if param == "" {
			continue
		}

		if key, _, found := strings.Cut(param, "="); found {
			params[i] = key + "=" + constants.Redacted
		} else {
			params[i] = constants.Redacted
		}
	}

	return strings.Join(params, "&")
}
