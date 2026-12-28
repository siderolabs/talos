// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// package parser provides a syslog parser that can parse both RFC3164 and RFC5424 with best effort.
package parser_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/app/syslogd/internal/parser"
)

func TestParser(t *testing.T) {
	year := time.Now().Year()

	for _, tc := range []struct {
		name     string
		input    []byte
		expected string
	}{
		{
			name:     "RFC3164 without tag and hostname",
			input:    []byte(`<4>Feb 16 17:54:19 time="2024-02-16T17:54:19.857755073Z" level=warning msg="Could not add /dev/mshv to the devices cgroup`),
			expected: fmt.Sprintf(`{"content":"time=\"2024-02-16T17:54:19.857755073Z\" level=warning msg=\"Could not add /dev/mshv to the devices cgroup","facility":0,"hostname":"localhost","priority":4,"severity":4,"tag":"unknown","timestamp":"%d-02-16T17:54:19Z"}`, year), //nolint:lll
		},
		{
			name:     "RFC3164 timestamp contains single digit day",
			input:    []byte(`<6>Mar  3 12:55:18 syslogd_test[834097]: Hello, syslogd!`),
			expected: fmt.Sprintf(`{"content":"Hello, syslogd!","facility":0,"hostname":"localhost","priority":6,"severity":6,"tag":"syslogd_test","timestamp":"%d-03-03T12:55:18Z"}`, year),
		},
		{
			name:     "RFC3164 timestamp contains single digit day & without tag and hostname",
			input:    []byte(`<6>Mar  3 12:55:18 Hello, syslogd!`),
			expected: fmt.Sprintf(`{"content":"Hello, syslogd!","facility":0,"hostname":"localhost","priority":6,"severity":6,"tag":"unknown","timestamp":"%d-03-03T12:55:18Z"}`, year),
		},
		{
			name:     "RFC3164 without hostname",
			input:    []byte(`<4>Feb 16 17:54:19 kata[2569]: time="2024-02-16T17:54:19.857755073Z" level=warning msg="Could not add /dev/mshv to the devices cgroup`),
			expected: fmt.Sprintf(`{"content":"time=\"2024-02-16T17:54:19.857755073Z\" level=warning msg=\"Could not add /dev/mshv to the devices cgroup","facility":0,"hostname":"localhost","priority":4,"severity":4,"tag":"kata","timestamp":"%d-02-16T17:54:19Z"}`, year), //nolint:lll
		},
		{
			name:     "RFC3164 with hostname",
			input:    []byte(`<4>Feb 16 17:54:19 hostname kata[2569]: time="2024-02-16T17:54:19.857755073Z" level=warning msg="Could not add /dev/mshv to the devices cgroup`),
			expected: fmt.Sprintf(`{"content":"time=\"2024-02-16T17:54:19.857755073Z\" level=warning msg=\"Could not add /dev/mshv to the devices cgroup","facility":0,"hostname":"hostname","priority":4,"severity":4,"tag":"kata","timestamp":"%d-02-16T17:54:19Z"}`, year), //nolint:lll
		},
		{
			name:     "RFC5424",
			input:    []byte(`<165>1 2003-10-11T22:14:15.003Z mymachine.example.com evntslog - ID47 [exampleSDID@32473 iut="3" eventSource="Application" eventID="1011"] An application event log entry...`),
			expected: `{"app_name":"evntslog","facility":20,"hostname":"mymachine.example.com","message":"An application event log entry...","msg_id":"ID47","priority":165,"proc_id":"-","severity":5,"structured_data":"[exampleSDID@32473 iut=\"3\" eventSource=\"Application\" eventID=\"1011\"]","timestamp":"2003-10-11T22:14:15.003Z","version":1}`, //nolint:lll
		},
		{
			name:     "RFC3164 minimum PRI",
			input:    []byte(`<0>Feb 16 17:54:19 tag[1]: msg`),
			expected: fmt.Sprintf(`{"content":"msg","facility":0,"hostname":"localhost","priority":0,"severity":0,"tag":"tag","timestamp":"%d-02-16T17:54:19Z"}`, year),
		},
		{
			name:     "RFC3164 maximum PRI",
			input:    []byte(`<191>Feb 16 17:54:19 tag[1]: msg`),
			expected: fmt.Sprintf(`{"content":"msg","facility":23,"hostname":"localhost","priority":191,"severity":7,"tag":"tag","timestamp":"%d-02-16T17:54:19Z"}`, year),
		},
		{
			name:     "RFC3164 trailing newline",
			input:    []byte("<14>Feb 16 17:54:19 myprog[42]: hello world\n"),
			expected: fmt.Sprintf(`{"content":"hello world\n","facility":1,"hostname":"localhost","priority":14,"severity":6,"tag":"myprog","timestamp":"%d-02-16T17:54:19Z"}`, year),
		},
		{
			name:     "RFC3164 multi-line content",
			input:    []byte("<13>Feb 16 17:54:19 myapp[1]: line one\nline two"),
			expected: fmt.Sprintf(`{"content":"line one\nline two","facility":1,"hostname":"localhost","priority":13,"severity":5,"tag":"myapp","timestamp":"%d-02-16T17:54:19Z"}`, year),
		},
		{
			name:     "RFC3164 unicode content",
			input:    []byte(`<13>Feb 16 17:54:19 myapp[1]: ünïcödé ✓`),
			expected: fmt.Sprintf(`{"content":"ünïcödé ✓","facility":1,"hostname":"localhost","priority":13,"severity":5,"tag":"myapp","timestamp":"%d-02-16T17:54:19Z"}`, year),
		},
		{
			name:     "RFC3164 empty content",
			input:    []byte(`<13>Feb 16 17:54:19 myapp[1]:`),
			expected: fmt.Sprintf(`{"content":"","facility":1,"hostname":"localhost","priority":13,"severity":5,"tag":"myapp","timestamp":"%d-02-16T17:54:19Z"}`, year),
		},
		{
			name:     "RFC3164 end of year",
			input:    []byte(`<13>Dec 31 23:59:59 myapp[1]: msg`),
			expected: fmt.Sprintf(`{"content":"msg","facility":1,"hostname":"localhost","priority":13,"severity":5,"tag":"myapp","timestamp":"%d-12-31T23:59:59Z"}`, year),
		},
		{
			name:     "RFC5424 NILVALUE fields",
			input:    []byte(`<13>1 2003-10-11T22:14:15.003Z host app - - - msg`),
			expected: `{"app_name":"app","facility":1,"hostname":"host","message":"msg","msg_id":"-","priority":13,"proc_id":"-","severity":5,"structured_data":"-","timestamp":"2003-10-11T22:14:15.003Z","version":1}`, //nolint:lll
		},
		{
			name:     "RFC5424 all NILVALUE",
			input:    []byte(`<13>1 - - - - - - msg`),
			expected: `{"app_name":"-","facility":1,"hostname":"-","message":"msg","msg_id":"-","priority":13,"proc_id":"-","severity":5,"structured_data":"-","timestamp":"0001-01-01T00:00:00Z","version":1}`, //nolint:lll
		},
		{
			name:     "RFC5424 without message",
			input:    []byte(`<13>1 2003-10-11T22:14:15.003Z host app 123 ID1 -`),
			expected: `{"app_name":"app","facility":1,"hostname":"host","message":"","msg_id":"ID1","priority":13,"proc_id":"123","severity":5,"structured_data":"-","timestamp":"2003-10-11T22:14:15.003Z","version":1}`, //nolint:lll
		},
		{
			name:     "RFC5424 multiple structured data elements",
			input:    []byte(`<13>1 2003-10-11T22:14:15.003Z host app 123 ID1 [a@1 x="y"][b@1 z="1"] msg`),
			expected: `{"app_name":"app","facility":1,"hostname":"host","message":"msg","msg_id":"ID1","priority":13,"proc_id":"123","severity":5,"structured_data":"[a@1 x=\"y\"][b@1 z=\"1\"]","timestamp":"2003-10-11T22:14:15.003Z","version":1}`, //nolint:lll
		},
		{
			name:     "RFC5424 escaped structured data value",
			input:    []byte(`<13>1 2003-10-11T22:14:15.003Z host app - - [a@1 x="y\"]"] msg`),
			expected: `{"app_name":"app","facility":1,"hostname":"host","message":"msg","msg_id":"-","priority":13,"proc_id":"-","severity":5,"structured_data":"[a@1 x=\"y\\\"]\"]","timestamp":"2003-10-11T22:14:15.003Z","version":1}`, //nolint:lll
		},
		{
			name:     "RFC5424 timestamp with offset and microseconds",
			input:    []byte(`<13>1 2003-08-24T05:14:15.000003-07:00 host app - - - msg`),
			expected: `{"app_name":"app","facility":1,"hostname":"host","message":"msg","msg_id":"-","priority":13,"proc_id":"-","severity":5,"structured_data":"-","timestamp":"2003-08-24T05:14:15.000003-07:00","version":1}`, //nolint:lll
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parsedJSON, err := parser.Parse(tc.input)
			require.NoError(t, err)

			require.Equal(t, tc.expected, parsedJSON)
		})
	}
}

