package mpv

import (
	"archive/zip"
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

type liveRun struct {
	ctx context.Context
	dir string
}

type liveProblem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
}

type liveEnvelope struct {
	OK       bool          `json:"ok"`
	Errors   []liveProblem `json:"errors"`
	Warnings []liveProblem `json:"warnings"`
	Checks   []liveProblem `json:"checks"`
}

const liveFolderPrefix = "ncly-mpv-test-"

var (
	sweepLiveOnce sync.Once
	sweepLiveErr  error
)

func newLiveRun(t *testing.T) liveRun {
	t.Helper()
	target := os.Getenv("NCLY_TEST_TARGET")
	if target == "" {
		t.Skip("set NCLY_TEST_TARGET to run live mpv tests")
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

func (r liveRun) invoke(t *testing.T, emptyPath bool, args ...string) ([]byte, []byte, int) {
	t.Helper()
	full := append(args, "--json")
	nclyBin, err := exec.LookPath("ncly")
	if err != nil {
		t.Fatalf("ncly not found on PATH: %v", err)
	}
	cmd := exec.CommandContext(r.ctx, nclyBin, full...)
	cmd.Dir = r.dir
	cmd.Stdin = bytes.NewReader(nil)
	env := append(os.Environ(), "NCLY_NO_INPUT=1", "NCLY_JSON=1")
	if emptyPath {
		emptyDir := t.TempDir()
		env = []string{"HOME=" + os.Getenv("HOME"), "PATH=" + emptyDir, "NCLY_NO_INPUT=1", "NCLY_JSON=1"}
	}
	cmd.Env = env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	exit := 0
	if err != nil {
		var exited *exec.ExitError
		if !errors.As(err, &exited) || r.ctx.Err() != nil {
			t.Fatalf("ncly %q: %v (stderr=%s)", args, err, stderr.String())
		}
		exit = exited.ExitCode()
	}
	return stdout, stderr.Bytes(), exit
}

func (r liveRun) mpv(t *testing.T, args ...string) []byte {
	t.Helper()
	out, errOut, exit := r.invoke(t, false, append([]string{"mpv"}, args...)...)
	if exit != 0 {
		t.Fatalf("ncly mpv %q exited %d: stdout=%s stderr=%s", args, exit, out, errOut)
	}
	got := liveDecode[liveEnvelope](t, out)
	if !got.OK || len(got.Errors) != 0 {
		t.Fatalf("ncly mpv %q not ok: %s", args, out)
	}
	return out
}

func (r liveRun) fail(t *testing.T, code string, wantExit int, args ...string) liveProblem {
	t.Helper()
	return r.failWithPath(t, false, code, wantExit, args...)
}

func (r liveRun) failWithPath(t *testing.T, emptyPath bool, code string, wantExit int, args ...string) liveProblem {
	t.Helper()
	out, errOut, exit := r.invoke(t, emptyPath, append([]string{"mpv"}, args...)...)
	if exit != wantExit || len(out) != 0 {
		t.Fatalf("ncly mpv %q exited %d, want %d with empty stdout: out=%s err=%s", args, exit, wantExit, out, errOut)
	}
	lines := bytes.Split(bytes.TrimSpace(errOut), []byte("\n"))
	got := liveDecode[liveEnvelope](t, lines[len(lines)-1])
	if got.OK || len(got.Errors) != 1 || got.Errors[0].Code != code {
		t.Fatalf("ncly mpv %q returned %s, want single error %s", args, errOut, code)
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

func (r liveRun) runFFmpeg(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(r.ctx, "ffmpeg", append([]string{"-v", "error", "-y"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg %v failed: %v: %s", args, err, out)
	}
}

func (r liveRun) makeSampleMP4(t *testing.T, name string) string {
	t.Helper()
	dst := r.path(name)
	r.runFFmpeg(t,
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100",
		"-t", "1",
		"-c:v", "libx264", "-g", "5", "-pix_fmt", "yuv420p",
		"-c:a", "aac",
		"-metadata", "title=DemoTitle",
		"-metadata", "comment=DemoComment",
		"-metadata:s:a:0", "language=eng",
		dst,
	)
	return dst
}

func (r liveRun) makeSampleMKV(t *testing.T, name string) string {
	t.Helper()
	dst := r.path(name)
	r.runFFmpeg(t,
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100",
		"-t", "3",
		"-c:v", "libx264", "-g", "5", "-pix_fmt", "yuv420p",
		"-c:a", "aac",
		"-metadata", "title=DemoMKV",
		"-metadata", "comment=DemoComment",
		dst,
	)
	return dst
}

func (r liveRun) makeShortMP4(t *testing.T, name string) string {
	t.Helper()
	dst := r.path(name)
	r.runFFmpeg(t,
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100",
		"-t", "0.2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a", "aac",
		dst,
	)
	return dst
}

func (r liveRun) makeVideoOnlyMP4(t *testing.T, name string) string {
	t.Helper()
	dst := r.path(name)
	r.runFFmpeg(t,
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-t", "0.5", "-an",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		dst,
	)
	return dst
}

func (r liveRun) makeAudioOnlyWAV(t *testing.T, name string) string {
	t.Helper()
	dst := r.path(name)
	r.runFFmpeg(t,
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100",
		"-t", "0.5", "-ac", "1",
		dst,
	)
	return dst
}

func (r liveRun) makeRawYUV(t *testing.T, name string) string {
	t.Helper()
	dst := r.path(name)
	r.runFFmpeg(t,
		"-f", "lavfi", "-i", "testsrc=size=16x16:rate=10",
		"-t", "0.2", "-pix_fmt", "yuv420p", "-f", "rawvideo",
		dst,
	)
	return dst
}

func (r liveRun) makeSubtitleSRT(t *testing.T, name string) string {
	t.Helper()
	dst := r.path(name)
	content := "1\n00:00:00,000 --> 00:00:01,000\nHello Nicely\n"
	if err := os.WriteFile(dst, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dst
}

func (r liveRun) makeZipWithFile(t *testing.T, zipName, memberName, srcPath string) string {
	t.Helper()
	dst := r.path(zipName)
	data, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create(memberName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return dst
}

func (r liveRun) startIPCServer(t *testing.T, media string) string {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "live.sock")
	cmd := exec.CommandContext(r.ctx, "mpv",
		"--no-config", "--load-scripts=no", "--input-terminal=no",
		"--vo=null", "--ao=null", "--pause=yes", "--keep-open=yes",
		"--fs", "--title=LiveIPC",
		"--input-ipc-server="+sock,
		"--", media,
	)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	return sock
}
