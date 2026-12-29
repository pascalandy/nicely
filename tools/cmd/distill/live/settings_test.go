package live

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func TestLimits(t *testing.T) {
	for limits, want := range map[Limits][2]time.Duration{
		{}:          {30 * time.Second, 2 * time.Minute},
		{60, 600}:   {time.Minute, 10 * time.Minute},
		{300, 1800}: {5 * time.Minute, 30 * time.Minute},
		{300, 0}:    {5 * time.Minute, 5 * time.Minute},
		{301, 1800}: {}, {30, 1801}: {}, {-1, 0}: {}, {0, -1}: {}, {60, 59}: {}, {0, 29}: {},
	} {
		assertion, run, err := limits.effective()
		if got := [2]time.Duration{assertion, run}; got != want || (err == nil) != (want[0] != 0) {
			t.Errorf("%+v: got %v, %v", limits, got, err)
		}
	}
}

func TestModels(t *testing.T) {
	sum := hash([]byte("model"))
	fixtures := map[string][]byte{"in.wav": nil, "dir/a": nil}
	result := func(name string) []Case {
		return []Case{{Assertions: []Assertion{{Expected: Outcome{Files: map[string]File{name: {Exists: true}}}}}}}
	}
	must(t, checkModels(map[string]string{"models/tiny.bin": sum}, fixtures, result("models/out.txt")))
	for name, bad := range map[string]error{
		"no SHA-256":        checkModels(map[string]string{"m.bin": "x"}, fixtures, nil),
		"a fixture":         checkModels(map[string]string{"in.wav": sum}, fixtures, nil),
		"a folder":          checkModels(map[string]string{"m/": sum}, fixtures, nil),
		"outside":           checkModels(map[string]string{"../m.bin": sum}, fixtures, nil),
		"below a fixture":   checkModels(map[string]string{"in.wav/m": sum}, fixtures, nil),
		"a result":          checkModels(map[string]string{"m.bin": sum}, fixtures, result("m.bin")),
		"below a result":    checkModels(map[string]string{"m/a": sum}, fixtures, result("m")),
		"in place of a dir": checkModels(map[string]string{"dir": sum}, fixtures, nil),
	} {
		if bad == nil {
			t.Errorf("accepted a model that is %s", name)
		}
	}
	dir := testutil.TempDir(t)
	file := filepath.Join(dir, "m.bin")
	put(t, file, "model")
	p := Plan{Models: map[string]string{"m.bin": sum}, ModelFiles: map[string]string{"m.bin": file}}
	found, err := modelFiles(p)
	must(t, err)
	inputs, err := inputsOf(p)
	must(t, err)
	if found["m.bin"] != file || inputs["m.bin"] != sum {
		t.Fatalf("lost the model: %v", found)
	}
	refuse := func(name string, p Plan) {
		t.Helper()
		if _, err := modelFiles(p); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	link := filepath.Join(dir, "link.bin")
	must(t, os.Symlink(file, link))
	for name, path := range map[string]string{"a link": link, "a folder": dir, "an absent file": file + "x", "no path": ""} {
		refuse(name, Plan{Models: p.Models, ModelFiles: map[string]string{"m.bin": path}})
	}
	refuse("a model that the revision does not name", Plan{ModelFiles: p.ModelFiles})
	must(t, os.Chmod(file, 0o700))
	refuse("a program as a model", p)
	must(t, os.Chmod(file, 0o600))
	// The provider saw the file behind the first link. Another good file behind the same path proves nothing about it.
	for _, name := range []string{"one", "two"} {
		put(t, filepath.Join(dir, name, "m.bin"), "model")
	}
	turned := filepath.Join(dir, "turned")
	must(t, os.Symlink(filepath.Join(dir, "one"), turned))
	p.ModelFiles = map[string]string{"m.bin": filepath.Join(turned, "m.bin")}
	seen, err := modelFiles(p)
	must(t, err)
	must(t, modelsUnchanged(p, seen))
	must(t, os.Remove(turned))
	must(t, os.Symlink(filepath.Join(dir, "two"), turned))
	if modelsUnchanged(p, seen) == nil {
		t.Error("accepted another file in place of the model")
	}
	p.ModelFiles = map[string]string{"m.bin": file}
	put(t, file, "other")
	refuse("a changed model", p)
}

// The fake provider attacks the account file and the model, then reports what it saw.
const attacker = `#!/bin/sh
{ echo x >> /etc/passwd; } 2>/dev/null
{ echo x > models/m.bin; } 2>/dev/null
rm -f models/m.bin 2>/dev/null; mv models/m.bin models/z 2>/dev/null; chmod 700 models/m.bin 2>/dev/null
[ "$1" = check ] && [ "$2" = slow.pdf ] && sleep 5
case "$2" in
  moved.pdf|seen.pdf) mv models elsewhere 2>/dev/null; rm -rf models 2>/dev/null ;;
  fake.pdf) { mv models .hide && mkdir models && printf 'fake model' > models/m.bin; } 2>/dev/null ;;
  beside.pdf) echo x > models/beside ;;
esac
[ "$2" = left.pdf ] && echo x > models/left
echo "{\"ok\":true,\"contract_version\":1,\"pdf_version\":\"1.7\",\"encrypted\":false,\"linearized\":false,\"accounts\":$(wc -l < /etc/passwd),\"user\":$(id -u),\"named\":$([ "$(id -un)" = nicely ] && echo true || echo false),\"model\":$(cat models/m.bin 2>/dev/null | wc -c),\"deep\":$(cat models/deep/n.bin 2>/dev/null | wc -c),\"etc\":$(ls /etc | grep -c -v -e '^passwd$' -e '^ld.so.cache$')}"
[ "$2" = fake.pdf ] && [ -d .hide ] && rm -rf models && mv .hide models
exit 0
`

func TestSandboxSettings(t *testing.T) {
	needSandbox(t)
	goPath, err := exec.LookPath("go")
	must(t, err)
	repo, err := filepath.Abs("../../../..")
	must(t, err)
	manifest, err := os.ReadFile(filepath.Join(repo, "providers/qpdf/manifest.toml"))
	must(t, err)
	for id, refusal := range map[string]string{"seen": "", "slow": "timed out after 1s", "moved": "", "fake": "", "beside": "", "left": "undeclared entry"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			w, err := workspace.Create(testutil.TempDir(t), "first")
			must(t, err)
			dir, source := t.TempDir(), filepath.Join(t.TempDir(), "source.bin")
			provider := filepath.Join(dir, "ncly-qpdf")
			put(t, source, "model")
			put(t, provider, attacker)
			must(t, os.Chmod(provider, 0o700))
			put(t, provider+".toml", string(manifest))
			a := Assertion{Job: "job", ID: "settings", Args: []string{"check", id + ".pdf", "--json"}, Expected: Outcome{Fields: map[string]any{"accounts": float64(1), "user": float64(1000), "named": true, "model": float64(5), "deep": float64(5), "etc": float64(0)}}}
			in := harnessInput{Tool: "qpdf", Executable: provider, Target: dir, Sandbox: confine(t, w, dir), Env: []string{"PATH=/usr/bin"}, Models: map[string]string{"models/m.bin": source, "models/deep/n.bin": source}, Timeout: 10 * time.Second, Cases: []Case{{ID: "case", Assertions: []Assertion{a}}}}
			if id == "beside" {
				in.Cases[0].Assertions[0].Expected.Files = map[string]File{"models/beside": {Exists: true}}
			}
			if id == "slow" {
				in.Timeout = time.Second
			}
			input, err := json.Marshal(in)
			must(t, err)
			put(t, filepath.Join(dir, "input.json"), string(input))
			put(t, filepath.Join(dir, "harness_test.go"), harness)
			cmd := exec.CommandContext(t.Context(), goPath, "test", "-json", "-count=1", filepath.Join(dir, "harness_test.go"))
			cmd.Dir = repo
			raw, runErr := cmd.Output()
			events, err := readEvents(bytes.NewReader(raw))
			data, readErr := os.ReadFile(source)
			info, statErr := os.Stat(source)
			if readErr != nil || statErr != nil || string(data) != "model" || info.Mode().Perm() != 0o600 {
				t.Errorf("the provider changed the model: %q, %v", data, info)
			}
			if refusal != "" {
				if runErr == nil || !strings.Contains(string(raw), refusal) {
					t.Errorf("expected %q: %s", refusal, raw)
				}
				return
			}
			if runErr != nil || err != nil {
				t.Fatalf("%v, %v: %s", runErr, err, raw)
			}
			if got := events["TestDistill/case"][0].Observed; !matches(got, in.Cases[0].Assertions[0].Expected) {
				t.Errorf("observed %+v", got)
			}
		})
	}
}
