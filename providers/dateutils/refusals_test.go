package dateutils

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/dateutils/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestRefusals(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	list := write(t, "2026-01-31\n")
	locked := write(t, "2026-01-31\n")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	usage, failed := contract.ExitUsage, contract.ExitRuntime
	type flags = map[string]string
	const echo, day, clock = "echo_lines", "2026-01-31", "2026-01-31T10:00:00"
	for _, tc := range []struct {
		name, path string
		args       []string
		flags      flags
		formats    []string
		body       string
		want       contract.Code
		exit       contract.ExitCode
	}{
		{"missing file", "add-list", []string{list + ".none", "1d"}, nil, nil, echo, client.CodeFileNotFound, usage},
		{"missing parent", "add-text", []string{filepath.Dir(list) + "/none/../input.txt", "1d"}, nil, nil, echo, client.CodeFileNotFound, usage},
		{"locked file", "add-durations", []string{day, locked}, nil, nil, echo, client.CodePermissionDenied, usage},
		{"folder", "add-list", []string{filepath.Dir(list), "1d"}, nil, nil, echo, contract.UsageInvalid, usage},
		{"empty file", "add-text", []string{write(t, ""), "1d"}, nil, nil, echo, client.CodeInvalidText, usage},
		{"NUL byte", "add-text", []string{write(t, "a\x00b\n"), "1d"}, nil, nil, echo, client.CodeInvalidText, usage},
		{"mark of the client", "add-text", []string{write(t, "a\x02b\n"), "1d"}, nil, nil, echo, client.CodeInvalidText, usage},
		{"loose carriage return", "add-text", []string{write(t, "a\rb\n"), "1d"}, nil, nil, echo, client.CodeInvalidText, usage},
		{"other encoding", "add-list", []string{write(t, "h\xe9\n"), "1d"}, nil, nil, echo, client.CodeInvalidText, usage},
		{"large file", "add-text", []string{write(t, strings.Repeat("a", 1_000_001)), "1d"}, nil, nil, echo, client.CodeInvalidText, usage},
		{"long list", "add-list", []string{write(t, strings.Repeat("x\n", 10_001)), "1d"}, nil, nil, echo, client.CodeInvalidText, usage},
		{"long list with a zone", "add-list", []string{write(t, strings.Repeat("x\n", 1_001)), "1d"}, flags{"zone": "UTC"}, nil, echo, client.CodeInvalidText, usage},
		{"text after a date", "add", []string{day + "x", "1d"}, nil, nil, echo, client.CodeInvalidDate, usage},
		{"minute 61", "add", []string{"2026-01-31T10:61:00", "1d"}, nil, nil, echo, client.CodeInvalidDate, usage},
		{"fraction", "add", []string{clock + ".5", "1h"}, nil, nil, echo, client.CodeInvalidDate, usage},
		{"compact date", "add", []string{"20260131", "1d"}, nil, nil, echo, client.CodeInvalidDate, usage},
		{"empty date", "add", []string{"", "1d"}, nil, nil, echo, client.CodeInvalidDate, usage},
		{"control character", "add", []string{day + "\x01", "1d"}, nil, []string{"%F"}, echo, client.CodeInvalidDate, usage},
		{"date that dateadd cannot read", "add", []string{day, "1d"}, nil, []string{"%d/%m"}, "while read -r l; do echo; done", client.CodeInvalidDate, usage},
		{"day zero", "add", []string{"x", "1d"}, nil, []string{"%d/%m"}, "echo 2026-01-00", client.CodeInvalidDate, usage},
		{"no duration", "add", []string{day}, nil, nil, echo, client.CodeInvalidDuration, usage},
		{"text for a duration", "add", []string{day, "soon"}, nil, nil, echo, client.CodeInvalidDuration, usage},
		{"decimal duration", "add-list", []string{list, "1.5d"}, nil, nil, echo, client.CodeInvalidDuration, usage},
		{"blank line for a duration", "add-durations", []string{day, write(t, "1d\n\n2d\n")}, nil, nil, echo, client.CodeInvalidDuration, usage},
		{"hours on a date", "add", []string{day, "1h"}, nil, nil, echo, client.CodePartMissing, usage},
		{"days on a time", "add", []string{"10:00:00", "1d"}, nil, nil, echo, client.CodePartMissing, usage},
		{"zone on a date", "add", []string{day, "1d"}, flags{"zone": "UTC"}, nil, echo, client.CodePartMissing, usage},
		{"clock format on a date", "add", []string{day, "1d"}, flags{"format": "%H"}, nil, echo, client.CodePartMissing, usage},
		{"seconds of a time", "add", []string{"10:00:00", "1h"}, flags{"format": "%s"}, nil, echo, client.CodePartMissing, usage},
		{"hours on a date of a list", "add-list", []string{list, "1h"}, nil, nil, echo, client.CodePartMissing, usage},
		{"large number", "add", []string{day, "99999999999999999999d"}, nil, nil, echo, client.CodeOutOfRange, usage},
		{"year after the range", "add", []string{day, "2100y"}, nil, nil, echo, client.CodeOutOfRange, usage},
		{"year before the range", "add", []string{"1601-12-31", "1d"}, nil, nil, echo, client.CodeOutOfRange, usage},
		{"step out of the range", "add", []string{day, "2100y-2100y"}, nil, nil, echo, client.CodeOutOfRange, usage},
		{"zone after its table", "add", []string{"2036-12-31T10:00:00", "1d"}, flags{"zone": "UTC"}, nil, echo, client.CodeOutOfRange, usage},
		{"zone before its table", "add", []string{"1970-12-31T10:00:00", "0d"}, flags{"from-zone": "UTC"}, nil, echo, client.CodeOutOfRange, usage},
		{"zone on a time", "add", []string{"10:00:00", "1h"}, flags{"zone": "UTC"}, nil, echo, client.CodePartMissing, usage},
		{"large number of seconds", "add", []string{"@999999999999", "1d"}, nil, nil, echo, client.CodeInvalidDate, usage},
		{"zone as a path", "add", []string{clock, "1h"}, flags{"zone": "/etc/localtime"}, nil, echo, client.CodeUnknownZone, usage},
		{
			"unknown zone", "add",
			[]string{clock, "1h"},
			flags{"zone": "No/Where"},
			nil,
			`[ -n "$probe" ] && { echo_lines; exit 0; }; echo "dadd: Error: cannot find zone specified in --zone: No/Where" >&2; exit 1`, client.CodeUnknownZone, usage,
		},
		{
			"unknown input zone", "add",
			[]string{clock, "1h"},
			flags{"from-zone": "No/Where"},
			nil,
			`[ -n "$probe" ] && { echo_lines; exit 0; }; echo "dadd: Error: cannot find zone specified in --from-zone: No/Where" >&2; exit 1`, client.CodeUnknownZone, usage,
		},
		{"locale with an encoding", "add", []string{day, "1d"}, flags{"locale": "fr_CA.UTF-8", "format": "%A"}, nil, echo, client.CodeUnknownLocale, usage},
		{"unknown English locale", "add", []string{day, "1d"}, flags{"locale": "en_ZZ", "format": "%B"}, nil, echo, client.CodeUnknownLocale, usage},
		{"unknown English input locale", "add", []string{"1 March 2026", "1d"}, flags{"from-locale": "en_ZZ"}, []string{"%d %B %Y"}, echo, client.CodeUnknownLocale, usage},
		{
			"locale that gives English", "add",
			[]string{day, "1d"},
			flags{"locale": "xx_XX", "format": "%A"},
			nil,
			`echo "Sunday January
Thursday February
Saturday March
Wednesday April
Saturday May
Wednesday June
Saturday July
Wednesday August
Sunday September
Wednesday October
Sunday November
Wednesday December"`, client.CodeUnknownLocale, usage,
		},
		{"locale without a name", "add", []string{day, "1d"}, flags{"locale": "fr_CA"}, nil, echo, contract.UsageInvalid, usage},
		{"two locales", "add", []string{day, "1d"}, flags{"locale": "fr_CA", "from-locale": "fr_CA", "format": "%A"}, []string{"%F"}, echo, contract.UsageInvalid, usage},
		{"input locale without a format", "add", []string{day, "1d"}, flags{"from-locale": "fr_CA"}, nil, echo, contract.UsageInvalid, usage},
		{"base without a format", "add", []string{day, "1d"}, flags{"base": day}, nil, echo, contract.UsageInvalid, usage},
		{"base that does not exist", "add", []string{"31/01", "1d"}, flags{"base": "2026-02-30"}, []string{"%d/%m"}, echo, contract.UsageInvalid, usage},
		{"empty flag", "add", []string{day, "1d"}, flags{"zone": ""}, nil, echo, contract.UsageInvalid, usage},
		{"empty input format", "add", []string{day, "1d"}, nil, []string{""}, echo, contract.UsageInvalid, usage},
		{"format without a specifier", "add", []string{day, "1d"}, flags{"format": "foo"}, nil, echo, contract.UsageInvalid, usage},
		{"format that prints zeros", "add", []string{day, "1d"}, flags{"format": "%N"}, nil, echo, contract.UsageInvalid, usage},
		{"format that prints broken bytes", "add", []string{day, "1d"}, flags{"format": "%dB"}, nil, echo, contract.UsageInvalid, usage},
		{"seconds in a zone", "add", []string{clock, "1h"}, flags{"format": "%s", "zone": "UTC"}, nil, echo, contract.UsageInvalid, usage},
		{"Julian day in a zone", "add", []string{clock, "1h"}, flags{"format": "jdn", "zone": "UTC"}, nil, echo, contract.UsageInvalid, usage},
		{"Matlab day in a zone", "add", []string{clock, "1h"}, flags{"format": "mdn", "zone": "UTC"}, nil, echo, contract.UsageInvalid, usage},
		{"seconds from a zone", "add", []string{"0", "1h"}, flags{"from-zone": "UTC"}, []string{"%s"}, echo, contract.UsageInvalid, usage},
		{"input format without a day", "add", []string{"01/2026", "1mo"}, nil, []string{"%m/%Y"}, echo, contract.UsageInvalid, usage},
		{"unmatched failure", "add", []string{day, "1d"}, nil, nil, "echo odd >&2; exit 1", contract.Runtime, failed},
		{"known text with another exit", "add", []string{day, "1d"}, nil, nil, "echo 'cannot find zone specified in --zone' >&2; exit 3", contract.Runtime, failed},
		{"message with exit 0", "add", []string{day, "1d"}, nil, nil, "echo_lines; echo odd >&2", contract.Runtime, failed},
		{"no result", "add", []string{day, "1d"}, nil, nil, `[ -n "$probe" ] && echo_lines; exit 0`, contract.Runtime, failed},
		{"cut result", "add", []string{day, "1d"}, nil, nil, `[ -n "$probe" ] && { echo_lines; exit 0; }; printf 2026`, contract.Runtime, failed},
		{"truncated default result with newline", "add", []string{day, "1d"}, nil, nil, `[ -n "$probe" ] && { echo_lines; exit 0; }; echo 2026-02-`, contract.Runtime, failed},
		{"missing line", "add-list", []string{write(t, day+"\n"+day+"\n"), "1d"}, nil, nil, `[ -n "$probe" ] && { echo_lines; exit 0; }; echo 2026-02-01`, contract.Runtime, failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, "0.4.11", tc.body)
			want := contract.Verdict{Lead: tc.want, Exit: tc.exit}
			if v := registry(t).Decide(run(t, tc.path, tc.args, tc.flags, tc.formats...)); v != want {
				t.Fatalf("got %+v", v)
			}
		})
	}
}
