package mise

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const guardMiseScript = fakeProbe + `
shift 2
case "$1 $2" in
"fmt --check") exit 0 ;;
"fmt "*) exit 0 ;;
"tasks ls") echo '[{"name":"greet","description":"Greet","depends":[]}]' ;;
"tasks info") echo '{"name":"greet","description":"Greet","depends":[]}' ;;
"tasks deps") echo 'greet' ;;
"tasks plan") echo 'greet' ;;
"tasks validate") echo '{"tasks_validated":1,"errors":0,"warnings":0}' ;;
"generate task-docs") echo '## greet' ;;
"run "*) echo 'local-task' ;;
"link "*) printf '%s\n' "$3" > "$MISE_DATA_DIR/linked" ;;
"ls --json") echo '{"demo":[{"version":"local","installed":true}]}' ;;
"where "*) cat "$MISE_DATA_DIR/linked" ;;
"exec "*) echo 'local-demo' ;;
"install-into "*)
	mkdir -p "$3/bin"
	printf '#!/bin/sh\necho ok\n' > "$3/bin/demo"
	chmod 755 "$3/bin/demo"
	printf 'note\n' > "$3/readme.txt"
	chmod 644 "$3/readme.txt"
	;;
*) exit 1 ;;
esac
`

type miseFixtures struct {
	config  string
	program string
	plugin  string
}

