package glances

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/glances/client"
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

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// fake installs a glances that answers the version probe, then runs script. In
// script, file is the export file and conf the configuration file.
func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	text := `#!/bin/sh
if [ "$1" = "--version" ]; then echo "Glances version: 5.0.0"; exit 0; fi
for word do
  case "$last" in --export-*-file) file=$word ;; --config) conf=$word ;; esac
  last=$word
done
` + script
	if err := os.WriteFile(filepath.Join(bin, "glances"), []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func prints(text string) string { return "/bin/cat <<'END'\n" + text + "\nEND\n" }

func saves(text string) string { return "/bin/cat > \"$file\" <<'END'\n" + text + "\nEND\n" }

func write(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func holds(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("%s holds %q, %v, want %q", path, got, err, want)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("other files stay: %v, %v", entries, err)
	}
}

func verdict(code contract.Code, exit contract.ExitCode) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: exit}
}

func newCall(t *testing.T, path string, args []string, flags ...string) provider.Call {
	t.Helper()
	c := provider.Call{Path: "glances " + path, Args: args, Flags: map[string]string{}, Lists: map[string][]string{}, Printer: testPrinter(t)}
	for i := 0; i < len(flags); i += 2 {
		if flags[i] == "plugin" {
			c.Lists["plugin"] = append(c.Lists["plugin"], flags[i+1])
		} else {
			c.Flags[flags[i]] = flags[i+1]
		}
	}
	return c
}

