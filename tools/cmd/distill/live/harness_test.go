package live

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestHarnessWireKeys(t *testing.T) {
	dir := t.TempDir()
	goPath, err := exec.LookPath("go")
	must(t, err)
	repo, err := filepath.Abs("../../../..")
	must(t, err)
	manifest, err := os.ReadFile(filepath.Join(repo, "providers/qpdf/manifest.toml"))
	must(t, err)
	provider := filepath.Join(dir, "ncly-qpdf")
	put(t, provider+".toml", string(manifest))
	put(t, provider, `#!/bin/sh
if [ "$1" = inspect ]; then
  echo '{"ok":true,"contract_version":1,"pages":2,"Count":1}'
else
  echo '{"ok":false,"contract_version":1,"errors":[{"code":"QPDF_FILE_NOT_FOUND","Code":"QPDF_INVALID_PDF","message":"missing","hint":"check"}]}' >&2
  exit 2
fi
`)
	must(t, os.Chmod(provider, 0o700))
	put(t, filepath.Join(dir, "harness_test.go"), harness)
	count := Assertion{Job: "count", ID: "count", Args: []string{"inspect", "page-count", "two.pdf", "--json"}, Expected: Outcome{Fields: map[string]any{"count": float64(1)}}}
	refuse := Assertion{Job: "refuse", ID: "refuse", Args: []string{"check", "two.pdf", "--json"}, Expected: Outcome{Exit: 2, Code: "QPDF_FILE_NOT_FOUND"}}
	for _, a := range []Assertion{count, refuse} {
		id := a.ID
		target := filepath.Join(dir, id)
		must(t, os.MkdirAll(filepath.Join(target, "fixtures"), 0o700))
		input, err := json.Marshal(harnessInput{Timeout: 30 * time.Second, Tool: "qpdf", Executable: provider, Target: target, Cases: []Case{{ID: id, Assertions: []Assertion{a}}}})
		must(t, err)
		put(t, filepath.Join(dir, "input.json"), string(input))
		cmd := exec.CommandContext(t.Context(), goPath, "test", "-json", "-count=1", filepath.Join(dir, "harness_test.go"))
		cmd.Dir = repo
		raw, runErr := cmd.Output()
		events, err := readEvents(bytes.NewReader(raw))
		if id == "count" {
			if runErr == nil || !bytes.Contains(raw, []byte("missing field count")) {
				t.Error("Count must not supply count")
			}
			continue
		}
		must(t, runErr)
		must(t, err)
		if events["TestDistill/refuse"][0].Observed.Code != "QPDF_FILE_NOT_FOUND" {
			t.Error("Code overrode code")
		}
	}
}

// The fake provider writes by the name of its output, so each case shows one behavior.
const writer = `#!/bin/sh
case "$3" in
  out.pdf) printf '%%PDF-fake' > out.pdf ;;
  stray.pdf) printf x > stray.pdf; printf x > stray.tmp ;;
  clobber.pdf) printf x > clobber.pdf; printf changed > two.pdf ;;
  link.pdf) ln -s two.pdf link.pdf ;;
  sub.pdf) mkdir sub.pdf ;;
esac
echo '{"ok":true,"contract_version":1,"output":"out.pdf","count":1}'
`

