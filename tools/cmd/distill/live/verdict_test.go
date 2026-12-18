package live

import (
	"bytes"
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

// Use the real CLI and receipts. The independent review event is a disposable fixture.
func checkFinish(t *testing.T, cli func(...string) ([]byte, error), dir, pin, revision, version string) {
	t.Helper()
	put(t, filepath.Join(dir, "records/progress.toml"), fixtureProgress(pin, version))
	run := func() ([]byte, error) { return cli("finish", "qpdf", "--workspace", dir) }
	if _, err := run(); err == nil {
		t.Fatal("missing independent review")
	}
	event := fmt.Sprintf(`{"Attempt":"qpdf-proof","SelectionSHA256":%q,"Revision":%q,"Author":"author","Coordinator":"lead","Session":"reviewer","Round":1,
 "Review":{"Scope":"full","Verdict":"approve","TestedRevision":%q,"Findings":{},"Checks":{"describe":"pass","doctor":"pass","dry-run":"pass","check":"pass","live":"pass"}}}`, pin, revision, revision)
	path := filepath.Join(dir, "event.json")
	put(t, path, event)
	if out, err := cli("review", "qpdf", "--workspace", dir, "--event", path); err != nil {
		t.Fatalf("review: %s", out)
	}
	out, err := run()
	var result struct{ Ready bool }
	if err != nil || json.Unmarshal(out, &result) != nil || !result.Ready {
		t.Fatalf("finish: %s", out)
	}
	if again, err := run(); err != nil || !bytes.Equal(out, again) {
		t.Fatal("unstable verdict")
	}
	marker := filepath.Join(dir, "target/retained")
	put(t, marker, "still here")
	if _, err := run(); err == nil {
		t.Fatal("dirty target accepted")
	}
	must(t, os.Remove(marker))
	must(t, os.Remove(filepath.Join(dir, "live-report.sha256")))
	if _, err := run(); err == nil {
		t.Fatal("missing proof accepted")
	}
}
