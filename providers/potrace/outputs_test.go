package potrace

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/potrace/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestFormats(t *testing.T) {
	tool(t, "")
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for _, tc := range []struct{ verb, output, format, want string }{
		{"trace", "x.svg", "", "ring.svg"},
		{"trace", "x.eps", "", "ring.eps"},
		{"trace", "x.pdf", "", "ring.pdf"},
		{"trace", "x.dxf", "", "ring.dxf"},
		{"trace", "x.geojson", "", "ring.geojson"},
		{"trace", "x", "gimppath", "ring.gimppath"},
		{"pages", "x.pdf", "", "ring.pdfpage"},
		{"pages", "x.ps", "", "ring.ps"},
		{"pages", "x.fig", "", "ring.xfig"},
		{"smooth", "x.PGM", "", "ring.pgm"},
	} {
		dir := t.TempDir()
		output := filepath.Join(dir, tc.output)
		args := []string{bitmap(t, t.TempDir(), "ring"), output}
		if tc.verb == "pages" {
			args[0], args[1] = args[1], args[0]
		}
		flags := map[string]string{}
		if tc.format != "" {
			flags["format"] = tc.format
		}
		v, data := run(t, newCall(t, tc.verb, flags, args...))
		got, _ := os.ReadFile(output)
		want, err := os.ReadFile("client/testdata/" + tc.want)
		if err != nil || v.Exit != 0 || !bytes.Equal(got, want) || data["bytes_written"] != int64(len(want)) || data["shapes"] != 3 || data["curves"] != 12 {
			t.Fatalf("%s: %+v %v", tc.want, v, data)
		}
		if info, err := os.Stat(output); err != nil || info.Mode().Perm() != 0o600 || names(t, dir) != tc.output {
			t.Errorf("%s: wrong mode or leftover files: %s", tc.want, names(t, dir))
		}
	}
}

func TestSeveralImages(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	v, data := run(t, newCall(t, "pages", nil, filepath.Join(dir, "x.pdf"), bitmap(t, t.TempDir(), "two")))
	if v.Exit != 0 || data["pages"] != 2 || data["shapes"] != 4 || data["width"] != 612.0 || data["page_size"] != "letter" {
		t.Errorf("%+v %v", v, data)
	}
}

func TestPaths(t *testing.T) {
	tool(t, "")
	work := t.TempDir()
	if err := os.MkdirAll(filepath.Join(work, "-in"), 0o700); err != nil {
		t.Fatal(err)
	}
	bitmap(t, work, "ring")
	bitmap(t, filepath.Join(work, "-in"), "ring")
	t.Chdir(work)
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for output, file := range map[string]string{"-x.svg": "-x.svg", "link/../y.svg": "real/y.svg", "a b.svg": "a b.svg"} {
		dry := newCall(t, "trace", map[string]string{"dry-run": "true"}, "-in/ring.pbm", output)
		if v, data := run(t, dry); v.Exit != 0 || data["overwrite"] != false {
			t.Errorf("dry run of %s: %+v", output, v)
		}
		if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the dry run wrote %s", file)
		}
		if v, _ := run(t, newCall(t, "trace", nil, "-in/ring.pbm", output)); v.Exit != 0 {
			t.Errorf("%s: %+v", output, v)
		}
		if _, err := os.Stat(file); err != nil {
			t.Error(err)
		}
	}
	missing := newCall(t, "trace", nil, "ring.pbm", "none/../z.svg")
	providertest.Refuses(t, Provider, missing, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, "real")
	if v, _ := run(t, newCall(t, "trace", map[string]string{"force": "true"}, "ring.pbm", "-x.svg")); v.Exit != 0 {
		t.Errorf("replacement: %+v", v)
	}
}

func TestCompetingWriter(t *testing.T) {
	dir := t.TempDir()
	ring, output := bitmap(t, t.TempDir(), "ring"), filepath.Join(dir, "x.svg")
	tool(t, `if [ $type = svg ]; then echo other > '`+output+`.new'; /bin/mv -f '`+output+`.new' '`+output+`'; fi`)
	if v, _ := run(t, newCall(t, "trace", nil, ring, output)); v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
		t.Errorf("new output: %+v", v)
	}
	if v, _ := run(t, newCall(t, "trace", map[string]string{"force": "true"}, ring, output)); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Errorf("replaced output: %+v", v)
	}
	if raw, _ := os.ReadFile(output); string(raw) != "other\n" {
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
		output := writeFile(t, filepath.Join(dir, "x.svg"), "old")
		tool(t, `if [ $type = svg ]; then : > '`+marker+`'; exec /bin/sleep 60; fi`)
		call := newCall(t, "trace", map[string]string{"force": "true"}, bitmap(t, dir, "ring"), output)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return write(ctx, call)
		})
	}
}
