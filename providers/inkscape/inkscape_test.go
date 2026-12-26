package inkscape

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/inkscape/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func tool(t *testing.T, extra string) {
	bin := t.TempDir()
	data, err := filepath.Abs("client/testdata/drawing.png")
	if err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
if [ "$1" = --version ]; then echo 'Inkscape 1.4.4'; exit 0; fi
for arg; do case "$arg" in --export-filename=*) out="${arg#*=}";; esac; done
` + extra + "\nexec /bin/cp '" + data + "' \"$out\"\n"
	if err := os.WriteFile(filepath.Join(bin, "inkscape"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

type flags = map[string]string

func writeFile(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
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

// newCall takes the input first for each command.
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
	return provider.Call{Path: "inkscape " + verb, Args: args, Flags: f, JSON: true, Printer: bundle.Printer("en")}
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, dir+"/-a.svg", "<svg/>")
	out := dir + "/out.png"
	tool(t, "")
	for _, tc := range []struct {
		in, out, script string
		code            contract.Code
		exit            int
	}{
		{writeFile(t, dir+"/cut.svg", "<svg>"), out, "", client.BadInput, 2},
		{input, writeFile(t, dir+"/old.png", "old"), "", contract.ConfirmationRequired, 2},
		{input, dir + "/missing/../out.png", "", contract.UsageInvalid, 2},
		{input, out, `echo bad > "$out"; exit 0`, contract.Runtime, 1},
		{input, out, "exit 7", contract.Runtime, 1},
		{input, out, "echo 'No pages selected, getting first page only.' >&2", client.BadInput, 2},
	} {
		tool(t, tc.script)
		providertest.Refuses(t, Provider, newCall(t, "render", nil, tc.in, tc.out), contract.Verdict{Lead: tc.code, Exit: contract.ExitCode(tc.exit)}, dir)
	}
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, newCall(t, "render", nil, input, out), contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
}

func TestConflict(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir+"/in.svg", "<svg/>")
	out := writeFile(t, dir+"/out.png", "old")
	tool(t, "echo competitor > '"+out+"'")
	v := registry(t).Decide(run(t.Context(), newCall(t, "render", flags{"force": "true"}, in, out)))
	if v.Lead != client.Conflict || v.Exit != 1 {
		t.Fatal(v)
	}
	if b, _ := os.ReadFile(out); string(b) != "competitor\n" {
		t.Fatal("lost concurrent write")
	}
}

func TestText(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("a/b", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a/b", "link"); err != nil {
		t.Fatal(err)
	}
	in := writeFile(t, "-a.svg", "<svg/>")
	for _, dry := range []string{"true", "false"} {
		var buf bytes.Buffer
		c := newCall(t, "render", flags{"dry-run": dry}, in, "link/../out.png")
		c.JSON, c.Stdout = false, &buf
		result := run(t.Context(), c)
		if v := registry(t).Decide(result); v.Exit != 0 || !strings.Contains(buf.String(), "out.png") {
			t.Fatal(v, buf.String())
		}
		if _, err := os.Stat("a/out.png"); (err == nil) != (dry == "false") {
			t.Fatal(err)
		}
	}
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
		output := writeFile(t, filepath.Join(dir, "x.png"), "old")
		tool(t, `: > '`+marker+`'; exec /bin/sleep 60`)
		call := newCall(t, "render", flags{"force": "true"}, writeFile(t, filepath.Join(dir, "a.svg"), "<svg/>"), output)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return run(ctx, call)
		})
	}
}

func TestPrivateOutput(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	input := writeFile(t, dir+"/in.svg", "<svg/>")
	output := dir + "/draw.png"
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	c := newCall(t, "render", nil, input, output)
	if v := registry(t).Decide(run(t.Context(), c)); v.Exit != 0 {
		t.Fatal(v)
	}
	info, err := os.Stat(output)
	if err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatal(info, err)
	}
	got, err := os.ReadFile(output)
	want, readErr := os.ReadFile("client/testdata/drawing.png")
	if err != nil || readErr != nil || !bytes.Equal(got, want) {
		t.Fatal("published bytes changed")
	}
}
