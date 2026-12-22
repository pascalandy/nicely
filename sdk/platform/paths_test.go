package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestCheckRegularInput(t *testing.T) {
	dir := t.TempDir()
	regular := filepath.Join(dir, "in.txt")
	if err := os.WriteFile(regular, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckRegularInput(regular); err != nil {
		t.Fatalf("regular file rejected: %v", err)
	}

	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(regular, link); err != nil {
		t.Fatal(err)
	}
	if err := CheckRegularInput(link); err != nil {
		t.Fatalf("symlink to regular file rejected: %v", err)
	}

	if err := CheckRegularInput(""); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("empty path err = %v, want ErrInvalid", err)
	}
	if err := CheckRegularInput("bad\x00name"); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("nul path err = %v, want ErrInvalid", err)
	}
	if err := CheckRegularInput(filepath.Join(dir, "missing.txt")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file err = %v, want ErrNotExist", err)
	}
	if err := CheckRegularInput(dir); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("directory err = %v, want ErrInvalid", err)
	}

	fifo := filepath.Join(dir, "pipe")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckRegularInput(fifo); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("fifo err = %v, want ErrInvalid", err)
	}
}

func TestCheckDistinctPaths(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	if err := os.WriteFile(a, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := CheckDistinctPaths(a, b); err != nil {
		t.Fatalf("distinct paths rejected: %v", err)
	}
	if err := CheckDistinctPaths(a, a); !errors.Is(err, ErrSamePath) {
		t.Fatalf("identical paths err = %v, want ErrSamePath", err)
	}

	hard := filepath.Join(dir, "hard.txt")
	if err := os.Link(a, hard); err != nil {
		t.Fatal(err)
	}
	if err := CheckDistinctPaths(a, hard); !errors.Is(err, ErrSamePath) {
		t.Fatalf("hardlink err = %v, want ErrSamePath", err)
	}

	symDir := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, symDir); err != nil {
		t.Fatal(err)
	}
	if err := CheckDistinctPaths(a, filepath.Join(symDir, "a.txt")); !errors.Is(err, ErrSamePath) {
		t.Fatalf("symlink dir alias err = %v, want ErrSamePath", err)
	}
	if err := CheckDistinctPaths(filepath.Join(dir, "new.txt"), filepath.Join(symDir, "new.txt")); !errors.Is(err, ErrSamePath) {
		t.Fatalf("missing sibling alias err = %v, want ErrSamePath", err)
	}
}

func TestFileArg(t *testing.T) {
	cases := map[string]string{
		"":         "",
		"a.txt":    "a.txt",
		"-a.txt":   "./-a.txt",
		"/tmp/-x":  "/tmp/-x",
		"./-a.txt": "./-a.txt",
	}
	for in, want := range cases {
		if got := FileArg(in); got != want {
			t.Errorf("FileArg(%q) = %q, want %q", in, got, want)
		}
	}
}
