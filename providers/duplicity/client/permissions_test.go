package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateTreeUsesOpenResult(t *testing.T) {
	parent := t.TempDir()
	initial := filepath.Join(parent, "result")
	if err := os.MkdirAll(filepath.Join(initial, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	result, err := os.OpenRoot(initial)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = result.Close() }()
	item := filepath.Join(initial, "sub", "item")
	if err := os.WriteFile(item, []byte("saved"), 0o600); err != nil {
		t.Fatal(err)
	}
	for path, mode := range map[string]os.FileMode{initial: 0o755, filepath.Dir(item): 0o755, item: 0o644} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(parent, "outside")
	if err := os.WriteFile(target, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := result.Symlink("../outside", "link"); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(parent, "moved")
	if err := os.Rename(initial, moved); err != nil {
		t.Fatal(err)
	}
	if err := privateTree(t.Context(), result); err != nil {
		t.Fatal(err)
	}
	for path, mode := range map[string]os.FileMode{moved: 0o700, filepath.Join(moved, "sub"): 0o700, filepath.Join(moved, "sub", "item"): 0o600, target: 0o644} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: want %o, got %v %v", path, mode, info, err)
		}
	}
	if data, err := result.ReadFile("sub/item"); err != nil || string(data) != "saved" {
		t.Fatalf("saved bytes: %q %v", data, err)
	}
	if link, err := result.Readlink("link"); err != nil || link != "../outside" {
		t.Fatalf("link: %q %v", link, err)
	}
}

func TestPrivateTreeRefusesSharedModeChange(t *testing.T) {
	dir := t.TempDir()
	result, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = result.Close() }()
	if err := result.WriteFile("item", []byte("saved"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := result.Chmod("item", 0o644); err != nil {
		t.Fatal(err)
	}
	if err := result.Link("item", "second"); err != nil {
		t.Fatal(err)
	}
	if err := privateTree(t.Context(), result); !errors.Is(err, errFailed) {
		t.Fatalf("expected safe refusal, got %v", err)
	}
	if info, err := result.Stat("second"); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("shared permissions changed: %v %v", info, err)
	}
}
