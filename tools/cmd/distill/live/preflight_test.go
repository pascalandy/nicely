package live

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, path, value string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o700))
	must(t, os.WriteFile(path, []byte(value), 0o600))
}

func approved(job, id, source string) inventory.Coverage {
	return inventory.Coverage{Job: job, Assertion: id, Kind: "operation", Source: source, Target: "result"}
}

func TestPreflight(t *testing.T) {
	t.Setenv("NCLY_DISTILL_LIVE", "1")
	w, err := workspace.Create(t.TempDir(), "first")
	must(t, err)
	setup := func() (Binding, Plan) {
		b := Binding{Attempt: "first", Tool: "qpdf", Executable: "qpdf", Version: "1", SelectionSHA256: strings.Repeat("a", 64), Coverage: []inventory.Coverage{approved("count", "pages", "page-count")}}
		b.Required, err = Required(b.Coverage, []string{"count"})
		must(t, err)
		a := Assertion{Job: "count", ID: "pages", Args: []string{"inspect", "page-count", "two.pdf", "--json"}, Expected: Outcome{Fields: map[string]any{"pages": float64(2)}}}
		return b, Plan{Fixtures: map[string][]byte{"two.pdf": {1}}, Cases: []Case{{ID: "read", Assertions: []Assertion{a}}}}
	}
	b, p := setup()
	must(t, validate(w, b, p))
	for _, test := range []string{"unknown", "duplicate", "sibling", "unlisted", "write", "mismatch", "wrong-refusal", "missing", "invalid-hash", "extra-flag", "wrong-job"} {
		t.Run(test, func(t *testing.T) {
			b, p := setup()
			a := &p.Cases[0].Assertions[0]
			switch test {
			case "unknown":
				b.Coverage[0].Source = "other"
			case "duplicate":
				p.Cases[0].Assertions = append(p.Cases[0].Assertions, *a)
			case "sibling":
				a.Args[2] = "../two.pdf"
				p.Fixtures[a.Args[2]] = nil
			case "unlisted":
				delete(p.Fixtures, "two.pdf")
			case "write":
				a.Args = []string{"transform", "two.pdf", "--json"}
			case "mismatch":
				a.Expected.Fields = map[string]any{"ok": true}
			case "wrong-refusal":
				b.Coverage[0].Source = "invalid-pdf"
				a.Args = []string{"check", "two.pdf", "--json"}
				a.Expected = Outcome{Code: "QPDF_INVALID_PDF", Exit: 1}
			case "missing":
				b.Coverage = nil
			case "invalid-hash":
				b.SelectionSHA256 = strings.Repeat("z", 64)
			case "extra-flag":
				a.Args = append(a.Args, "--output=file")
			case "wrong-job":
				a.Job = "second"
			}
			if validate(w, b, p) == nil {
				t.Fatal("unexpected approval")
			}
		})
	}
	if _, err := Required(b.Coverage, []string{"count", "absent"}); err == nil {
		t.Fatal("lost selected job")
	}
	b.Coverage = append(b.Coverage, inventory.Coverage{Job: "count", Assertion: "pages", Target: "parameter", Name: "other"})
	if _, err := Required(b.Coverage, []string{"count"}); err == nil {
		t.Fatal("duplicate effect")
	}
	p.Program = filepath.Join(w.Dir(), "qpdf")
	put(t, p.Program, "#!/bin/sh\nexit 0\n")
	must(t, os.Chmod(p.Program, 0o700))
	if safeLocal(b, p) == nil {
		t.Fatal("accepted substitute executable")
	}
}

func TestPinnedSource(t *testing.T) {
	repo, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	git := func(args ...string) {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = repo
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + repo, "GIT_CONFIG_NOSYSTEM=1"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	git("init", "-q")
	put(t, filepath.Join(repo, "src/a"), "committed")
	git("add", "src/a")
	git("-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "fixture")
	rev, err := sourceRevision(t.Context(), repo)
	must(t, err)
	put(t, filepath.Join(repo, "src/a"), "modified")
	put(t, filepath.Join(repo, "src/b"), "extra")
	build := workspace.Build{Revision: rev, Package: "./providers/qpdf/cmd/ncly-qpdf", Name: "ncly-qpdf"}
	for _, change := range []string{"source", "sidecar", "revision", "package"} {
		bad := build
		switch change {
		case "source":
			bad.Source = repo
		case "sidecar":
			bad.Sidecars = map[string][]byte{"x": nil}
		case "revision":
			bad.Revision = strings.Repeat("0", 40)
		case "package":
			bad.Package = "./other"
		}
		if snapshot(t.Context(), repo, t.TempDir(), bad) == nil {
			t.Fatalf("accepted %s", change)
		}
	}
	dirty := t.TempDir()
	put(t, filepath.Join(dirty, "stale.go"), "foreign")
	if snapshot(t.Context(), repo, dirty, build) == nil {
		t.Error("accepted nonempty stage")
	}
	put(t, filepath.Join(repo, ".git/info/attributes"), "src/a export-ignore\n")
	dest := t.TempDir()
	must(t, snapshot(t.Context(), repo, dest, build))
	data, err := os.ReadFile(filepath.Join(dest, "src/a"))
	must(t, err)
	if string(data) != "committed" {
		t.Fatal("copied working file")
	}
	if _, err = os.Stat(filepath.Join(dest, "src/b")); !os.IsNotExist(err) {
		t.Fatal("copied untracked file")
	}
}
