package gifsicle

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
	raw := animation(t, 5, 0, 1, 2)
	put(t, "-in $(x);.gif", raw)
	put(t, "real/up.gif", raw)
	made := animation(t, 5, 2, 0)
	tool(t, "echo \"$*\" > log\n"+save, made)
	v, data := run(t, call(t, "select", map[string]string{"frames": "-1,0"}, "-in $(x);.gif", "-out.gif"))
	for key, want := range map[string]any{
		"output": "-out.gif", "input_bytes": int64(len(raw)), "bytes_written": int64(len(made)), "width": 5, "height": 4, "frames": 2,
		"duration_ms": 200, "delay_ms": 100, "loop_count": 0, "colors": 3, "same_frames": true, "file_count": 1,
	} {
		if v.Exit != 0 || data[key] != want {
			t.Errorf("%+v, %s: got %v, want %v", v, key, data[key], want)
		}
	}
	if got, _ := os.ReadFile("-out.gif"); !bytes.Equal(got, made) {
		t.Fatal("published other bytes")
	}
	args, _ := os.ReadFile("log")
	if text := string(args); strings.Contains(text, "$(x)") || !strings.Contains(text, "in-0.gif #2 #0 --output /") {
		t.Fatalf("got %q", text)
	}
	if v, _ := run(t, call(t, "select", map[string]string{"frames": "-1,0"}, "link/../up.gif", "link/../new.gif")); v.Exit != 0 {
		t.Fatalf("got %+v", v)
	}
	if _, err := os.Stat("real/new.gif"); err != nil {
		t.Fatal(err)
	}
}

// TestSameFrames tells a result with other pixels from one with the wanted pixels.
func TestSameFrames(t *testing.T) {
	dir := t.TempDir()
	in := put(t, filepath.Join(dir, "in.gif"), animation(t, 5, 0, 1))
	for want, made := range map[bool][]byte{true: animation(t, 5, 0, 1), false: animation(t, 5, 0, 2)} {
		tool(t, save, made)
		v, data := run(t, call(t, "loop", map[string]string{"count": "0", "force": "true"}, in, filepath.Join(dir, "out.gif")))
		if v.Exit != 0 || data["same_frames"] != want {
			t.Fatalf("got %+v, %v, want %v", v, data, want)
		}
	}
}

func TestExplode(t *testing.T) {
	dir := t.TempDir()
	in := put(t, filepath.Join(dir, "in.gif"), animation(t, 5, 1, 1, 1))
	tool(t, "for last; do :; done\nfor n in 000 002; do /bin/cat \"$MADE\" > \"$last.$n\"; done\n", animation(t, 5, 1))
	v, data := run(t, call(t, "explode", map[string]string{"frames": "2,0"}, in, filepath.Join(dir, "f.gif")))
	if v.Exit != 0 || data["file_count"] != 2 || data["same_frames"] != true {
		t.Fatalf("got %+v, %v", v, data)
	}
	for _, name := range []string{"f-000.gif", "f-002.gif"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error(err)
		}
	}
	// gifsicle that saves another number of files gives no success.
	if v, _ := run(t, call(t, "explode", nil, in, filepath.Join(dir, "g.gif"))); v.Lead != contract.Runtime {
		t.Fatalf("got %+v", v)
	}
}

// TestExplodeManyFrames uses the width that gifsicle gives to the numbers of 1001 frames or more.
func TestExplodeManyFrames(t *testing.T) {
	dir := t.TempDir()
	in := put(t, filepath.Join(dir, "in.gif"), animation(t, 5, make([]int, 1001)...))
	tool(t, "for last; do :; done\n/bin/cat \"$MADE\" > \"$last.0007\"\n", animation(t, 5, 0))
	if v, _ := run(t, call(t, "explode", map[string]string{"frames": "7"}, in, filepath.Join(dir, "f.gif"))); v.Exit != 0 {
		t.Fatalf("got %+v", v)
	}
	if _, err := os.Stat(filepath.Join(dir, "f-0007.gif")); err != nil {
		t.Fatal(err)
	}
}

const report = `cat <<'END'
* in-0.gif 2 images
  logical screen 5x4
  global color table [4]
  |   0: #FF0000       1: #00FF00       2: #0000FF       3: #000000
  background 0
  loop forever
  + image #0 5x4
    compressed size 9
    delay 0.10s
  + image #1 5x4
    compressed size 9
    disposal asis delay 0.10s
END
`

func TestInfo(t *testing.T) {
	in := put(t, filepath.Join(t.TempDir(), "in.gif"), animation(t, 5, 0, 1))
	script := strings.Replace(report, "cat ", "/bin/cat ", 1)
	tool(t, script, nil)
	v, data := run(t, call(t, "info", nil, in))
	if v.Exit != 0 || data["frames"] != 2 || data["compressed_bytes"] != 18 || data["table_colors"] != 4 || data["loop_count"] != 0 {
		t.Fatalf("got %+v, %v", v, data)
	}
	for _, change := range [][2]string{{"5x4\n  global", "6x4\n  global"}, {"0.10s", "0.30s"}, {"loop forever", "loop count 3"}, {"image #1", "picture 1"}} {
		tool(t, strings.Replace(script, change[0], change[1], 1), nil)
		if v, _ := run(t, call(t, "info", nil, in)); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Errorf("%v: got %+v", change, v)
		}
	}
}

