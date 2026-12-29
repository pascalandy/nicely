package live

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func TestPrograms(t *testing.T) {
	setup := func() (Binding, Plan) {
		return Binding{Executable: "env", Version: "1", Programs: map[string]string{"awk": "2"}}, Plan{Program: "/usr/bin/env", Programs: map[string]string{"awk": "/usr/bin/awk"}}
	}
	b, p := setup()
	list, err := programsOf(b, p)
	must(t, err)
	if len(list) != 2 || list[0].name != "env" || list[1].name != "awk" || list[1].version != "2" || !digest.MatchString(list[1].hash) || list[0].hash == list[1].hash {
		t.Fatalf("wrong programs: %+v", list)
	}
	copied := filepath.Join(t.TempDir(), "awk")
	put(t, copied, "#!/bin/sh\n")
	must(t, os.Chmod(copied, 0o700))
	for name, change := range map[string]func(*Binding, *Plan){
		"not in the inventory": func(_ *Binding, p *Plan) { p.Programs["sed"] = "/usr/bin/sed" },
		"no path":              func(_ *Binding, p *Plan) { p.Programs = nil },
		"outside /usr":         func(_ *Binding, p *Plan) { p.Programs["awk"] = copied },
		"another program":      func(_ *Binding, p *Plan) { p.Programs["awk"] = "/usr/bin/env" },
		"no version":           func(b *Binding, _ *Plan) { b.Programs["awk"] = "" },
		"the tool again":       func(b *Binding, p *Plan) { b.Programs["env"], p.Programs["env"] = "1", "/usr/bin/env" },
		"a path as a name":     func(b *Binding, p *Plan) { b.Programs["../bin/sed"], p.Programs["../bin/sed"] = "1", "/usr/bin/sed" },
	} {
		b, p := setup()
		change(&b, &p)
		if got, err := programsOf(b, p); err == nil {
			t.Errorf("%s: accepted %+v", name, got)
		}
	}
	// A program that changes during the run gives no credit, even behind the same name.
	sum, err := fileHash(copied)
	must(t, err)
	swapped := []installed{{name: "awk", path: copied, hash: sum}}
	must(t, unchanged(swapped))
	put(t, copied, "#!/bin/sh\nexit 1\n")
	if unchanged(swapped) == nil {
		t.Error("accepted a changed program")
	}
	must(t, os.Remove(copied))
	must(t, os.Symlink("/usr/bin/awk", copied))
	if unchanged(swapped) == nil {
		t.Error("accepted a link in place of the program")
	}
}

// FFmpeg is the most common second program. Its libraries print their own numbers after its release.
func TestFFmpegVersion(t *testing.T) {
	const libraries = " Copyright (c) 2000-2026 the FFmpeg developers\nbuilt with gcc 16 (GCC)\nlibavutil      61. 19.100 / 61. 19.100"
	for _, c := range []struct{ text, executable, want string }{
		{"ffmpeg version n9.1" + libraries, "ffmpeg", "9.1"},
		{"ffprobe version n9.1-3-gabc" + libraries, "ffprobe", "9.1-3-gabc"},
		{"ffmpeg version 6.1.1-3ubuntu5" + libraries, "ffmpeg", "6.1.1-3ubuntu5"},
		{"tool n9.1 uses 2.0", "tool", "2.0"},
	} {
		if got := versionIn(c.text, c.executable); got != c.want {
			t.Errorf("%q: got %q, want %q", c.text, got, c.want)
		}
	}
}

func TestUndeclaredPrograms(t *testing.T) {
	manifest := []byte("[programs.enc]\nversion='1'\n[programs.dec]\n[programs.extra]\n")
	b := Binding{Executable: "enc", Programs: map[string]string{"dec": "1"}}
	names, err := undeclared(manifest, b)
	must(t, err)
	if !slices.Equal(names, []string{"extra"}) {
		t.Fatalf("got %q", names)
	}
	r := Report{Receipts: []Receipt{{}, {}}}
	r.identify([]installed{{name: "enc"}, {name: "dec", version: "1", hash: "h"}}, names)
	for _, receipt := range r.Receipts {
		if !slices.Equal(receipt.Undeclared, names) || len(receipt.Programs) != 1 || receipt.Programs["dec"] != (Companion{"1", "h"}) {
			t.Errorf("receipt: %+v", receipt)
		}
	}
	if !slices.Equal(r.Undeclared, names) {
		t.Errorf("report: %+v", r)
	}
	if _, err := undeclared([]byte("programs = ["), b); err == nil {
		t.Error("accepted an unreadable manifest")
	}
}

