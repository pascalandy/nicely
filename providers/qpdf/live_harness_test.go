package qpdf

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
	OK       bool
	Errors   []liveProblem
	Warnings []liveProblem
	Checks   []liveProblem
}

const liveFolderPrefix = "ncly-qpdf-test-"

var (
	sweepLiveOnce sync.Once
	sweepLiveErr  error
)

func newLiveRun(t *testing.T) liveRun {
	t.Helper()
	target := os.Getenv("NCLY_TEST_TARGET")
	if target == "" {
		t.Skip("set NCLY_TEST_TARGET to run live qpdf tests")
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
	return r.invokeMode(t, emptyPath, true, args...)
}

func (r liveRun) invokeMode(t *testing.T, emptyPath, structured bool, args ...string) ([]byte, []byte, int) {
	t.Helper()
	jsonMode := "0"
	if structured {
		args = append(args, "--json")
		jsonMode = "1"
	}
	cmd := exec.CommandContext(r.ctx, "ncly", args...)
	cmd.Dir = r.dir
	cmd.Env = append(cmd.Environ(), "NCLY_NO_INPUT=1", "NCLY_JSON="+jsonMode)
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

func (r liveRun) qpdf(t *testing.T, args ...string) []byte {
	t.Helper()
	out, errOut, exit := r.invoke(t, false, append([]string{"qpdf"}, args...)...)
	if exit != 0 {
		t.Fatalf("ncly qpdf %q exited %d: %s %s", args, exit, out, errOut)
	}
	got := liveDecode[liveEnvelope](t, out)
	if !got.OK || len(got.Errors) != 0 {
		t.Fatalf("ncly qpdf %q returned %s", args, out)
	}
	return out
}

func (r liveRun) fail(t *testing.T, code string, wantExit int, args ...string) liveProblem {
	t.Helper()
	return r.failWithPath(t, false, code, wantExit, args...)
}

func (r liveRun) failWithPath(t *testing.T, emptyPath bool, code string, wantExit int, args ...string) liveProblem {
	t.Helper()
	out, errOut, exit := r.invoke(t, emptyPath, append([]string{"qpdf"}, args...)...)
	if exit != wantExit || len(out) != 0 {
		t.Fatalf("ncly qpdf %q exited %d, want %d with empty stdout: %s %s", args, exit, wantExit, out, errOut)
	}
	lines := bytes.Split(bytes.TrimSpace(errOut), []byte("\n"))
	got := liveDecode[liveEnvelope](t, lines[len(lines)-1])
	if got.OK || len(got.Errors) != 1 || got.Errors[0].Code != code {
		t.Fatalf("ncly qpdf %q returned %s, want one error %s", args, errOut, code)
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

func liveFlag(name, value string) string {
	return "--" + name + "=" + value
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

func (r liveRun) write(t *testing.T, command, input, output string, flags ...string) {
	t.Helper()
	args := append(strings.Fields(command), input)
	if output != "" {
		args = append(args, output)
	}
	r.assertOutput(t, output, append(args, flags...)...)
}

func (r liveRun) assertOutput(t *testing.T, output string, args ...string) {
	t.Helper()
	got := liveDecode[struct{ Output string }](t, r.qpdf(t, args...))
	liveEqual(t, got.Output, output)
}

func (r liveRun) pageCount(t *testing.T, pdf string, flags ...string) int {
	t.Helper()
	args := append([]string{"inspect", "page-count", pdf}, flags...)
	return liveDecode[struct{ Pages int }](t, r.qpdf(t, args...)).Pages
}

func (r liveRun) check(t *testing.T, pdf string, flags ...string) liveCheck {
	t.Helper()
	return liveDecode[liveCheck](t, r.qpdf(t, append([]string{"check", pdf}, flags...)...))
}

type liveCheck struct {
	liveEnvelope
	Version        string `json:"pdf_version"`
	MaxMemoryUsage int64  `json:"max_memory_usage"`
	Encrypted      *bool
	Linearized     *bool
}

func (r liveRun) document(t *testing.T, pdf string, flags ...string) fields {
	t.Helper()
	got := liveDecode[struct{ Document fields }](t, r.qpdf(t, append([]string{"json", "export", pdf}, flags...)...))
	if got.Document == nil {
		t.Fatal("JSON export lacks document")
	}
	return got.Document
}
