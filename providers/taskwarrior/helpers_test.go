package taskwarrior

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/taskwarrior/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func tool(t *testing.T, extra string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "task"), []byte(strings.Replace(fake, "EXTRA", extra, 1)), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sed", "wc", "cat", "sleep"} {
		for _, dir := range []string{"/usr/bin", "/bin"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				_ = os.Symlink(filepath.Join(dir, name), filepath.Join(bin, name))
				break
			}
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
}

// folder holds the inputs of each example in the folder data and beside it.
func folder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"data", "shared"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{
		"data/taskchampion.sqlite3": one + two, "data/undo.log": "x\n", "data/pending.data": "x", "data/completed.data": "x",
		"rc":     "extra=1\ncontext.work.read=+w\ncontext.other.read=+o\ncontext=work\n",
		"t.json": `[{"description":"a"},{"description":"b","uuid":"33333333-0000-4000-8000-000000000003"}]`,
	} {
		put(t, dir, name, text)
	}
	return dir
}

func put(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (e example) call(t *testing.T, dir string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	call := provider.Call{
		Path: "taskwarrior " + e.path, JSON: true, Lists: e.lists, Printer: bundle.Printer("en"),
		Flags: flags{"data": filepath.Join(dir, "data"), "taskrc": filepath.Join(dir, "rc")},
	}
	for _, a := range e.args {
		call.Args = append(call.Args, strings.ReplaceAll(a, "$D", dir))
	}
	for k, v := range e.opts {
		call.Flags[k] = strings.ReplaceAll(v, "$D", dir)
	}
	return call
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func run(t *testing.T, c provider.Call) (contract.Verdict, map[string]any) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	raw, err := json.Marshal(out.Data)
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	return registry(t).Decide(out), data
}

// state gives the content of each file below a folder.
func state(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		b.WriteString(path + "=" + string(raw) + ";")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

const invalid = contract.UsageInvalid

func exit(code contract.Code) contract.Verdict {
	switch code {
	case contract.Runtime, contract.ResumeUnsafe, client.CodeDataLocked, client.CodeSyncFailed:
		return contract.Verdict{Lead: code, Exit: contract.ExitRuntime}
	case contract.PrereqMissing:
		return contract.Verdict{Lead: code, Exit: 78}
	}
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

// refuses checks both modes of a write, and the one mode of a read.
func refuses(t *testing.T, call provider.Call, code contract.Code, dir string) {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := m.Command(call.Path); c.Effects.UserWrites {
		providertest.Refuses(t, Provider, call, exit(code), dir)
		return
	}
	before := state(t, dir)
	if v, _ := run(t, call); v != exit(code) || state(t, dir) != before {
		t.Errorf("%+v, want %s", v, code)
	}
}
