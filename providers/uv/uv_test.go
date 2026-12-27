package uv

import (
	"archive/tar"
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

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

func installFakeUv(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	path := filepath.Join(bin, "uv")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return path
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestAbsent(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, provider.Call{Path: "uv script", Args: []string{"test.py"}, Printer: testPrinter(t)}, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman})
}

const fakeProbe = `if [ "$1" = --version ]; then echo "uv 0.13.12"; exit 0; fi
`

func TestRefusals(t *testing.T) {
	installFakeUv(t, fakeProbe+"exit 1")
	d := t.TempDir()
	taken := filepath.Join(d, "kept.py")
	if err := os.WriteFile(taken, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for path, code := range map[string]contract.Code{taken: contract.ConfirmationRequired, filepath.Join(d, "missing", "script.py"): "UV_INVALID_PATH"} {
		providertest.Refuses(t, Provider, provider.Call{Path: "uv script", Args: []string{path}, Printer: testPrinter(t)}, contract.Verdict{Lead: code, Exit: contract.ExitUsage}, d)
	}
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func TestReadFailures(t *testing.T) {
	t.Chdir(t.TempDir())
	for script, code := range map[string]contract.Code{"exit 0": contract.Runtime, "echo unexpected; exit 1": contract.Runtime, "echo '{}'": contract.Runtime, "echo 'Failed to parse' >&2; exit 2": "UV_INVALID_PROJECT"} {
		installFakeUv(t, fakeProbe+script)
		c := provider.Call{Path: "uv self version", Printer: testPrinter(t), JSON: true}
		v := registry(t).Decide(Provider.Handlers[c.Path](t.Context(), c))
		if v.Lead != code || (code == "UV_INVALID_PROJECT" && v.Exit != contract.ExitUsage) || (code == contract.Runtime && v.Exit != contract.ExitRuntime) {
			t.Fatalf("%s: %+v", script, v)
		}
	}
}

func TestCancellation(t *testing.T) {
	for signal, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		marker := filepath.Join(t.TempDir(), "started")
		installFakeUv(t, fakeProbe+`: > "`+marker+`"; exec /bin/sleep 60`)
		c := provider.Call{Path: "uv self version", Printer: testPrinter(t), JSON: true}
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want}, func(ctx context.Context) contract.Outcome { return Provider.Handlers[c.Path](ctx, c) })
	}
}

func TestNoPublicationOnTruncationOrRace(t *testing.T) {
	for _, race := range []bool{true, false} {
		dir := t.TempDir()
		t.Chdir(dir)
		script := `printf '[project]\nname="demo"\n' > "$2/pyproject.toml"`
		if race {
			script = `printf 'kept' > 'new.toml'
printf '[project]\nname="demo"\nversion="0.1.0"\nrequires-python=">=3.12"\ndependencies=[]\n' > "$2/pyproject.toml"`
		}
		installFakeUv(t, fakeProbe+script)
		call := provider.Call{Path: "uv init", Args: []string{"demo", "new.toml"}, Printer: testPrinter(t), JSON: true}
		v := registry(t).Decide(write(t.Context(), call))
		b, err := os.ReadFile("new.toml")
		if race {
			if v.Lead != "UV_OUTPUT_CONFLICT" || v.Exit != contract.ExitRuntime || string(b) != "kept" {
				t.Fatalf("race: %+v %q", v, b)
			}
		} else if v.Lead != contract.Runtime || !os.IsNotExist(err) {
			t.Fatalf("truncation: %+v %v", v, err)
		}
	}
}

func TestOccupiedDirectory(t *testing.T) {
	installFakeUv(t, fakeProbe+"exit 1")
	dir := t.TempDir()
	providertest.Refuses(t, Provider, provider.Call{Path: "uv pip install", Args: []string{"demo.whl", dir}, Printer: testPrinter(t)}, contract.Verdict{Lead: "UV_OCCUPIED", Exit: contract.ExitUsage}, dir)
}

func TestCodeRequiresConsent(t *testing.T) {
	t.Chdir(t.TempDir())
	installFakeUv(t, fakeProbe+`: > EXECUTED; echo unexpected`)
	if os.WriteFile("hello.py", []byte("print(42)"), 0o600) != nil {
		t.Fatal("fixture")
	}
	c := provider.Call{Path: "uv run", Args: []string{"hello.py", "stdout.txt"}, Flags: map[string]string{"dry-run": "true"}, Printer: testPrinter(t), JSON: true, Mode: contract.NonInteractive}
	if v := registry(t).Decide(action(t.Context(), c)); v.Exit != contract.ExitOK {
		t.Fatal(v)
	}
	c.Flags = nil
	if v := registry(t).Decide(action(t.Context(), c)); v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
		t.Fatal(v)
	}
	for _, path := range []string{"EXECUTED", "stdout.txt"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal(path)
		}
	}
}

func TestMaliciousRecord(t *testing.T) {
	installFakeUv(t, fakeProbe+"exit 0")
	dir := t.TempDir()
	if err := os.Mkdir(dir+"/demo-1.dist-info", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/demo-1.dist-info/RECORD", []byte("../outside,,\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, provider.Call{Path: "uv pip uninstall", Args: []string{"demo", dir}, Printer: testPrinter(t)}, contract.Verdict{Lead: "UV_INVALID_PATH", Exit: contract.ExitUsage}, dir)
}

