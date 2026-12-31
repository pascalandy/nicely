package hledger

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/pascalandy/nicely/providers/hledger/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

type stdinProbe struct{ read atomic.Bool }

func (probe *stdinProbe) Read([]byte) (int, error) {
	probe.read.Store(true)
	return 0, io.EOF
}

func TestInteractiveDryRunOccupied(t *testing.T) {
	var stdin stdinProbe
	t.Cleanup(func() {
		if stdin.read.Load() {
			t.Error("stdin must not be read during --dry-run")
		}
	})
	main := write(t, "main.journal", "; base\n")
	src := write(t, "data.journal", "; new\n")
	kept := write(t, "kept.journal", "old\n")
	printer := testPrinter(t)
	cases := []struct {
		name   string
		path   string
		args   []string
		script string
	}{
		{"import", "hledger import", []string{main, src, kept}, appendEntry},
		{"catchup", "hledger catchup", []string{src, kept}, `for arg do case "$arg" in */data.journal) echo 2024-01-01 > "${arg%/*}/.latest.data.journal";; esac; done`},
	}
	for _, tc := range cases {
		fake(t, tc.script)
		for _, jsonMode := range []bool{false, true} {
			var buf bytes.Buffer
			call := provider.Call{
				Path:    tc.path,
				Args:    tc.args,
				Flags:   map[string]string{"dry-run": "true"},
				Mode:    contract.Interactive,
				JSON:    jsonMode,
				Stdin:   &stdin,
				Stdout:  &buf,
				Printer: printer,
			}
			v := registry(t).Decide(handle(t.Context(), call))
			if v.Lead != contract.ConfirmationRequired || v.Exit != 2 {
				t.Fatalf("%s json=%v: got %+v, want CONFIRMATION_REQUIRED/2", tc.name, jsonMode, v)
			}
			if jsonMode && buf.Len() != 0 {
				t.Fatalf("%s json mode wrote stdout: %q", tc.name, buf.String())
			}
			if got, err := os.ReadFile(kept); err != nil || string(got) != "old\n" {
				t.Fatalf("%s modified kept file: %q %v", tc.name, got, err)
			}
		}
		for _, jsonMode := range []bool{false, true} {
			var buf bytes.Buffer
			call := provider.Call{
				Path:    tc.path,
				Args:    tc.args,
				Flags:   map[string]string{"dry-run": "true", "force": "true"},
				Mode:    contract.Interactive,
				JSON:    jsonMode,
				Stdin:   &stdin,
				Stdout:  &buf,
				Printer: printer,
			}
			out := handle(t.Context(), call)
			if v := registry(t).Decide(out); v.Exit != 0 {
				t.Fatalf("%s --dry-run --force json=%v: got %+v", tc.name, jsonMode, v)
			}
			data, ok := out.Data.(fields)
			if !ok || data["dry_run"] != true || data["overwrite"] != true {
				t.Fatalf("%s unexpected dry-run data: %#v", tc.name, out.Data)
			}
			checks, ok := data["pending_checks"].([]provider.PendingCheck)
			if !ok || len(checks) == 0 || checks[0].ID != "publication.rename" {
				t.Fatalf("%s unexpected pending_checks: %#v", tc.name, data["pending_checks"])
			}
			if jsonMode && buf.Len() != 0 {
				t.Fatalf("%s json mode wrote stdout: %q", tc.name, buf.String())
			}
			if !jsonMode && buf.Len() == 0 {
				t.Fatalf("%s plain mode wrote empty stdout", tc.name)
			}
			if got, err := os.ReadFile(kept); err != nil || string(got) != "old\n" {
				t.Fatalf("%s --dry-run --force modified kept file: %q %v", tc.name, got, err)
			}
		}
	}
}

func TestInvalidInputBeforeOccupied(t *testing.T) {
	main := write(t, "main.journal", "; base\n")
	kept := write(t, "kept.journal", "old\n")
	missing := filepath.Join(t.TempDir(), "missing.journal")
	inc := write(t, "inc.journal", "include other.journal\n")
	badUTF8 := write(t, "badutf8.journal", string([]byte{0xff, '\n'}))
	fake(t, "exit 0")
	printer := testPrinter(t)
	invalid := contract.Verdict{Lead: client.Invalid, Exit: 2}
	for _, bad := range []string{missing, inc, badUTF8} {
		for _, call := range []provider.Call{
			{Path: "hledger import", Args: []string{main, bad, kept}, Printer: printer},
			{Path: "hledger import", Args: []string{bad, main, kept}, Printer: printer},
			{Path: "hledger catchup", Args: []string{bad, kept}, Printer: printer},
		} {
			assertVerdict(t, call, invalid)
			if got, err := os.ReadFile(kept); err != nil || string(got) != "old\n" {
				t.Fatalf("kept file modified: %q %v", got, err)
			}
		}
	}
}
