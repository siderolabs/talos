// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package parser provides a syslog parser that can parse both RFC3164 and RFC5424 with best effort.
package parser

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jeromer/syslogparser"
	"github.com/jeromer/syslogparser/rfc3164"
	"github.com/jeromer/syslogparser/rfc5424"
)

// maxPriority is the largest valid PRI value (facility 23, severity 7).
const maxPriority = 23*8 + 7

var (
	errInvalidPRI  = errors.New("syslog message has missing or invalid PRI")
	errNoTimestamp = errors.New("syslog message has no timestamp")
)

// Parse parses a syslog message and returns a json encoded representation of the message.
// If an RFC3164 message is detected and there is no hostname field in the message,
// the hostname field is set to "localhost".
func Parse(b []byte) (string, error) {
	// Detect the RFC version
	rfc, err := detectRFC(b)
	if err != nil {
		return "", err
	}

	var parser syslogparser.LogParser

	switch rfc {
	case syslogparser.RFC_3164:
		input := slices.Clone(b)

		tagPresent, hostnamePresent := rfc3164ContainsTagHostname(b)

		if !tagPresent {
			input, err = enhanceRFC3164WithTag(b)
			if err != nil {
				return "", err
			}
		}

		parser = rfc3164.NewParser(input)

		if !hostnamePresent {
			parser.WithHostname("localhost")
		}
	case syslogparser.RFC_5424:
		parser = rfc5424.NewParser(b)
	default:
		return "", fmt.Errorf("unsupported RFC version: %v", rfc)
	}

	if err = safeParse(parser); err != nil {
		return "", err
	}

	msg, err := json.Marshal(parser.Dump())
	if err != nil {
		return "", err
	}

	return string(msg), nil
}

// safeParse runs the upstream parser, converting any panic into an error.
//
// The upstream parsers do not bounds-check their cursor, so truncated messages
// (e.g. `<13>1 `) cause index out of range panics.
func safeParse(p syslogparser.LogParser) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("failed to parse syslog message: %v", r)
		}
	}()

	return p.Parse()
}

// detectRFC determines whether b is an RFC5424 or an RFC3164 message.
//
// Both formats start with a PRI part:
//
//	PRI = "<" 1*3DIGIT ">"   ; value 0..191
//
// RFC5424 then immediately continues with:
//
//	VERSION SP               ; VERSION = NONZERO-DIGIT 0*2DIGIT
//
// whereas RFC3164 continues with a "Mmm dd" timestamp. Anything with a valid PRI
// that is not followed by a VERSION is treated as RFC3164.
//
//nolint:gocyclo
func detectRFC(b []byte) (syslogparser.RFC, error) {
	if len(b) == 0 || b[0] != '<' {
		return syslogparser.RFC_UNKNOWN, errInvalidPRI
	}

	// '>' must be within the first 5 bytes: '<' + up to 3 digits + '>'
	end := bytes.IndexByte(b[:min(len(b), 5)], '>')
	if end < 2 {
		return syslogparser.RFC_UNKNOWN, errInvalidPRI
	}

	pri := 0

	for _, c := range b[1:end] {
		if !isDigit(c) {
			return syslogparser.RFC_UNKNOWN, errInvalidPRI
		}

		pri = pri*10 + int(c-'0')
	}

	if pri > maxPriority {
		return syslogparser.RFC_UNKNOWN, errInvalidPRI
	}

	rest := b[end+1:]

	n := 0
	for n < len(rest) && n < 3 && isDigit(rest[n]) {
		n++
	}

	if n > 0 && rest[0] != '0' && n < len(rest) && rest[n] == ' ' {
		return syslogparser.RFC_5424, nil
	}

	return syslogparser.RFC_3164, nil
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func rfc3164ContainsTagHostname(buf []byte) (bool, bool) {
	indx := bytes.Index(buf, []byte(`]:`)) //nolint:modernize
	if indx == -1 {
		return false, false
	}

	// handle case when timestamp is of the format `<6>Mar  3 12:55:18`
	if len(bytes.Split(buf[:indx], []byte(`  `))) > 1 {
		return true, false
	}

	return true, bytes.Count(buf[:indx], []byte(` `)) > 3
}

func enhanceRFC3164WithTag(buf []byte) ([]byte, error) {
	var count int

	spaces := 3

	singleDigitDayIndex := bytes.Index(buf, []byte(`  `))
	if singleDigitDayIndex != -1 && singleDigitDayIndex < 8 {
		spaces = 4
	}

	i := bytes.IndexFunc(
		buf, func(r rune) bool {
			if r == rune(' ') {
				count++
			}

			if count == spaces {
				return true
			}

			return false
		},
	)

	// not enough fields for a "<PRI>Mmm dd hh:mm:ss" header
	if i == -1 {
		return nil, errNoTimestamp
	}

	initial := buf[:i]
	remaining := buf[i:]

	var syslogBytes bytes.Buffer

	syslogBytes.Write(initial)
	syslogBytes.WriteString(" unknown:")
	syslogBytes.Write(remaining)

	return syslogBytes.Bytes(), nil
}
