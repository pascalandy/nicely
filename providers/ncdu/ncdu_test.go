package ncdu

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/ncdu/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const (
	plain    = `[1,2,{},[{"name":"/x"},{"name":"a","asize":5,"dsize":4096},{"name":"b","excluded":"pattern"}]]`
	extended = `[1,2,{},[{"name":"/x","uid":1},{"name":"a","asize":5,"dsize":4096},{"name":"b","excluded":"pattern"}]]`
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

// fake installs an ncdu that answers the version probe, then runs script.
func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	text := "#!/bin/sh\n" + `if [ "$1" = "--version" ]; then echo "ncdu 2.9.2"; exit 0; fi` + "\n" + script
	if err := os.WriteFile(filepath.Join(bin, "ncdu"), []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

// prints answers each call with one export.
func prints(export string) string { return "/bin/cat <<'END'\n" + export + "\nEND\n" }

// reads answers a scan with scan, and a call with -f with the export that it names.
func reads(scan string) string {
	return `for word do
  [ "$last" = "-f" ] && exec /bin/cat "$word"
  last=$word
done
` + scan
}

// fails answers as ncdu does, after its clear sequence.
func fails(text string) string { return `printf '\033[J` + text + `\n' >&2; exit 1` }

func write(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func usage() contract.Verdict {
	return contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
}

func own(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	source := write(t, filepath.Join(dir, "in.json"), plain)
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for path, input := range map[string]string{"ncdu export": dir, "ncdu convert": source} {
		call := provider.Call{Path: path, Args: []string{input, filepath.Join(dir, "out.json")}, Printer: testPrinter(t)}
		providertest.Refuses(t, Provider, call, want, dir)
	}
}

func TestRefusalsInBothModes(t *testing.T) {
	dir := t.TempDir()
	in := func(name string) string { return filepath.Join(dir, name) }
	source := write(t, in("in.json"), plain)
	write(t, in("kept.json"), "kept")
	write(t, in("list"), "a")
	write(t, in("old.bin"), "\xbfncduEX1rest")
	if err := os.Mkdir(in("folder"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("in.json", in("alias.json")); err != nil {
		t.Fatal(err)
	}
	pipe := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	call := func(verb, input, output string, flags ...string) provider.Call {
		c := provider.Call{Path: "ncdu " + verb, Args: []string{input, output}, Flags: map[string]string{}, Printer: testPrinter(t)}
		for i := 0; i < len(flags); i += 2 {
			c.Flags[flags[i]] = flags[i+1]
		}
		return c
	}
	emptyPattern := call("export", dir, in("out"))
	emptyPattern.Lists = map[string][]string{"exclude": {"a", ""}}
	const unused = "exit 9"
	for _, tc := range []struct {
		name, script string
		call         provider.Call
		want         contract.Verdict
	}{
		{"missing folder", unused, call("export", in("nope"), in("out")), own(client.CodePathNotFound)},
		{"missing parent then dots", unused, call("export", in("nope")+"/..", in("out")), own(client.CodePathNotFound)},
		{"empty folder name", unused, call("export", "", in("out")), usage()},
		{"file as folder", unused, call("export", source, in("out")), usage()},
		{"empty pattern", unused, emptyPattern, usage()},
		{"empty pattern file name", unused, call("export", dir, in("out"), "exclude-from", ""), usage()},
		{"missing pattern file", unused, call("export", dir, in("out"), "exclude-from", in("nope")), own(client.CodePathNotFound)},
		{"pipe as pattern file", unused, call("export", dir, in("out"), "exclude-from", pipe), usage()},
		{"pattern file as output", unused, call("export", dir, in("list"), "exclude-from", in("list"), "force", "true"), usage()},
		{"occupied export", unused, call("export", dir, in("kept.json")), own(contract.ConfirmationRequired)},
		{"folder as output", unused, call("export", dir, in("folder"), "force", "true"), usage()},
		{"empty output", unused, call("export", dir, ""), usage()},
		{"output in a missing folder", unused, call("export", dir, in("nope")+"/out"), own(client.CodePathNotFound)},
		{"level without compress", unused, call("export", dir, in("out"), "compress-level", "3"), usage()},
		{"level zero", unused, call("export", dir, in("out"), "compress", "true", "compress-level", "0"), usage()},
		{"level twenty", unused, call("convert", source, in("out"), "compress", "true", "compress-level", "20"), usage()},
		{"level word", unused, call("convert", source, in("out"), "compress", "true", "compress-level", "best"), usage()},
		{"missing export", unused, call("convert", in("nope"), in("out")), own(client.CodePathNotFound)},
		{"pipe as export", unused, call("convert", pipe, in("out")), usage()},
		{"folder as export", unused, call("convert", dir, in("out")), usage()},
		{"binary export", unused, call("convert", in("old.bin"), in("out")), own(client.CodeInvalidExport)},
		{"occupied conversion", unused, call("convert", source, in("kept.json")), own(contract.ConfirmationRequired)},
		{"output is the export", unused, call("convert", source, source, "force", "true"), usage()},
		{"output is a link to the export", unused, call("convert", source, in("alias.json"), "force", "true"), usage()},
		{"damaged export", fails("Error importing file on line 4:10: invalid character in string."), call("convert", source, in("out")), own(client.CodeInvalidExport)},
		{"empty export", fails("Error reading file x: Unexpected end of file."), call("convert", source, in("out")), own(client.CodeInvalidExport)},
		{"unknown failure", fails("boom"), call("convert", source, in("out")), contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		{"truncated output with exit 0", prints(plain[:40]), call("convert", source, in("out")), contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.script)
			providertest.Refuses(t, Provider, tc.call, tc.want, dir)
		})
	}
}

func TestUnreadablePaths(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a normal user, because root reads every folder")
	}
	fake(t, "exit 9")
	dir, out := t.TempDir(), filepath.Join(t.TempDir(), "out")
	source := write(t, filepath.Join(dir, "in.json"), plain)
	for _, path := range []string{source, dir} {
		if err := os.Chmod(path, 0o000); err != nil {
			t.Fatal(err)
		}
		verb := "ncdu convert"
		if path == dir {
			verb = "ncdu export"
		}
		call := provider.Call{Path: verb, Args: []string{path, out}, Printer: testPrinter(t)}
		providertest.Refuses(t, Provider, call, own(client.CodePermissionDenied), filepath.Dir(out))
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
}

// TestScanFailures covers what only a scan can find, after a dry run that passes.
func TestScanFailures(t *testing.T) {
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for _, tc := range []struct {
		name, script string
		want         contract.Verdict
	}{
		{"folder vanished", fails("Error opening directory: No such file or directory."), own(client.CodePathNotFound)},
		{"folder closed", fails("Error opening directory: Access denied."), own(client.CodePermissionDenied)},
		{"long pattern", fails("Error reading excludes from x: StreamTooLong."), usage()},
		{"unknown failure", fails("boom"), failed},
		{"no output with exit 0", "exit 0", failed},
		{"truncated output with exit 0", reads(prints(strings.TrimSuffix(plain, "]"))), failed},
		{"stage refused", `case "$*" in *" -f "*) ` + fails("Error importing file on line 1:1: x") + `;; esac` + "\n" + prints(plain), failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.script)
			dir := t.TempDir()
			kept := write(t, filepath.Join(dir, "kept.json"), "kept")
			call := provider.Call{Path: "ncdu export", Args: []string{dir, kept}, Flags: map[string]string{"force": "true"}, Printer: testPrinter(t), JSON: true}
			if got := registry(t).Decide(handleExport(t.Context(), call)); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			onlyFile(t, kept, "kept")
		})
	}
}

// onlyFile checks that a folder holds one file with this text.
func onlyFile(t *testing.T, path, want string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || len(entries) != 1 || string(got) != want {
		t.Fatalf("got %q among %v, %v, want %q alone", got, entries, err, want)
	}
}
