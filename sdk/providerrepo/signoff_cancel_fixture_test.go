package providerrepo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func cancelWrite(t *testing.T, name, data string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(data), 0o700); err != nil {
		t.Fatal(err)
	}
}

func cancelRead(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func cancelPID(t *testing.T, file string) int {
	t.Helper()
	pid, err := strconv.Atoi(strings.TrimSpace(string(cancelRead(t, file))))
	if err != nil || pid <= 0 {
		t.Fatalf("invalid PID in %s", file)
	}
	return pid
}

// cancelWait waits up to 20 seconds. After that, state says how far the programs came.
func cancelWait(t *testing.T, ready func() bool, state func() string) {
	t.Helper()
	until := time.Now().Add(20 * time.Second)
	for !ready() {
		if time.Now().After(until) {
			t.Fatalf("fixture readiness timed out: %s", state())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func cancelCommand(t *testing.T, dir string, env []string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	if env == nil {
		env = cancelEnv()
	}
	cmd.Dir, cmd.Env = dir, env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	out := append(stdout.Bytes(), stderr.Bytes()...)
	t.Logf("argv=%q cwd=%q env=%q exit=%v stdout=%s stderr=%s", cmd.Args, dir, cmd.Environ(), err, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// TestSignoffCancelHelper supplies strict tool fixtures through an ordinary build of this test binary, without changing production code.
func TestSignoffCancelHelper(t *testing.T) {
	at := slices.Index(os.Args, "--")
	if at < 0 {
		return
	}
	args := os.Args[at+1:]
	dir := os.Getenv("NCLY_SIGNOFF_CANCEL_ROOT")
	events := filepath.Join(dir, "events")
	cwd, _ := os.Getwd()
	data, _ := json.Marshal(struct {
		Args, Env []string
		Cwd       string
	}{args, os.Environ(), cwd})
	cancelWrite(t, filepath.Join(events, fmt.Sprintf("command-%d.json", os.Getpid())), string(data))
	code := 96
	switch args[0] {
	case "git":
		if len(args) > 2 && args[1] == "worktree" && args[2] == "remove" {
			rows := cancelCommand(t, cwd, nil, "ps", "-eo", "pid=,ppid=,pgid=,stat=")
			cancelWrite(t, filepath.Join(events, "remove.snapshot"), rows)
			pids, _ := filepath.Glob(filepath.Join(events, "*.pid"))
			var live []string
			for _, file := range pids {
				if filepath.Base(file) == "owner.pid" {
					continue
				}
				pid := cancelPID(t, file)
				for row := range strings.SplitSeq(rows, "\n") {
					fields := strings.Fields(row)
					if len(fields) == 4 && fields[0] == strconv.Itoa(pid) && !strings.HasPrefix(fields[3], "Z") {
						live = append(live, row)
					}
				}
			}
			if len(live) > 0 {
				cancelWrite(t, filepath.Join(events, "live-at-remove"), strings.Join(live, "\n"))
				os.Exit(97)
			}
		}
		cmd := exec.Command(os.Getenv("NCLY_SIGNOFF_CANCEL_GIT"), args[1:]...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		code = signoffExit(cmd.Run())
	case "gh":
		if slices.Equal(args[1:], []string{"--version"}) {
			cmd := exec.Command(os.Getenv("NCLY_SIGNOFF_CANCEL_GIT"), "symbolic-ref", "--quiet", "HEAD")
			if cmd.Run() == nil {
				os.Exit(95)
			}
			fmt.Println("gh version fixture")
			code = 0
		} else {
			cancelWrite(t, filepath.Join(events, "gh-status"), strings.Join(args, " "))
		}
	case "go":
		switch {
		case slices.Equal(args[1:], []string{"version"}):
			fmt.Println("go version cancellation-fixture")
			code = 0
		case slices.Equal(args[1:], []string{"env", "GOVERSION"}):
			fmt.Println("go1.27.0")
			code = 0
		case slices.Equal(args[1:], []string{"tool", "-n", "nicelyvet"}):
			fmt.Println(filepath.Join(os.Getenv("NCLY_SIGNOFF_CANCEL_BIN"), "nicelyvet"))
			code = 0
		case slices.Equal(args[1:], []string{"tool", "-n", "github.com/pascalandy/nicely/sdk/providerrepo/cmd/providerrepo"}):
			fmt.Println(filepath.Join(os.Getenv("NCLY_SIGNOFF_CANCEL_BIN"), "providerrepo"))
			code = 0
		case len(args) > 4 && slices.Equal(args[1:4], []string{"list", "-deps", "-test"}):
			if os.Getenv("NCLY_SIGNOFF_CANCEL_MODE") == "metadata" {
				cancelBlock(t, events, "metadata-"+filepath.Base(cwd))
			}
			file, name := "fixture.go", "example.com/cancel"+strings.ReplaceAll(strings.TrimPrefix(cwd, filepath.Dir(filepath.Dir(cwd))), "/", "-")
			switch filepath.Base(cwd) {
			case "worktree":
				file, name = "root.go", "example.com/cancel"
			case "tools":
				cwd, file, name = filepath.Join(cwd, "cmd/probe"), "main.go", "example.com/canceltools/cmd/probe"
			}
			if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"Dir": cwd, "ImportPath": name, "GoFiles": []string{file}}); err != nil {
				t.Fatal(err)
			}
			code = 0
		case slices.Equal(args[1:], []string{"build", "-o", os.DevNull, "example.com/canceltools/cmd/probe"}):
			cancelBlock(t, events, "execution")
		}
	}
	cancelWrite(t, filepath.Join(events, fmt.Sprintf("exit-%d", os.Getpid())), strconv.Itoa(code))
	if code == 96 {
		fmt.Fprintf(os.Stderr, "UNEXPECTED FIXTURE COMMAND %q cwd=%s\n", args, cwd)
	}
	os.Exit(code)
}

func cancelBlock(t *testing.T, events, slot string) {
	signal.Ignore(syscall.SIGINT, syscall.SIGTERM)
	cmd := exec.Command("sleep", "600")
	if os.Getenv("NCLY_SIGNOFF_CANCEL_MODE") == "stubborn" {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	cancelWrite(t, filepath.Join(events, "go-"+slot+".pid"), strconv.Itoa(os.Getpid()))
	cancelWrite(t, filepath.Join(events, "desc-"+slot+".pid"), strconv.Itoa(cmd.Process.Pid))
	cancelWrite(t, filepath.Join(events, "ready-"+slot), "ready\n")
	_ = cmd.Wait()
	os.Exit(0)
}

func cancelEnv() []string {
	var env []string
	for _, name := range []string{"HOME", "PATH", "TMPDIR", "LANG", "LC_ALL", "GOCACHE", "GOMODCACHE", "GOPATH"} {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	return env
}

func cancelCanonical(t *testing.T, path string) string {
	t.Helper()
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return canonical
}