// The provider finds each approved program by its name, and no other program of the system.
func TestHarnessPrograms(t *testing.T) {
	needSandbox(t)
	goPath, err := exec.LookPath("go")
	must(t, err)
	repo, err := filepath.Abs("../../../..")
	must(t, err)
	manifest, err := os.ReadFile(filepath.Join(repo, "providers/qpdf/manifest.toml"))
	must(t, err)
	for _, swapped := range []bool{false, true} {
		w, err := workspace.Create(testutil.TempDir(t), "first")
		must(t, err)
		dir := t.TempDir()
		provider, programs := filepath.Join(dir, "ncly-qpdf"), filepath.Join(dir, "programs")
		put(t, provider, `#!/bin/sh
has() { command -v "$1" >/dev/null && echo true || echo false; }
echo "{\"ok\":true,\"contract_version\":1,\"pdf_version\":\"1.7\",\"encrypted\":false,\"linearized\":false,\"first\":$(has env),\"second\":$(has awk),\"other\":$(has sed),\"runs\":$(awk 'BEGIN{print 2}')}"
`)
		must(t, os.Chmod(provider, 0o700))
		put(t, provider+".toml", string(manifest))
		list, err := programsOf(Binding{Executable: "env", Version: "1", Programs: map[string]string{"awk": "2"}}, Plan{Program: "/usr/bin/env", Programs: map[string]string{"awk": "/usr/bin/awk"}})
		must(t, err)
		must(t, link(programs, list))
		hashes := map[string]string{list[1].path: list[1].hash}
		if swapped {
			hashes[list[1].path] = list[0].hash
		}
		a := Assertion{Job: "job", ID: "programs", Args: []string{"check", "two.pdf", "--json"}, Expected: Outcome{Fields: map[string]any{"first": true, "second": true, "other": false, "runs": float64(2)}}}
		input, err := json.Marshal(harnessInput{Timeout: 30 * time.Second, Tool: "qpdf", Executable: provider, Target: dir, Sandbox: confine(t, w, dir), Env: []string{"PATH=" + programs}, Hashes: hashes, Cases: []Case{{ID: "case", Assertions: []Assertion{a}}}})
		must(t, err)
		put(t, filepath.Join(dir, "input.json"), string(input))
		put(t, filepath.Join(dir, "harness_test.go"), harness)
		cmd := exec.CommandContext(t.Context(), goPath, "test", "-json", "-count=1", filepath.Join(dir, "harness_test.go"))
		cmd.Dir = repo
		raw, runErr := cmd.Output()
		events, err := readEvents(bytes.NewReader(raw))
		if swapped {
			if runErr == nil || !bytes.Contains(raw, []byte("artifact changed")) {
				t.Errorf("ran a changed second program: %s", raw)
			}
			continue
		}
		if runErr != nil || err != nil {
			t.Fatalf("%v, %v: %s", runErr, err, raw)
		}
		if got := events["TestDistill/case"][0].Observed; !matches(got, a.Expected) {
			t.Errorf("observed %+v", got)
		}
	}
}

func TestGoVersion(t *testing.T) {
	const arch = "go version go1.27.5-X:nodwarf5 linux/amd64"
	for _, c := range []struct{ text, executable, want string }{
		{arch, "go", "1.27.5-X:nodwarf5"},
		{"go version go1.27.5 darwin/arm64", "go", "1.27.5"},
		{arch, "other", ""},
	} {
		if got := versionIn(c.text, c.executable); got != c.want {
			t.Errorf("%s: %q: got %q, want %q", c.executable, c.text, got, c.want)
		}
	}
}
