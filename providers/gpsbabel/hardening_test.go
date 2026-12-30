package gpsbabel

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/providers/gpsbabel/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestMalformedCoordinates proves that NaN, Inf, and out-of-range coordinates from gpsbabel fail with RUNTIME.
func TestMalformedCoordinates(t *testing.T) {
	for name, tc := range map[string]struct{ command, body string }{
		"gpx nan lat":    {"show w.gpx", `printf '%s<wpt lat="NaN" lon="-73"/></gpx>' '` + head + `' > "$out"; exit 0`},
		"gpx inf lon":    {"show w.gpx", `printf '%s<wpt lat="45" lon="Inf"/></gpx>' '` + head + `' > "$out"; exit 0`},
		"gpx nan ele":    {"show w.gpx", `printf '%s<wpt lat="45" lon="-73"><ele>NaN</ele></wpt></gpx>' '` + head + `' > "$out"; exit 0`},
		"gpx -inf ele":   {"convert w.gpx new.gpx", `printf '%s<wpt lat="45" lon="-73"><ele>-Inf</ele></wpt></gpx>' '` + head + `' > "$out"; exit 0`},
		"gpx lat > 90":   {"show w.gpx", `printf '%s<wpt lat="91" lon="-73"/></gpx>' '` + head + `' > "$out"; exit 0`},
		"gpx lon < -180": {"convert w.gpx new.gpx", `printf '%s<wpt lat="45" lon="-181"/></gpx>' '` + head + `' > "$out"; exit 0`},
		"kml nan":        {"last-position log.nmea new.kml", `[ "$kind" = kml ] && { printf '<kml><coordinates>NaN,45</coordinates></kml>' > "$out"; exit 1; }`},
		"kml inf":        {"last-position log.nmea new.kml", `[ "$kind" = kml ] && { printf '<kml><coordinates>-73,+Inf</coordinates></kml>' > "$out"; exit 1; }`},
		"kml lat > 90":   {"last-position log.nmea new.kml", `[ "$kind" = kml ] && { printf '<kml><coordinates>-73,95</coordinates></kml>' > "$out"; exit 1; }`},
		"kml lon > 180":  {"last-position log.nmea new.kml", `[ "$kind" = kml ] && { printf '<kml><coordinates>185,45</coordinates></kml>' > "$out"; exit 1; }`},
	} {
		t.Run(name, func(t *testing.T) {
			dir := folder(t)
			before := snapshot(t, dir)
			fake(t, "1.10.0", tc.body)
			if v := registry(t).Decide(run(t, call(t, tc.command, nil))); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
				t.Fatalf("got %+v", v)
			}
			if !maps.Equal(before, snapshot(t, dir)) {
				t.Error("a file changed")
			}
		})
	}
}

// TestStderrWithExitZero proves that stderr notes on exit 0 populate messages and message_count.
func TestStderrWithExitZero(t *testing.T) {
	const warn = `echo 'gpx: skipped unknown tag' >&2; echo 'gpx: normalized track' >&2`
	want := []string{"gpx: skipped unknown tag", "gpx: normalized track"}
	for _, tc := range []struct {
		name, command string
		flags         flags
	}{
		{"convert", "convert w.gpx new.gpx", nil},
		{"show", "show w.gpx", flags{"limit": "1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder(t)
			fake(t, "1.10.0", warn)
			out := run(t, call(t, tc.command, tc.flags))
			if len(out.Errors) != 0 {
				t.Fatalf("unexpected errors: %+v", out.Errors)
			}
			data := out.Data.(fields)
			msgs, ok := data["messages"].([]string)
			if !ok || !slices.Equal(msgs, want) {
				t.Fatalf("messages = %#v, want %#v", data["messages"], want)
			}
			if count := data["message_count"]; count != len(want) {
				t.Fatalf("message_count = %v, want %d", count, len(want))
			}
		})
	}
}

// TestStdoutDiscipline checks silent stdout on human refusals and clean JSON-only output under --json.
func TestStdoutDiscipline(t *testing.T) {
	for _, tc := range []struct {
		name, command, body string
		flags               flags
		want                contract.Code
	}{
		{"convert occupied", "convert w.gpx kept.gpx", "", nil, contract.ConfirmationRequired},
		{"merge occupied", "merge kept.gpx w.gpx t.gpx", "", nil, contract.ConfirmationRequired},
		{"filter occupied", "filter w.gpx kept.gpx", "", flags{"step": "swap"}, contract.ConfirmationRequired},
		{"tag-photo occupied", "tag-photo p.jpg w.gpx kept.gpx", tag, nil, contract.ConfirmationRequired},
		{"last-position occupied", "last-position log.nmea kept.gpx", last, nil, contract.ConfirmationRequired},
		{"show invalid", "show bad.gpx", "", nil, client.CodeInvalidInput},
	} {
		t.Run("human refusal "+tc.name, func(t *testing.T) {
			folder(t)
			fake(t, "1.10.0", tc.body)
			var stdout bytes.Buffer
			c := call(t, tc.command, tc.flags)
			c.JSON, c.Stdout = false, &stdout
			if v := registry(t).Decide(run(t, c)); v.Lead != tc.want || v.Exit != contract.ExitUsage {
				t.Fatalf("got %+v, want %s", v, tc.want)
			}
			if stdout.Len() != 0 {
				t.Errorf("human refusal wrote to stdout: %q", stdout.String())
			}
		})
	}

	for _, tc := range calls {
		t.Run("json clean "+tc.command, func(t *testing.T) {
			folder(t)
			fake(t, "1.10.0", tc.body)
			var stdout bytes.Buffer
			c := call(t, tc.command, tc.flags)
			c.JSON, c.Stdout = true, &stdout
			out := run(t, c)
			if len(out.Errors) != 0 {
				t.Fatalf("unexpected errors: %+v", out.Errors)
			}
			if stdout.Len() != 0 {
				t.Errorf("json mode leaked human text to stdout: %q", stdout.String())
			}
			raw, err := json.Marshal(out.Data)
			if err != nil {
				t.Fatalf("json.Marshal(Data): %v", err)
			}
			var decoded map[string]any
			if err := json.Unmarshal(raw, &decoded); err != nil {
				t.Fatalf("json.Unmarshal: %v", err)
			}
		})
	}
}
