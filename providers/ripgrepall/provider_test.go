package ripgrepall

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/ripgrepall/client"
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

func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	for name, v := range map[string]string{"rga": "0.10.10", "rg": "16.0.0", "ffmpeg": "9.1", "ffprobe": "9.1", "pandoc": "3.11", "pdftotext": "26.12.0"} {
		probe := "#!/bin/sh\ncase \"$1\" in --version|-v|-version) echo " + name + " " + v + "; exit 0;; esac\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(probe+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
}

func TestCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

// answers is the start of a fake: rg accepts the pattern, ffmpeg finds no damage, and the first small file fills the cache.
const answers = `case "$0" in */rg|*/ffmpeg) exit 1;; esac
for last do :; done
case "$last" in */first.gz) exit 0;; esac
`

func usage(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

func ask(t *testing.T, verb string, args ...string) provider.Call {
	t.Helper()
	return provider.Call{Path: "ripgrepall " + verb, Args: args, Printer: testPrinter(t)}
}

func files1(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := os.WriteFile(name, []byte("abc"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// TestMissing runs every command without its programs.
func TestMissing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", "")
	for path := range Provider.Handlers {
		refuses(t, provider.Call{Path: path, Args: []string{dir, dir}, Printer: testPrinter(t)}, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman})
	}
}

func TestRefusals(t *testing.T) {
	t.Chdir(t.TempDir())
	files1(t, "a.txt")
	call := ask(t, "search", "alpha", ".")
	runtime := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for _, script := range []string{"exit 3", "exit 2", "echo '{}'", "echo '{'", "echo 'oops' >&2; exit 1", "echo 'rg: something new' >&2; exit 2"} {
		fake(t, answers+script)
		refuses(t, call, runtime)
	}
	fake(t, "echo 'rg: any reason' >&2; exit 2")
	refuses(t, call, usage(client.CodePatternInvalid))
	fake(t, answers+"exit 1")
	if err := syscall.Mkfifo("pipe", 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"missing", "missing/..", "pipe"} {
		refuses(t, ask(t, "search", "alpha", path), usage(client.CodePathInvalid))
		refuses(t, provider.Call{Path: "ripgrepall files", Args: []string{path}, Printer: testPrinter(t)}, usage(client.CodePathInvalid))
	}
	if os.Geteuid() == 0 {
		return
	}
	if err := os.Mkdir("closed", 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod("a.txt", 0); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"closed", "a.txt"} {
		refuses(t, ask(t, "search", "alpha", path), usage(client.CodePathInvalid))
	}
}

// TestSkipped keeps the results of the good files of a folder, and refuses the only file.
func TestSkipped(t *testing.T) {
	t.Chdir(t.TempDir())
	files1(t, "bad.pdf", "cut.mkv")
	fake(t, `case "$0" in */rg) exit 1;; */ffmpeg) echo '[in] File ended prematurely' >&2; exit 0;; esac
case "$*" in */first.gz) exit 0;; *' --files '*) printf './cut.mkv\000./bad.pdf\000./caf\351\351.mkv\000'; exit 0;; *--files-without-match*) printf './cut.mkv\000a.txt\000'; echo 'rg: ./c.txt: Permission denied (os error 13)' >&2; exit 2;; esac
printf 'z.txt\0002\na.txt\0001\n'
[ "$PART" = 1 ] && exit 0
echo 'rg: ./c.txt: Permission denied (os error 13)' >&2
echo 'rg: ./caf��.mkv: Permission denied (os error 13)' >&2
echo "rg: bad.pdf: preprocessor command failed: '\"rga-preproc\" \"bad.pdf\"': " >&2
printf -- '-----\n/x/bad.pdf adapter: poppler\nError: during preprocessing\n\nCaused by:\n    0: first\n    1: no trailer\n    2: ExitStatus(unix_wait_status(256))\n-----\n' >&2
exit 2`)
	out := handle(t, ask(t, "count", "a", "."))
	data := out.Data.(fields)
	want := []client.Skip{{Path: "./c.txt", Reason: "Permission denied"}, {Path: "./caf\uFFFD.mkv", Reason: "Permission denied"}, {Path: "./cut.mkv", Reason: "File ended prematurely"}, {Path: "bad.pdf", Reason: "no trailer"}}
	if v := registry(t).Decide(out); v.Exit != 0 || len(out.Warnings) != 1 || out.Warnings[0].Code != client.WarnFilesSkipped || data["count"] != 3 || !slices.Equal(data["skipped"].([]client.Skip), want) {
		t.Errorf("%+v %+v", v, out)
	}
	if e := data["entries"].([]client.Entry); e[0].Path != "a.txt" || *e[1].Count != 2 {
		t.Errorf("%+v", e)
	}
	if data := handle(t, ask(t, "unmatched", "a", ".")).Data.(fields); data["count"] != 1 || data["entries"].([]client.Entry)[0].Path != "a.txt" || len(data["skipped"].([]client.Skip)) != 3 {
		t.Errorf("%+v", data)
	}
	refuses(t, ask(t, "count", "a", "bad.pdf"), usage(client.CodeFileUnreadable))
	t.Setenv("PART", "1")
	refuses(t, ask(t, "count", "a", "cut.mkv"), usage(client.CodeFileUnreadable))
}

func TestPaths(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	files1(t, "-notes", "real/notes")
	fake(t, answers+`case "$last" in ./-notes|link/../notes) printf '%s\0002\n' "$last";; *) exit 3;; esac`)
	for _, path := range []string{"-notes", "link/../notes"} {
		for _, jsonMode := range []bool{true, false} {
			var out bytes.Buffer
			call := ask(t, "count", "a", path)
			call.Stdout, call.JSON = &out, jsonMode
			result := handle(t, call)
			if len(result.Errors) > 0 || result.Data.(fields)["count"] != 2 || strings.Contains(out.String(), "Total: 2") == jsonMode {
				t.Fatalf("%+v %q", result, out.String())
			}
		}
	}
}

// TestText keeps a printable line as it is, and reads a line that is not UTF-8.
func TestText(t *testing.T) {
	t.Chdir(t.TempDir())
	files1(t, "a.txt")
	fake(t, answers+`cat='{"type":"begin","data":{}}
{"type":"match","data":{"path":{"text":"a.txt"},"lines":{"text":"say \"a\\b\"\n"},"line_number":1}}
{"type":"match","data":{"path":{"text":"a.txt"},"lines":{"bytes":"Y2Fm6SBh"},"line_number":2}}
{"type":"match","data":{"path":{"text":"a.txt"},"lines":{"text":"\u001b[1m"},"line_number":3}}
{"type":"summary","data":{"stats":{"matched_lines":3,"matches":3,"searches":1,"bytes_searched":9}}}'
printf '%s\n' "$cat"`)
	var out bytes.Buffer
	call := ask(t, "search", "a", "a.txt")
	call.Stdout = &out
	if v := registry(t).Decide(handle(t, call)); v.Exit != 0 {
		t.Fatalf("%+v", v)
	}
	want := "a.txt:1: say \"a\\b\"\na.txt:2: caf\uFFFD a\na.txt:3: \"\\x1b[1m\"\nMatches: 3, files searched: 1, bytes searched: 9\nTotal: 3\n"
	if out.String() != want {
		t.Errorf("%q\n%q", out.String(), want)
	}
}

func TestCancellation(t *testing.T) {
	kept := filepath.Join(t.TempDir(), "kept")
	marker := filepath.Join(t.TempDir(), "started")
	if err := os.WriteFile(kept, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		t.Run(tc.signal.String(), func(t *testing.T) {
			_ = os.Remove(marker)
			fake(t, `: > "`+marker+`"
exec /bin/sleep 10
`)
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{kept}}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers["ripgrepall adapters"](ctx, provider.Call{Path: "ripgrepall adapters", JSON: true, Printer: testPrinter(t)})
			})
		})
	}
}

func handle(t *testing.T, call provider.Call) contract.Outcome {
	t.Helper()
	return Provider.Handlers[call.Path](t.Context(), call)
}

// Read-only commands have no dry run, so check both output modes directly.
func refuses(t *testing.T, call provider.Call, want contract.Verdict) {
	t.Helper()
	for _, mode := range []bool{true, false} {
		call.JSON = mode
		if got := registry(t).Decide(handle(t, call)); got != want {
			t.Fatalf("%s %q: got %+v want %+v", call.Path, call.Args, got, want)
		}
	}
}
