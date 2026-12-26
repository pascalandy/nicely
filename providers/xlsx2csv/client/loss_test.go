package client

import (
	"strconv"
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
