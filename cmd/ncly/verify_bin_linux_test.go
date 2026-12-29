package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestVerifyKeepsTheRealBinFolder runs the agent fixture of verify-nicely for
// a stand-in home whose XDG_BIN_HOME and ~/.local/bin each hold a sentinel
// ncly and sit on PATH. prepare installs only in the run's scratch home. The
// wrapper's PATH leaves out both folders, also when HOME ends with a slash,
// and the wrapper points XDG_BIN_HOME at the scratch home.
func TestVerifyKeepsTheRealBinFolder(t *testing.T) {
	for _, name := range []string{"dbus-run-session", "gnome-keyring-daemon"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s is required for the verify-nicely prepare test", name)
		}
	}
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(repo, ".agents", "skills", "verify-nicely", "scripts", "verify.sh")
	for _, tc := range []struct{ name, slash string }{{"plain-home", ""}, {"home-with-trailing-slash", "/"}} {
		t.Run(tc.name, func(t *testing.T) { checkRealBinFolder(t, repo, script, tc.slash) })
	}
}

// checkRealBinFolder runs one case of TestVerifyKeepsTheRealBinFolder, with
// slash appended to HOME.
func checkRealBinFolder(t *testing.T, repo, script, slash string) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	xdgBin, localBin := filepath.Join(root, "bin"), filepath.Join(home, ".local", "bin")
	sentinel := []byte("#!/bin/sh\necho the installed ncly\n")
	for _, dir := range []string{xdgBin, localBin} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "ncly"), sentinel, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"GOCACHE", "GOMODCACHE"} {
		out, err := exec.Command("go", "env", name).Output()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv(name, strings.TrimSpace(string(out)))
	}
	// Run the real install recipe for just the two programs this fixture uses.
	if err := os.WriteFile(filepath.Join(root, "just"), []byte("#!/bin/sh\n[ \"$1\" = install ] || exit 2\nexec bash scripts/install.sh ncly agent\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	path := strings.Join([]string{root, xdgBin, localBin, os.Getenv("PATH")}, string(os.PathListSeparator))
	for name, value := range map[string]string{
		"HOME": home + slash, "XDG_BIN_HOME": xdgBin, "PATH": path,
		"XDG_CACHE_HOME": filepath.Join(home, ".cache"), "XDG_CONFIG_HOME": filepath.Join(home, ".config"),
		"XDG_DATA_HOME": filepath.Join(home, ".local", "share"), "XDG_STATE_HOME": filepath.Join(home, ".local", "state"),
		"XDG_RUNTIME_DIR": filepath.Join(root, "caller-runtime"), "DBUS_SESSION_BUS_ADDRESS": "unix:path=" + filepath.Join(root, "no-caller-bus"),
	} {
		t.Setenv(name, value)
	}
	call := func(args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "bash", append([]string{script}, args...)...)
		cmd.Dir = repo
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("verify %v: %v\n%s\n%s", args, err, &stdout, &stderr)
		}
		return stdout.String()
	}
	run := strings.TrimSpace(call("start"))
	cleaned := false
	t.Cleanup(func() {
		if !cleaned {
			call("cleanup", run)
		}
	})
	call("prepare", run, "agent")
	for _, dir := range []string{xdgBin, localBin} {
		if got, err := os.ReadFile(filepath.Join(dir, "ncly")); err != nil || !bytes.Equal(got, sentinel) {
			t.Errorf("prepare replaced %s/ncly: %v", dir, err)
		}
	}
	wrapper, err := os.ReadFile(filepath.Join(run, "scratch", "bin", "ncly"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(wrapper), "\n")
	scratchBin := "XDG_BIN_HOME='" + filepath.Join(run, "scratch", "home", ".local", "bin") + "'"
	if !slices.Contains(lines, scratchBin) {
		t.Errorf("the wrapper has no line %s", scratchBin)
	}
	paths := 0
	for _, line := range lines {
		if value, found := strings.CutPrefix(line, "PATH="); found {
			paths++
			for _, dir := range filepath.SplitList(strings.Trim(value, "'")) {
				if dir := filepath.Clean(dir); dir == xdgBin || dir == localBin {
					t.Errorf("the wrapper's PATH holds the real bin folder %s", dir)
				}
			}
		}
	}
	if paths != 1 {
		t.Errorf("the wrapper has %d PATH lines, want 1:\n%s", paths, wrapper)
	}
	call("cleanup", run)
	cleaned = true
}
