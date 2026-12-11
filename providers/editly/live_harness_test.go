package editly

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const liveFolderPrefix = "ncly-editly-test-"

type liveRun struct {
	ctx context.Context
	dir string
}

type liveProblem struct {
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Hint    string   `json:"hint"`
	Next    []string `json:"next"`
}

type liveCheck struct {
	ID        string   `json:"id"`
	Component string   `json:"component"`
	Status    string   `json:"status"`
	Code      string   `json:"code"`
	Message   string   `json:"message"`
	Hint      string   `json:"hint"`
	Next      []string `json:"next"`
}

type liveEnvelope struct {
	OK       bool          `json:"ok"`
	Errors   []liveProblem `json:"errors"`
	Warnings []liveProblem `json:"warnings"`
	Checks   []liveCheck   `json:"checks"`
}

type liveRenderData struct {
	liveEnvelope
	Output       string   `json:"output"`
	Format       string   `json:"format"`
	Width        int      `json:"width"`
	Height       int      `json:"height"`
	FPS          float64  `json:"fps"`
	SizeBytes    int64    `json:"size_bytes"`
	Fast         bool     `json:"fast"`
	VerboseLines []string `json:"verbose_lines"`
}

type liveProbe struct {
	Streams []struct {
		CodecType  string `json:"codec_type"`
		CodecName  string `json:"codec_name"`
		Width      int    `json:"width"`
		Height     int    `json:"height"`
		RFrameRate string `json:"r_frame_rate"`
	} `json:"streams"`
	Format struct {
		FormatName string `json:"format_name"`
		Duration   string `json:"duration"`
	} `json:"format"`
}

type liveFixtures struct {
	image string
	video string
	audio string
	font  string
}

var (
	sweepLiveOnce sync.Once
	sweepLiveErr  error
)

