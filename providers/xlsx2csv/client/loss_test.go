package client

import (
	"strconv"
	"strings"
	"testing"
)

func TestOrdinaryRows(t *testing.T) {
	var loss Losses
	for i := range 40000 {
		row := strconv.Itoa(i + 1)
		number := strconv.Itoa(i)
		half := strconv.FormatFloat(float64(i)*1.5, 'f', -1, 64)
		loss.compare(nil, "Data", cellCheck{ref: "A" + row, value: number}, number)
		loss.compare(nil, "Data", cellCheck{ref: "B" + row, value: half}, strconv.FormatFloat(float64(i)*1.5, 'f', 2, 64))
		loss.compare(nil, "Data", cellCheck{ref: "C" + row, value: "46023", style: "date"}, "2026-01-01")
	}
	if len(loss.Examples) != 0 {
		t.Fatal(loss)
	}
}

func TestLossReferences(t *testing.T) {
	var loss Losses
	for _, tc := range []struct{ ref, raw, formatted, kind, style string }{
		{"A5", "1e-7", "0", "n", ""},
		{"A8", "0.123456789012", "0.123457", "n", ""},
		{"B1", "1.253472222222222", "06:05", "n", "duration"},
		{"C3", "", "", "uncached", ""},
		{"D2", "0.125", "12.50%", "n", ""},
	} {
		loss.compare(nil, "Test", cellCheck{ref: tc.ref, value: tc.raw, kind: tc.kind, style: tc.style}, tc.formatted)
	}
	if loss.Rounded != 2 || loss.Durations != 1 || loss.Uncached != 1 || loss.Changed != 0 {
		t.Fatal(loss)
	}
	for i, want := range []string{"rounded 'Test'!A5", "rounded 'Test'!A8", "duration 'Test'!B1", "uncached 'Test'!C3"} {
		if loss.Examples[i] != want {
			t.Fatal(loss.Examples)
		}
	}
}

// TestNumberFormats keeps the letters of a colour, a unit or a currency apart from a date.
func TestNumberFormats(t *testing.T) {
	for code, want := range map[string]string{
		"[Red]0.00": "", "[Magenta]0": "", `0 "days"`: "", "0\\d": "", "[$-409]h:mm AM/PM": "date",
		"yyyy": "date", "dd/mm/yyyy hh:mm:ss": "date", "[h]:mm:ss": "duration", "[mm]:ss": "duration",
	} {
		code = strings.ReplaceAll(code, `"`, "&quot;")
		got := readStyles([]byte(`<styleSheet><numFmts><numFmt numFmtId="170" formatCode="` + code + `"/></numFmts><cellXfs><xf numFmtId="170"/></cellXfs></styleSheet>`))
		if len(got) != 1 || got[0] != want {
			t.Errorf("%s: %q", code, got)
		}
	}
}

// TestDurationWithFormats counts a lost day also when the caller chose the format.
func TestDurationWithFormats(t *testing.T) {
	var loss Losses
	loss.compare(options{"date": "%Y", "time": "%H:%M"}, "Test", cellCheck{ref: "B1", value: "1.25", kind: "n", style: "duration"}, "06:00")
	if loss.Durations != 1 {
		t.Fatal(loss)
	}
}
