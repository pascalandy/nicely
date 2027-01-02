package dateutils

import (
	"testing"

	"github.com/pascalandy/nicely/providers/dateutils/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestZonedBounds(t *testing.T) {
	for _, tc := range []struct{ date, duration string }{
		{"2036-12-31T00:00:00", "24h"},
		{"2036-12-31T00:00:00", "12h12h"},
		{"2036-12-31T23:59:59", "1s"},
		{"2036-12-31T23:00:00", "30m1800s-1h"},
		{"1971-01-01T00:00:00", "-24h"},
		{"1971-01-01T00:00:00", "-12h12h"},
		{"1971-01-01T00:30:00", "-15m901s"},
	} {
		t.Run(tc.date+tc.duration, func(t *testing.T) {
			fake(t, "0.4.11", `if [ -n "$probe" ]; then echo_lines; else echo 2000-01-01T00:00:00; fi`)
			out := run(t, "add", []string{tc.date, tc.duration}, map[string]string{"zone": "UTC"})
			if v := registry(t).Decide(out); v.Lead != client.CodeOutOfRange || v.Exit != contract.ExitUsage {
				t.Fatalf("got %+v", v)
			}
		})
	}
}

func TestZonedMonthEnd(t *testing.T) {
	fake(t, "0.4.11", `if [ -n "$probe" ]; then echo_lines; else echo 2036-12-31T12:00:00; fi`)
	out := run(t, "add", []string{"2036-01-31T12:00:00", "1mo306d"}, map[string]string{"zone": "UTC"})
	if got := answer(t, out)["result"]; got != "2036-12-31T12:00:00" {
		t.Fatal(got)
	}
}

func TestSkippedZone(t *testing.T) {
	for _, flag := range []string{"zone", "from-zone"} {
		t.Run(flag, func(t *testing.T) {
			fake(t, "0.4.11", "echo 'cannot find zone specified in --"+flag+": No/Where' >&2; exit 1")
			out := run(t, "add-list", []string{write(t, "bad\n"), "1d"}, map[string]string{"skip-invalid": "true", flag: "No/Where"})
			if v := registry(t).Decide(out); v.Lead != client.CodeUnknownZone || v.Exit != contract.ExitUsage {
				t.Fatalf("got %+v", v)
			}
		})
	}
}

func TestBusinessBounds(t *testing.T) {
	for _, tc := range []struct {
		date, duration string
		valid          bool
	}{
		{"2036-12-26T12:00:00", "4b", false},
		{"1971-01-04T12:00:00", "-2b", false},
		{"2036-12-28T12:00:00", "3b", true},
		{"1971-01-03T12:00:00", "-1b", true},
		{"2036-12-25T12:00:00", "1b1b1b1b1b", false},
	} {
		t.Run(tc.date+tc.duration, func(t *testing.T) {
			fake(t, "0.4.11", `if [ -n "$probe" ]; then echo_lines; else echo 2036-12-31T12:00:00; fi`)
			out := run(t, "add", []string{tc.date, tc.duration}, map[string]string{"zone": "UTC"})
			if tc.valid {
				answer(t, out)
			} else if v := registry(t).Decide(out); v.Lead != client.CodeOutOfRange || v.Exit != contract.ExitUsage {
				t.Fatalf("got %+v", v)
			}
		})
	}
}

func TestConvertedBounds(t *testing.T) {
	for _, tc := range []struct{ date, result, zone string }{
		{"2036-12-31T22:00:00", "2037-01-01T08:00:00", "Asia/Tokyo"},
		{"1971-01-01T01:00:00", "1970-12-31T21:00:00", "America/Toronto"},
	} {
		for _, format := range []string{"", "%H"} {
			t.Run(tc.zone+format, func(t *testing.T) {
				fake(t, "0.4.11", `if [ -n "$probe" ]; then echo_lines; else echo `+tc.result+`; fi`)
				flags := map[string]string{"zone": tc.zone}
				if format != "" {
					flags["format"] = format
				}
				out := run(t, "add", []string{tc.date, "1h"}, flags)
				if v := registry(t).Decide(out); v.Lead != client.CodeOutOfRange || v.Exit != contract.ExitUsage {
					t.Fatalf("got %+v", v)
				}
			})
		}
	}
}

