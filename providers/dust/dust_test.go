package dust

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/dust/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

const probe = `if [ "$1" = "--version" ]; then echo "Dust 1.2.8"; exit 0; fi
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

// fake installs a dust that answers the version probe, then runs script.
func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "dust"), []byte("#!/bin/sh\n"+probe+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

// prints answers with the JSON of dust.
func prints(json string) string { return "/bin/cat <<'END'\n" + json + "\nEND\n" }

// fails answers with a message on stderr.
func fails(text, exit string) string { return "/bin/cat >&2 <<'END'\n" + text + "\nEND\nexit " + exit }

func write(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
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
	in := func(name string) string { return filepath.Join(dir, name) }
	write(t, in("kept.txt"), "kept")
	write(t, in("empty.list"), "\n\r\n")
	write(t, in("latin.list"), "caf\xe9\n")
	write(t, in("missing.list"), in("kept.txt")+"\n"+in("nope")+"\n")
	write(t, in("missing0.list"), in("kept.txt")+"\x00"+in("nope")+"\x00")
	write(t, in("ok.list"), in("kept.txt"))
	write(t, in("large.list"), "")
	if err := os.Truncate(in("large.list"), 16_000_001); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(in("pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	own := func(code contract.Code) contract.Verdict {
		return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
	}
	paths := func(args ...string) provider.Call { return provider.Call{Path: "dust measure", Args: args} }
	flag := func(name, value string) provider.Call {
		return provider.Call{Path: "dust measure", Flags: map[string]string{name: value}}
	}
	both := func(name, value string) provider.Call {
		return provider.Call{Path: "dust measure", Args: []string{in("kept.txt")}, Flags: map[string]string{name: value}}
	}
	list := func(name, value string) provider.Call {
		return provider.Call{Path: "dust measure", Lists: map[string][]string{name: {value}}}
	}
	const unused = "exit 9"
	for _, tc := range []struct {
		name, script string
		call         provider.Call
		want         contract.Verdict
	}{
		{"missing path", unused, paths(in("kept.txt"), in("nope")), own(client.CodePathNotFound)},
		{"missing parent then dots", unused, paths(in("nope") + "/.."), own(client.CodePathNotFound)},
		{"empty path", unused, paths(""), usage},
		{"path not utf8", unused, paths("caf\xe9"), usage},
		{"named pipe", unused, paths(in("pipe")), usage},
		{"missing list", unused, flag("files-from", in("nope")), own(client.CodePathNotFound)},
		{"list is a folder", unused, flag("files-from", dir), usage},
		{"list without a path", unused, flag("files-from", in("empty.list")), usage},
		{"list not utf8", unused, flag("files-from", in("latin.list")), usage},
		{"missing listed path", unused, flag("files-from", in("missing.list")), own(client.CodePathNotFound)},
		{"missing listed path after nul", unused, flag("files0-from", in("missing0.list")), own(client.CodePathNotFound)},
		{"path beside a list", unused, both("files-from", in("ok.list")), usage},
		{"path beside a nul list", unused, both("files0-from", in("ok.list")), usage},
		{"ignore file not utf8", unused, flag("ignore-all-in-file", in("latin.list")), usage},
		{"ignore file too large", unused, flag("ignore-all-in-file", in("large.list")), usage},
		{"list too large", unused, flag("files-from", in("large.list")), usage},
		{"ignore file is a pipe", unused, flag("ignore-all-in-file", in("pipe")), usage},
		{"missing ignore file", unused, flag("ignore-all-in-file", in("nope")), own(client.CodePathNotFound)},
		{"empty list flag", unused, flag("files-from", ""), usage},
		{"no lines", unused, flag("number-of-lines", "0"), usage},
		{"too many lines", unused, flag("number-of-lines", "100001"), usage},
		{"negative depth", unused, flag("depth", "-1"), usage},
		{"words as days", unused, flag("mtime", "soon"), usage},
		{"fraction of days", unused, flag("ctime", "1.5"), usage},
		{"empty filter", unused, list("filter", ""), usage},
		{"filter not utf8", unused, list("filter", "\xe9"), usage},
		{"pattern", fails("Ignoring bad value for regex Syntax(\nregex parse error:", "1"), list("filter", "["), own(client.CodeInvalidPattern)},
		{"size with exit 0", fails("Ignoring invalid min-size: 1x", "0"), flag("min-size", "1x"), usage},
		{"empty size with exit 0", fails("Ignoring invalid min-size: ", "0"), flag("min-size", ""), usage},
		{"days of dust", fails(`Invalid value for time filter: "+1"`, "1"), flag("mtime", "+1"), usage},
		{"path vanished", fails("No such file or directory: a", "1"), paths(), own(client.CodePathNotFound)},
		{"unknown failure", fails("boom", "1"), paths(), failed},
		{"unknown message with exit 0", fails("boom", "0"), paths(), failed},
		{"no output with exit 0", "exit 0", paths(), failed},
		{"truncated output with exit 0", prints(`{"size":"1B","name":".","children":[`), paths(), failed},
		{"second document", prints(`{"size":"1B","name":".","children":[]} {}`), paths(), failed},
		{"missing field", prints(`{"size":"1B","name":"."}`), paths(), failed},
		{"rounded size", prints(`{"size":"4.0Ki","name":".","children":[]}`), paths(), failed},
		{"size without unit", prints(`{"size":"4","name":".","children":[]}`), paths(), failed},
		{"count with unit", prints(`{"size":"4B","name":".","children":[]}`), provider.Call{Path: "dust count"}, failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.script)
			refuses(t, tc.call, tc.want)
		})
	}
}

func TestUnreadablePaths(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a normal user, because root reads every folder")
	}
	fake(t, "exit 9")
	dir := t.TempDir()
	closed, list := filepath.Join(dir, "closed"), write(t, filepath.Join(dir, "list"), "a")
	if err := os.Mkdir(closed, 0o000); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(list, 0o000); err != nil {
		t.Fatal(err)
	}
	want := contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage}
	refuses(t, provider.Call{Path: "dust measure", Args: []string{closed}}, want)
	refuses(t, provider.Call{Path: "dust measure", Flags: map[string]string{"files-from": list}}, want)
}