// refuses checks a writing command in both modes, and a reading one in its only mode.
func refuses(t *testing.T, call provider.Call, want contract.Verdict, paths ...string) {
	t.Helper()
	if strings.HasPrefix(call.Path, "glances export-") {
		providertest.Refuses(t, Provider, call, want, paths...)
		return
	}
	call.JSON = true
	if got := registry(t).Decide(Provider.Handlers[call.Path](t.Context(), call)); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func run(t *testing.T, call provider.Call) (fields, string) {
	t.Helper()
	var stdout bytes.Buffer
	call.Stdout = &stdout
	out := Provider.Handlers[call.Path](t.Context(), call)
	if len(out.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", out.Errors)
	}
	return out.Data.(fields), stdout.String()
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	for path, args := range map[string][]string{
		"read": {"cpu"}, "sample": {"cpu.total"}, "summary": nil, "modules": nil, "export-csv": {out}, "export-json": {out},
	} {
		refuses(t, newCall(t, path, args), verdict(contract.PrereqMissing, contract.ExitHuman), dir)
	}
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	in := func(name string) string { return filepath.Join(dir, name) }
	write(t, in("kept"), "kept")
	write(t, in("t.tpl"), "x")
	write(t, in("bin.tpl"), "\xff\xfe")
	write(t, in("big.tpl"), strings.Repeat("x", 1_000_001))
	write(t, in("closed.tpl"), "x")
	if err := os.Chmod(in("closed.tpl"), 0); err != nil {
		t.Fatal(err)
	}
	pipe := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	usage, runtime := verdict(contract.UsageInvalid, contract.ExitUsage), verdict(contract.Runtime, contract.ExitRuntime)
	missing, denied := verdict(client.CodePathNotFound, contract.ExitUsage), verdict(client.CodePermissionDenied, contract.ExitUsage)
	template := func(path string) provider.Call { return newCall(t, "summary", nil, "template", path) }
	const unused = "exit 9"
	for _, tc := range []struct {
		name, script string
		call         provider.Call
		want         contract.Verdict
	}{
		{"plugin that needs a configuration", unused, newCall(t, "read", []string{"ports"}), usage},
		{"interval zero", unused, newCall(t, "read", []string{"cpu"}, "interval", "0"), usage},
		{"interval too long", unused, newCall(t, "export-csv", []string{in("out")}, "interval", "3601"), usage},
		{"process as a sample", unused, newCall(t, "sample", []string{"processlist"}), usage},
		{"key in a statistic", unused, newCall(t, "sample", []string{"network.lo.is_up"}), usage},
		{"comma in a statistic", unused, newCall(t, "sample", []string{"cpu.total,mem"}), usage},
		{"empty field", unused, newCall(t, "sample", []string{"cpu."}), usage},
		{"repeated statistic", unused, newCall(t, "sample", []string{"cpu", "cpu.total"}), usage},
		{"no sample", unused, newCall(t, "sample", []string{"cpu"}, "samples", "0"), usage},
		{"too few cycles", unused, newCall(t, "export-csv", []string{in("out")}, "cycles", "2"), usage},
		{"process as CSV", unused, newCall(t, "export-csv", []string{in("out")}, "plugin", "processlist"), usage},
		{"plugin without an export", unused, newCall(t, "export-json", []string{in("out")}, "plugin", "version"), usage},
		{"occupied output", unused, newCall(t, "export-csv", []string{in("kept")}), verdict(contract.ConfirmationRequired, contract.ExitUsage)},
		{"folder as output", unused, newCall(t, "export-json", []string{dir}, "force", "true"), usage},
		{"empty output", unused, newCall(t, "export-json", []string{""}), usage},
		{"output in a missing folder", unused, newCall(t, "export-csv", []string{in("nope") + "/../out"}), missing},
		{"file as the output folder", unused, newCall(t, "export-json", []string{in("kept") + "/out"}), usage},
		{"long output name", unused, newCall(t, "export-csv", []string{in(strings.Repeat("n", 256))}), usage},
		{"missing template", unused, template(in("nope")), missing},
		{"missing template folder then dots", unused, template(in("nope") + "/../t.tpl"), missing},
		{"unreadable template", unused, template(in("closed.tpl")), denied},
		{"pipe as template", unused, template(pipe), usage},
		{"folder as template", unused, template(dir), usage},
		{"empty template name", unused, template(""), usage},
		{"binary template", unused, template(in("bin.tpl")), usage},
		{"large template", unused, template(in("big.tpl")), usage},
		{"template that fails", "echo '--fetch: the template failed: UndefinedError: nope' >&2; exit 2", template(in("t.tpl")), verdict(client.CodeInvalidTemplate, contract.ExitUsage)},
		{"template that divides by zero", `printf 'Traceback\n  File "<template>", line 1, in top-level template code\nZeroDivisionError: division by zero\n' >&2; exit 1`, template(in("t.tpl")), verdict(client.CodeInvalidTemplate, contract.ExitUsage)},
		{"traceback of glances", `printf 'Traceback\n  File "main.py", line 1, in main\nOSError: no\n' >&2; exit 1`, template(in("t.tpl")), runtime},
		{"unknown failure", "echo boom >&2; exit 2", template(in("t.tpl")), runtime},
		{"summary of another shape", prints("hello"), newCall(t, "summary", nil), runtime},
		{"modules of another shape", prints("hello"), newCall(t, "modules", nil), runtime},
		{"one refresh", prints(`{"cpu": {"user": 1}}`), newCall(t, "read", []string{"cpu"}), runtime},
		{"cut object", prints("{}\n" + `{"cpu": {"user": 1`), newCall(t, "read", []string{"cpu"}), runtime},
		{"number as a plugin", prints("{}\n" + `{"cpu": 1}`), newCall(t, "read", []string{"cpu"}), runtime},
		{"another plugin", prints("{}\n" + `{"cpu": {"a": 1}, "mem": {"a": 1}}`), newCall(t, "read", []string{"cpu"}), runtime},
		{"missing row", prints("cpu.total"), newCall(t, "sample", []string{"cpu.total"}), runtime},
		{"short row", prints("cpu.a,cpu.b\n1"), newCall(t, "sample", []string{"cpu"}), runtime},
		{"column of another plugin", prints("cpu.a,mem.a\n1,2"), newCall(t, "sample", []string{"cpu"}), runtime},
		{"unknown field", prints("fs./.nope,cpu.total\nN/A,2"), newCall(t, "sample", []string{"fs.nope", "cpu.total"}), verdict(client.CodeStatNotFound, contract.ExitUsage)},
		{"no column", prints("\n"), newCall(t, "sample", []string{"raid"}), verdict(client.CodeNoData, contract.ExitRuntime)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.script)
			refuses(t, tc.call, tc.want, in("kept"), in("t.tpl"))
		})
	}
}
