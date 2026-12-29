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

// The fake provider changes folders by the name of its output, so each case shows one behavior.
const treeWriter = `#!/bin/sh
case "$3" in
  out.pdf) printf x > out.pdf ;;
  out/a/new.pdf) mkdir -p out/a; printf '%%PDF-fake' > out/a/new.pdf ;;
  out/stray.pdf) mkdir -p out/b; printf x > out/stray.pdf; printf x > out/b/stray.tmp ;;
  out/void.pdf) mkdir -p out/void; printf x > out/void.pdf ;;
  out/dry.pdf) mkdir out ;;
  out/link.pdf) mkdir out; ln -s ../two.pdf out/link.pdf ;;
  linked/link.pdf) mkdir real; printf x > real/link.pdf; ln -s real linked ;;
  deep-change.pdf) printf x > deep-change.pdf; printf changed > deep/in/two.pdf ;;
  deep-link.pdf) printf x > deep-link.pdf; mv deep/in moved; ln -s ../moved deep/in ;;
  deep-swap.pdf) printf x > deep-swap.pdf; rm deep/in/two.pdf; mkdir deep/in/two.pdf ;;
  deep-gone.pdf) printf x > deep-gone.pdf; rm -r deep ;;
  made/) mkdir made ;;
  void/) rmdir void ;;
  void-gone.pdf) printf x > void-gone.pdf; rmdir void ;;
  void/in.pdf) printf x > void/in.pdf ;;
  pipe.pdf) mkfifo pipe.pdf ;;
  "Alien (1979)/a b.pdf") mkdir "Alien (1979)" _resources; printf x > "Alien (1979)/a b.pdf" ;;
  "Alien (1979)/a c.pdf") mkdir "Alien (1979)"; printf x > "Alien (1979)/a c.pdf"; printf x > "Alien (1979)/a d.pdf" ;;
esac
echo '{"ok":true,"contract_version":1,"output":"out.pdf","count":1}'
`

// The runner checks the whole tree of an assertion, so nothing can hide in a folder or behind a link.
func TestHarnessTree(t *testing.T) {
	goPath, err := exec.LookPath("go")
	must(t, err)
	repo, err := filepath.Abs("../../../..")
	must(t, err)
	manifest, err := os.ReadFile(filepath.Join(repo, "providers/qpdf/manifest.toml"))
	must(t, err)
	file := func(name string, f File) map[string]File { return map[string]File{name: f} }
	tests := []struct {
		id, output, refusal string
		expected            Outcome
		observed            map[string]File
	}{
		{id: "deep", output: "out/a/new.pdf", expected: Outcome{Files: file("out/a/new.pdf", File{Exists: true, Prefix: "25504446"})}, observed: file("out/a/new.pdf", File{Exists: true, Prefix: "25504446"})},
		{id: "deep-same", output: "out.pdf", expected: Outcome{Files: map[string]File{"out.pdf": {Exists: true}, "deep/in/two.pdf": {Exists: true, Same: true}}}, observed: map[string]File{"out.pdf": {Exists: true}, "deep/in/two.pdf": {Exists: true, Same: true}}},
		{id: "deep-stray", output: "out/stray.pdf", expected: Outcome{Files: file("out/stray.pdf", File{Exists: true})}, refusal: "undeclared entry"},
		{id: "deep-stray-folder", output: "out/void.pdf", expected: Outcome{Files: file("out/void.pdf", File{Exists: true})}, refusal: "undeclared entry"},
		{id: "dry-run-folder", output: "out/dry.pdf", expected: Outcome{Files: file("out/dry.pdf", File{})}, refusal: "undeclared entry"},
		{id: "deep-symlink", output: "out/link.pdf", expected: Outcome{Files: file("out/link.pdf", File{Exists: true})}, refusal: "undeclared entry"},
		{id: "linked-folder", output: "linked/link.pdf", expected: Outcome{Files: map[string]File{"linked/link.pdf": {Exists: true}, "real/link.pdf": {Exists: true}}}, refusal: "undeclared entry"},
		{id: "deep-fixture", output: "deep-change.pdf", expected: Outcome{Files: file("deep-change.pdf", File{Exists: true})}, refusal: "fixture changed"},
		{id: "deep-fixture-link", output: "deep-link.pdf", expected: Outcome{Files: map[string]File{"deep-link.pdf": {Exists: true}, "moved/two.pdf": {Exists: true}}}, refusal: "undeclared entry"},
		{id: "deep-fixture-folder", output: "deep-swap.pdf", expected: Outcome{Files: file("deep-swap.pdf", File{Exists: true})}, refusal: "undeclared entry"},
		{id: "deep-fixture-gone", output: "deep-gone.pdf", expected: Outcome{Files: file("deep-gone.pdf", File{Exists: true})}, refusal: "fixture changed"},
		{id: "made-folder", output: "made/", expected: Outcome{Files: file("made/", File{Exists: true})}, observed: file("made/", File{Exists: true})},
		{id: "absent-folder", output: "none", expected: Outcome{Files: file("made/", File{Exists: true})}, observed: file("made/", File{})},
		{id: "removed-folder", output: "void/", expected: Outcome{Files: file("void/", File{})}, observed: file("void/", File{})},
		{id: "folder-gone", output: "void-gone.pdf", expected: Outcome{Files: file("void-gone.pdf", File{Exists: true})}, refusal: "fixture changed"},
		{id: "filled-folder", output: "void/in.pdf", expected: Outcome{Files: file("void/in.pdf", File{Exists: true})}, observed: file("void/in.pdf", File{Exists: true})},
		{id: "filled-undeclared", output: "void/in.pdf", expected: Outcome{Files: file("void/", File{Exists: true})}, refusal: "undeclared entry"},
		{id: "spaces", output: "Alien (1979)/a b.pdf", expected: Outcome{Files: map[string]File{"Alien (1979)/a b.pdf": {Exists: true}, "_resources/": {Exists: true}}}, observed: map[string]File{"Alien (1979)/a b.pdf": {Exists: true}, "_resources/": {Exists: true}}},
		{id: "spaces-stray", output: "Alien (1979)/a c.pdf", expected: Outcome{Files: file("Alien (1979)/a c.pdf", File{Exists: true})}, refusal: "undeclared entry"},
		{id: "pipe", output: "pipe.pdf", expected: Outcome{Files: file("pipe.pdf", File{Exists: true})}, refusal: "undeclared entry"},
	}
	for _, test := range tests {
		t.Run(test.id, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			provider := filepath.Join(dir, "ncly-qpdf")
			put(t, provider, treeWriter)
			must(t, os.Chmod(provider, 0o700))
			put(t, provider+".toml", string(manifest))
			must(t, os.MkdirAll(filepath.Join(dir, "fixtures/void"), 0o700))
			fixtures := map[string]string{"void/": hash(nil)}
			for _, name := range []string{"two.pdf", "deep/in/two.pdf"} {
				put(t, filepath.Join(dir, "fixtures", name), "fixture")
				fixtures[name] = hash([]byte("fixture"))
			}
			a := Assertion{Job: "job", ID: test.id, Args: []string{"rewrite", "two.pdf", test.output, "--json"}, Expected: test.expected}
			input, err := json.Marshal(harnessInput{Timeout: 30 * time.Second, Tool: "qpdf", Executable: provider, Target: dir, Fixtures: fixtures, Commands: map[string]string{"job": "qpdf rewrite"}, Cases: []Case{{ID: "case", Assertions: []Assertion{a}}}})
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
