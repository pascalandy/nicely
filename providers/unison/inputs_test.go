package unison

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestCancel(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		signal syscall.Signal
		want   contract.Verdict
	}{
		{"sigint", syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{"sigterm", syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := setup(t)
			c.Flags["force"] = "true"
			marker := filepath.Join(t.TempDir(), "start")
			fake(t, `: >"`+marker+`"; exec /bin/sleep 10`)
			providertest.Cancels(t, m.Registry(), providertest.CancelCase{
				Marker: marker,
				Signal: tc.signal,
				Want:   tc.want,
				Paths:  c.Args,
			}, func(ctx context.Context) contract.Outcome { return dispatch(ctx, c) })
		})
	}
}

func TestEnvAndFlags(t *testing.T) {
	c := setup(t)
	t.Setenv("UNISONLOCALHOSTNAME", "caller-host")
	t.Setenv("UNISONBACKUPDIR", "/tmp/caller-backup")
	t.Setenv("UNISON", "/tmp/caller-state")
	t.Setenv("LC_ALL", "fr_CA.UTF-8")
	t.Setenv("NO_COLOR", "")

	home, err := filepath.EvalSymlinks(os.Getenv("HOME"))
	if err != nil {
		t.Fatal(err)
	}
	wantA, err := filepath.EvalSymlinks(c.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	wantB, err := filepath.EvalSymlinks(c.Args[1])
	if err != nil {
		t.Fatal(err)
	}
	wantState := filepath.Join(home, ".ncly-unison")

	envCheck := `
test "${UNISONLOCALHOSTNAME+set}" = "" || exit 91
test "${UNISONBACKUPDIR+set}" = "" || exit 92
test "$UNISON" = "` + wantState + `" || exit 93
test "$LC_ALL" = "C" || exit 94
test "$NO_COLOR" = "1" || exit 95
found_a=0; found_b=0; prev=""
for arg do
  if [ "$prev" = "-nodeletion" ]; then
    [ "$arg" = "` + wantA + `" ] && found_a=1
    [ "$arg" = "` + wantB + `" ] && found_b=1
  fi
  prev="$arg"
done
test "$found_a" = 1 && test "$found_b" = 1 || exit 90
case "$*" in
  *"-fastcheck false -perms 0 -dontchmod -color false"*) ;;
  *) exit 96 ;;
esac
`
	c.Flags["force"] = "true"
	fake(t, envCheck+"exit 0")
	if out := dispatch(t.Context(), c); len(out.Errors) != 0 {
		t.Fatalf("sync failed: %+v", out.Errors)
	}

	c.Path = "unison prefer"
	for i, side := range []string{"left", "right"} {
		fake(t, envCheck+`case "$*" in
  *"-color false -prefer "*) ;;
  *) exit 97 ;;
esac
for last do :; done
test "$last" = "$`+[]string{"1", "2"}[i]+`" || exit 98`)
		c.Args = []string{c.Args[0], c.Args[1], side}
		if out := dispatch(t.Context(), c); len(out.Errors) != 0 {
			t.Fatalf("prefer %s failed: %+v", side, out.Errors)
		}
	}

	c.Path = "unison path"
	fake(t, envCheck+`case "$*" in
  *"-color false -path -dashfile") ;;
  *) exit 99 ;;
esac`)
	c.Args = []string{c.Args[0], c.Args[1], "-dashfile"}
	if out := dispatch(t.Context(), c); len(out.Errors) != 0 {
		t.Fatalf("path -dashfile failed: %+v", out.Errors)
	}
}

func TestFolderArgumentsAndDashPaths(t *testing.T) {
	c := setup(t)
	fake(t, "exit 0")
	t.Chdir(t.TempDir())
	for _, dir := range []string{"-notes", "other", "other/nested"} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("other/nested", "link"); err != nil {
		t.Fatal(err)
	}
	invalid := contract.Verdict{Lead: "UNISON_INVALID_INPUT", Exit: 2}
	for _, first := range []string{"link/..", "missing/../-notes", "other/nested"} {
		c.Path = "unison sync"
		c.Args = []string{first, "other"}
		providertest.Refuses(t, Provider, c, invalid, "other", "-notes")
	}
	c.Flags["force"] = "true"
	for _, tc := range []struct {
		path string
		args []string
	}{
		{"unison sync", []string{"-notes", "other"}},
		{"unison path", []string{"-notes", "other", "-dashfile"}},
	} {
		for _, dry := range []string{"true", "false"} {
			call := c
			call.Path = tc.path
			call.Args = tc.args
			call.Flags = map[string]string{"force": "true", "dry-run": dry}
			if out := dispatch(t.Context(), call); len(out.Errors) != 0 {
				t.Fatalf("%s dry=%s: %+v", tc.path, dry, out.Errors)
			}
		}
	}
}

func TestInvalidRootsAndSelectors(t *testing.T) {
	c := setup(t)
	fake(t, "exit 3")
	a, b := c.Args[0], c.Args[1]
	file := filepath.Join(a, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(a, "sub")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	stateDir := filepath.Join(os.Getenv("HOME"), ".ncly-unison")
	if err := os.Mkdir(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}

	invalid := contract.Verdict{Lead: "UNISON_INVALID_INPUT", Exit: 2}
	for _, badArgs := range [][]string{
		{},
		{"", b},
		{a, ""},
		{a, a},
		{a, nested},
		{nested, a},
		{"/", b},
		{os.Getenv("HOME"), b},
		{stateDir, b},
		{file, b},
		{fifo, b},
		{filepath.Join(a, "missing"), b},
		{"ssh://host/root", b},
		{"socket://host/root", b},
		{"file:///tmp/root", b},
		{a + "\x00x", b},
		{a + "\r", b},
		{a + "\n", b},
	} {
		call := c
		call.Path = "unison sync"
		call.Args = badArgs
		providertest.Refuses(t, Provider, call, invalid, a, b)
	}

	for _, badSide := range []string{"", "other", "left\x00", "right\n"} {
		call := c
		call.Path = "unison prefer"
		call.Args = []string{a, b, badSide}
		providertest.Refuses(t, Provider, call, invalid, a, b)
	}

	for _, badRel := range []string{
		"", ".", "..", "../x", "missing/../x", "/tmp/x", "a/./x", "a/",
		"ssh://host/x", "socket://host/x", "file:///x",
		"x\x00y", "x\ry", "x\ny",
	} {
		call := c
		call.Path = "unison path"
		call.Args = []string{a, b, badRel}
		providertest.Refuses(t, Provider, call, invalid, a, b)
	}
}

func TestUmaskAndHistoryFailures(t *testing.T) {
	c := setup(t)
	c.Flags["force"] = "true"
	fake(t, `case "$*" in
  *"-perms 0 -dontchmod"*) exit 0 ;;
  *) exit 3 ;;
esac`)
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)

	if out := dispatch(t.Context(), c); len(out.Errors) != 0 {
		t.Fatal(out)
	}
	state := filepath.Join(os.Getenv("HOME"), ".ncly-unison")
	info, err := os.Stat(state)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Fatalf("got state dir mode %#o, want 0700", perm)
	}

	c2 := setup(t)
	fake(t, "exit 0")
	history := filepath.Join(os.Getenv("HOME"), ".ncly-unison")
	if err := os.WriteFile(history, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	want := contract.Verdict{Lead: contract.Runtime, Exit: 1}
	providertest.Refuses(t, Provider, c2, want, c2.Args...)
	t.Setenv("HOME", "")
	providertest.Refuses(t, Provider, c2, want, c2.Args...)
}

func TestLineBreakEntryNamesRefused(t *testing.T) {
	invalid := contract.Verdict{Lead: "UNISON_INVALID_INPUT", Exit: 2}
	names := []string{"one\n  skipped: two", "one\rtwo"}

	for _, name := range names {
		for _, inRight := range []bool{false, true} {
			c := setup(t)
			c.Flags["force"] = "true"
			fake(t, "exit 3")
			a, b := c.Args[0], c.Args[1]
			target := a
			if inRight {
				target = b
			}
			sub := filepath.Join(target, "sub")
			if err := os.Mkdir(sub, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(sub, name), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct {
				path string
				args []string
			}{
				{"unison sync", []string{a, b}},
				{"unison prefer", []string{a, b, "left"}},
				{"unison path", []string{a, b, "sub"}},
			} {
				call := c
				call.Path = tc.path
				call.Args = tc.args
				providertest.Refuses(t, Provider, call, invalid, a, b)
			}
		}
	}

	c := setup(t)
	c.Flags["force"] = "true"
	fake(t, "exit 0")
	locked := filepath.Join(c.Args[0], "locked")
	if err := os.Mkdir(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	if out := dispatch(t.Context(), c); len(out.Errors) != 0 {
		t.Fatalf("unreadable subdir should not fail pre-check: %+v", out.Errors)
	}
}

func TestPathDoesNotTraverseIntermediateSymlink(t *testing.T) {
	for _, side := range []string{"left", "right"} {
		t.Run(side, func(t *testing.T) {
			c := setup(t)
			fake(t, "exit 0")
			base := t.TempDir()
			left := filepath.Join(base, "L")
			right := filepath.Join(base, "R")
			outsideSub := filepath.Join(base, "outside", "sub")
			for _, dir := range []string{left, right, outsideSub} {
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(outsideSub, "bad\nname"), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			linkRoot := left
			if side == "right" {
				linkRoot = right
			}
			if err := os.Symlink("../outside", filepath.Join(linkRoot, "link")); err != nil {
				t.Fatal(err)
			}
			for _, dry := range []string{"true", "false"} {
				call := c
				call.Path = "unison path"
				call.Args = []string{left, right, "link/sub"}
				call.Flags = map[string]string{"force": "true", "dry-run": dry}
				if out := dispatch(t.Context(), call); len(out.Errors) != 0 {
					t.Fatalf("side=%s dry=%s unexpectedly failed: %+v", side, dry, out.Errors)
				}
			}
		})
	}

	c := setup(t)
	c.Flags["force"] = "true"
	fake(t, "exit 3")
	a, b := c.Args[0], c.Args[1]
	nested := filepath.Join(a, "sub", "deep")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "bad\nname"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	invalid := contract.Verdict{Lead: "UNISON_INVALID_INPUT", Exit: 2}
	for _, rel := range []string{"sub", "sub/deep"} {
		call := c
		call.Path = "unison path"
		call.Args = []string{a, b, rel}
		providertest.Refuses(t, Provider, call, invalid, a, b)
	}
}
