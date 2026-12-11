package autoeditor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const liveFolderPrefix = "ncly-autoeditor-test-"

type liveRun struct {
	ctx context.Context
	dir string
}

type liveProblem struct {
	Code    string
	Message string
	Hint    string
}

type liveEnvelope struct {
	OK       bool
	Errors   []liveProblem
	Warnings []liveProblem
	Checks   []liveProblem
}

var (
	sweepLiveOnce sync.Once
	sweepLiveErr  error
)

func newLiveRun(t *testing.T) liveRun {
	t.Helper()
	target := os.Getenv("NCLY_TEST_TARGET")
	if target == "" {
		t.Skip("set NCLY_TEST_TARGET to run live autoeditor tests")
	}
	sweepLiveOnce.Do(func() { sweepLiveErr = sweepLiveFolders(target) })
	if sweepLiveErr != nil {
		t.Fatal(sweepLiveErr)
	}
	dir, err := os.MkdirTemp(target, liveFolderPrefix)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	t.Cleanup(cancel)
	return liveRun{ctx: ctx, dir: dir}
}

func sweepLiveFolders(target string) error {
	entries, err := os.ReadDir(target)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if _, stale := strings.CutPrefix(entry.Name(), liveFolderPrefix); stale {
			if err := os.RemoveAll(filepath.Join(target, entry.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r liveRun) path(name string) string {
	return filepath.Join(r.dir, name)
}

func (r liveRun) invokeEnv(t *testing.T, emptyPath bool, extraEnv []string, args ...string) ([]byte, []byte, int) {
	t.Helper()
	fullArgs := append([]string{"--json"}, args...)
	cmd := exec.CommandContext(r.ctx, "ncly", fullArgs...)
	cmd.Dir = r.dir
	env := append(cmd.Environ(), "NCLY_NO_INPUT=1", "NCLY_JSON=1")
	if emptyPath {
		env = append(env, "PATH="+t.TempDir())
	}
	env = append(env, extraEnv...)
	cmd.Env = env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	exit := 0
	if err != nil {
		var exited *exec.ExitError
		if !errors.As(err, &exited) || r.ctx.Err() != nil {
			t.Fatalf("ncly %q: %v", args, err)
		}
		exit = exited.ExitCode()
	}
	return stdout, stderr.Bytes(), exit
}

func (r liveRun) autoeditor(t *testing.T, args ...string) []byte {
	t.Helper()
	return r.autoeditorEnv(t, nil, args...)
}

func (r liveRun) autoeditorEnv(t *testing.T, extraEnv []string, args ...string) []byte {
	t.Helper()
	out, errOut, exit := r.invokeEnv(t, false, extraEnv, append([]string{"autoeditor"}, args...)...)
	if exit != 0 {
		t.Fatalf("ncly autoeditor %q exited %d: %s %s", args, exit, out, errOut)
	}
	got := liveDecode[liveEnvelope](t, out)
	if !got.OK || len(got.Errors) != 0 {
		t.Fatalf("ncly autoeditor %q returned %s", args, out)
	}
	return out
}

func (r liveRun) fail(t *testing.T, code string, wantExit int, args ...string) liveProblem {
	t.Helper()
	return r.failEnv(t, false, nil, code, wantExit, args...)
}

func (r liveRun) failEnv(t *testing.T, emptyPath bool, extraEnv []string, code string, wantExit int, args ...string) liveProblem {
	t.Helper()
	out, errOut, exit := r.invokeEnv(t, emptyPath, extraEnv, append([]string{"autoeditor"}, args...)...)
	if exit != wantExit || len(out) != 0 {
		t.Fatalf("ncly autoeditor %q exited %d, want %d with empty stdout: %s %s", args, exit, wantExit, out, errOut)
	}
	lines := bytes.Split(bytes.TrimSpace(errOut), []byte("\n"))
	got := liveDecode[liveEnvelope](t, lines[len(lines)-1])
	if got.OK || len(got.Errors) != 1 || got.Errors[0].Code != code {
		t.Fatalf("ncly autoeditor %q returned %s, want code %s", args, errOut, code)
	}
	return got.Errors[0]
}

func liveDecode[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("decode JSON: %v: %s", err, raw)
	}
	return value
}

func liveEqual[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func (r liveRun) ffmpeg(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(r.ctx, "ffmpeg", append([]string{"-hide_banner", "-loglevel", "error", "-y"}, args...)...)
	cmd.Dir = r.dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg %v: %v\n%s", args, err, out)
	}
}

func (r liveRun) sampleClip(t *testing.T, name, description string) string {
	t.Helper()
	out := r.path(name)
	args := []string{
		"-f", "lavfi", "-i", "testsrc2=size=320x180:rate=30:duration=4",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=1",
		"-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono:d=2",
		"-f", "lavfi", "-i", "sine=frequency=660:sample_rate=48000:duration=1",
		"-filter_complex", "[1:a][2:a][3:a]concat=n=3:v=0:a=1[a]",
		"-map", "0:v", "-map", "[a]",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-shortest",
	}
	if description != "" {
		args = append(args, "-metadata", "description="+description)
	}
	args = append(args, out)
	r.ffmpeg(t, args...)
	return out
}

func (r liveRun) silentClip(t *testing.T, name string) string {
	t.Helper()
	out := r.path(name)
	r.ffmpeg(t,
		"-f", "lavfi", "-i", "color=c=black:s=160x90:r=30:d=2",
		"-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono:d=2",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-shortest", out,
	)
	return out
}

func (r liveRun) clipWithSubtitles(t *testing.T, name string) string {
	t.Helper()
	base := r.sampleClip(t, "sub_base.mp4", "")
	srt := r.path("embedded.srt")
	content := "1\n00:00:00,000 --> 00:00:01,000\nHello nicely\n\n2\n00:00:03,000 --> 00:00:04,000\nSecond cue\n"
	if err := os.WriteFile(srt, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	out := r.path(name)
	r.ffmpeg(t, "-i", base, "-i", srt, "-c:v", "copy", "-c:a", "copy", "-c:s", "srt", out)
	return out
}

func (r liveRun) uhdClip(t *testing.T, name string) string {
	t.Helper()
	out := r.path(name)
	r.ffmpeg(t,
		"-f", "lavfi", "-i", "color=c=blue:s=3840x2160:r=10:d=1",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=1",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-shortest", out,
	)
	return out
}

func liveSystemFont(t *testing.T) string {
	t.Helper()
	for _, candidate := range []string{
		"/usr/share/fonts/Adwaita/AdwaitaMono-Bold.ttf",
		"/usr/share/fonts/TTF/DejaVuSans.ttf",
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
		"/System/Library/Fonts/Supplemental/Arial.ttf",
	} {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate
		}
	}
	t.Fatal("no local .ttf font found for live font test")
	return ""
}
