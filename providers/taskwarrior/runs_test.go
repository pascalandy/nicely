package taskwarrior

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/taskwarrior/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
	"github.com/pascalandy/nicely/sdk/record"
)

// TestPrerequisites covers each command without task on PATH.
func TestPrerequisites(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	for _, e := range examples {
		t.Run(e.path, func(t *testing.T) {
			t.Parallel()
			dir := folder(t)
			refuses(t, e.call(t, dir), contract.PrereqMissing, dir)
		})
	}
}

// TestRecordedCreate repeats a call, gives its ID to another call, and kills the run at each boundary.
func TestRecordedCreate(t *testing.T) {
	tool(t, "")
	dir := folder(t)
	add := example{path: "add", args: []string{"bread"}, opts: flags{"run-id": "r1"}}.call(t, dir)
	tasks := func() int { return strings.Count(state(t, filepath.Join(dir, "data")), `"uuid"`) }
	_, first := run(t, add)
	v, again := run(t, add)
	if v.Exit != 0 || tasks() != 3 || first["run_id"] != "r1" || again["uuids"].([]any)[0] != first["uuids"].([]any)[0] {
		t.Fatalf("a repeat added a task: %+v %v %v", v, first, again)
	}
	other := example{path: "add", args: []string{"butter"}, opts: flags{"run-id": "r1"}}.call(t, dir)
	refuses(t, other, invalid, dir)
	for name, tc := range map[string]struct {
		want  contract.Verdict
		tasks int
	}{
		"before-intent":     {contract.Verdict{}, 3},
		"after-intent":      {exit(contract.ResumeUnsafe), 2},
		"before-completion": {exit(contract.ResumeUnsafe), 3},
		"after-completion":  {contract.Verdict{}, 3},
	} {
		dir = folder(t)
		call := example{path: "add", args: []string{"bread"}, opts: flags{"run-id": name}}.call(t, dir)
		func() {
			defer func() { record.Boundary = nil; _ = recover() }()
			record.Boundary = func(at string) {
				if at == name {
					panic(at)
				}
			}
			Provider.Handlers[call.Path](t.Context(), call)
		}()
		if v, _ := run(t, call); v != tc.want || tasks() != tc.tasks {
			t.Errorf("%s: %+v, %d tasks", name, v, tasks())
		}
	}
}

// TestCancels stops a change while it runs on the private copy.
func TestCancels(t *testing.T) {
	tool(t, `case "$verb" in start) : > "$HOME/started"; exec sleep 30;; esac`)
	for sig, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT: {Lead: contract.Interrupted, Exit: 130}, syscall.SIGTERM: {Lead: contract.Terminated, Exit: 143},
	} {
		dir, marker := folder(t), filepath.Join(os.Getenv("HOME"), "started")
		_ = os.Remove(marker)
		call := example{path: "start", args: []string{"x"}}.call(t, dir)
		c := providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{dir}}
		providertest.Cancels(t, registry(t), c, func(ctx context.Context) contract.Outcome { return Provider.Handlers[call.Path](ctx, call) })
	}
}

// TestSyncBackends covers the ways that the config names: a folder, a git repository, and a git remote on this machine.
func TestSyncBackends(t *testing.T) {
	tool(t, "")
	git := "sync.git.local_path=/x\nsync.git.branch=b\nsync.encryption_secret=x\nsync.git.git_path=$D/t.json\n"
	for name, tc := range map[string]struct{ rc, want string }{
		"folder": {"sync.local.server_dir=$D/shared\n", client.BackendFolder}, "git": {git, client.BackendGit},
		"near remote": {git + "sync.git.remote=/y.git\n", client.BackendGit}, "offline remote": {git + "sync.git.remote=origin\nsync.git.local_only=1\n", client.BackendGit},
	} {
		dir := folder(t)
		put(t, dir, "rc", strings.ReplaceAll(tc.rc, "$D", dir))
		call := example{path: "sync"}.call(t, dir)
		if v, data := run(t, call); v.Exit != 0 || data["backend"] != tc.want || data["sent"] != 5.0 || data["backlog"] != 0.0 {
			t.Errorf("%s: %+v %v", name, v, data)
		}
	}
}

func TestCreateNeedsStateRoot(t *testing.T) {
	tool(t, "")
	for _, verb := range []string{"add", "log", "duplicate"} {
		for _, home := range []string{"", "relative"} {
			t.Run(verb+"/"+home, func(t *testing.T) {
				t.Chdir(t.TempDir())
				t.Setenv("HOME", home)
				t.Setenv("XDG_STATE_HOME", home)
				dir := folder(t)
				before := state(t, dir)
				call := example{path: verb, args: []string{"milk"}, opts: flags{"force": "true"}}.call(t, dir)
				if home != "" {
					call.Flags["run-id"] = "r1"
				}
				for _, dry := range []string{"true", "false"} {
					call.Flags["dry-run"] = dry
					if v, data := run(t, call); v != (contract.Verdict{Lead: contract.ConfigInvalid, Exit: 78}) || data["run_id"] != nil {
						t.Errorf("dry=%s: %+v %v", dry, v, data)
					}
				}
				if _, err := os.Stat("runs"); !os.IsNotExist(err) || state(t, dir) != before {
					t.Error("created local runs or changed task data")
				}
			})
		}
	}
}

func TestCreateUnreadableLock(t *testing.T) {
	tool(t, "")
	for _, id := range []string{"fresh", "completed"} {
		t.Run(id, func(t *testing.T) {
			dir := folder(t)
			call := example{path: "add", args: []string{"bread"}, opts: flags{"run-id": id}}.call(t, dir)
			runs, problem := record.Runs(call.Printer)
			if problem != nil {
				t.Fatal(problem)
			}
			if id == "completed" {
				if v, _ := run(t, call); v.Exit != 0 {
					t.Fatal(v)
				}
			} else {
				if err := os.MkdirAll(runs.Dir, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(runs.Lock(id), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			tasks, saved := state(t, dir), state(t, runs.Dir)
			if err := os.Chmod(runs.Lock(id), 0); err != nil {
				t.Fatal(err)
			}
			if _, err := os.ReadFile(runs.Lock(id)); err == nil {
				t.Skip("can read mode 000")
			}
			for _, dry := range []string{"true", "false"} {
				call.Flags["dry-run"] = dry
				if v, data := run(t, call); v != exit(contract.Runtime) || data["run_id"] != id {
					t.Errorf("dry=%s: %+v run_id=%v", dry, v, data["run_id"])
				}
			}
			if err := os.Chmod(runs.Lock(id), 0o600); err != nil {
				t.Fatal(err)
			}
			if tasks != state(t, dir) || saved != state(t, runs.Dir) {
				t.Error("changed tasks or records")
			}
		})
	}
}