func newLiveRun(t *testing.T) liveRun {
	t.Helper()
	target := os.Getenv("NCLY_TEST_TARGET")
	if target == "" {
		t.Skip("set NCLY_TEST_TARGET to run live editly tests")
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

func (r liveRun) invoke(t *testing.T, extraEnv []string, args ...string) ([]byte, []byte, int) {
	t.Helper()
	fullArgs := append(append([]string{}, args...), "--json")
	cmd := exec.CommandContext(r.ctx, "ncly", fullArgs...)
	cmd.Dir = r.dir
	cmd.Env = append(cmd.Environ(), "NCLY_NO_INPUT=1", "NCLY_JSON=1")
	cmd.Env = append(cmd.Env, extraEnv...)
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

func (r liveRun) editlyOK(t *testing.T, extraEnv []string, args ...string) liveRenderData {
	t.Helper()
	out, errOut, exit := r.invoke(t, extraEnv, append([]string{"editly"}, args...)...)
	if exit != 0 {
		t.Fatalf("ncly editly %q exited %d: out=%s err=%s", args, exit, out, errOut)
	}
	got := decodeLive[liveRenderData](t, out)
	if !got.OK || len(got.Errors) != 0 {
		t.Fatalf("ncly editly %q returned %s", args, out)
	}
	return got
}

func (r liveRun) editlyFail(t *testing.T, extraEnv []string, wantCode string, wantExit int, args ...string) liveProblem {
	t.Helper()
	out, errOut, exit := r.invoke(t, extraEnv, append([]string{"editly"}, args...)...)
	if exit != wantExit || len(out) != 0 {
		t.Fatalf("ncly editly %q exited %d, want %d with empty stdout: out=%s err=%s", args, exit, wantExit, out, errOut)
	}
	lines := bytes.Split(bytes.TrimSpace(errOut), []byte("\n"))
	got := decodeLive[liveEnvelope](t, lines[len(lines)-1])
	if got.OK || len(got.Errors) != 1 || got.Errors[0].Code != wantCode {
		t.Fatalf("ncly editly %q returned %s, want code %s", args, errOut, wantCode)
	}
	return got.Errors[0]
}

func (r liveRun) makeFixtures(t *testing.T) liveFixtures {
	t.Helper()
	img := r.path("frame.png")
	vid := r.path("clip.mp4")
	aud := r.path("tone.mp3")
	runFF := func(args ...string) {
		cmd := exec.CommandContext(r.ctx, "ffmpeg", args...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg fixture %v: %v: %s", args, err, out)
		}
	}
	runFF("-y", "-f", "lavfi", "-i", "color=c=blue:s=64x64:d=1", "-frames:v", "1", img)
	runFF("-y", "-f", "lavfi", "-i", "color=c=red:s=64x64:d=1", "-f", "lavfi", "-i", "sine=frequency=440:duration=1", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", vid)
	runFF("-y", "-f", "lavfi", "-i", "sine=frequency=660:duration=1", "-c:a", "libmp3lame", aud)
	return liveFixtures{image: img, video: vid, audio: aud, font: findSystemTTF(t)}
}

func (r liveRun) probe(t *testing.T, mediaPath string) liveProbe {
	t.Helper()
	cmd := exec.CommandContext(r.ctx, "ffprobe", "-v", "error", "-show_entries", "format=format_name,duration", "-show_entries", "stream=codec_type,codec_name,width,height,r_frame_rate", "-of", "json", mediaPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe %q: %v: %s", mediaPath, err, out)
	}
	return decodeLive[liveProbe](t, out)
}

func (p liveProbe) hasCodecType(kind string) bool {
	for _, s := range p.Streams {
		if s.CodecType == kind {
			return true
		}
	}
	return false
}

func findSystemTTF(t *testing.T) string {
	t.Helper()
	var found string
	for _, root := range []string{"/usr/share/fonts", "/System/Library/Fonts", "/Library/Fonts"} {
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || found != "" || d.IsDir() {
				return nil
			}
			if strings.ToLower(filepath.Ext(path)) == ".ttf" {
				found = path
				return filepath.SkipAll
			}
			return nil
		})
		if found != "" {
			return found
		}
	}
	t.Fatal("no system .ttf font found for live font-path test")
	return ""
}

func decodeLive[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var val T
	if err := json.Unmarshal(raw, &val); err != nil {
		t.Fatalf("decode JSON: %v: %s", err, raw)
	}
	return val
}

func (r liveRun) makeColorPNG(t *testing.T, name, color string) string {
	t.Helper()
	out := r.path(name)
	cmd := exec.CommandContext(r.ctx, "ffmpeg", "-y", "-f", "lavfi", "-i", "color=c="+color+":s=64x64:d=1", "-frames:v", "1", out)
	if raw, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg color png %q: %v: %s", name, err, raw)
	}
	return out
}

func (r liveRun) measureMeanVolumeDB(t *testing.T, mediaPath, startSec, durSec string) float64 {
	t.Helper()
	cmd := exec.CommandContext(r.ctx, "ffmpeg", "-v", "info", "-ss", startSec, "-t", durSec, "-i", mediaPath, "-af", "volumedetect", "-f", "null", "-")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg volumedetect %q: %v: %s", mediaPath, err, out)
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if _, after, found := strings.Cut(line, "mean_volume:"); found {
			fields := strings.Fields(after)
			if len(fields) > 0 {
				v, parseErr := strconv.ParseFloat(fields[0], 64)
				if parseErr == nil {
					return v
				}
			}
		}
	}
	t.Fatalf("mean_volume not found in volumedetect output for %q:\n%s", mediaPath, out)
	return 0
}

func (r liveRun) frameHashAt(t *testing.T, mediaPath, atSec string) string {
	t.Helper()
	cmd := exec.CommandContext(r.ctx, "ffmpeg", "-v", "error", "-ss", atSec, "-i", mediaPath, "-frames:v", "1", "-f", "framemd5", "-")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg framemd5 %q: %v: %s", mediaPath, err, out)
	}
	var last string
	for line := range strings.SplitSeq(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if _, isComment := strings.CutPrefix(line, "#"); !isComment {
			last = line
		}
	}
	if last == "" {
		t.Fatalf("no frame hash returned for %q at %ss:\n%s", mediaPath, atSec, out)
	}
	return last
}

func writeLiveFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
