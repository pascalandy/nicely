package live

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureProgress(pin, version string) string {
	progress := fmt.Sprintf("format_version=1\ncontract_version=1\nskill=%q\nselection_sha256=%q\n", strings.Repeat("a", 40), pin)
	for _, job := range []struct{ id, command string }{
		{"inspect-page-count", "qpdf inspect page-count"},
		{"check", "qpdf check"},
		{"rewrite-copy", "qpdf rewrite"},
	} {
		progress += fmt.Sprintf("[[jobs]]\nid=%[1]q\nsource=%[1]q\nclass='command'\ncommand=%[3]q\nowner='fixture'\nstatus='tested'\nwave=1\ntool_version=%[2]q\nevidence='live-report.sha256'\n", job.id, version, job.command)
	}
	return progress
}

// Check status ready, repeat verification, and dirty-target refusal through the real CLI.
func checkFinish(t *testing.T, cli func(...string) ([]byte, error), dir string) {
	t.Helper()
	out, err := cli("status", "qpdf", "--workspace", dir)
	var st struct {
		Phase string
		Ready bool
	}
	if err != nil || json.Unmarshal(out, &st) != nil || !st.Ready || st.Phase != "ready" {
		t.Fatalf("status: %v: %s", err, out)
	}
	marker := filepath.Join(dir, "target/retained")
	put(t, marker, "still here")
	if _, err := cli("verify", "qpdf", "--workspace", dir); err == nil {
		t.Fatal("dirty target accepted")
	}
	must(t, os.Remove(marker))
}
