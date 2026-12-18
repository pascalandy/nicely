package live

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// readyFixture gives the live proof a committed candidate whose selected jobs are tested.
func readyFixture(t *testing.T, source, dir, input, pin, progress string) string {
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
	must(t, os.WriteFile(path, []byte(progress), 0o600))
	for _, name := range []string{"selection.toml", "inventory.toml", "source.txt"} {
		data, err := os.ReadFile(filepath.Join(input, name))
		must(t, err)
		must(t, os.WriteFile(filepath.Join(dir, "providers/qpdf", name), data, 0o600))
	}
	must(t, os.WriteFile(filepath.Join(dir, "providers/qpdf/selection.sha256"), []byte(pin+"\n"), 0o600))
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "core.hooksPath=" + os.DevNull, "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.com", "commit", "-qm", "Prepare candidate"}} {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("prepare fixture: %s: %v", out, err)
		}
	}
	return dir
}