func TestUntrustedEnvironment(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, path := range []string{"pyproject.toml", "uv.lock"} {
		if err := os.WriteFile(path, []byte("version = 1"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	installFakeUv(t, fakeProbe+`
case "$*" in
*'--system --target'*) echo '[]' ;;
*'workspace metadata'*) test -n "$UV_PROJECT_ENVIRONMENT" || exit 1
echo '{"workspace_root":"/sample","resolution":{},"members":[]}' ;;
*) exit 1 ;;
esac`)
	for _, path := range []string{"uv workspace metadata", "uv pip list"} {
		c := provider.Call{Path: path, Args: []string{"."}, Printer: testPrinter(t), JSON: true}
		if v := registry(t).Decide(Provider.Handlers[path](t.Context(), c)); v.Exit != contract.ExitOK {
			t.Fatalf("%s: %+v", path, v)
		}
	}
}

func TestFullTextAndLeadingDash(t *testing.T) {
	t.Chdir(t.TempDir())
	installFakeUv(t, fakeProbe+`printf 'Usage: uv test\nCommands:\n%0300d\nlastline\n' 0`)
	var out bytes.Buffer
	c := provider.Call{Path: "uv manual", Printer: testPrinter(t), Stdout: &out}
	if v := registry(t).Decide(Provider.Handlers[c.Path](t.Context(), c)); v.Exit != contract.ExitOK || !strings.HasSuffix(out.String(), "\nlastline\n") {
		t.Fatal(v, out.String())
	}
	c = provider.Call{Path: "uv script", Args: []string{"-sample.py"}, Flags: map[string]string{"dry-run": "true"}, Printer: testPrinter(t), Stdout: &out}
	if v := registry(t).Decide(write(t.Context(), c)); v.Exit != contract.ExitOK || !strings.Contains(out.String(), "-sample.py") {
		t.Fatal(v)
	}
}

func TestBadInputs(t *testing.T) {
	t.Chdir(t.TempDir())
	installFakeUv(t, fakeProbe+"echo 'warning: Package(s) not found for: demo' >&2; exit 1")
	if err := os.WriteFile("pyproject.toml", []byte("["), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		args []string
		code contract.Code
	}{
		{"uv bump", []string{"next.toml"}, "UV_INVALID_PROJECT"},
		{"uv add", []string{"pyproject.toml", "--index", "next.toml"}, "UV_REQUIREMENT"},
		{"uv pip show", []string{".", "demo"}, "UV_NOT_FOUND"},
	} {
		c := provider.Call{Path: tc.path, Args: tc.args, JSON: true, Printer: testPrinter(t)}
		if v := registry(t).Decide(Provider.Handlers[c.Path](t.Context(), c)); v.Lead != tc.code || v.Exit != contract.ExitUsage {
			t.Fatal(tc.path, v)
		}
	}
}

func TestApprovedCommands(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "uv")
	if err != nil {
		t.Fatal(err)
	}
	if len(Provider.Handlers) != 56 {
		t.Fatalf("got %d handlers", len(Provider.Handlers))
	}
	for _, path := range []string{"uv auth login", "uv auth token", "uv auth logout", "uv venv", "uv sync", "uv tool install", "uv tool upgrade", "uv tool uninstall", "uv python install", "uv python upgrade"} {
		if _, ok := Provider.Handlers[path]; ok {
			t.Error("unexpected handler", path)
		}
		for _, cmd := range m.Commands {
			if strings.Join(cmd.Path, " ") == path {
				t.Error("unexpected command", path)
			}
		}
	}
	for _, path := range []string{"uv auth dir", "uv pip sync", "uv environment check", "uv python uninstall"} {
		if Provider.Handlers[path] == nil {
			t.Error("missing command", path)
		}
	}
}

func TestIncompleteEnvironment(t *testing.T) {
	installFakeUv(t, fakeProbe+"exit 1")
	t.Chdir(t.TempDir())
	const env = "state/tools/demo"
	if err := os.MkdirAll(env+"/lib/python3.14/site-packages", 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"pyproject.toml", "uv.lock", env + "/pyvenv.cfg"} {
		if err := os.WriteFile(name, []byte("version = 1"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tree := func() string {
		var b bytes.Buffer
		if err := tar.NewWriter(&b).AddFS(os.DirFS(".")); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	before := tree()
	for path, arg := range map[string]string{"uv environment check": env, "uv pip tree": env, "uv pip check": env, "uv tool list": "state", "uv tool outdated": "state"} {
		c := provider.Call{Path: path, Args: []string{arg}, Printer: testPrinter(t), JSON: true}
		v := registry(t).Decide(Provider.Handlers[path](t.Context(), c))
		if v.Lead != "UV_INCOMPLETE_ENVIRONMENT" || v.Exit != contract.ExitUsage || tree() != before {
			t.Error(path, v)
		}
	}
}
