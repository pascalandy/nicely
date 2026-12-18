package live

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// readyFixture gives the live proof a committed candidate whose selected jobs are tested.
func readyFixture(t *testing.T, source, dir string) string {
	t.Helper()
	must(t, os.Mkdir(dir, 0o700))
	archive := exec.CommandContext(t.Context(), "git", "-C", source, "archive", "HEAD")
	data, err := archive.Output()
	must(t, err)
	unpack := exec.CommandContext(t.Context(), "tar", "-x", "-C", dir)
	unpack.Stdin = bytes.NewReader(data)
	out, err := unpack.CombinedOutput()
	if err != nil {
		t.Fatalf("unpack fixture: %s: %v", out, err)
	}
	path := filepath.Join(dir, "providers/qpdf/progress.toml")
	data, err = os.ReadFile(path)
	must(t, err)
	progress := string(data)
	for _, id := range []string{"inspect-page-count", "check", "rewrite-copy"} {
		start := strings.Index(progress, "id = \""+id+"\"")
		if start < 0 {
			t.Fatalf("missing candidate job %s", id)
		}
		end := strings.Index(progress[start:], "\n[[jobs]]")
		if end < 0 {
			end = len(progress)
		} else {
			end += start
		}
		row := progress[start:end]
		updated := strings.Replace(row, "status = \"implemented\"", "status = \"tested\"\ntool_version = \"fixture\"\nevidence = \"fixture\"", 1)
		if updated == row {
			t.Fatalf("unexpected candidate status for %s", id)
		}
		progress = progress[:start] + updated + progress[end:]
	}
	must(t, os.WriteFile(path, []byte(progress), 0o600))
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=Fixture", "-c", "user.email=fixture@example.com", "commit", "-qm", "Prepare candidate"}} {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("prepare fixture: %s: %v", out, err)
		}
	}
	return dir
}