func TestFromZoneBounds(t *testing.T) {
	for _, tc := range []struct{ local, utc, duration, zone string }{
		{"2036-12-31T18:00:00", "2036-12-31T23:00:00", "1h", "America/Toronto"},
		{"1971-01-01T09:00:00", "1971-01-01T00:00:00", "-1h", "Asia/Tokyo"},
	} {
		t.Run(tc.zone, func(t *testing.T) {
			fake(t, "0.4.11", `case "$*" in *--from-zone=*) echo `+tc.utc+`;; *) echo_lines;; esac`)
			out := run(t, "add", []string{tc.local, tc.duration}, map[string]string{"from-zone": tc.zone})
			if v := registry(t).Decide(out); v.Lead != client.CodeOutOfRange || v.Exit != contract.ExitUsage {
				t.Fatalf("got %+v", v)
			}
		})
	}
}

func TestTextIgnoresClockAtBounds(t *testing.T) {
	for _, tc := range []struct{ date, duration string }{
		{"4094-12-31", "-8784h+366d"},
		{"1602-01-01", "8784h-366d"},
	} {
		t.Run(tc.date, func(t *testing.T) {
			fake(t, "0.4.11", "echo "+tc.date)
			out := run(t, "add-text", []string{write(t, tc.date), tc.duration}, nil)
			if v := registry(t).Decide(out); v.Lead != client.CodeOutOfRange || v.Exit != contract.ExitUsage {
				t.Fatalf("got %+v", v)
			}
		})
	}
}

func TestRealSecondBounds(t *testing.T) {
	for _, tc := range []struct{ date, count, result string }{
		{"2016-12-31T23:59:59", "631152001", "2036-12-31T23:59:59"},
		{"2017-01-01T00:00:00", "-1451692801", "1971-01-01T00:00:26"},
	} {
		t.Run(tc.date, func(t *testing.T) {
			fake(t, "0.4.11", `if [ -n "$probe" ]; then echo_lines; else echo `+tc.result+`; fi`)
			flags := map[string]string{"zone": "UTC"}
			ordinary := run(t, "add", []string{tc.date, tc.count + "s"}, flags)
			if v := registry(t).Decide(ordinary); v.Lead != client.CodeOutOfRange || v.Exit != contract.ExitUsage {
				t.Fatalf("ordinary seconds got %+v", v)
			}
			out := run(t, "add", []string{tc.date, tc.count + "rs"}, flags)
			if got := answer(t, out)["result"]; got != tc.result {
				t.Fatal(got)
			}
		})
	}
}

func TestFinalLeapInZone(t *testing.T) {
	const tool = `case "$*" in
	*--zone=America/Toronto*"+0d") echo 2016-12-31T18:59:59-05:00;;
	*+0d) echo_lines;;
	"-- 2016-12-31T23:59:59 +1rs") echo 2016-12-31T23:59:60;;
	"-- 2016-12-31T23:59:59 +2rs") echo 2017-01-01T00:00:00;;
	*) echo 2016-12-31T19:00:00;;
	esac`
	fake(t, "0.4.11", tool)
	out := run(t, "add-durations", []string{"2016-12-31T23:59:59", write(t, "1s\n1rs\n2rs\n")}, map[string]string{"zone": "America/Toronto"})
	items := answer(t, out)["items"].([]fields)
	for i, want := range []string{"2016-12-31T19:00:00", "2016-12-31T18:59:60", "2016-12-31T19:00:00"} {
		if got := items[i]["result"]; got != want {
			t.Fatalf("line %d got %v, want %s", i+1, got, want)
		}
	}
}

