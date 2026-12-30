package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestEnvironment(t *testing.T) {
	t.Setenv("MISE_CONFIG_FILE", "private")
	t.Setenv("PRIVATE_CANARY", "private")
	root := t.TempDir()
	env := environment(root)
	for _, key := range []string{"PRIVATE_CANARY", "MISE_CONFIG_FILE", "MISE_TRUSTED_CONFIG_PATHS"} {
		if env[key] != "" {
			t.Fatalf("inherited %s", key)
		}
	}
	for _, key := range []string{"HOME", "MISE_DATA_DIR", "MISE_STATE_DIR", "MISE_CACHE_DIR", "TMPDIR", "XDG_CONFIG_HOME"} {
		if filepath.Dir(env[key]) != root {
			t.Fatalf("%s outside scratch", key)
		}
	}
}

func TestInstallRejectsLinkAndCompetingDirectory(t *testing.T) {
	p := Plan{root: t.TempDir(), Output: filepath.Join(t.TempDir(), "out")}
	bin := filepath.Join(p.root, "export", "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "demo"), []byte("demo"), 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(bin, "link")
	if err := os.Symlink("demo", link); err != nil {
		t.Fatal(err)
	}
	if err := p.install(); !errors.Is(err, fs.ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := os.Stat(p.Output); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p.Output, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := p.install(); !errors.Is(err, fs.ErrExist) {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(p.Output)
	if err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestInstallEdgeCasesAndPermissions(t *testing.T) {
	t.Run("no executable", func(t *testing.T) {
		p := Plan{root: t.TempDir(), Output: filepath.Join(t.TempDir(), "out")}
		dir := filepath.Join(p.root, "export", "bin")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "note"), []byte("text"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := p.install(); !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("got %v", err)
		}
		if _, err := os.Lstat(p.Output); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("unexpected output: %v", err)
		}
	})

	t.Run("zero byte executable", func(t *testing.T) {
		p := Plan{root: t.TempDir(), Output: filepath.Join(t.TempDir(), "out")}
		dir := filepath.Join(p.root, "export", "bin")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "demo"), nil, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := p.install(); !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("got %v", err)
		}
		if _, err := os.Lstat(p.Output); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("unexpected output: %v", err)
		}
	})

	t.Run("fifo entry", func(t *testing.T) {
		p := Plan{root: t.TempDir(), Output: filepath.Join(t.TempDir(), "out")}
		dir := filepath.Join(p.root, "export", "bin")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "demo"), []byte("#!/bin/sh\necho ok\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := p.install(); !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("got %v", err)
		}
		if _, err := os.Lstat(p.Output); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("unexpected output: %v", err)
		}
	})

	t.Run("umask 077 permissions", func(t *testing.T) {
		t.Chdir(".")
		defer syscall.Umask(syscall.Umask(0o077))
		p := Plan{root: t.TempDir(), Output: filepath.Join(t.TempDir(), "out")}
		dir := filepath.Join(p.root, "export", "bin")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "demo"), []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p.root, "export", "note.txt"), []byte("info\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := p.install(); err != nil {
			t.Fatal(err)
		}
		for path, want := range map[string]fs.FileMode{
			p.Output:                            0o700,
			filepath.Join(p.Output, "bin"):      0o700,
			filepath.Join(p.Output, "bin/demo"): 0o700,
			filepath.Join(p.Output, "note.txt"): 0o600,
		} {
			st, err := os.Lstat(path)
			if err != nil || st.Mode().Perm() != want {
				t.Fatalf("%s: got %v, err=%v, want %o", path, st, err, want)
			}
		}
	})
}

func TestTaskNameValidation(t *testing.T) {
	for _, name := range []string{"greet", "build:css", "build:css:watch", "a_b-c"} {
		if !taskName.MatchString(name) {
			t.Errorf("task name %q rejected", name)
		}
	}
	for _, name := range []string{"-build:css", ":build", "", "build/css", "build css"} {
		if taskName.MatchString(name) {
			t.Errorf("invalid task name %q accepted", name)
		}
	}
}
