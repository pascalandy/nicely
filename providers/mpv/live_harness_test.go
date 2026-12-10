package mpv

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pascalandy/nicely/providers/mpv/client"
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

type liveBatchItem struct {
	OK                 bool          `json:"ok"`
	Input              string        `json:"input"`
	VideoOutput        string        `json:"video_output"`
	AudioOutput        string        `json:"audio_output"`
	VideoWidth         int           `json:"video_width"`
	VideoHeight        int           `json:"video_height"`
	PixelFormat        string        `json:"pixel_format"`
	AudioSampleRate    int           `json:"audio_sample_rate"`
	SelectedVideoTrack int           `json:"selected_video_track"`
	SelectedAudioTrack int           `json:"selected_audio_track"`
	SelectedSubTrack   int           `json:"selected_sub_track"`
	Errors             []liveProblem `json:"errors"`
}

type liveEnvelope struct {
	OK       bool            `json:"ok"`
	Errors   []liveProblem   `json:"errors"`
	Warnings []liveProblem   `json:"warnings"`
	Checks   []liveProblem   `json:"checks"`
	Results  []liveBatchItem `json:"results"`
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
	return r.invokeCustom(t, emptyPath, nil, nil, args...)
}

func (r liveRun) invokeCustom(t *testing.T, emptyPath bool, stdin []byte, extraEnv []string, args ...string) ([]byte, []byte, int) {
	t.Helper()
	full := append(args, "--json")
	nclyBin, err := exec.LookPath("ncly")
	if err != nil {
		t.Fatalf("ncly not found on PATH: %v", err)
	}
	cmd := exec.CommandContext(r.ctx, nclyBin, full...)
	cmd.Dir = r.dir
	cmd.Stdin = bytes.NewReader(stdin)
	env := append(os.Environ(), "NCLY_NO_INPUT=1", "NCLY_JSON=1")
	if emptyPath {
		emptyDir := t.TempDir()
		env = []string{"HOME=" + os.Getenv("HOME"), "PATH=" + emptyDir, "NCLY_NO_INPUT=1", "NCLY_JSON=1"}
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

// runPlayAndInspect starts ncly mpv play with --keep-open yes and --ipc-server,
// queries requested live properties through ncly mpv inspect --socket, then quits mpv cleanly.
func (r liveRun) runPlayAndInspect(t *testing.T, playArgs []string, props ...string) (client.InspectResult, []byte) {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "play-ipc.sock")
	fullPlay := append([]string{"mpv", "play"}, playArgs...)
	fullPlay = append(fullPlay, "--keep-open", "yes", "--ipc-server", sock)

	type playDone struct {
		out, errOut []byte
		exit        int
	}
	done := make(chan playDone, 1)
	go func() {
		out, errOut, exit := r.invoke(t, false, fullPlay...)
		done <- playDone{out: out, errOut: errOut, exit: exit}
	}()

	inspectArgs := []string{"mpv", "inspect", "--socket", sock}
	for _, prop := range props {
		inspectArgs = append(inspectArgs, "--property", prop)
	}
	var rawInspect []byte
	wait := 50 * time.Millisecond
	for attempt := range 10 {
		out, _, exit := r.invoke(t, false, inspectArgs...)
		if exit == 0 {
			rawInspect = out
			break
		}
		if attempt < 9 {
			time.Sleep(wait)
			wait = min(wait*2, 400*time.Millisecond)
		}
	}
	sendIPCQuit(sock)
	finished := <-done
	if len(rawInspect) == 0 {
		t.Fatalf("could not inspect live play socket; play exit=%d out=%s err=%s", finished.exit, finished.out, finished.errOut)
	}
	if finished.exit != 0 {
		t.Fatalf("ncly mpv play exited %d: out=%s err=%s", finished.exit, finished.out, finished.errOut)
	}
	return liveDecode[client.InspectResult](t, rawInspect), finished.out
}

func sendIPCQuit(sock string) {
	conn, err := net.DialTimeout("unix", sock, time.Second)
	if err == nil {
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(time.Second))
		_, _ = conn.Write([]byte(`{"command":["quit"]}` + "\n"))
	}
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