func TestUnrepresentableLeap(t *testing.T) {
	fake(t, "0.4.11", `case "$*" in
	*+0d) echo_lines;;
	"-- 2016-12-31T23:59:59 +1rs") echo 2016-12-31T23:59:60;;
	"-- 2016-12-31T23:59:58 +1rs") echo 2016-12-31T23:59:59;;
	*) echo 2017-01-01T09:00:00;;
	esac`)
	out := run(t, "add-list", []string{write(t, "2016-12-31T23:59:58\n2016-12-31T23:59:59\n"), "1rs"}, map[string]string{"zone": "Asia/Tokyo"})
	if v := registry(t).Decide(out); v.Lead != contract.Runtime || out.Data != nil {
		t.Fatalf("got %+v", out)
	}
}

func TestLeapInput(t *testing.T) {
	const stamp = "2016-12-31T23:59:60"
	fake(t, "0.4.11", `case "$*" in
	*--empty-mode*) echo 2016-12-31T23:59:60;;
	*--zone=America/Toronto*"23:59:59 +0d") echo 2016-12-31T18:59:59-05:00;;
	"-- 2016-12-31T23:59:60 +0rs"|"-- 2016-12-31T23:59:60 +0d") echo 2016-12-31T23:59:60;;
	"-- 2016-12-31T23:59:60 -1rs") echo 2016-12-31T23:59:59;;
	"-- 2016-12-31T23:59:60 +1rs") echo 2017-01-01T00:00:00;;
	*--zone=America/Toronto*"-1rs") echo 2016-12-31T18:59:59;;
	*) echo 2016-12-31T19:00:00;;
	esac`)
	flags := map[string]string{"zone": "America/Toronto"}
	path := write(t, "0rs\n1rs\n0d\n-1rs\n")
	out := run(t, "add-durations", []string{stamp, path}, flags, "%FT%T")
	items := answer(t, out)["items"].([]fields)
	for i, want := range []string{"2016-12-31T18:59:60", "2016-12-31T19:00:00", "2016-12-31T18:59:60", "2016-12-31T18:59:59"} {
		if got := items[i]["result"]; got != want {
			t.Fatalf("line %d got %v, want %s", i+1, got, want)
		}
	}
	out = run(t, "add", []string{stamp, "0d"}, flags)
	if v := registry(t).Decide(out); v.Lead != client.CodeInvalidDate {
		t.Fatalf("default input got %+v", v)
	}
}

func TestLeapLostInSourceZone(t *testing.T) {
	fake(t, "0.4.11", `case "$*" in
	*--from-zone=*) echo 2017-01-01T00:00:00;;
	*) echo 2016-12-31T18:59:59; echo 2016-12-31T18:59:60;;
	esac`)
	path := write(t, "2016-12-31T18:59:59\n2016-12-31T18:59:60\n")
	out := run(t, "add-list", []string{path, "0d"}, map[string]string{"from-zone": "America/Toronto"}, "%FT%T")
	if v := registry(t).Decide(out); v.Lead != client.CodeInvalidDate || out.Data != nil {
		t.Fatalf("got %+v", out)
	}
}

func TestLeapWrap(t *testing.T) {
	const tool = `case "$*" in
	*--empty-mode*) echo 2016-12-31T23:59:60;;
	*) echo 4012-12-31T23:59:60;;
	esac`
	for _, duration := range []string{
		"-2100y", "-25200mo", "-120000w", "-800000d", "-600000b", "-19000000h", "-999999999m",
		"2100y", "25200mo", "120000w", "800000d", "600000b", "19000000h", "999999999m+999999999m",
		"-414y-366d+366d", "2078y1d-1d",
	} {
		t.Run(duration, func(t *testing.T) {
			fake(t, "0.4.11", tool)
			out := run(t, "add", []string{"2016-12-31T23:59:60", duration}, nil, "%FT%T")
			if v := registry(t).Decide(out); v.Lead != client.CodeOutOfRange || v.Exit != contract.ExitUsage {
				t.Fatalf("got %+v", v)
			}
		})
	}
}