func TestParserInvalid(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input []byte
	}{
		{name: "empty", input: []byte(``)},
		{name: "open bracket only", input: []byte(`<`)},
		{name: "no number", input: []byte(`<>   `)},
		{name: "unterminated PRI", input: []byte(`<13`)},
		{name: "empty PRI", input: []byte(`<>Feb 16 17:54:19 hello`)},
		{name: "non-digit PRI", input: []byte(`<ab>Feb 16 17:54:19 hello`)},
		{name: "PRI too long", input: []byte(`<1234>Feb 16 17:54:19 hello`)},
		{name: "PRI out of range", input: []byte(`<192>Feb 16 17:54:19 hello`)},
		{name: "PRI out of range 2", input: []byte(`<200>Feb 16 17:54:19 hello`)},
		{name: "PRI out of range 3", input: []byte(`<-500>Feb 16 17:54:19 hello`)},
		{name: "PRI only", input: []byte(`<13>`)},
		{name: "no PRI", input: []byte(`hello world, this is not syslog`)},
		{name: "minimum PRI only", input: []byte(`<0>`)},
		{name: "maximum PRI only", input: []byte(`<191>`)},
		{name: "negative PRI", input: []byte(`<-1>Feb 16 17:54:19 tag[1]: msg`)},
		{name: "leading space in PRI", input: []byte(`< 13>Feb 16 17:54:19 tag[1]: msg`)},
		{name: "trailing space in PRI", input: []byte(`<13 >Feb 16 17:54:19 tag[1]: msg`)},
		{name: "PRI and version only", input: []byte(`<13>1`)},
		{name: "RFC3164 without timestamp", input: []byte(`<13>hello`)},
		{name: "RFC3164 timestamp only", input: []byte(`<13>Feb 16 17:54:19`)},
		{name: "RFC3164 partial timestamp", input: []byte(`<13>Feb 16`)},
		{name: "RFC3164 invalid month", input: []byte(`<13>Foo 16 17:54:19 myapp[1]: msg`)},
		{name: "RFC3164 invalid day", input: []byte(`<13>Feb 32 17:54:19 myapp[1]: msg`)},
		{name: "RFC3164 invalid hour", input: []byte(`<13>Feb 16 25:54:19 myapp[1]: msg`)},
		{name: "RFC5424 version zero", input: []byte(`<13>0 2003-10-11T22:14:15.003Z host app - - - msg`)},
		{name: "RFC5424 unsupported version", input: []byte(`<13>10 2003-10-11T22:14:15.003Z host app - - - msg`)},
		{name: "RFC5424 version too long", input: []byte(`<13>1000 2003-10-11T22:14:15.003Z host app - - - msg`)},
		{name: "RFC5424 truncated after version", input: []byte(`<13>1 `)},
		{name: "RFC5424 truncated after timestamp", input: []byte(`<13>1 2003-10-11T22:14:15.003Z`)},
		{name: "RFC5424 truncated after hostname", input: []byte(`<13>1 2003-10-11T22:14:15.003Z host`)},
		{name: "RFC5424 truncated after app name", input: []byte(`<13>1 2003-10-11T22:14:15.003Z host app`)},
		{name: "RFC5424 truncated after proc ID", input: []byte(`<13>1 2003-10-11T22:14:15.003Z host app - -`)},
		{name: "RFC5424 unterminated structured data", input: []byte(`<13>1 2003-10-11T22:14:15.003Z host app - - [a@1 x="y"`)},
		{name: "RFC5424 unterminated structured data value", input: []byte(`<13>1 2003-10-11T22:14:15.003Z host app - - [a@1 x="y`)},
		{name: "RFC5424 invalid timestamp", input: []byte(`<13>1 notatime host app - - - msg`)},
		{name: "RFC5424 invalid month", input: []byte(`<13>1 2003-13-11T22:14:15.003Z host app - - - msg`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parser.Parse(tc.input)
			require.Error(t, err)
		})
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{
		``,
		`<`,
		`<>`,
		`<>   `,
		`<13>`,
		`<13>1`,
		`<13>1 `,
		`<13>hello`,
		`<6>Mar  3 12:55:18 Hello, syslogd!`,
		`<6>Mar  3 12:55:18 syslogd_test[834097]: Hello, syslogd!`,
		`<4>Feb 16 17:54:19 hostname kata[2569]: msg`,
		`<165>1 2003-10-11T22:14:15.003Z mymachine.example.com evntslog - ID47 [exampleSDID@32473 iut="3"] msg`,
	} {
		f.Add([]byte(s))
	}

	f.Fuzz(func(t *testing.T, b []byte) {
		parser.Parse(b) //nolint:errcheck
	})
}
