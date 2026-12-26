package gifski

import (
	"bytes"
	"context"
	"errors"
	"maps"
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

func same(t *testing.T, got, want fields) {
	t.Helper()
	if !maps.EqualFunc(got, want, func(a, b any) bool { return a == b }) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAnimate(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := errors.Join(os.MkdirAll("real/deep", 0o700), os.Symlink("real/deep", "link")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"-a.png", "b.png", "real/up.png"} {
		put(t, name, still(t, 4, 2))
	}
	made := moving(t, 4, 2, 3, 20, 20, 20)
	tool(t, "echo \"$*\" > log\n"+save, made)
	f := flags{
		"fps": "5.0", "quality": "80", "motion-quality": "70", "lossy-quality": "60", "width": "9", "height": "8", "repeat": "3",
		"fixed-color": "#12FE34", "matte": "00ff00", "fast": "true", "no-sort": "true", "bounce": "true",
	}
	v, data := run(t, call(t, "animate", f, "-out.gif", "-a.png", "b.png"))
	if v.Exit != 0 {
		t.Fatalf("got %+v", v)
	}
	same(t, data, fields{
		"output": "-out.gif", "images": 2, "width": 4, "height": 2, "frames": 3, "duration_ms": 600, "repeat": 3,
		"colors": 2, "fixed_color_used": true, "bytes_written": int64(len(made)),
	})
	if got, _ := os.ReadFile("-out.gif"); !bytes.Equal(got, made) {
		t.Fatal("published other bytes")
	}
	log, _ := os.ReadFile("log")
	_, args, _ := strings.Cut(string(log), "result.gif ")
	want := "--fps=5 --quality=80 --motion-quality=70 --lossy-quality=60 --width=9 --height=8 --repeat=3 --fixed-color=12fe34 --matte=00ff00 --fast --no-sort --bounce -- ./-a.png b.png\n"
	if args != want || !strings.HasPrefix(string(log), "--quiet --output=./") {
		t.Fatalf("got %q", log)
	}
	tool(t, save, moving(t, 4, 2, 0, 5, 5))
	if v, _ := run(t, call(t, "animate", nil, "link/../new.gif", "link/../up.png", "b.png")); v.Exit != 0 {
		t.Fatalf("got %+v", v)
	}
	if _, err := os.Stat("real/new.gif"); err != nil {
		t.Fatal(err)
	}
}

// TestJoinedFrames accepts a GIF with fewer frames than images only when its duration is complete.
func TestJoinedFrames(t *testing.T) {
	dir := t.TempDir()
	a, out := put(t, filepath.Join(dir, "a.png"), still(t, 4, 2)), filepath.Join(dir, "out.gif")
	for _, tc := range []struct {
		fps    string
		delays []int
		exit   int
	}{
		{"20", []int{15}, 0},
		{"20", []int{5, 5}, 1},
		{"20", []int{5, 5, 5, 5}, 1},
		{"24", []int{4, 4, 5}, 0},
		{"0.01", []int{30000}, 0},
		{"0.005", []int{30000}, 2},
		{"0.01", []int{10000}, 1},
	} {
		tool(t, save, moving(t, 4, 2, 0, tc.delays...))
		if v, _ := run(t, call(t, "animate", flags{"fps": tc.fps, "force": "true"}, out, a, a, a)); int(v.Exit) != tc.exit {
			t.Errorf("%+v: got %+v", tc, v)
		}
	}
}

func TestConvert(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.gif")
	made := moving(t, 4, 2, -1, 20, 5)
	tool(t, "echo \"$*\" > '"+dir+"/log'\necho '[in @ 0x1] Changing video frame properties on the fly is not supported by all filters.' >&2\n"+save, made)
	for name, format := range map[string]struct {
		word string
		size int
	}{"none": {"", 17}, "420": {" C420jpeg", 17}, "422": {" C422", 21}, "444": {" C444", 27}} {
		in := put(t, filepath.Join(dir, name+".Y4M"), y4m(format.word, format.size))
		v, data := run(t, call(t, "convert", flags{"y4m-color-override": "bt709", "fast-forward": "2", "repeat": "-1", "extra": "true", "force": "true"}, in, out))
		if v.Exit != 0 {
			t.Fatalf("%s: got %+v", name, v)
		}
		same(t, data, fields{
			"input": in, "output": out, "width": 4, "height": 2, "frames": 2, "duration_ms": 250, "repeat": -1,
			"colors": 2, "bytes_written": int64(len(made)),
		})
	}
	if log, _ := os.ReadFile(dir + "/log"); !strings.Contains(string(log), "--fast-forward=2 --repeat=-1 --extra --y4m-color-override=bt709 -- /") {
		t.Fatalf("got %q", log)
	}
}

// TestVideoName keeps FFmpeg from reading the start of a name as a protocol.
func TestVideoName(t *testing.T) {
	t.Chdir(t.TempDir())
	tool(t, "echo \"$*\" > log\n"+save, moving(t, 4, 2, 0, 5))
	probe(t, "echo \"$*\" > probed\n"+says(`"width":4,"height":2`))
	for _, name := range []string{"12:30.mp4", "-a.mp4", "./b.mp4"} {
		if v, _ := run(t, call(t, "convert", flags{"force": "true"}, put(t, name, []byte("video")), "out.gif")); v.Exit != 0 {
			t.Fatalf("%s: got %+v", name, v)
		}
		want := " ./" + strings.TrimPrefix(name, "./") + "\n"
		for _, log := range []string{"log", "probed"} {
			if got, _ := os.ReadFile(log); !strings.HasSuffix(string(got), want) {
				t.Errorf("%s: got %q", log, got)
			}
		}
	}
}

// TestLostPart compares the duration of the GIF with the one of the video stream.
func TestLostPart(t *testing.T) {
	dir := t.TempDir()
	in, out := put(t, filepath.Join(dir, "in.mp4"), []byte("video")), filepath.Join(dir, "out.gif")
	for _, tc := range []struct {
		stream, speed, fps string
		exit               int
	}{
		{`"duration":"2.000000"`, "1", "20", 0},
		{`"duration":"1.000000"`, "1", "20", 0},
		{`"duration":"2.280000"`, "1", "20", 0},
		{`"duration":"2.500000"`, "1", "20", 2},
		{`"duration":"2.500000"`, "1", "2", 0},
		{`"duration":"4.000000"`, "2", "20", 0},
		{`"duration":"5.000000"`, "2", "20", 2},
		{`"duration":"N/A"`, "1", "20", 0},
		{`"tags":{"DURATION":"00:00:02.000000000"}`, "1", "20", 0},
		{`"tags":{"DURATION":"00:01:02.000000000"}`, "1", "20", 2},
	} {
		tool(t, save, moving(t, 4, 2, 0, 100, 100))
		probe(t, says(tc.stream))
		if v, _ := run(t, call(t, "convert", flags{"fps": tc.fps, "fast-forward": tc.speed, "force": "true"}, in, out)); int(v.Exit) != tc.exit {
			t.Errorf("%+v: got %+v", tc, v)
		}
	}
}

func TestDryRunAndText(t *testing.T) {
	dir := t.TempDir()
	in, out := put(t, filepath.Join(dir, "in.mp4"), []byte("video")), filepath.Join(dir, "out.gif")
	made := moving(t, 4, 2, 0, 20, 5)
	tool(t, save, made)
	t.Setenv("TMPDIR", t.TempDir())
	v, data := run(t, call(t, "convert", flags{"dry-run": "true", "fixed-color": "abcdef"}, in, out))
	if v.Exit != 0 || data["dry_run"] != true || data["expected_bytes"] != int64(len(made)) || data["pending_checks"] == nil || data["fixed_color_used"] != false {
		t.Fatalf("got %+v, %v", v, data)
	}
	for _, folder := range []string{dir, os.TempDir()} {
		if entries, _ := os.ReadDir(folder); len(entries) > 1 || folder != dir && len(entries) > 0 {
			t.Fatalf("left %v", entries)
		}
	}
	for _, tc := range [][2]string{{"dry-run", "Would write "}, {"force", "Wrote "}} {
		var stdout bytes.Buffer
		c := call(t, "convert", flags{tc[0]: "true"}, in, out)
		c.JSON, c.Stdout = false, &stdout
		if v, _ := run(t, c); v.Exit != 0 || !strings.HasPrefix(stdout.String(), tc[1]) || !strings.Contains(stdout.String(), ": 4 x 2, 2 frames, 0.25 s, ") {
			t.Fatalf("got %+v, %q", v, stdout.String())
		}
	}
}

func TestPublishesUnderTheUmask(t *testing.T) {
	dir := t.TempDir()
	in, out := put(t, filepath.Join(dir, "in.mp4"), []byte("video")), filepath.Join(dir, "out.gif")
	tool(t, "umask 000\n"+save, moving(t, 4, 2, 0, 5))
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	v, _ := run(t, call(t, "convert", nil, in, out))
	info, err := os.Stat(out)
	if v.Exit != 0 || err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("got %+v, %v, %v", v, info, err)
	}
}

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	in, marker := put(t, filepath.Join(dir, "in.mp4"), []byte("video")), filepath.Join(dir, "started")
	tool(t, ": > '"+marker+"'\nexec /bin/sleep 10\n", nil)
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		_ = os.Remove(marker)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{in}}, func(ctx context.Context) contract.Outcome {
			return write(ctx, call(t, "convert", nil, in, filepath.Join(dir, "out.gif")))
		})
	}
}