func makeFixtures(t *testing.T) miseFixtures {
	t.Helper()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "sample.toml")
	if err := os.WriteFile(cfg, []byte("[tasks.greet]\nrun = \"echo ok\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	prog := filepath.Join(dir, "demo.sh")
	if err := os.WriteFile(prog, []byte("#!/bin/sh\necho ok\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	plugin := filepath.Join(dir, "plugin")
	if err := os.MkdirAll(filepath.Join(plugin, "bin"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"install", "list-all"} {
		if err := os.WriteFile(filepath.Join(plugin, "bin", f), []byte("#!/bin/sh\necho 1.0.0\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return miseFixtures{config: cfg, program: prog, plugin: plugin}
}

func guardCall(t *testing.T, command, output string) provider.Call {
	t.Helper()
	installFakeMise(t, guardMiseScript)
	fx := makeFixtures(t)
	var args []string
	switch command {
	case "mise format", "mise check", "mise tasks list", "mise tasks validate", "mise tasks docs":
		args = []string{fx.config, output}
	case "mise tasks info", "mise tasks deps", "mise tasks plan", "mise run":
		args = []string{fx.config, "greet", output}
	case "mise list", "mise where", "mise exec":
		args = []string{"demo", fx.program, output}
	case "mise install-into":
		args = []string{"demo", "1.0.0", fx.plugin, output}
	default:
		t.Fatalf("unexpected command %q", command)
	}
	return provider.Call{
		Path:    command,
		Args:    args,
		Printer: testPrinter(t),
		Flags:   map[string]string{"force": "true"},
		JSON:    true,
	}
}

func TestColonTaskNameAcceptedByTaskCommands(t *testing.T) {
	installFakeMise(t, strings.ReplaceAll(guardMiseScript, "greet", "build:css"))
	fx := makeFixtures(t)
	for _, command := range []string{"mise tasks info", "mise tasks deps", "mise tasks plan", "mise run"} {
		t.Run(command, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out")
			c := provider.Call{Path: command, Args: []string{fx.config, "build:css", out}, Printer: testPrinter(t), Flags: map[string]string{"force": "true"}, JSON: true}
			v := registry(t).Decide(Provider.Handlers[command](t.Context(), c))
			if v.Exit != 0 {
				t.Fatalf("%s rejected colon task: %+v", command, v)
			}
		})
	}
}

func TestConfirmationAndDryRun(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "invoked")
	installFakeMise(t, fakeProbe+`: > "`+marker+`"; exit 99`)
	fx := makeFixtures(t)
	for _, tc := range []struct {
		path string
		args []string
	}{
		{"mise format", []string{fx.config, filepath.Join(t.TempDir(), "out")}},
		{"mise run", []string{fx.config, "greet", filepath.Join(t.TempDir(), "out")}},
		{"mise install-into", []string{"demo", "1.0.0", fx.plugin, filepath.Join(t.TempDir(), "out")}},
	} {
		outPath := tc.args[len(tc.args)-1]
		c := provider.Call{Path: tc.path, Args: tc.args, Printer: testPrinter(t), JSON: true}
		v := registry(t).Decide(Provider.Handlers[tc.path](t.Context(), c))
		if v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
			t.Fatalf("%s without force: got %+v", tc.path, v)
		}
		if _, err := os.Lstat(marker); !os.IsNotExist(err) {
			t.Fatalf("%s without force invoked mise", tc.path)
		}
		if _, err := os.Lstat(outPath); !os.IsNotExist(err) {
			t.Fatalf("%s without force created output", tc.path)
		}

		dry := provider.Call{Path: tc.path, Args: tc.args, Printer: testPrinter(t), Flags: map[string]string{"dry-run": "true"}, JSON: true}
		res := Provider.Handlers[tc.path](t.Context(), dry)
		v = registry(t).Decide(res)
		data, _ := res.Data.(map[string]any)
		checks, _ := data["pending_checks"].([]provider.PendingCheck)
		if v.Exit != 0 || res.Effect != contract.NoEffect || data["dry_run"] != true || len(checks) == 0 {
			t.Fatalf("%s dry-run: got %+v, verdict %+v", tc.path, res, v)
		}
		if _, err := os.Lstat(marker); !os.IsNotExist(err) {
			t.Fatalf("%s dry-run invoked mise", tc.path)
		}
		if _, err := os.Lstat(outPath); !os.IsNotExist(err) {
			t.Fatalf("%s dry-run created output", tc.path)
		}
	}
}

func TestCheckFormat(t *testing.T) {
	fx := makeFixtures(t)
	const diagnostic = "Following config files are not properly formatted:"
	for _, tc := range []struct {
		name, script, want string
		runtime            bool
	}{
		{"formatted", "exit 0", "true", false},
		{"unformatted", "echo '" + diagnostic + "' >&2; exit 1", "false", false},
		{"prefixed", "echo 'warn' >&2; echo '" + diagnostic + "' >&2; exit 1", "false", false},
		{"unmatched", "echo 'unexpected failure' >&2; exit 1", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installFakeMise(t, fakeProbe+tc.script)
			out := filepath.Join(t.TempDir(), "result")
			c := provider.Call{Path: "mise check", Args: []string{fx.config, out}, Printer: testPrinter(t), Flags: map[string]string{"force": "true"}, JSON: true}
			res := Provider.Handlers[c.Path](t.Context(), c)
			v := registry(t).Decide(res)
			data, err := os.ReadFile(out)
			if tc.runtime {
				if v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime || !os.IsNotExist(err) {
					t.Fatalf("got %+v, err=%v", v, err)
				}
				return
			}
			if v.Exit != 0 || err != nil || string(data) != tc.want {
				t.Fatalf("got %+v, data=%q, err=%v", v, data, err)
			}
		})
	}
}

func TestEmptyStdoutRefused(t *testing.T) {
	fx := makeFixtures(t)
	installFakeMise(t, fakeProbe+"exit 0")
	for _, tc := range []struct {
		path string
		args []string
	}{
		{"mise run", []string{fx.config, "greet", filepath.Join(t.TempDir(), "out")}},
		{"mise exec", []string{"demo", fx.program, filepath.Join(t.TempDir(), "out")}},
	} {
		out := tc.args[len(tc.args)-1]
		c := provider.Call{Path: tc.path, Args: tc.args, Printer: testPrinter(t), Flags: map[string]string{"force": "true"}, JSON: true}
		v := registry(t).Decide(Provider.Handlers[tc.path](t.Context(), c))
		if v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Fatalf("%s empty stdout: got %+v", tc.path, v)
		}
		if _, err := os.Lstat(out); !os.IsNotExist(err) {
			t.Fatalf("%s empty stdout created output", tc.path)
		}
	}
}

func TestInvalidReleaseAndDestinations(t *testing.T) {
	installFakeMise(t, guardMiseScript)
	fx := makeFixtures(t)
	dir := t.TempDir()
	wantInvalid := contract.Verdict{Lead: "MISE_INVALID_INPUT", Exit: contract.ExitUsage}

	for _, rel := range []string{"latest", "1", "1.2.3.4.5", "1.0.0-alpha"} {
		c := provider.Call{Path: "mise install-into", Args: []string{"demo", rel, fx.plugin, filepath.Join(dir, "out")}, Printer: testPrinter(t)}
		providertest.Refuses(t, Provider, c, wantInvalid, dir)
	}
	for _, dst := range []string{".", "..", "-", dir + "/", dir + "/.", dir + "/..", dir + "/missing/../out"} {
		cFmt := provider.Call{Path: "mise format", Args: []string{fx.config, dst}, Printer: testPrinter(t)}
		providertest.Refuses(t, Provider, cFmt, wantInvalid, dir)
		cInst := provider.Call{Path: "mise install-into", Args: []string{"demo", "1.0.0", fx.plugin, dst}, Printer: testPrinter(t)}
		providertest.Refuses(t, Provider, cInst, wantInvalid, dir)
	}

	work := t.TempDir()
	in := filepath.Join(work, "-sample.toml")
	if err := os.WriteFile(in, []byte("[tasks.greet]\nrun = \"echo ok\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)
	defer syscall.Umask(syscall.Umask(0o077))
	c := provider.Call{Path: "mise format", Args: []string{"-sample.toml", "-exported"}, Printer: testPrinter(t), Flags: map[string]string{"force": "true"}, JSON: true}
	v := registry(t).Decide(Provider.Handlers[c.Path](t.Context(), c))
	if v.Exit != 0 {
		t.Fatalf("leading dash failed: %+v", v)
	}
	st, err := os.Lstat("-exported")
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0o600 {
		t.Fatalf("leading dash output: st=%v, err=%v", st, err)
	}
}

func TestPublicationPreview(t *testing.T) {
	for command := range Provider.Handlers {
		switch command {
		case "mise version", "mise registry", "mise manual", "mise backends":
			continue
		}
		t.Run(command, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "new")
			call := guardCall(t, command, output)
			call.Flags["dry-run"] = "true"
			res := handle(t.Context(), call)
			data, _ := res.Data.(map[string]any)
			checks, _ := data["pending_checks"].([]provider.PendingCheck)
			want := "publication.link"
			if command == "mise install-into" {
				want = "publication.rename-noreplace"
			}
			if data["output"] != output || data["overwrite"] != false || len(checks) != 2 ||
				checks[0].ID != want || checks[1].ID != "execution" {
				t.Fatalf("unexpected preview: %+v", res)
			}
			if _, err := os.Lstat(output); !os.IsNotExist(err) {
				t.Fatalf("preview changed destination: %v", err)
			}
		})
	}
}
