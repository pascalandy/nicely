package resvg

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

type flags = map[string]string

func tool(t *testing.T, extra string) {
	t.Helper()
	bin := t.TempDir()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 1))); err != nil {
		t.Fatal(err)
	}
	src := writeFile(t, filepath.Join(bin, "fixture.png"), b.String())
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 0.51.0; exit; fi\n" + extra + "\n/bin/cp '" + src + "' \"$2\"\n"
	if err := os.WriteFile(filepath.Join(bin, "resvg"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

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
	return provider.Call{Path: "resvg " + verb, Args: args, Flags: f, JSON: true, Printer: bundle.Printer("en")}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, dir+"/a.svg", "<svg/>")
	old := writeFile(t, dir+"/old.png", "old")
	for _, tc := range []struct {
		script string
		code   contract.Code
		exit   contract.ExitCode
	}{
		{"echo 'Error: unexpected end of stream.' >&2; exit 1", "RESVG_INPUT_INVALID", 2},
		{"echo 'Error: SVG has an invalid size.' >&2; exit 1", "RESVG_INPUT_INVALID", 2},
		{`echo "Warning (in usvg::parser::shapes:138): Rect 'z' has an invalid 'width' value. Skipped." >&2
echo "Error: SVG doesn't have 'hid' ID." >&2; exit 1`, "RESVG_INPUT_INVALID", 2},
		{"echo Warning >&2; echo 'Error: unknown failure' >&2; exit 1", contract.Runtime, 1},
		{"echo other >&2; exit 1", contract.Runtime, 1},
		{"echo truncated > \"$2\"; exit", contract.Runtime, 1},
	} {
		tool(t, tc.script)
		providertest.Refuses(t, Provider, newCall(t, "render", flags{"force": "true"}, input, old), contract.Verdict{Lead: tc.code, Exit: tc.exit}, dir)
	}
	for _, f := range []flags{{"dpi": "9"}, {"zoom": "NaN"}, {"width": "-1"}, {"height": "2", "zoom": "2"}, {"stylesheet": "missing.css"}} {
		providertest.Refuses(t, Provider, newCall(t, "render", f, input, dir+"/out.png"), contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
	}
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, newCall(t, "render", nil, input, dir+"/out.png"), contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
}

func TestWarningOnSuccess(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, dir+"/warn.svg", "<svg/>")
	old := writeFile(t, dir+"/old.png", "old")
	tool(t, `echo "Warning (in usvg::parser::image:112): 'missing.png' is not a path to an image." >&2`)
	want := contract.Verdict{Lead: contract.Runtime, Exit: 1}
	providertest.Refuses(t, Provider, newCall(t, "render", nil, input, dir+"/new.png"), want, dir)
	providertest.Refuses(t, Provider, newCall(t, "render", flags{"force": "true"}, input, old), want, dir)
}

func TestCompetition(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, dir+"/a.svg", "<svg/>")
	output := dir + "/old.png"
	tool(t, "echo other > '"+output+"'")
	v, _ := run(t, newCall(t, "render", nil, input, output))
	created, err := os.ReadFile(output)
	if err != nil || v.Lead != contract.ConfirmationRequired || v.Exit != 2 || string(created) != "other\n" {
		t.Fatal(v, string(created), err)
	}
	writeFile(t, output, "first")
	v, _ = run(t, newCall(t, "render", flags{"force": "true"}, input, output))
	data, _ := os.ReadFile(output)
	if v.Lead != "RESVG_OUTPUT_CONFLICT" || v.Exit != 1 || string(data) != "other\n" {
		t.Fatal(v, string(data))
	}
}

func TestPaths(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "real/a.svg", "<svg/>")
	writeFile(t, "-a.svg", "<svg/>")
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for _, in := range []string{"-a.svg", "link/../a.svg"} {
		out := in + ".png"
		call := newCall(t, "render", nil, in, out)
		var b bytes.Buffer
		call.JSON = false
		call.Stdout = &b
		v, data := run(t, call)
		info, err := os.Stat(out)
		if v.Exit != 0 || data["width"] != 2 || err != nil || info.Mode().Perm() != 0o600 || !strings.Contains(b.String(), "Saved") {
			t.Fatal(v, data, err, b.String())
		}
	}
	providertest.Refuses(t, Provider, newCall(t, "render", nil, "missing/../-a.svg", "out.png"), contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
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
			return handle(ctx, call)
		})
	}
}
