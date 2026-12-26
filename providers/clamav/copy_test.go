package clamav

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/clamav/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestCopy(t *testing.T) {
	dir := t.TempDir()
	bad := write(t, filepath.Join(dir, "bad.txt"), "bad")
	output := filepath.Join(dir, "out")
	copies := `[ -n "$copy" ] && printf '%s' "$CONTENT" > "$copy/bad.txt"; ` + infected
	fake(t, copies)
	t.Setenv("CONTENT", "bad")
	if out := run(t, "clamav copy", map[string]string{"dry-run": "true"}, bad, output); len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
	if _, err := os.Lstat(output); err == nil {
		t.Fatal("the dry run wrote the output")
	}
	if out := run(t, "clamav copy", nil, bad, output); len(out.Errors) != 0 || out.Data.(fields)["bytes_written"] != int64(3) {
		t.Fatalf("%+v", out)
	}
	if got, err := os.ReadFile(output); err != nil || string(got) != "bad" {
		t.Fatalf("%q %v", got, err)
	}
	// A cut copy, or none, never replaces the output.
	for name, body := range map[string]string{"cut": copies, "none": infected} {
		fake(t, body)
		t.Setenv("CONTENT", "ba")
		if v := registry(t).Decide(run(t, "clamav copy", map[string]string{"force": "true"}, bad, output)); v.Lead != contract.Runtime {
			t.Errorf("%s: got %+v", name, v)
		}
		if got, _ := os.ReadFile(output); string(got) != "bad" {
			t.Errorf("%s: output is %q", name, got)
		}
	}
}

// TestCompetingWriter lets another program take the output during the scan.
func TestCompetingWriter(t *testing.T) {
	bad := write(t, filepath.Join(t.TempDir(), "bad.txt"), "bad")
	for _, tc := range []struct {
		old, force string
		want       contract.Verdict
	}{
		{"", "true", contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}},
		{"old", "true", contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}},
		{"", "false", contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}},
	} {
		dir := t.TempDir()
		output := filepath.Join(dir, "out")
		if tc.old != "" {
			write(t, output, tc.old)
		}
		fake(t, `printf bad > "$copy/bad.txt"; echo other > '`+dir+`/new'; /bin/mv '`+dir+`/new' '`+output+`'; `+infected)
		if v := registry(t).Decide(run(t, "clamav copy", map[string]string{"force": tc.force}, bad, output)); v != tc.want {
			t.Errorf("%q force=%s: got %+v", tc.old, tc.force, v)
		}
		if got, err := os.ReadFile(output); err != nil || string(got) != "other\n" {
			t.Errorf("%q force=%s: the other writer lost its file: %q", tc.old, tc.force, got)
		}
	}
}

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	bad := write(t, filepath.Join(dir, "bad.txt"), "bad")
	marker := filepath.Join(dir, "started")
	fake(t, ": > '"+marker+"'; exec /bin/sleep 10")
	printer := testPrinter(t)
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		_ = os.Remove(marker)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{bad}},
			func(ctx context.Context) contract.Outcome {
				return handleCopy(ctx, provider.Call{Path: "clamav copy", Args: []string{bad, filepath.Join(dir, "out")}, JSON: true, Printer: printer})
			})
	}
}
