package svgo

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/svgo/client"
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
	writeFile(t, bin+"/svgo", "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 4.1.0; exit 0; fi\n"+body+"\n")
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
	return provider.Call{Path: "svgo " + verb, Args: args, Flags: f, JSON: true, Printer: bundle.Printer("en")}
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
		output := writeFile(t, filepath.Join(dir, "x.svg"), "old")
		tool(t, `: > '`+marker+`'; exec /bin/sleep 60`)
		call := newCall(t, "optimize", flags{"force": "true"}, writeFile(t, filepath.Join(dir, "a.svg"), "<svg/>"), output)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return write(ctx, call)
		})
	}
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	src := writeFile(t, dir+"/a.svg", "<svg/>")
	dest := dir + "/out.svg"
	c := newCall(t, "optimize", nil, src, dest)
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
	tool(t, "echo '<svg>'")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
	for _, bad := range []string{"<svg>", "<svg/>junk", "<svg/><svg/>", "<html/>"} {
		writeFile(t, src, bad)
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.Invalid, Exit: 2}, dir)
	}
}

func TestConflict(t *testing.T) {
	dir := t.TempDir()
	dest := dir + "/out.svg"
	tool(t, "echo competitor > '"+dest+"'; echo '<svg/>'")
	c := newCall(t, "optimize", nil, writeFile(t, dir+"/a.svg", "<svg/>"), dest)
	o := write(t.Context(), c)
	b, err := os.ReadFile(dest)
	if registry(t).Decide(o).Exit != 1 || err != nil || string(b) != "competitor\n" || len(o.Errors) != 1 || o.Errors[0].Code != client.Conflict {
		t.Fatal(o, err)
	}
}

func TestText(t *testing.T) {
	tool(t, "printf '<svg/>'")
	dir := t.TempDir()
	input := writeFile(t, dir+"/-logo.svg", "<svg><!-- comment --></svg>")
	output := dir + "/out.svg"
	for _, dry := range []bool{true, false} {
		c := newCall(t, "optimize", nil, input, output)
		var buf bytes.Buffer
		c.Stdout, c.JSON = &buf, false
		want := "Saved"
		if dry {
			c.Flags["dry-run"] = "true"
			want = "Would write"
		}
		o := write(t.Context(), c)
		if registry(t).Decide(o).Exit != 0 || !strings.HasPrefix(buf.String(), want) {
			t.Fatal(buf.String(), o)
		}
		b, err := os.ReadFile(output)
		if dry && !os.IsNotExist(err) || !dry && string(b) != "<svg/>" {
			t.Fatal(err, string(b))
		}
	}
}

func TestReads(t *testing.T) {
	dir := t.TempDir()
	src := writeFile(t, dir+"/a.svg", "<svg/>")
	for _, tc := range []struct {
		verb, body, path string
		code             contract.Code
		exit             int
	}{
		{"plugins", "echo 'new format'", "", contract.Runtime, 1},
		{"plugins", "echo 'Currently available plugins:'; echo ' [ example ] description'", "", "", 0},
		{"uri", "echo 'data:image/svg+xml;base64,PHN2Zz4='", src, contract.Runtime, 1},
		{"uri", "printf 'data:image/svg+xml;base64,PHN2Zy8+'", src, "", 0},
		{"folder", "printf '<svg/>'", dir, "", 0},
		{"folder", "printf '<svg>'", dir, contract.Runtime, 1},
		{"uri", "echo 'SvgoParserError: bad' >&2; exit 1", src, client.Invalid, 2},
		{"uri", "exit 1", src, contract.Runtime, 1},
	} {
		tool(t, tc.body)
		c := newCall(t, tc.verb, nil, tc.path, "")
		result := read(t.Context(), c)
		v := registry(t).Decide(result)
		if int(v.Exit) != tc.exit || v.Lead != tc.code {
			t.Errorf("%s: %+v", tc.body, v)
		}
	}
}
