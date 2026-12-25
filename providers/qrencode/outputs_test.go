package qrencode

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/qrencode/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestImages(t *testing.T) {
	tool(t, "")
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for format, kind := range map[string]string{"png": "PNG", "png32": "PNG32", "svg": "SVG", "eps": "EPS", "xpm": "XPM"} {
		dir := t.TempDir()
		output := filepath.Join(dir, "x")
		flags := small("format", format)
		if format == "xpm" {
			flags["size"] = "1"
		}
		v, data := run(t, newCall(t, "micro", flags, output))
		got, _ := os.ReadFile(output)
		want, err := os.ReadFile("client/testdata/micro." + kind)
		if err != nil || v.Exit != 0 || !bytes.Equal(got, want) || data["bytes_written"] != int64(len(want)) || data["symbol_version"] != 1 {
			t.Fatalf("%s: %+v %v", format, v, data)
		}
		if info, err := os.Stat(output); err != nil || info.Mode().Perm() != 0o600 || names(t, dir) != "x" {
			t.Errorf("%s: wrong mode or leftover files: %s", format, names(t, dir))
		}
	}
}

func TestOutputs(t *testing.T) {
	tool(t, "")
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for output, file := range map[string]string{"-x.png": "-x.png", "link/../y.png": "real/y.png"} {
		dry := newCall(t, "micro", small("dry-run", "true"), output)
		if v, data := run(t, dry); v.Exit != 0 || data["overwrite"] != false {
			t.Errorf("dry run of %s: %+v", output, v)
		}
		if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the dry run wrote %s", file)
		}
		if v, _ := run(t, newCall(t, "micro", small(), output)); v.Exit != 0 {
			t.Errorf("%s: %+v", output, v)
		}
		if _, err := os.Stat(file); err != nil {
			t.Error(err)
		}
	}
	missing := newCall(t, "micro", small(), "none/../z.png")
	providertest.Refuses(t, Provider, missing, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, "real")
	if v, _ := run(t, newCall(t, "micro", small("force", "true"), "-x.png")); v.Exit != 0 {
		t.Errorf("replacement: %+v", v)
	}
}

// A tool that exits 0 with a cut, wrong, or missing image publishes nothing.
func TestBadImages(t *testing.T) {
	for name, script := range map[string]string{
		"cut":     `if [ "$out" != - ]; then /usr/bin/head -c 90 "$DATA/micro.PNG" > "$out"; exit 0; fi`,
		"other":   `if [ "$out" != - ]; then /bin/cat "$DATA/part-01.png" > "$out"; exit 0; fi`,
		"missing": `if [ "$out" != - ]; then exit 0; fi`,
	} {
		tool(t, script)
		dir := t.TempDir()
		output := writeFile(t, filepath.Join(dir, "x.png"), "old")
		v, _ := run(t, newCall(t, "micro", small("force", "true"), output))
		raw, _ := os.ReadFile(output)
		if v.Lead != contract.Runtime || string(raw) != "old" || names(t, dir) != "x.png" {
			t.Errorf("%s: %+v, %s", name, v, names(t, dir))
		}
	}
}

func TestCompetingWriter(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "x.png")
	tool(t, `if [ "$out" != - ]; then echo other > '`+output+`.new'; /bin/mv -f '`+output+`.new' '`+output+`'; fi`)
	if v, _ := run(t, newCall(t, "micro", small(), output)); v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
		t.Errorf("new output: %+v", v)
	}
	if v, _ := run(t, newCall(t, "micro", small("force", "true"), output)); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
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
		writeFile(t, filepath.Join(dir, "x.png"), "old")
		tool(t, `if [ "$out" != - ]; then : > '`+marker+`'; exec /bin/sleep 60; fi`)
		call := newCall(t, "micro", small("force", "true"), filepath.Join(dir, "x.png"))
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return encode(ctx, call)
		})
	}
}
