package live

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestFragmentedEvents(t *testing.T) {
	const a, b = "TestDistill/init", "TestDistill/read"
	output := func(test, s string) event { return event{Action: "output", Test: test, Output: s} }
	line := func(id string) string {
		raw, err := json.Marshal(observation{Job: "git", ID: id, AuditSHA256: hash([]byte(id))})
		must(t, err)
		return "DISTILL_OBSERVATION " + string(raw) + "\n"
	}
	// test2json backs up to the start of a rune crossing byte 1024.
	id := strings.Repeat("x", 1023-strings.Index(line("é"), "é")) + "é"
	long := line(id)
	short := line("read")
	for _, tc := range []struct {
		name  string
		parts []event
		valid bool
	}{
		{"long", []event{output(a, long[:1023]), output(a, long[1023:]), output(b, short)}, true},
		{"interleaved", []event{output(a, long[:1023]), output(b, short[:10]), output(a, long[1023:]), output(b, short[10:])}, true},
		{"marker", []event{output(a, long[:10]), output(a, long[10:]), output(b, short)}, true},
		{"unterminated", []event{output(a, strings.TrimSuffix(long, "\n")), output(b, short)}, false},
		{"oversized", []event{output(a, strings.Repeat(" ", 2<<20)), output(a, strings.Repeat(" ", 2<<20)), output(a, long), output(b, short)}, false},
		{"invalid", []event{output(a, "DISTILL_OBSER"), output(a, "VATION {\n"), output(b, short)}, false},
		{"cached", []event{output(a, long), output("", "ok (ca"), output(b, short), output("", "ched)\n")}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			for _, e := range []event{{Action: "start"}, {Action: "run", Test: "TestDistill"}, {Action: "run", Test: a}, {Action: "run", Test: b}} {
				must(t, enc.Encode(e))
			}
			for _, e := range tc.parts {
				must(t, enc.Encode(e))
			}
			for _, name := range []string{a, b, "TestDistill", ""} {
				must(t, enc.Encode(event{Action: "pass", Test: name}))
			}
			got, err := readEvents(&buf)
			if !tc.valid {
				if err == nil || len(got) != 0 {
					t.Fatal("credited invalid stream")
				}
				return
			}
			must(t, err)
			if len(got[a]) != 1 || got[a][0].ID != id || len(got[b]) != 1 || got[b][0].ID != "read" {
				t.Fatal("lost or misattributed observation")
			}
		})
	}
}
