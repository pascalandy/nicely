package handbrake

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
}

const liveFolderPrefix = "ncly-handbrake-test-"

var (
	sweepLiveOnce sync.Once
	sweepLiveErr  error
)

func newLiveRun(t *testing.T) liveRun {
	t.Helper()
	target := os.Getenv("NCLY_TEST_TARGET")
	if target == "" {
		t.Skip("set NCLY_TEST_TARGET to run live handbrake tests")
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

func (r liveRun) invoke(t *testing.T, emptyPath bool, extraEnv []string, args ...string) ([]byte, []byte, int) {
	t.Helper()
	args = append(args, "--json")
	cmd := exec.CommandContext(r.ctx, "ncly", args...)
	cmd.Dir = r.dir
	env := append(cmd.Environ(), "NCLY_NO_INPUT=1", "NCLY_JSON=1")
	if emptyPath {
		env = append(env, "PATH=")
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

func (r liveRun) handbrake(t *testing.T, args ...string) []byte {
	t.Helper()
	return r.handbrakeEnv(t, nil, args...)
}

func (r liveRun) handbrakeEnv(t *testing.T, extraEnv []string, args ...string) []byte {
	t.Helper()
	out, errOut, exit := r.invoke(t, false, extraEnv, append([]string{"handbrake"}, args...)...)
	if exit != 0 {
		t.Fatalf("ncly handbrake %q exited %d: %s %s", args, exit, out, errOut)
	}
	got := liveDecode[liveEnvelope](t, out)
	if !got.OK || len(got.Errors) != 0 {
		t.Fatalf("ncly handbrake %q returned %s", args, out)
	}
	return out
}

func (r liveRun) fail(t *testing.T, code string, wantExit int, args ...string) liveProblem {
	t.Helper()
	return r.failEnv(t, false, nil, code, wantExit, args...)
}

func (r liveRun) failEnv(t *testing.T, emptyPath bool, extraEnv []string, code string, wantExit int, args ...string) liveProblem {
	t.Helper()
	out, errOut, exit := r.invoke(t, emptyPath, extraEnv, append([]string{"handbrake"}, args...)...)
	if exit != wantExit || len(out) != 0 {
		t.Fatalf("ncly handbrake %q exited %d, want %d with empty stdout: %s %s", args, exit, wantExit, out, errOut)
	}
	lines := bytes.Split(bytes.TrimSpace(errOut), []byte("\n"))
	got := liveDecode[liveEnvelope](t, lines[len(lines)-1])
	if got.OK || len(got.Errors) != 1 || got.Errors[0].Code != code {
		t.Fatalf("ncly handbrake %q returned %s, want code %s", args, errOut, code)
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

func liveWrite(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func (r liveRun) sampleMKV(t *testing.T) (string, string, string) {
	t.Helper()
	srt := liveWrite(t, r.path("sub.srt"), "1\n00:00:00,100 --> 00:00:01,500\nHello HandBrake\n")
	ssa := liveWrite(t, r.path("sub.ssa"), "[Script Info]\nScriptType: v4.00+\nPlayResX: 320\nPlayResY: 240\n[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\nStyle: Default,Sans,16,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,1,0,2,10,10,10,1\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:00.10,0:00:01.50,Default,,0,0,0,,Hello SSA\n")
	meta := liveWrite(t, r.path("meta.txt"), ";FFMETADATA1\ntitle=Sample Clip\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=0\nEND=1000\ntitle=Chapter 1\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=1000\nEND=2000\ntitle=Chapter 2\n")
	out := r.path("sample.mkv")
	cmd := exec.CommandContext(r.ctx, "ffmpeg", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=2:size=320x240:rate=24",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-f", "lavfi", "-i", "sine=frequency=880:duration=2",
		"-i", srt, "-i", meta,
		"-map", "0:v", "-map", "1:a", "-map", "2:a", "-map", "3:s", "-map_metadata", "4",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a:0", "aac", "-metadata:s:a:0", "language=eng", "-metadata:s:a:0", "title=English AAC",
		"-c:a:1", "ac3", "-metadata:s:a:1", "language=fre", "-metadata:s:a:1", "title=French AC3",
		"-c:s", "srt", "-metadata:s:s:0", "language=eng", "-metadata:s:s:0", "title=English Sub",
		out,
	)
	if combined, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg fixture failed: %v: %s", err, combined)
	}
	return out, srt, ssa
}

func (r liveRun) interlacedMKV(t *testing.T) string {
	t.Helper()
	out := r.path("interlaced.mkv")
	cmd := exec.CommandContext(r.ctx, "ffmpeg", "-nostdin", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=2:size=320x240:rate=48",
		"-vf", "tinterlace=interleave_top,format=yuv420p",
		"-c:v", "libx264", out,
	)
	if combined, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg interlaced fixture failed: %v: %s", err, combined)
	}
	return out
}

func (r liveRun) videoMD5(t *testing.T, path string) string {
	t.Helper()
	cmd := exec.CommandContext(r.ctx, "ffmpeg", "-nostdin", "-v", "error", "-i", path, "-f", "md5", "-")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg md5 %s failed: %v: %s", path, err, out)
	}
	sum := strings.TrimSpace(string(out))
	if _, ok := strings.CutPrefix(sum, "MD5="); !ok {
		t.Fatalf("unexpected md5 output for %s: %q", path, sum)
	}
	return sum
}

type liveScanAnswer struct {
	HandBrakeVersion string `json:"handbrake_version"`
	MainFeature      int    `json:"main_feature"`
	Titles           []struct {
		Index           int    `json:"index"`
		Container       string `json:"container"`
		VideoCodec      string `json:"video_codec"`
		Width           int    `json:"width"`
		Height          int    `json:"height"`
		PARNum          int    `json:"par_num"`
		PARDen          int    `json:"par_den"`
		FPSNum          int    `json:"fps_num"`
		FPSDen          int    `json:"fps_den"`
		DurationSeconds int    `json:"duration_seconds"`
		Color           struct {
			BitDepth int `json:"bit_depth"`
			Range    int `json:"range"`
			Primary  int `json:"primary"`
			Transfer int `json:"transfer"`
			Matrix   int `json:"matrix"`
		} `json:"color"`
		Metadata map[string]string `json:"metadata"`
		Chapters []struct {
			Index int    `json:"index"`
			Name  string `json:"name"`
		} `json:"chapters"`
		AudioTracks []struct {
			TrackNumber  int    `json:"track_number"`
			CodecName    string `json:"codec_name"`
			LanguageCode string `json:"language_code"`
			Name         string `json:"name"`
			SampleRate   int    `json:"sample_rate"`
		} `json:"audio_tracks"`
		SubtitleTracks []struct {
			TrackNumber  int    `json:"track_number"`
			LanguageCode string `json:"language_code"`
			Name         string `json:"name"`
			Default      bool   `json:"default"`
		} `json:"subtitle_tracks"`
	} `json:"titles"`
}

func (r liveRun) scan(t *testing.T, input string, flags ...string) liveScanAnswer {
	t.Helper()
	args := append([]string{"scan", input}, flags...)
	return liveDecode[liveScanAnswer](t, r.handbrake(t, args...))
}

func (r liveRun) encodeOK(t *testing.T, input, output string, flags ...string) int64 {
	t.Helper()
	args := append([]string{"encode", input, output}, flags...)
	got := liveDecode[struct {
		Output string `json:"output"`
		Bytes  int64  `json:"bytes"`
	}](t, r.handbrake(t, args...))
	liveEqual(t, got.Output, output)
	if got.Bytes <= 0 {
		t.Fatalf("expected positive bytes for %s, got %d", output, got.Bytes)
	}
	return got.Bytes
}
