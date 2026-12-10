package handbrake

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestWriteDryRunRequiresHandBrakeCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "clip.mkv")
	out := filepath.Join(dir, "out.mkv")
	if err := os.WriteFile(in, []byte("sample"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	call := testCall(t, "encode", in, out)
	call.Flags["dry-run"] = "true"
	got := runTestCall(t, call)
	assertVerdict(t, got, contract.PrereqMissing, 78)
	if len(got.Errors) != 1 || got.Errors[0].Hint == "" {
		t.Fatalf("expected HandBrakeCLI install hint, got %v", got.Errors)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("dry-run output should be absent: %v", err)
	}
}
