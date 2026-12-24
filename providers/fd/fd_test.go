package fd

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/fd/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

const probe = `if [ "$1" = "--version" ]; then echo "fd 10.5.2"; exit 0; fi
`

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

// fake installs an fd that answers the version probe, then runs script.
func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "fd"), []byte("#!/bin/sh\n"+probe+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func run(call provider.Call) contract.Outcome {
	return Provider.Handlers[call.Path](context.Background(), call)
}

func data(t *testing.T, out contract.Outcome) fields {
	t.Helper()
	if len(out.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", out.Errors)
	}
	return out.Data.(fields)
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func refuses(t *testing.T, call provider.Call, want contract.Verdict) {
	t.Helper()
	call.Printer, call.JSON = testPrinter(t), true
	if got := registry(t).Decide(run(call)); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for path := range Provider.Handlers {
		refuses(t, provider.Call{Path: path}, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman})
	}
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	write(t, file, "kept")
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	own := func(code contract.Code) contract.Verdict {
		return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
	}
	stderr := func(text string, exit string) string {
		return "/bin/cat >&2 <<'END'\n" + text + "\nEND\nexit " + exit
	}
	if _, err := os.Stat("/bin/cat"); err != nil {
		t.Fatal(err)
	}
	find := func(flags map[string]string, args ...string) provider.Call {
		return provider.Call{Path: "fd find", Args: args, Flags: flags}
	}
	for _, tc := range []struct {
		name, script string
		call         provider.Call
		want         contract.Verdict
	}{
		{"missing folder", "exit 9", find(nil, "", filepath.Join(dir, "nope")), own(client.CodePathNotFound)},
		{"missing parent then dots", "exit 9", find(nil, "", filepath.Join(dir, "nope")+"/.."), own(client.CodePathNotFound)},
		{"file as folder", "exit 9", find(nil, "", file), usage},
		{"negative depth", "exit 9", find(map[string]string{"max-depth": "-1"}), usage},
		{"zero results", "exit 9", find(map[string]string{"max-results": "0"}), usage},
		{"empty extension", "exit 9", provider.Call{Path: "fd find", Lists: map[string][]string{"extension": {""}}}, usage},
		{"empty type", "exit 9", provider.Call{Path: "fd find", Lists: map[string][]string{"type": {""}}}, usage},
		{"empty exclude", "exit 9", provider.Call{Path: "fd find", Lists: map[string][]string{"exclude": {""}}}, usage},
		{"negative min depth", "exit 9", find(map[string]string{"min-depth": "-1"}), usage},
		{"too many results", "exit 9", find(map[string]string{"max-results": "100001"}), usage},
		{"exclude glob", stderr("[fd error]: error parsing glob '[': unclosed character class; missing ']'", "1"), provider.Call{Path: "fd find", Lists: map[string][]string{"exclude": {"["}}}, own(client.CodeInvalidPattern)},
		{"changed before", stderr("[fd error]: 'blah' is not a valid date or duration. See 'fd --help'.", "1"), find(map[string]string{"changed-before": "blah"}), usage},
		{"regex", stderr("[fd error]: regex parse error:", "1"), find(nil, "("), own(client.CodeInvalidPattern)},
		{"glob", stderr("[fd error]: error parsing glob '[': unclosed character class; missing ']'", "1"), find(nil, "["), own(client.CodeInvalidPattern)},
		{"large regex", stderr("[fd error]: Compiled regex exceeds size limit of 10485760 bytes.", "1"), find(nil, "x"), own(client.CodeInvalidPattern)},
		{"separator", stderr("[fd error]: The search pattern 'a/b' contains a path-separation character", "1"), find(nil, "a/b"), own(client.CodeInvalidPattern)},
		{"exists regex", stderr("[fd error]: regex parse error:", "1"), provider.Call{Path: "fd exists", Args: []string{"("}}, own(client.CodeInvalidPattern)},
		{"time", stderr("[fd error]: 'blah' is not a valid date or duration. See 'fd --help'.", "1"), find(map[string]string{"changed-within": "blah"}), usage},
		{"size", stderr("error: invalid value '1x' for '--size <size>'", "2"), find(map[string]string{"size": "1x"}), usage},
		{"unknown failure", stderr("boom", "1"), find(nil), contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		{"exists unknown failure", stderr("boom", "1"), provider.Call{Path: "fd exists"}, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		{"unknown message with exit 0", stderr("boom", "0"), find(nil), contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		{"truncated output with exit 0", `printf './a\0./b'`, find(nil), contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.script)
			refuses(t, tc.call, tc.want)
		})
	}
}

func TestUnreadableFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	fake(t, "exit 9")
	dir := filepath.Join(t.TempDir(), "closed")
	if err := os.Mkdir(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	call := provider.Call{Path: "fd find", Args: []string{"", dir}, Printer: testPrinter(t), JSON: true}
	if v := registry(t).Decide(run(call)); v.Lead != client.CodePermissionDenied || v.Exit != contract.ExitUsage {
		t.Fatalf("got %+v", v)
	}
}

func TestIncompleteSearchIsReported(t *testing.T) {
	fake(t, `echo "[fd error]: ./deny: Permission denied (os error 13)" >&2
printf './b\0./a\nb\0./x\377\0./z\0'`)
	var stdout bytes.Buffer
	out := run(provider.Call{Path: "fd find", Flags: map[string]string{"max-results": "3"}, Printer: testPrinter(t), Stdout: &stdout})
	got := data(t, out)
	if got["count"] != 2 || got["truncated"] != true || got["non_utf8"] != 1 || got["search_errors"] != 1 {
		t.Fatalf("got %+v", got)
	}
	want := "\"./a\\nb\"\n./b\nMatches: 2\n"
	if !strings.HasPrefix(stdout.String(), want) || !strings.Contains(stdout.String(), "Raise --max-results") {
		t.Fatalf("stdout %q", stdout.String())
	}
}

func TestExistsSeparatesNoMatchFromErrors(t *testing.T) {
	call := provider.Call{Path: "fd exists", Printer: testPrinter(t), JSON: true}
	fake(t, `echo "[fd error]: ./deny: Permission denied (os error 13)" >&2; exit 1`)
	if got := data(t, run(call)); got["found"] != false || got["search_errors"] != 1 {
		t.Fatalf("got %+v", got)
	}
	fake(t, "exit 0")
	if got := data(t, run(call)); got["found"] != true || got["search_errors"] != 0 {
		t.Fatalf("got %+v", got)
	}
}
