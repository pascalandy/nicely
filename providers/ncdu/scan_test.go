package ncdu

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/ncdu/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// TestScanFailures covers what only a scan can find, after a dry run that passes.
func TestScanFailures(t *testing.T) {
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for _, tc := range []struct {
		name, script string
		want         contract.Verdict
	}{
		{"folder vanished", fails("Error opening directory: No such file or directory."), own(client.CodePathNotFound)},
		{"folder closed", fails("Error opening directory: Access denied."), own(client.CodePermissionDenied)},
		{"long pattern", fails("Error reading excludes from x: StreamTooLong."), usage()},
		{"unknown failure", fails("boom"), failed},
		{"no output with exit 0", "exit 0", failed},
		{"truncated output with exit 0", reads(prints(strings.TrimSuffix(plain, "]"))), failed},
		{"stage refused", `case "$*" in *" -f "*) ` + fails("Error importing file on line 1:1: x") + `;; esac` + "\n" + prints(plain), failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.script)
			dir := t.TempDir()
			kept := write(t, filepath.Join(dir, "kept.json"), "kept")
			call := provider.Call{Path: "ncdu export", Args: []string{dir, kept}, Flags: map[string]string{"force": "true"}, Printer: testPrinter(t), JSON: true}
			if got := registry(t).Decide(handleExport(t.Context(), call)); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			onlyFile(t, kept, "kept")
		})
	}
}

// onlyFile checks that a folder holds one file with this text.
func onlyFile(t *testing.T, path, want string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || len(entries) != 1 || string(got) != want {
		t.Fatalf("got %q among %v, %v, want %q alone", got, entries, err, want)
	}
}
