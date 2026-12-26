package watson

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const (
	first   = `[1796115600,1796119200,"web","aaaa1111",["qa"],1796119200]`
	second  = `[1796166000,1796173200,"docs","aabb2222",["ui"],1796173200]`
	third   = `[1796461200,1796466600,"new","cccc3333",[],1796466600]`
	two     = "[" + first + "," + second + "]"
	three   = "[" + first + "," + second + "," + third + "]"
	running = `{"project":"web","start":1796200000,"tags":[]}`
	counts  = `printf '2 frames will be left unchanged\n%s frames will be merged\n%s frames will need to be resolved\n'`
)

// saves acts as Watson does when it saves a file of the data folder.
func saves(name, content string) string {
	return "printf '%s' '" + content + `' > "$WATSON_DIR/` + name + "\"\n"
}

func says(text string) string { return "echo 'Error: " + text + "' >&2; exit 1\n" }

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// fake installs a watson that answers the version probe and then runs mode. The shell has no PATH, so mode uses only what it holds itself.
func fake(t *testing.T, mode string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\n[ \"$1\" = --version ] && { echo 'Watson, version 3.0.2'; exit 0; }\n" + mode + "\n"
	if err := os.WriteFile(filepath.Join(bin, "watson"), []byte(script), 0o700); err != nil { //nolint:gosec // The fake program must run.
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func write(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func holds(t *testing.T, path, want string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Fatalf("%s holds %q, %v, want %q", path, got, err, want)
	}
}

// setZone gives the test its own local time. Go reads TZ once, at its start, so the variable alone changes nothing here.
func setZone(t *testing.T, zone *time.Location) {
	t.Helper()
	old := time.Local
	time.Local = zone
	t.Cleanup(func() { time.Local = old })
}

// folder makes a data folder. An empty text leaves its file out.
func folder(t *testing.T, frames, state string) string {
	t.Helper()
	t.Setenv("TZ", "UTC")
	setZone(t, time.UTC)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	if frames != "" {
		write(t, filepath.Join(dir, "frames"), frames)
	}
	if state != "" {
		write(t, filepath.Join(dir, "state"), state)
	}
	return dir
}

func newCall(t *testing.T, path, dir string, args ...string) provider.Call {
	t.Helper()
	return provider.Call{Path: path, Args: args, Flags: map[string]string{"data": dir}, Lists: map[string][]string{}, JSON: true, Printer: testPrinter(t)}
}

func run(t *testing.T, call provider.Call) contract.Outcome {
	t.Helper()
	return Provider.Handlers[call.Path](t.Context(), call)
}

func succeeds(t *testing.T, call provider.Call) map[string]any {
	t.Helper()
	out := run(t, call)
	if v := registry(t).Decide(out); v.Exit != 0 {
		t.Fatalf("%s: got %+v, %+v", call.Path, v, out)
	}
	return out.Data.(map[string]any)
}

var writing = map[string][]string{
	"watson start": {"web"}, "watson restart": nil, "watson stop": nil, "watson cancel": nil,
	"watson add": {"web"}, "watson rename": {"project", "web", "site"}, "watson remove": {"aaaa"}, "watson merge": {"FRAMES"},
}

// check compares a refusal of the run and, for a writing command, of the dry run.
func check(t *testing.T, call provider.Call, want contract.Verdict, paths ...string) {
	t.Helper()
	if _, writes := writing[call.Path]; writes {
		providertest.Refuses(t, Provider, call, want, paths...)
		return
	}
	if v := registry(t).Decide(run(t, call)); v != want {
		t.Fatalf("got %+v, want %+v", v, want)
	}
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestPrerequisite(t *testing.T) {
	dir := folder(t, two, running)
	other := write(t, filepath.Join(t.TempDir(), "other"), three)
	t.Setenv("PATH", t.TempDir())
	for path := range Provider.Handlers {
		call := newCall(t, path, dir, writing[path]...)
		if path == "watson merge" {
			call.Args = []string{other}
		}
		if path == "watson add" {
			call.Flags["from"], call.Flags["to"] = "2026-12-05 09:00", "2026-12-05 10:30"
		}
		check(t, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	}
}
