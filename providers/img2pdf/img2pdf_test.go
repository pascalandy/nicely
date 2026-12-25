package img2pdf

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/img2pdf/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// fake answers with a file that the real img2pdf wrote in client/testdata. An extra script can act first.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo 'img2pdf 0.6.3'; exit 0; fi
[ "$LC_ALL$TZ$PYTHONUTF8$PYTHONPATH$PYTHONINSPECT" = CUTC1 ] || exit 9
name=plain
while [ $# -gt 0 ]; do case "$1" in
--output=*) out="${1#*=}";; --pdfa=*) name=archive;; --colorspace=L) name=gray;; --) shift; break;; esac; shift; done
EXTRA
exec /bin/cp "$DATA/$name.pdf.real" "$out"
`

type flags = map[string]string

func tool(t *testing.T, extra string) {
	t.Helper()
	bin := t.TempDir()
	script := strings.Replace(fake, "EXTRA", "DATA='"+data(t, "")+"'\n"+extra, 1)
	if err := os.WriteFile(filepath.Join(bin, "img2pdf"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func data(t *testing.T, name string) string {
	t.Helper()
	path, err := filepath.Abs("client/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// folder holds copies of the images, so a test can prove that no input changes.
func folder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{
		"wide.png", "photo.jpg", "cut.jpg", "gray.jp2", "moving.png", "srgb.icc", "v4.icc",
		"hole.jpg", "hole.png", "badpart.jp2", "cutthumb.mpo", "short.icc", "pages.tif",
	} {
		raw, err := os.ReadFile(data(t, name))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, name), string(raw))
		if name == "pages.tif" {
			writeFile(t, filepath.Join(dir, "cut.tif"), string(raw[:len(raw)-1]))
		}
	}
	writeFile(t, filepath.Join(dir, "old.pdf"), "old")
	writeFile(t, filepath.Join(dir, "empty.png"), "")
	return dir
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newCall(t *testing.T, verb string, f flags, args ...string) provider.Call {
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
	return provider.Call{Path: "img2pdf " + verb, Args: args, Flags: f, JSON: true, Printer: bundle.Printer("en")}
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func run(t *testing.T, call provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := write(t.Context(), call)
	answer, _ := out.Data.(fields)
	return registry(t).Decide(out), answer
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

// TestConflict changes the output while img2pdf runs.
func TestConflict(t *testing.T) {
	dir := folder(t)
	tool(t, `/bin/rm "`+dir+`/old.pdf"; echo new > "`+dir+`/old.pdf"`)
	v, _ := run(t, newCall(t, "convert", flags{"force": "true"}, dir+"/old.pdf", dir+"/wide.png"))
	if v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Fatalf("verdict %+v", v)
	}
	if raw, err := os.ReadFile(dir + "/old.pdf"); err != nil || string(raw) != "new\n" {
		t.Fatalf("the other writer lost its file: %q %v", raw, err)
	}
}

// TestCompetingWriter creates the output while img2pdf runs.
func TestCompetingWriter(t *testing.T) {
	dir := folder(t)
	tool(t, `echo new > "`+dir+`/x.pdf"`)
	v, _ := run(t, newCall(t, "convert", nil, dir+"/x.pdf", dir+"/wide.png"))
	if v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
		t.Fatalf("verdict %+v", v)
	}
	if raw, err := os.ReadFile(dir + "/x.pdf"); err != nil || string(raw) != "new\n" {
		t.Fatalf("the other writer lost its file: %q %v", raw, err)
	}
}

func TestTextAndMode(t *testing.T) {
	tool(t, "")
	dir := folder(t)
	t.Chdir(dir)
	writeFile(t, "-dash.png", "png")
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for _, tc := range []struct{ dry, want string }{{"true", "Would write"}, {"false", "Wrote"}} {
		var stdout bytes.Buffer
		call := newCall(t, "convert", flags{"dry-run": tc.dry}, "-x.pdf", "-dash.png")
		call.JSON, call.Stdout = false, &stdout
		v, _ := run(t, call)
		if v.Exit != 0 || !strings.HasPrefix(stdout.String(), tc.want) || !strings.Contains(stdout.String(), "Pages: 1. First page: 40 x 20 pt.") {
			t.Errorf("%+v %q", v, stdout.String())
		}
		info, err := os.Stat("-x.pdf")
		if tc.dry == "true" && err == nil || tc.dry == "false" && (err != nil || info.Mode().Perm() != 0o600) {
			t.Errorf("dry run %s left %v %v", tc.dry, info, err)
		}
	}
	if left, err := filepath.Glob(".ncly-*"); err != nil || len(left) > 0 {
		t.Errorf("left %v %v", left, err)
	}
}

func TestCancels(t *testing.T) {
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		dir, marker := folder(t), filepath.Join(t.TempDir(), "started")
		tool(t, `: > "`+marker+`"; exec /bin/sleep 10`)
		call := newCall(t, "convert", flags{"force": "true"}, dir+"/old.pdf", dir+"/wide.png")
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}},
			func(ctx context.Context) contract.Outcome { return write(ctx, call) })
	}
}
