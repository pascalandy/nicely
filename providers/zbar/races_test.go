package zbar

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/zbar/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// TestCompetingWriter lets another program take the output during the read.
func TestCompetingWriter(t *testing.T) {
	image := write(t, filepath.Join(t.TempDir(), "code.png"), png)
	for _, tc := range []struct {
		old, force string
		want       contract.Verdict
	}{
		{"", "true", contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}},
		{"old", "true", contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}},
		{"", "false", contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}},
	} {
		dir := t.TempDir()
		output := filepath.Join(dir, "out.bin")
		if tc.old != "" {
			write(t, output, tc.old)
		}
		fake(t, "echo other > '"+dir+"/new'; /bin/mv '"+dir+"/new' '"+output+"'; "+says(oneCode), "printf hello")
		call := provider.Call{Path: "zbar extract", Args: []string{image, output}, Flags: map[string]string{"force": tc.force}, JSON: true, Printer: testPrinter(t)}
		if v := registry(t).Decide(handleExtract(t.Context(), call)); v != tc.want {
			t.Errorf("%q force=%s: got %+v", tc.old, tc.force, v)
		}
		entries, err := os.ReadDir(dir)
		if got, _ := os.ReadFile(output); err != nil || string(got) != "other\n" || len(entries) != 1 {
			t.Errorf("%q force=%s: the other writer lost its file: %q %v", tc.old, tc.force, got, entries)
		}
	}
}
