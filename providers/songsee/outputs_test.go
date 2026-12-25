package songsee

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/songsee/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDraw(t *testing.T) {
	data := tool(t, "")
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	input := writeFile(t, filepath.Join(t.TempDir(), "a.wav"), "sound")
	for name, format := range map[string]string{"x.png": "png", "x.JPG": "jpg", "x.jpeg": "jpg"} {
		dir := t.TempDir()
		output := filepath.Join(dir, name)
		call := newCall(t, map[string]string{"start": "0.5", "duration": "0.25"}, input, output)
		call.Lists = map[string][]string{"view": {"mel", "flux"}}
		v, got := run(t, call)
		want := readFile(t, filepath.Join(data, format))
		if v.Exit != 0 || readFile(t, output) != want || got["bytes_written"] != int64(len(want)) || got["format"] != format {
			t.Fatalf("%s: %+v %v", name, v, got)
		}
		if got["audio_seconds"] != 2.0 || got["drawn_seconds"] != 0.25 || got["columns"] != 2 || got["rows"] != 1 || got["blank"] != false {
			t.Errorf("%s: %v", name, got)
		}
		if info, err := os.Stat(output); err != nil || info.Mode().Perm() != 0o600 || names(t, dir) != name {
			t.Errorf("%s: wrong mode or leftover files: %s", name, names(t, dir))
		}
	}
	for line := range strings.Lines(readFile(t, filepath.Join(data, "calls"))) {
		if !strings.Contains(line, "--ffmpeg=/dev/null") || !strings.Contains(line, "--output=- ") {
			t.Errorf("ffmpeg could start, or songsee could write a file: %s", line)
		}
	}
}

func TestPaths(t *testing.T) {
	tool(t, "")
	t.Chdir(t.TempDir())
	for _, dir := range []string{"-in", "real/deep"} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, "-in/a.wav", "sound")
	writeFile(t, "-", "sound")
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for output, file := range map[string]string{"-x.png": "-x.png", "link/../y.png": "real/y.png", "a b.png": "a b.png"} {
		if v, data := run(t, newCall(t, map[string]string{"dry-run": "true"}, "-in/a.wav", output)); v.Exit != 0 || data["overwrite"] != false {
			t.Errorf("dry run of %s: %+v", output, v)
		}
		if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the dry run wrote %s", file)
		}
		if v, _ := run(t, newCall(t, nil, "-in/a.wav", output)); v.Exit != 0 {
			t.Errorf("%s: %+v", output, v)
		}
		if _, err := os.Stat(file); err != nil {
			t.Error(err)
		}
	}
	if v, _ := run(t, newCall(t, map[string]string{"force": "true"}, "-", "-x.png")); v.Exit != 0 {
		t.Errorf("replacement from a file named -: %+v", v)
	}
	missing := newCall(t, nil, "-", "none/../z.png")
	providertest.Refuses(t, Provider, missing, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, "real")
}

func TestCompetingWriter(t *testing.T) {
	dir := t.TempDir()
	input, output := writeFile(t, filepath.Join(t.TempDir(), "a.wav"), "sound"), filepath.Join(dir, "x.png")
	// The other program writes while songsee counts the samples, before the drawing starts.
	tool(t, `if [ $kind = probe ]; then echo other > '`+output+`.new'; /bin/mv -f '`+output+`.new' '`+output+`'; fi`)
	if v, _ := run(t, newCall(t, nil, input, output)); v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
		t.Errorf("new output: %+v", v)
	}
	if v, _ := run(t, newCall(t, map[string]string{"force": "true"}, input, output)); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Errorf("replaced output: %+v", v)
	}
	if readFile(t, output) != "other\n" || names(t, dir) != "x.png" {
		t.Errorf("the other writer lost its file: %s", names(t, dir))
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
		input, output := writeFile(t, filepath.Join(dir, "a.wav"), "sound"), writeFile(t, filepath.Join(dir, "x.png"), "old")
		tool(t, `if [ $kind = png ]; then : > '`+marker+`'; exec /bin/sleep 60; fi`)
		call := newCall(t, map[string]string{"force": "true"}, input, output)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return draw(ctx, call)
		})
	}
}
