package live

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/BurntSushi/toml"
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
	scopeQPDF(t, filepath.Join(dir, "providers/qpdf"))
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

// The fixture proves three jobs. Keep its real handlers and expose only those commands and their groups.
func scopeQPDF(t *testing.T, dir string) {
	t.Helper()
	var m map[string]any
	file := filepath.Join(dir, "manifest.toml")
	_, err := toml.DecodeFile(file, &m)
	must(t, err)
	commands := m["commands"].([]map[string]any)
	m["commands"] = slices.DeleteFunc(commands, func(c map[string]any) bool {
		switch c["path"] {
		case "qpdf", "qpdf inspect", "qpdf inspect page-count", "qpdf check", "qpdf rewrite":
			return false
		}
		return true
	})
	var out bytes.Buffer
	must(t, toml.NewEncoder(&out).Encode(m))
	put(t, file, out.String())
	put(t, filepath.Join(dir, "skill/SKILL.md"), "---\nname: qpdf\ndescription: Check or rewrite local PDF files and count pages.\n---\n# qpdf\n")
	put(t, filepath.Join(dir, "scope.go"), `package qpdf

func init() {
	for path:=range Provider.Handlers {
		switch path {
		case "qpdf inspect page-count","qpdf check","qpdf rewrite":
		default: delete(Provider.Handlers,path)
		}
	}
}
`)
}