func TestHarnessFiles(t *testing.T) {
	goPath, err := exec.LookPath("go")
	must(t, err)
	repo, err := filepath.Abs("../../../..")
	must(t, err)
	manifest, err := os.ReadFile(filepath.Join(repo, "providers/qpdf/manifest.toml"))
	must(t, err)
	local := "path = \"qpdf check\"\nsummary = \"qpdf.command.check\"\neffects = { user_writes = false, network = false"
	if !bytes.Contains(manifest, []byte(local)) {
		t.Fatal("the qpdf manifest changed; update this fixture")
	}
	remote := bytes.Replace(manifest, []byte(local), []byte(local[:len(local)-5]+"true"), 1)
	paid := bytes.Replace(manifest, []byte(local+", paid = false"), []byte(local+", paid = true"), 1)
	keyed := bytes.Replace(manifest, []byte(local+", paid = false }\nrequires = { bins = [\"qpdf\"] }"), []byte(local+", paid = false }\nrequires = { bins = [\"qpdf\"], keys = [\"openai\"] }"), 1)
	file := func(name string, f File) map[string]File { return map[string]File{name: f} }
	tests := []struct {
		id, output, refusal string
		expected            Outcome
		observed            map[string]File
	}{
		{id: "written", output: "out.pdf", expected: Outcome{Files: file("out.pdf", File{Exists: true, Prefix: "25504446"})}, observed: file("out.pdf", File{Exists: true, Prefix: "25504446"})},
		{id: "absent", output: "none.pdf", expected: Outcome{Files: file("none.pdf", File{Exists: true, Prefix: "25"})}, observed: file("none.pdf", File{})},
		{id: "stray", output: "stray.pdf", expected: Outcome{Files: file("stray.pdf", File{Exists: true})}, refusal: "undeclared entry"},
		{id: "clobber", output: "clobber.pdf", expected: Outcome{Files: file("clobber.pdf", File{Exists: true})}, refusal: "fixture changed"},
		{id: "declared", output: "clobber.pdf", expected: Outcome{Files: map[string]File{"clobber.pdf": {Exists: true}, "two.pdf": {Exists: true, Same: true}}}, observed: map[string]File{"clobber.pdf": {Exists: true}, "two.pdf": {Exists: true}}},
		{id: "no-file", output: "out.pdf", expected: Outcome{Fields: map[string]any{"count": float64(1)}}, refusal: "needs an expected file"},
		{id: "symlink", output: "link.pdf", expected: Outcome{Files: file("link.pdf", File{Exists: true})}, refusal: "undeclared entry"},
		{id: "folder", output: "sub.pdf", expected: Outcome{Files: file("sub.pdf", File{Exists: true})}, refusal: "undeclared entry"},
		{id: "swapped", output: "out.pdf", expected: Outcome{Files: file("out.pdf", File{Exists: true})}, refusal: "command of its job"},
		{id: "unknown", expected: Outcome{Fields: map[string]any{"count": float64(1)}}, refusal: "no declared command"},
		{id: "remote", expected: Outcome{Fields: map[string]any{"count": float64(1)}}, refusal: "only local commands"},
		{id: "paid", expected: Outcome{Fields: map[string]any{"count": float64(1)}}, refusal: "only local commands"},
		{id: "keyed", expected: Outcome{Fields: map[string]any{"count": float64(1)}}, refusal: "only local commands"},
	}
	variants := map[string][]byte{"remote": remote, "paid": paid, "keyed": keyed}
	for _, test := range tests {
		t.Run(test.id, func(t *testing.T) {
			dir := t.TempDir()
			provider := filepath.Join(dir, "ncly-qpdf")
			put(t, provider, writer)
			must(t, os.Chmod(provider, 0o700))
			put(t, provider+".toml", string(manifest))
			a := Assertion{Job: "job", ID: test.id, Args: []string{"rewrite", "two.pdf", test.output, "--json"}, Expected: test.expected}
			commands := map[string]string{"job": "qpdf rewrite"}
			switch test.id {
			case "unknown":
				a.Args = []string{"absent", "two.pdf", "--json"}
			case "swapped":
				commands["job"] = "qpdf check"
			case "remote", "paid", "keyed":
				a.Args, commands["job"] = []string{"check", "two.pdf", "--json"}, "qpdf check"
				if bytes.Equal(variants[test.id], manifest) {
					t.Fatal("the qpdf manifest changed; update this fixture")
				}
				put(t, provider+".toml", string(variants[test.id]))
			}
			// A fixture can carry the name of a folder that the runner makes.
			fixtures := map[string]string{}
			for _, name := range []string{"two.pdf", "fixtures", "run-1"} {
				put(t, filepath.Join(dir, "fixtures", name), "fixture")
				fixtures[name] = hash([]byte("fixture"))
			}
			in := harnessInput{Timeout: 30 * time.Second, Tool: "qpdf", Executable: provider, Target: dir, Fixtures: fixtures, Commands: commands, Cases: []Case{{ID: "case", Assertions: []Assertion{a}}}}
			input, err := json.Marshal(in)
			must(t, err)
			put(t, filepath.Join(dir, "input.json"), string(input))
			put(t, filepath.Join(dir, "harness_test.go"), harness)
			cmd := exec.CommandContext(t.Context(), goPath, "test", "-json", "-count=1", filepath.Join(dir, "harness_test.go"))
			cmd.Dir = repo
			raw, runErr := cmd.Output()
			events, err := readEvents(bytes.NewReader(raw))
			if test.refusal != "" {
				if runErr == nil || err == nil || !bytes.Contains(raw, []byte(test.refusal)) {
					t.Fatalf("expected %q: %s", test.refusal, raw)
				}
				return
			}
			must(t, runErr)
			must(t, err)
			if got := events["TestDistill/case"][0].Observed.Files; !maps.Equal(got, test.observed) {
				t.Fatalf("observed %+v, want %+v", got, test.observed)
			}
		})
	}
}