// TestInfoComments skips an empty comment as gifsicle does, and reads the text from the file.
func TestInfoComments(t *testing.T) {
	raw := animation(t, 5, 0, 1)
	in := put(t, filepath.Join(t.TempDir(), "in.gif"), append(raw[:len(raw)-1:len(raw)-1], "\x21\xfe\x00\x21\xfe\x03\xc3\xa9!\x00\x3b"...))
	tool(t, strings.Replace(strings.Replace(report, "cat ", "/bin/cat ", 1), "\nEND", "\n  end comment \\303\\251!\nEND", 1), nil)
	v, data := run(t, call(t, "info", nil, in))
	if texts, _ := data["comment_texts"].([]string); v.Exit != 0 || len(texts) != 1 || texts[0] != "é!" {
		t.Fatalf("got %+v, %v", v, data["comment_texts"])
	}
}

func TestDryRunAndText(t *testing.T) {
	dir := t.TempDir()
	in, out := put(t, filepath.Join(dir, "in.gif"), animation(t, 5, 0, 1)), filepath.Join(dir, "out.gif")
	made := animation(t, 5, 0, 1)
	tool(t, "echo 'gifsicle: warning: too many colors' >&2\n"+save, made)
	v, data := run(t, call(t, "optimize", map[string]string{"dry-run": "true"}, in, out))
	if v.Exit != 0 || data["dry_run"] != true || data["expected_bytes"] != int64(len(made)) || data["pending_checks"] == nil {
		t.Fatalf("got %+v, %v", v, data)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("left %v", entries)
	}
	for _, tc := range [][2]string{{"dry-run", "Would write "}, {"force", "Wrote "}} {
		var stdout bytes.Buffer
		c := call(t, "optimize", map[string]string{tc[0]: "true"}, in, out)
		c.JSON, c.Stdout = false, &stdout
		v, _ := run(t, c)
		if text := stdout.String(); v.Exit != 0 || !strings.HasPrefix(text, tc[1]) || !strings.Contains(text, "gifsicle: too many colors") {
			t.Fatalf("got %+v, %q", v, text)
		}
	}
}

func TestPublishesUnderTheUmask(t *testing.T) {
	dir := t.TempDir()
	in, out := put(t, filepath.Join(dir, "in.gif"), animation(t, 5, 0)), filepath.Join(dir, "out.gif")
	if err := os.Chmod(in, 0o644); err != nil {
		t.Fatal(err)
	}
	tool(t, "umask 000\n"+save, animation(t, 5, 0))
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	v, _ := run(t, call(t, "optimize", nil, in, out))
	info, err := os.Stat(out)
	if v.Exit != 0 || err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("got %+v, %v, %v", v, info, err)
	}
}

// TestChangeDuringTheWork writes into an output while gifsicle runs, with an output that already stood there.
func TestChangeDuringTheWork(t *testing.T) {
	dir := t.TempDir()
	in := put(t, filepath.Join(dir, "in.gif"), animation(t, 5, 1, 1))
	for verb, name := range map[string]string{"optimize": "o.gif", "explode": "o-001.gif"} {
		target := put(t, filepath.Join(dir, name), []byte("keep"))
		saves := save
		if verb == "explode" {
			saves = "for last; do :; done\nfor n in 000 001; do /bin/cat \"$MADE\" > \"$last.$n\"; done\n"
		}
		tool(t, "echo late >> '"+target+"'\n"+saves, animation(t, 5, map[string][]int{"optimize": {1, 1}, "explode": {1}}[verb]...))
		if v, _ := run(t, call(t, verb, map[string]string{"force": "true"}, in, filepath.Join(dir, "o.gif"))); v.Lead != "GIFSICLE_OUTPUT_CONFLICT" {
			t.Errorf("%s: got %+v", verb, v)
		}
		if got, _ := os.ReadFile(target); string(got) != "keeplate\n" {
			t.Errorf("%s: output holds %q", verb, got)
		}
	}
}

func TestConflictKeepsTheOtherFile(t *testing.T) {
	dir := t.TempDir()
	in, target := put(t, filepath.Join(dir, "in.gif"), animation(t, 5, 0)), filepath.Join(dir, "old.gif")
	tool(t, save+"echo raced > '"+target+"'\n", animation(t, 5, 0))
	for force, want := range map[string]contract.Verdict{
		"true":  {Lead: "GIFSICLE_OUTPUT_CONFLICT", Exit: contract.ExitRuntime},
		"false": {Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage},
	} {
		_ = os.Remove(target)
		if v, _ := run(t, call(t, "optimize", map[string]string{"force": force}, in, target)); v != want {
			t.Fatalf("force %s: got %+v", force, v)
		}
		if got, _ := os.ReadFile(target); string(got) != "raced\n" {
			t.Fatalf("output holds %q", got)
		}
	}
}

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	in, marker := put(t, filepath.Join(dir, "in.gif"), animation(t, 5, 0)), filepath.Join(dir, "started")
	tool(t, ": > '"+marker+"'\nexec /bin/sleep 10\n", nil)
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		_ = os.Remove(marker)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{in}}, func(ctx context.Context) contract.Outcome {
			return write(ctx, call(t, "optimize", nil, in, filepath.Join(dir, "out.gif")))
		})
	}
}
