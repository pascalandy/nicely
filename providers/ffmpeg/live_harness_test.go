package ffmpeg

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
	OK     bool
	Errors []liveProblem
	Checks []liveProblem
}

type liveWrite struct {
	liveEnvelope
	Output     string
	Outputs    []string
	SizeBytes  int64          `json:"size_bytes"`
	Progress   map[string]any `json:"progress"`
	Benchmark  map[string]any `json:"benchmark"`
	ReportFile string         `json:"report_file"`
}

type liveStream struct {
	Index    string            `json:"index"`
	Type     string            `json:"type"`
	Codec    string            `json:"codec"`
	Details  string            `json:"details"`
	Language string            `json:"language"`
	Metadata map[string]string `json:"metadata"`
}

type liveInspect struct {
	liveEnvelope
	Input       string            `json:"input"`
	Format      string            `json:"format"`
	Duration    string            `json:"duration"`
	Streams     []liveStream      `json:"streams"`
	Metadata    map[string]string `json:"metadata"`
	Graph       map[string]any    `json:"graph"`
	PacketLines int               `json:"packet_lines"`
	DebugLines  int               `json:"debug_lines"`
}

const liveFolderPrefix = "ncly-ffmpeg-test-"

var (
	sweepLiveOnce sync.Once
	sweepLiveErr  error
)

func newLiveRun(t *testing.T) liveRun {
	t.Helper()
	target := os.Getenv("NCLY_TEST_TARGET")
	if target == "" {
		t.Skip("set NCLY_TEST_TARGET to run live ffmpeg tests")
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
	return liveRun{ctx, dir}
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

func (r liveRun) invoke(t *testing.T, emptyPath bool, args ...string) ([]byte, []byte, int) {
	t.Helper()
	args = append(args, "--json")
	cmd := exec.CommandContext(r.ctx, "ncly", args...)
	cmd.Dir = r.dir
	cmd.Stdin = bytes.NewReader(nil)
	cmd.Env = append(cmd.Environ(), "NCLY_NO_INPUT=1", "NCLY_JSON=1")
	if emptyPath {
		cmd.Env = append(cmd.Env, "PATH=")
	}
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

func (r liveRun) ffmpeg(t *testing.T, args ...string) []byte {
	t.Helper()
	out, errOut, exit := r.invoke(t, false, append([]string{"ffmpeg"}, args...)...)
	if exit != 0 {
		t.Fatalf("ncly ffmpeg %q exited %d: %s %s", args, exit, out, errOut)
	}
	got := liveDecode[liveEnvelope](t, out)
	if !got.OK || len(got.Errors) != 0 {
		t.Fatalf("ncly ffmpeg %q returned %s", args, out)
	}
	return out
}

func (r liveRun) fail(t *testing.T, code string, wantExit int, args ...string) liveProblem {
	t.Helper()
	return r.failWithPath(t, false, code, wantExit, args...)
}

func (r liveRun) failWithPath(t *testing.T, emptyPath bool, code string, wantExit int, args ...string) liveProblem {
	t.Helper()
	out, errOut, exit := r.invoke(t, emptyPath, append([]string{"ffmpeg"}, args...)...)
	if exit != wantExit || len(out) != 0 {
		t.Fatalf("ncly ffmpeg %q exited %d, want %d with empty stdout: %s %s", args, exit, wantExit, out, errOut)
	}
	lines := bytes.Split(bytes.TrimSpace(errOut), []byte("\n"))
	got := liveDecode[liveEnvelope](t, lines[len(lines)-1])
	if got.OK || len(got.Errors) != 1 || got.Errors[0].Code != code {
		t.Fatalf("ncly ffmpeg %q returned %s, want one error %s", args, errOut, code)
	}
	return got.Errors[0]
}

func (r liveRun) sampleMP4(t *testing.T, name string) string {
	t.Helper()
	out := r.path(name)
	res := liveDecode[liveWrite](t, r.ffmpeg(t, "generate", out,
		"--video-source=testsrc=duration=1.5:size=160x120:rate=10",
		"--audio-source=sine=frequency=440:duration=1.5:sample_rate=44100",
		"--duration=1.5",
		"--video-codec=libx264",
		"--pixel-format=yuv420p",
		"--audio-codec=aac",
		"--tag=title=Sample",
	))
	liveEqual(t, res.Output, out)
	return out
}

func (r liveRun) sampleWAV(t *testing.T, name string) string {
	t.Helper()
	out := r.path(name)
	res := liveDecode[liveWrite](t, r.ffmpeg(t, "generate", out,
		"--audio-source=sine=frequency=440:duration=1:sample_rate=44100",
		"--duration=1",
		"--audio-codec=pcm_s16le",
	))
	liveEqual(t, res.Output, out)
	return out
}

func (r liveRun) inspect(t *testing.T, file string, extra ...string) liveInspect {
	t.Helper()
	return liveDecode[liveInspect](t, r.ffmpeg(t, append([]string{"inspect", file}, extra...)...))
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

func liveFlag(name, value string) string {
	return "--" + name + "=" + value
}

func liveHas(text, sub string) bool {
	_, _, ok := strings.Cut(text, sub)
	return ok
}

func (r liveRun) path(name string) string {
	return filepath.Join(r.dir, name)
}

func liveWriteFile(t *testing.T, path string, data []byte) string {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func liveReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
