package live

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"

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
	w, err := workspace.Create(testutil.TempDir(t), "first")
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
	// Another tool, a flag value, a refusal and file states pass the same checks.
	b.Tool, b.Executable = "flac", "flac"
	p.Cases[0].Assertions[0] = Assertion{Job: "count", ID: "pages", Args: []string{"convert", "two.pdf", "out.flac", "--level=8", "--json"}, Expected: Outcome{Files: map[string]File{"out.flac": {Exists: true, Prefix: "664c6143"}, "two.pdf": {Exists: true, Same: true}}}}
	must(t, validate(w, b, p))
	p.Cases[0].Assertions[0].Expected = Outcome{Exit: 2, Code: "FLAC_OUTPUT_EXISTS", Files: map[string]File{"two.pdf": {Exists: true, Same: true}}}
	must(t, validate(w, b, p))
	// A file can be in a folder, and a folder can be a result.
	p.Fixtures["in/two.pdf"] = []byte{1}
	p.Cases[0].Assertions[0].Expected = Outcome{Files: map[string]File{"out/a/two.pdf": {Exists: true, Prefix: "25"}, "in/two.pdf": {Exists: true, Same: true}, "empty/": {Exists: true}}}
	must(t, validate(w, b, p))
	// The name of a program may start with a digit. The name of a provider may not, and neither one is a path.
	for _, name := range []struct {
		tool, executable string
		want             bool
	}{{"sevenzip", "7z", true}, {"sevenzip", "7zip-tool", true}, {"sevenzip", "7Z", false}, {"7z", "7z", false}, {"sevenzip", "../7z", false}, {"sevenzip", "7z/x", false}, {"sevenzip", "..", false}, {"sevenzip", ".", false}, {"sevenzip", "-7z", false}, {"sevenzip", "", false}} {
		b, p := setup()
		b.Tool, b.Executable = name.tool, name.executable
		if err := validate(w, b, p); (err == nil) != name.want {
			t.Errorf("tool %q with program %q: %v", name.tool, name.executable, err)
		}
	}
	// A plan can add an assertion to a selected job, with a valid ID.
	b, p = setup()
	p.Cases[0].Assertions = append(p.Cases[0].Assertions, Assertion{Job: "count", ID: "refusal", Args: []string{"check", "two.pdf", "--json"}, Expected: Outcome{Exit: 2, Code: "QPDF_INVALID_PDF"}})
	must(t, validate(w, b, p))
	p.Cases[0].Assertions[1].ID = "Not An ID"
	if validate(w, b, p) == nil {
		t.Fatal("accepted an invalid assertion ID")
	}
	b, p = setup()
	tests := []string{"excluded", "duplicate", "sibling", "absolute", "flag-path", "envelope", "text", "no-outcome", "refusal-without-code", "success-with-code", "refusal-with-field", "missing", "invalid-hash", "extra-flag", "wrong-job", "no-command", "file-path", "absolute-file", "folder-prefix", "folder-same", "absent-prefix", "same-without-fixture", "bad-prefix"}
	for _, test := range tests {
		t.Run(test, func(t *testing.T) {
			b, p := setup()
			a := &p.Cases[0].Assertions[0]
			switch test {
			case "excluded":
				b.Coverage[0].Target = "exclusion"
			case "duplicate":
				p.Cases[0].Assertions = append(p.Cases[0].Assertions, *a)
			case "sibling":
				a.Args[2] = "../two.pdf"
			case "absolute":
				a.Args[2] = "/etc/hostname"
			case "flag-path":
				a.Args = []string{"inspect", "page-count", "--password-file=sub/../../key", "two.pdf", "--json"}
			case "envelope":
				a.Expected.Fields = map[string]any{"ok": true}
			case "text":
				a.Expected.Fields = map[string]any{"pages": "2"}
			case "no-outcome":
				a.Expected = Outcome{}
			case "refusal-without-code":
				a.Expected = Outcome{Exit: 2}
			case "success-with-code":
				a.Expected.Code = "QPDF_INVALID_PDF"
			case "refusal-with-field":
				a.Expected = Outcome{Exit: 2, Code: "QPDF_INVALID_PDF", Fields: map[string]any{"pages": float64(2)}}
			case "missing":
				b.Coverage = nil
			case "invalid-hash":
				b.SelectionSHA256 = strings.Repeat("z", 64)
			case "extra-flag":
				a.Args = append(a.Args, "--output=file")
			case "wrong-job":
				a.Job = "second"
			case "no-command":
				a.Args = []string{"--json"}
			case "file-path":
				a.Expected.Files = map[string]File{"sub/../../out.pdf": {Exists: true}}
			case "absolute-file":
				a.Expected.Files = map[string]File{"/tmp/out.pdf": {Exists: true}}
			case "folder-prefix":
				a.Expected.Files = map[string]File{"sub/": {Exists: true, Prefix: "25"}}
			case "folder-same":
				p.Fixtures["sub/"] = nil
				a.Expected.Files = map[string]File{"sub/": {Exists: true, Same: true}}
			case "absent-prefix":
				a.Expected.Files = map[string]File{"out.pdf": {Prefix: "25"}}
			case "same-without-fixture":
				a.Expected.Files = map[string]File{"out.pdf": {Exists: true, Same: true}}
			case "bad-prefix":
				a.Expected.Files = map[string]File{"out.pdf": {Exists: true, Prefix: "%PDF"}}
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
	p.Program = filepath.Join(w.Dir(), "sh")
	put(t, p.Program, "#!/bin/sh\nexit 0\n")
	must(t, os.Chmod(p.Program, 0o700))
	b.Executable = "sh"
	if safeLocal(b, p) == nil {
		t.Fatal("accepted substitute executable")
	}
	// The name selects the trusted program, so a trusted path of another program is refused.
	b.Executable = "grep"
	p.Program = "/usr/bin/grep"
	must(t, safeLocal(b, p))
	b.Executable = "env"
	if safeLocal(b, p) == nil {
		t.Fatal("accepted another program")
	}
	b.Executable = "../bin/sh"
	if safeLocal(b, p) == nil {
		t.Fatal("accepted a path as a program name")
	}
	b.Executable = "7z"
	if err := safeLocal(b, p); err == nil || !strings.Contains(err.Error(), "not the trusted local 7z") {
		t.Fatalf("7z must pass the name check and fail on the file: %v", err)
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
		if snapshot(t.Context(), repo, t.TempDir(), "qpdf", bad) == nil {
			t.Fatalf("accepted %s", change)
		}
	}
	dirty := t.TempDir()
	put(t, filepath.Join(dirty, "stale.go"), "foreign")
	if snapshot(t.Context(), repo, dirty, "qpdf", build) == nil {
		t.Error("accepted nonempty stage")
	}
	put(t, filepath.Join(repo, ".git/info/attributes"), "src/a export-ignore\n")
	dest := t.TempDir()
	must(t, snapshot(t.Context(), repo, dest, "qpdf", build))
	data, err := os.ReadFile(filepath.Join(dest, "src/a"))
	must(t, err)
	if string(data) != "committed" {
		t.Fatal("copied working file")
	}
	if _, err = os.Stat(filepath.Join(dest, "src/b")); !os.IsNotExist(err) {
		t.Fatal("copied untracked file")
	}
	other := workspace.Build{Revision: rev, Package: "./providers/flac/cmd/ncly-flac", Name: "ncly-flac"}
	must(t, snapshot(t.Context(), repo, t.TempDir(), "flac", other))
	if snapshot(t.Context(), repo, t.TempDir(), "qpdf", other) == nil {
		t.Fatal("accepted another provider's package")
	}
	wrongName := other
	wrongName.Name = "ncly-qpdf"
	if snapshot(t.Context(), repo, t.TempDir(), "flac", wrongName) == nil {
		t.Fatal("accepted another provider's executable name")
	}
	if snapshot(t.Context(), repo, t.TempDir(), "../flac", other) == nil {
		t.Fatal("accepted an unsafe provider name")
	}
}
