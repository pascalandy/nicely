package librsvg

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/librsvg/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestFormats(t *testing.T) {
	tool(t, "")
	t.Setenv("TMPDIR", t.TempDir())
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	input := writeFile(t, filepath.Join(t.TempDir(), "draw.svg"), "<svg/>")
	for _, tc := range []struct {
		verb, output, format, want string
		width                      float64
		key                        string
		value                      any
	}{
		{"render", "x.png", "", "draw.png", 40, "visible_pixels", 188},
		{"pages", "x.pdf", "", "draw.pdf", 30, "pages", 1},
		{"pages", "x", "pdf1.4", "draw.pdf1.4", 30, "pages", 1},
		{"pages", "x.ps", "", "draw.ps", 30, "pages", 1},
		{"pages", "x.eps", "", "draw.eps", 24, "pages", 1},
		{"flatten", "x.SVG", "", "draw.svg", 40, "elements", 2},
	} {
		dir := t.TempDir()
		output, f := filepath.Join(dir, tc.output), flags{}
		if tc.format != "" {
			f["format"] = tc.format
		}
		dry := flags{"dry-run": "true", "format": tc.format}
		v, data := run(t, newCall(t, tc.verb, dry, input, output))
		if v.Exit != 0 || data["overwrite"] != false || data["width"] != tc.width || data[tc.key] != tc.value || names(t, dir) != "" {
			t.Errorf("dry run of %s: %+v %v", tc.want, v, data)
		}
		v, data = run(t, newCall(t, tc.verb, f, input, output))
		got, _ := os.ReadFile(output)
		want, err := os.ReadFile("client/testdata/" + tc.want + ".real")
		if err != nil || v.Exit != 0 || !bytes.Equal(got, want) || data["bytes_written"] != int64(len(want)) || data["width"] != tc.width || data[tc.key] != tc.value {
			t.Fatalf("%s: %+v %v", tc.want, v, data)
		}
		if info, err := os.Stat(output); err != nil || info.Mode().Perm() != 0o600 || names(t, dir) != tc.output {
			t.Errorf("%s: wrong mode or leftover files: %s", tc.want, names(t, dir))
		}
	}
	if left := names(t, os.Getenv("TMPDIR")); left != "" {
		t.Errorf("a dry run left %s", left)
	}
}

func TestSeveralInputs(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "draw.svg"), "<svg/>")
	call := newCall(t, "pages", nil, input, filepath.Join(dir, "x.pdf"))
	call.Args = append(call.Args, input)
	if v, data := run(t, call); v.Exit != 0 || data["pages"] != 2 {
		t.Errorf("%+v %v", v, data)
	}
	for _, format := range []string{"eps", "pdf1.4", "pdf1.7"} {
		call := newCall(t, "pages", flags{"format": format}, input, filepath.Join(dir, "y"))
		call.Args = append(call.Args, input)
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	}
}

func TestAllowMissing(t *testing.T) {
	tool(t, `echo 'could not load image "b.png": gone'`)
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.svg"), "<svg/>")
	if v, data := run(t, newCall(t, "render", flags{"allow-missing": "true"}, input, filepath.Join(dir, "x.png"))); v.Exit != 0 || data["missing_resources"] != 1 {
		t.Errorf("%+v %v", v, data)
	}
}

func TestPaths(t *testing.T) {
	tool(t, `[ -f "$1" ] || exit 8`)
	t.Chdir(t.TempDir())
	for _, dir := range []string{"-in", "file:", "real/deep"} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ input, output, file string }{
		{"-in/a.svg", "-x.png", "-x.png"}, {"file:/a.svg", "link/../y.png", "real/y.png"}, {"-a.svg", "a b.png", "a b.png"},
	} {
		writeFile(t, tc.input, "<svg/>")
		if v, _ := run(t, newCall(t, "render", flags{"dry-run": "true"}, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("dry run of %s: %+v", tc.output, v)
		}
		if _, err := os.Stat(tc.file); err == nil {
			t.Errorf("the dry run wrote %s", tc.file)
		}
		if v, _ := run(t, newCall(t, "render", nil, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("%s: %+v", tc.output, v)
		}
		if _, err := os.Stat(tc.file); err != nil {
			t.Error(err)
		}
	}
	missing := newCall(t, "render", nil, "-a.svg", "none/../z.png")
	providertest.Refuses(t, Provider, missing, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, "real")
}

func TestCompetingWriter(t *testing.T) {
	dir := t.TempDir()
	input, output := writeFile(t, filepath.Join(t.TempDir(), "a.svg"), "<svg/>"), filepath.Join(dir, "x.png")
	tool(t, `echo other > '`+output+`.new'; /bin/mv -f '`+output+`.new' '`+output+`'`)
	if v, _ := run(t, newCall(t, "render", nil, input, output)); v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
		t.Errorf("new output: %+v", v)
	}
	if v, _ := run(t, newCall(t, "render", flags{"force": "true"}, input, output)); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Errorf("replaced output: %+v", v)
	}
	if raw, _ := os.ReadFile(output); string(raw) != "other\n" || names(t, dir) != "x.png" {
		t.Errorf("the other writer lost its file: %q", raw)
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
			return write(ctx, call)
		})
	}
}
