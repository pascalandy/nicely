package subliminal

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

const liveFolderPrefix = "ncly-subliminal-test-"

type liveRun struct {
	ctx       context.Context
	dir       string
	cacheDir  string
	configDir string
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
		t.Skip("set NCLY_TEST_TARGET to run live subliminal tests")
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
	cacheDir := filepath.Join(dir, "cache")
	configDir := filepath.Join(dir, "xdg-config")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	t.Cleanup(cancel)
	return liveRun{ctx: ctx, dir: dir, cacheDir: cacheDir, configDir: configDir}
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
	return r.invokeEnv(t, emptyPath, nil, args...)
}

func (r liveRun) invokeEnv(t *testing.T, emptyPath bool, extraEnv []string, args ...string) ([]byte, []byte, int) {
	t.Helper()
	args = append(args, "--json")
	nclyBin, err := exec.LookPath("ncly")
	if err != nil {
		t.Fatalf("ncly not on PATH: %v", err)
	}
	cmd := exec.CommandContext(r.ctx, nclyBin, args...)
	cmd.Dir = r.dir
	cmd.Stdin = bytes.NewReader(nil)
	env := append(os.Environ(),
		"NCLY_NO_INPUT=1",
		"NCLY_JSON=1",
		"XDG_CONFIG_HOME="+r.configDir,
		"XDG_CACHE_HOME="+filepath.Join(r.dir, "xdg-cache"),
		"SUBLIMINAL_CONFIG=",
	)
	env = append(env, extraEnv...)
	if emptyPath {
		env = append(env, "PATH="+t.TempDir())
	}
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

func (r liveRun) ok(t *testing.T, args ...string) []byte {
	t.Helper()
	out, errOut, exit := r.invoke(t, false, append([]string{"subliminal"}, args...)...)
	if exit != 0 {
		t.Fatalf("ncly subliminal %q exited %d: stdout=%s stderr=%s", args, exit, out, errOut)
	}
	env := liveDecode[liveEnvelope](t, out)
	if !env.OK || len(env.Errors) != 0 {
		t.Fatalf("ncly subliminal %q not ok: %s", args, out)
	}
	return out
}

func (r liveRun) fail(t *testing.T, emptyPath bool, code string, wantExit int, args ...string) []byte {
	t.Helper()
	out, errOut, exit := r.invoke(t, emptyPath, append([]string{"subliminal"}, args...)...)
	if exit != wantExit || len(out) != 0 {
		t.Fatalf("ncly subliminal %q exited %d (want %d) stdout=%s stderr=%s", args, exit, wantExit, out, errOut)
	}
	lines := bytes.Split(bytes.TrimSpace(errOut), []byte("\n"))
	last := lines[len(lines)-1]
	env := liveDecode[liveEnvelope](t, last)
	if env.OK || len(env.Errors) == 0 || env.Errors[0].Code != code {
		t.Fatalf("ncly subliminal %q returned %s, want code %s", args, last, code)
	}
	return last
}

func liveDecode[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("decode JSON: %v: %s", err, raw)
	}
	return value
}
