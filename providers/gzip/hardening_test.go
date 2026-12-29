package gzip

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/spf13/cobra"
)

func executeManifestCLI(t *testing.T, args ...string) error {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	p := testPrinter(t)
	root := &cobra.Command{Use: "ncly", SilenceErrors: true, SilenceUsage: true}
	command.AddGlobalFlags(root, p)
	command.AddManifest(root, p, p, m, func(contract.Command) func(*cobra.Command, []string) error {
		return func(*cobra.Command, []string) error { return nil }
	})
	root.SetArgs(append([]string{"gzip"}, args...))
	return root.Execute()
}

func TestLevelBoundsUsageInvalid(t *testing.T) {
	var messages []string
	for _, tc := range []struct {
		level string
		want  string
	}{
		{"0", "between 1 and 9"},
		{"10", "between 1 and 9"},
		{"fast", "Expected type integer"},
	} {
		err := executeManifestCLI(t, "compress", "in.txt", "out.gz", "--level", tc.level)
		var fail *command.Failure
		if !errors.As(err, &fail) || len(fail.Outcome.Errors) != 1 {
			t.Fatalf("level=%s: expected command failure, got %v", tc.level, err)
		}
		got := fail.Outcome.Errors[0]
		if got.Code != contract.UsageInvalid || !strings.Contains(got.Message, tc.want) {
			t.Fatalf("level=%s: got %+v, want %q", tc.level, got, tc.want)
		}
		messages = append(messages, got.Message)
	}
	if messages[0] == messages[2] || messages[1] == messages[2] {
		t.Fatalf("expected distinct range vs type diagnostics, got %v", messages)
	}
	if err := executeManifestCLI(t, "compress", "in.txt", "out.gz", "--level", "1"); err != nil {
		t.Fatalf("level=1 unexpectedly failed: %v", err)
	}
	if err := executeManifestCLI(t, "compress", "in.txt", "out.gz", "--level", "9"); err != nil {
		t.Fatalf("level=9 unexpectedly failed: %v", err)
	}
}

func TestDecompressDryRunPendingChecks(t *testing.T) {
	installFakeGzip(t, `if [ "$1" = "--version" ]; then echo "gzip 1.15"; exit 0; fi; exit 1`)
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"not":"gzip"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	out := handleDecompress(t.Context(), provider.Call{
		Path:    "gzip decompress",
		Args:    []string{bad, filepath.Join(dir, "out.txt")},
		Flags:   map[string]string{"dry-run": "true"},
		JSON:    true,
		Printer: testPrinter(t),
	})
	if len(out.Errors) != 0 {
		t.Fatalf("unexpected dry-run errors: %+v", out.Errors)
	}
	data, ok := out.Data.(fields)
	if !ok {
		t.Fatalf("unexpected data type: %T", out.Data)
	}
	checks, ok := data["pending_checks"].([]provider.PendingCheck)
	if !ok {
		t.Fatalf("unexpected pending_checks type: %T", data["pending_checks"])
	}
	found := false
	for _, c := range checks {
		if c.ID == "archive.integrity" && c.Message != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected archive.integrity in pending_checks, got %+v", checks)
	}
}
