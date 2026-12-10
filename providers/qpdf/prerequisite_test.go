package qpdf

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestWriteDryRunRequiresQPDF(t *testing.T) {
	f := localFiles(t)
	t.Setenv("PATH", t.TempDir())
	call := testCall(t, "rewrite", f.input, f.out)
	call.Flags["dry-run"] = "true"
	got := runTestCall(t, call)
	assertCore(t, got, contract.PrereqMissing, 78)
	if len(got.Errors) != 1 || got.Errors[0].Hint == "" {
		t.Fatalf("expected a qpdf install hint, got %v", got.Errors)
	}
	if _, err := os.Stat(f.out); !os.IsNotExist(err) {
		t.Fatalf("dry-run output should be absent: %v", err)
	}
}
