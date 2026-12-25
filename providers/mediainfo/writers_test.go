package mediainfo

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/mediainfo/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestCompetingWriter lets another program take the output while mediainfo runs.
func TestCompetingWriter(t *testing.T) {
	input := writeFile(t, filepath.Join(t.TempDir(), "a.avi"), "x")
	for _, tc := range []struct {
		old   string
		flags flags
		want  contract.Verdict
	}{
		{"", nil, refusal(contract.ConfirmationRequired)},
		{"", flags{"force": "true"}, contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}},
		{"old", flags{"force": "true"}, contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}},
	} {
		dir := t.TempDir()
		if tc.old != "" {
			writeFile(t, dir+"/x", tc.old)
		}
		tool(t, `case "$all" in *JSON*) ;; *) echo other > '`+dir+`/new'; /bin/mv '`+dir+`/new' '`+dir+`/x';; esac`)
		if v, _ := run(t, newCall(t, "report", tc.flags, input, dir+"/x")); v != tc.want {
			t.Errorf("%q: %+v", tc.old, v)
		}
		if raw, _ := os.ReadFile(dir + "/x"); string(raw) != "other\n" || names(t, dir) != "x" {
			t.Errorf("%q: the other writer lost its file: %q %s", tc.old, raw, names(t, dir))
		}
	}
}

// TestLateWriter lets another program write into the output during the first call on the input, before the publication starts.
func TestLateWriter(t *testing.T) {
	input := writeFile(t, filepath.Join(t.TempDir(), "a.avi"), "x")
	conflict := contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}
	for _, verb := range []string{"report", "graph", "trace", "cover"} {
		for _, old := range []string{"", "old"} {
			dir := t.TempDir()
			if old != "" {
				writeFile(t, dir+"/x", old)
			}
			tool(t, `case "$all" in *JSON*) echo other > '`+dir+`/x';; esac`)
			v, _ := run(t, newCall(t, verb, flags{"force": "true"}, input, dir+"/x"))
			if raw, _ := os.ReadFile(dir + "/x"); v != conflict || string(raw) != "other\n" || names(t, dir) != "x" {
				t.Errorf("%s over %q: %+v %q", verb, old, v, raw)
			}
		}
	}
}
