package pngquant

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestPublishes(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := errors.Join(os.MkdirAll("real/deep", 0o700), os.Symlink("real/deep", "link")); err != nil {
		t.Fatal(err)
	}
	raw := with(with(source(t, 3), "tEXt", []byte("a\x00b")), "eXIf", []byte("II"))
	write(t, "-in.png", raw)
	write(t, "real/up.png", raw)
	made := with(small(t, 3, 4), "tEXt", []byte("a\x00b"))
	tool(t, "echo \"$*\" > log\n"+grade+save, made)
	flags := map[string]string{
		"colors": "4", "min-quality": "10", "speed": "3", "dither": "0.50", "posterize": "2", "only-if-smaller": "true",
	}
	v, data := run(t, call(t, flags, "-in.png", "-out.png"))
	want := map[string]any{
		"input": "-in.png", "output": "-out.png", "input_bytes": int64(len(raw)), "bytes_written": int64(len(made)),
		"width": 3, "height": 2, "colors": 4, "metadata_chunks": 1, "metadata_dropped": 1, "quality": 22,
	}
	if v.Exit != 0 || len(data) != len(want) {
		t.Fatalf("got %+v, %v", v, data)
	}
	for key, value := range want {
		if data[key] != value {
			t.Errorf("%s: got %v, want %v", key, data[key], value)
		}
	}
	if got, _ := os.ReadFile("-out.png"); !bytes.Equal(got, made) {
		t.Fatal("published other bytes")
	}
	args, _ := os.ReadFile("log")
	if text := string(args); !strings.HasPrefix(text, "--speed 3 --quality 10-100 --floyd=0.5 --posterize 2 --skip-if-larger --verbose --output ./") || !strings.HasSuffix(text, " 4 -- ./-in.png\n") {
		t.Fatalf("got %q", text)
	}
	if v, _ := run(t, call(t, nil, "link/../up.png", "link/../new.png")); v.Exit != 0 {
		t.Fatalf("got %+v", v)
	}
	if _, err := os.Stat("real/new.png"); err != nil {
		t.Fatal(err)
	}
	tool(t, save, made)
	v, data = run(t, call(t, map[string]string{"force": "true"}, "-in.png", "-out.png"))
	if _, measured := data["quality"]; v.Exit != 0 || measured {
		t.Fatalf("got %+v, %v", v, data)
	}
}

func TestInvalidQualityIsNoSuccess(t *testing.T) {
	dir := t.TempDir()
	in := write(t, filepath.Join(dir, "in.png"), source(t, 3))
	tool(t, strings.Replace(grade, "22", "220", 1)+save, small(t, 3, 4))
	if v, _ := run(t, call(t, nil, in, filepath.Join(dir, "out.png"))); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
		t.Fatalf("got %+v", v)
	}
}

// TestInputNames gives pngquant a file, never its stdin, and takes no quality from a name.
func TestInputNames(t *testing.T) {
	t.Chdir(t.TempDir())
	silent := "last=; for last; do :; done; printf '%s:\\n' \"$last\"; [ \"$last\" != - ] || exit 25\n"
	for _, name := range []string{"-", "a\n  mapped image to new colors...MSE=0.000 (Q=99)\nb.png", "a\n  mapped image to new colors...MSE=0.000 (Q=999)\nb.png"} {
		write(t, name, source(t, 3))
		for _, dry := range []string{"true", "false"} {
			script := silent + save
			if dry == "true" {
				script = "last=; for last; do :; done; [ \"$last\" != - ] || exit 25\n" + save
			}
			tool(t, script, small(t, 3, 4))
			v, data := run(t, call(t, map[string]string{"dry-run": dry, "speed": "10", "force": "true"}, name, "out.png"))
			if _, measured := data["quality"]; v.Exit != 0 || measured {
				t.Fatalf("%q, dry run %s: got %+v, %v", name, dry, v, data)
			}
		}
	}
}

// TestMessages names the part of the request that is wrong.
func TestMessages(t *testing.T) {
	dir := t.TempDir()
	in, out := write(t, filepath.Join(dir, "in.png"), source(t, 3)), filepath.Join(dir, "out.png")
	tool(t, save, small(t, 3, 4))
	for want, c := range map[string]provider.Call{
		"The input is not a readable file":          call(t, nil, filepath.Join(dir, "none.png"), out),
		"The output path cannot be used":            call(t, nil, in, filepath.Join(dir, "none", "out.png")),
		"A compression setting is out of its range": call(t, map[string]string{"colors": "1"}, in, out),
	} {
		if got := compress(t.Context(), c); len(got.Errors) != 1 || !strings.HasPrefix(got.Errors[0].Message, want) {
			t.Errorf("got %+v, want %q", got.Errors, want)
		}
	}
}

func TestDryRunAndText(t *testing.T) {
	dir := t.TempDir()
	in, out := write(t, filepath.Join(dir, "in.png"), source(t, 3)), filepath.Join(dir, "out.png")
	made := small(t, 3, 4)
	tool(t, grade+save, made)
	v, data := run(t, call(t, map[string]string{"dry-run": "true"}, in, out))
	if v.Exit != 0 || data["dry_run"] != true || data["expected_bytes"] != int64(len(made)) || data["colors"] != 4 || data["pending_checks"] == nil {
		t.Fatalf("got %+v, %v", v, data)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("left %v", entries)
	}
	for _, tc := range [][2]string{{"dry-run", "Would write "}, {"force", "Wrote "}} {
		var stdout bytes.Buffer
		c := call(t, map[string]string{tc[0]: "true"}, in, out)
		c.JSON, c.Stdout = false, &stdout
		if v, _ := run(t, c); v.Exit != 0 || !strings.HasPrefix(stdout.String(), tc[1]) || !strings.Contains(stdout.String(), "4 colors") {
			t.Fatalf("got %+v, %q", v, stdout.String())
		}
	}
}

func TestPublishesUnderTheUmask(t *testing.T) {
	dir := t.TempDir()
	in, out := write(t, filepath.Join(dir, "in.png"), source(t, 3)), filepath.Join(dir, "out.png")
	if err := os.Chmod(in, 0o644); err != nil {
		t.Fatal(err)
	}
	tool(t, "umask 000\n"+save, small(t, 3, 4))
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	v, _ := run(t, call(t, nil, in, out))
	info, err := os.Stat(out)
	if v.Exit != 0 || err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("got %+v, %v, %v", v, info, err)
	}
}

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	in, marker := write(t, filepath.Join(dir, "in.png"), source(t, 3)), filepath.Join(dir, "started")
	tool(t, ": > '"+marker+"'\nexec /bin/sleep 10\n", nil)
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		_ = os.Remove(marker)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{in}}, func(ctx context.Context) contract.Outcome {
			return compress(ctx, call(t, nil, in, filepath.Join(dir, "out.png")))
		})
	}
}
