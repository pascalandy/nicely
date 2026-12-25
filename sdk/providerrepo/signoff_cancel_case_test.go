package providerrepo

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
)

func cancelCase(t *testing.T, source, bin, mode string, sig syscall.Signal) {
	dir := cancelCanonical(t, t.TempDir())
	caller := filepath.Join(dir, "caller")
	for _, name := range []string{"bin", "events", "cache", "caller/scripts", "caller/tools/cmd/probe", "caller/testdata/providers/standalone", "caller/testdata/providers/standalone-named"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	env := append(cancelEnv(), "NCLY_SIGNOFF_CANCEL_ROOT="+dir, "NCLY_SIGNOFF_CANCEL_MODE="+mode,
		"NCLY_SIGNOFF_CANCEL_HELPER="+filepath.Join(bin, "helper"), "NCLY_SIGNOFF_CANCEL_GIT="+git,
		"NCLY_SIGNOFF_CANCEL_BIN="+bin, "PATH="+filepath.Join(dir, "bin")+":"+os.Getenv("PATH"), "XDG_CACHE_HOME="+filepath.Join(dir, "cache"))
	for _, tool := range []string{"go", "git", "gh"} {
		cancelWrite(t, filepath.Join(dir, "bin", tool), "#!/bin/sh\nexec \"$NCLY_SIGNOFF_CANCEL_HELPER\" -test.run='^TestSignoffCancelHelper$' -- "+tool+" \"$@\"\n")
	}
	cancelWrite(t, filepath.Join(dir, "bin", "checker-entry"), `#!/bin/sh
set -eu
events="$NCLY_SIGNOFF_CANCEL_ROOT/events"
echo "$$" >"$events/checker.pid"
pwd -P >"$events/checker.cwd"
git rev-parse HEAD >"$events/checker.sha"
if git symbolic-ref --quiet HEAD; then exit 95; fi
exec "$NCLY_SIGNOFF_CANCEL_BIN/checker" "$@"
`)
	cancelWrite(t, filepath.Join(caller, "scripts/signoff.sh"), string(cancelRead(t, filepath.Join(source, "scripts/signoff.sh"))))
	// The checker reads the packages of the race detector from this script.
	cancelWrite(t, filepath.Join(caller, "scripts/test.sh"), "echo example.com/cancel\n")
	cancelWrite(t, filepath.Join(caller, "justfile"), `signoff:
    @echo "$$" >"$NCLY_SIGNOFF_CANCEL_ROOT/events/owner.pid"; exec bash scripts/signoff.sh

check:
    @exec "$NCLY_SIGNOFF_CANCEL_ROOT/bin/checker-entry" --root . --base base --head "$(git rev-parse HEAD)" --phase code
`)
	for _, module := range []string{"", "tools", "testdata/providers/standalone", "testdata/providers/standalone-named"} {
		cancelWrite(t, filepath.Join(caller, module, "go.mod"), "module example.com/cancel"+strings.ReplaceAll(module, "/", "-")+"\n\ngo 1.27.0\n")
	}
	for _, name := range []string{"root.go", "testdata/providers/standalone/fixture.go", "testdata/providers/standalone-named/fixture.go"} {
		cancelWrite(t, filepath.Join(caller, name), "package fixture\n")
	}
	probe := filepath.Join(caller, "tools/cmd/probe/main.go")
	cancelWrite(t, probe, "package main\nconst value = 1\nfunc main() {}\n")
	cancelCommand(t, caller, nil, git, "init", "-q")
	for _, setting := range [][2]string{{"user.name", "Signoff fixture"}, {"user.email", "test@example.com"}, {"core.hooksPath", "/dev/null"}, {"commit.gpgsign", "false"}} {
		cancelCommand(t, caller, nil, git, "config", setting[0], setting[1])
	}
	cancelCommand(t, caller, nil, git, "add", ".")
	cancelCommand(t, caller, nil, git, "commit", "-qm", "base")
	cancelCommand(t, caller, nil, git, "tag", "base")
	cancelWrite(t, probe, "package main\nconst value = 2\nfunc main() {}\n")
	cancelCommand(t, caller, nil, git, "add", ".")
	cancelCommand(t, caller, nil, git, "commit", "-qm", "changed probe")
	sha := strings.TrimSpace(cancelCommand(t, caller, nil, git, "rev-parse", "HEAD"))
	cancelWrite(t, filepath.Join(caller, "root.go"), "package fixture\n// caller dirt\n")
	cancelWrite(t, filepath.Join(caller, "untracked"), "caller file\n")
	before := cancelCommand(t, caller, nil, git, "status", "--porcelain=v1") + cancelCommand(t, caller, nil, git, "diff")
	cmd := exec.Command("just", "signoff")
	cmd.Dir, cmd.Env = caller, env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdoutFile, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	stderrFile, err := os.Create(filepath.Join(dir, "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdout, cmd.Stderr = stdoutFile, stderrFile
	launched := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var runErr error
	go func() { runErr = cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		_ = stdoutFile.Close()
		_ = stderrFile.Close()
		t.Logf("argv=%q cwd=%q env=%q exit=%v stdout=%s stderr=%s", cmd.Args, caller, cmd.Environ(), runErr,
			cancelRead(t, filepath.Join(dir, "stdout")), cancelRead(t, filepath.Join(dir, "stderr")))
	})
	t.Cleanup(func() {
		select {
		case <-done:
		default:
			if data, err := os.ReadFile(filepath.Join(dir, "events/owner.pid")); err == nil {
				pid, _ := strconv.Atoi(strings.TrimSpace(string(data)))
				if pid > 0 {
					_ = syscall.Kill(pid, syscall.SIGTERM)
				}
			}
			select {
			case <-done:
			case <-time.After(20 * time.Second):
			}
		}
		pids, _ := filepath.Glob(filepath.Join(dir, "events", "*.pid"))
		for _, file := range pids {
			if pid := cancelPID(t, file); pid > 0 {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("fixture owner did not stop")
		}
		cancelWait(t, func() bool {
			for _, file := range pids {
				if platform.Running(cancelPID(t, file)) {
					return false
				}
			}
			return true
		}, func() string { return "a program of the fixture still runs" })
	})
	ready := 1
	if mode == "metadata" {
		ready = 4
	}
	cancelWait(t, func() bool {
		files, _ := filepath.Glob(filepath.Join(dir, "events", "ready-*"))
		return len(files) == ready
	}, func() string {
		files, _ := filepath.Glob(filepath.Join(dir, "events", "*"))
		return fmt.Sprintf("mode=%s, want %d ready programs, events %v", mode, ready, files)
	})
	t.Logf("mode=%s ready_seconds=%.3f", mode, time.Since(launched).Seconds())
	checker := cancelPID(t, filepath.Join(dir, "events/checker.pid"))
	rows := cancelCommand(t, caller, nil, "ps", "-eo", "pid=,ppid=,pgid=,stat=")
	groups := map[int][]string{}
	for line := range strings.SplitSeq(rows, "\n") {
		f := strings.Fields(line)
		if len(f) == 4 {
			pid, _ := strconv.Atoi(f[0])
			groups[pid] = f
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, "events/go-*.pid"))
	for _, file := range files {
		pid := cancelPID(t, file)
		desc := cancelPID(t, strings.Replace(file, "/go-", "/desc-", 1))
		if len(groups[checker]) == 0 || len(groups[pid]) == 0 || len(groups[desc]) == 0 || groups[pid][1] != strconv.Itoa(checker) || groups[desc][1] != strconv.Itoa(pid) || groups[pid][2] == groups[checker][2] {
			t.Fatalf("wrong checker/Go/descendant ancestry or groups: %v %v %v", groups[checker], groups[pid], groups[desc])
		}
	}
	if got := strings.TrimSpace(string(cancelRead(t, filepath.Join(dir, "events/checker.sha")))); got != sha {
		t.Fatalf("checker SHA %q, want %s", got, sha)
	}
	worktree := strings.TrimSpace(string(cancelRead(t, filepath.Join(dir, "events/checker.cwd"))))
	if !strings.HasPrefix(worktree, filepath.Join(dir, "cache/nicely/signoff")+string(filepath.Separator)) {
		t.Fatalf("checker ran outside isolated worktree: %s", worktree)
	}
	cancelWrite(t, filepath.Join(dir, "events/cancel-requested"), "ready\n")
	started := time.Now()
	if err := syscall.Kill(cancelPID(t, filepath.Join(dir, "events/owner.pid")), sig); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
		if runErr == nil || cmd.ProcessState.ExitCode() != 1 {
			t.Errorf("signoff exit %v, want 1", cmd.ProcessState)
		}
	case <-time.After(40 * time.Second):
		t.Fatal("signoff exceeded cleanup bound")
	}
	stdout := string(cancelRead(t, filepath.Join(dir, "stdout")))
	stderr := string(cancelRead(t, filepath.Join(dir, "stderr")))
	t.Logf("signal=%s mode=%s cancellation_seconds=%.3f", sig, mode, time.Since(started).Seconds())
	commands, _ := filepath.Glob(filepath.Join(dir, "events/command-*.json"))
	for _, command := range commands {
		t.Logf("tool invocation: %s", cancelRead(t, command))
	}
	if strings.Contains(stderr, "UNEXPECTED FIXTURE COMMAND") {
		t.Error("unexpected fixture fallback")
	}
	t.Logf("removal observer: %s", cancelRead(t, filepath.Join(dir, "events/remove.snapshot")))
	if mode == "stubborn" && time.Since(started) < 14*time.Second {
		t.Error("stubborn child did not exercise the production cleanup bound")
	}
	pids, _ := filepath.Glob(filepath.Join(dir, "events/*.pid"))
	for _, file := range pids {
		if platform.Running(cancelPID(t, file)) {
			t.Errorf("owned process still running after signoff: %s", file)
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, "events/live-at-remove")); err == nil {
		t.Errorf("live owned processes BEFORE worktree removal: %s", data)
	}
	if _, err := os.Stat(worktree); !os.IsNotExist(err) {
		t.Error("isolated worktree remains")
	}
	if got := cancelCommand(t, caller, nil, git, "worktree", "list", "--porcelain"); strings.Count(got, "worktree ") != 1 {
		t.Error("isolated worktree registration remains")
	}
	if _, err := os.Stat(filepath.Join(dir, "events/gh-status")); !os.IsNotExist(err) || strings.Contains(stdout, "Signed off on ") {
		t.Error("canceled signoff attempted status")
	}
	var receipt signoffReceipt
	if err := json.Unmarshal(cancelRead(t, filepath.Join(filepath.Dir(worktree), "receipt.json")), &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.SHA != sha || receipt.Signoff != nil || len(receipt.Checks) != 1 || receipt.Checks[0].Exit != 1 {
		t.Errorf("canceled receipt: %+v", receipt)
	}
	if after := cancelCommand(t, caller, nil, git, "status", "--porcelain=v1") + cancelCommand(t, caller, nil, git, "diff"); before != after || strings.TrimSpace(cancelCommand(t, caller, nil, git, "rev-parse", "HEAD")) != sha || string(cancelRead(t, filepath.Join(caller, "untracked"))) != "caller file\n" {
		t.Error("caller changed")
	}
	if mode == "execution" && !strings.Contains(stderr, `"package":"example.com/canceltools/cmd/probe"`) {
		t.Error("execution did not select the affected tools package")
	}
}
