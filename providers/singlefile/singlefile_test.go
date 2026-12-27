package singlefile

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestContract(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

type flags = map[string]string

func tool(t *testing.T, body string) {
	bin := t.TempDir()
	writeFile(t, bin+"/node", "#!/bin/sh\necho v26.15.1\n")
	writeFile(t, bin+"/single-file", "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 2.39.0; exit 0; fi\n"+body+"\n")
	writeFile(t, bin+"/chromium", "#!/bin/sh\necho Chromium 159.0.8154.112\n")
	writeFile(t, bin+"/sleep", "#!/bin/sh\necho sleep 9.12\n")
	t.Setenv("PATH", bin)
}

func writeFile(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func newCall(t *testing.T, verb string, f flags, input, output string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if f == nil {
		f = flags{}
	}
	args := []string{input, output}
	return provider.Call{Path: "singlefile " + verb, Args: args, Flags: f, JSON: true, Printer: bundle.Printer("en")}
}

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		signal os.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		dir, marker := t.TempDir(), filepath.Join(t.TempDir(), "started")
		output := writeFile(t, filepath.Join(dir, "x.html"), "old")
		tool(t, `: > '`+marker+`'; exec /bin/sleep 60`)
		call := newCall(t, "save", flags{"force": "true"}, writeFile(t, filepath.Join(dir, "a.html"), "<p>test</p>"), output)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return write(ctx, call)
		})
	}
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	src := writeFile(t, dir+"/a.html", "<p>test</p>")
	dest := dir + "/out.html"
	c := newCall(t, "save", nil, src, dest)
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
	tool(t, `echo "<html><head>" > "$2"`)
	if v := registry(t).Decide(write(t.Context(), c)); v.Lead != contract.Runtime {
		t.Fatal(v)
	}
}

func TestCaptureArguments(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, dir+"/-local page.html", "<p>before</p>")
	tool(t, `
test "$3" = '--blocked-url-pattern=^(?!file:|data:|blob:|about:)' || exit 1
test "$4" = '--browser-arg=--host-resolver-rules=MAP * ~NOTFOUND' || exit 1
case "$5" in --browser-executable-path=*/chromium) ;; *) exit 1 ;; esac
test "$6" = '--compress-html=false' || exit 1
test "$7" = '--insert-single-file-comment=false' || exit 1
test "$#" = 7 || exit 1
test "$2" = '--dump-content' || exit 1
echo '<html><head></head><body>Rendered</body></html>'`)
	c := newCall(t, "dump", nil, input, "")
	c.Args = c.Args[:1]
	out := read(t.Context(), c)
	if len(out.Errors) != 0 || out.Data.(fields)["html"] != "<html><head></head><body>Rendered</body></html>" {
		t.Fatal(out)
	}
	c.Args[0] = "file:" + input
	if v := registry(t).Decide(read(t.Context(), c)); v.Lead != contract.UsageInvalid {
		t.Fatal(v)
	}
}

func TestLocalPaths(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/child", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/child", "link"); err != nil {
		t.Fatal(err)
	}
	const right = "<html><head></head><body>RIGHT_PAGE</body></html>"
	writeFile(t, "real/page.html", right)
	writeFile(t, "page.html", "<html><head></head><body>WRONG_PAGE</body></html>")
	writeFile(t, "-page.html", right)
	tool(t, `case "$1" in /*) ;; *) exit 1 ;; esac
if [ "$2" = --dump-content ]; then /bin/cat "$1"; else /bin/cat "$1" > "$2"; fi`)
	for _, input := range []string{"link/../page.html", "-page.html", "missing/../page.html"} {
		for _, verb := range []string{"save", "dump"} {
			t.Run(verb+"/"+input, func(t *testing.T) {
				dest := t.TempDir() + "/copy.html"
				c := newCall(t, verb, nil, input, dest)
				if verb == "dump" {
					c.Args = c.Args[:1]
				}
				if input == "missing/../page.html" {
					if verb == "dump" {
						if v := registry(t).Decide(read(t.Context(), c)); v.Lead != contract.UsageInvalid || v.Exit != 2 {
							t.Fatal(v)
						}
						return
					}
					providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, filepath.Dir(dest))
					return
				}
				out := Provider.Handlers[c.Path](t.Context(), c)
				if len(out.Errors) != 0 {
					t.Fatal(out)
				}
				if verb == "dump" {
					if got := out.Data.(fields)["html"]; got != right {
						t.Fatal(got)
					}
				} else {
					checkFile(t, dest, right)
				}
			})
		}
	}
}

func checkFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("%s: got %q, %v", path, got, err)
	}
}

func TestOutputConflict(t *testing.T) {
	t.Chdir(t.TempDir())
	src := writeFile(t, "page.html", "source")
	tool(t, `printf competitor > copy.html
printf '<html><head></head></html>' > "$2"`)
	for _, replace := range []bool{false, true} {
		c := newCall(t, "save", nil, src, "copy.html")
		if replace {
			writeFile(t, "copy.html", "old")
			c.Flags["force"] = "true"
		}
		if v := registry(t).Decide(write(t.Context(), c)); v.Lead != "SINGLEFILE_OUTPUT_CONFLICT" || v.Exit != 1 {
			t.Fatal(v)
		}
		checkFile(t, "copy.html", "competitor")
		if files, err := os.ReadDir("."); err != nil || len(files) != 2 {
			t.Fatalf("unexpected files: %v, %v", files, err)
		}
	}
}

func TestPublication(t *testing.T) {
	t.Chdir(t.TempDir())
	defer syscall.Umask(syscall.Umask(0o077))
	const html = "<html><head></head><body>Rendered</body></html>"
	tool(t, `if [ "$2" = --dump-content ]; then printf '`+html+`'; else printf '`+html+`' > "$2"; fi`)
	src := writeFile(t, "page.html", "source")
	c := newCall(t, "save", nil, src, "copy.html")
	var stdout bytes.Buffer
	c.JSON, c.Stdout = false, &stdout
	run := func(want string) {
		t.Helper()
		stdout.Reset()
		if out := Provider.Handlers[c.Path](t.Context(), c); len(out.Errors) != 0 || stdout.String() != want+"\n" {
			t.Fatalf("outcome %v, stdout %q", out, stdout.String())
		}
	}
	c.Flags["dry-run"] = "true"
	run(`Would write "copy.html"`)
	delete(c.Flags, "dry-run")
	run(`Saved "copy.html"`)
	checkFile(t, "copy.html", html)
	if info, err := os.Stat("copy.html"); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("private output: %v, %v", info, err)
	}
	writeFile(t, "copy.html", "old")
	if err := os.Chmod("copy.html", 0o640); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}, "copy.html")
	checkFile(t, "copy.html", "old")
	c.Flags["force"] = "true"
	run(`Saved "copy.html"`)
	checkFile(t, "copy.html", html)
	if info, err := os.Stat("copy.html"); err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("replaced output: %v, %v", info, err)
	}
	c = newCall(t, "dump", nil, src, "")
	c.JSON, c.Stdout, c.Args = false, &stdout, c.Args[:1]
	run(html)
}
