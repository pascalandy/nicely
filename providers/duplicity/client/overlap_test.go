package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSourceParentIdentity(t *testing.T) {
	source := t.TempDir()
	sub := filepath.Join(source, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	parent, err := os.Stat(sub)
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(checkSourceTree(source, parent), ErrInvalid) {
		t.Fatal("a mounted subdirectory cannot be the output parent")
	}
	external := t.TempDir()
	outside, err := os.Stat(external)
	if err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"cycle": source, "external": external} {
		if err := os.Symlink(target, filepath.Join(sub, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := checkSourceTree(source, outside); err != nil {
		t.Fatalf("symlink targets are not source directories: %v", err)
	}
	if !errors.Is(checkSourceTree(filepath.Join(source, "missing"), outside), ErrInvalid) {
		t.Fatal("uninspectable source accepted")
	}
	seen := directorySet{}
	if !seen.enter(parent) || seen.enter(parent) {
		t.Fatal("repeated directory identity accepted")
	}
}

func TestRepositoryRequiresFlatFiles(t *testing.T) {
	call, _, _ := fakeClientCall(t, "exit 1")
	if err := os.Mkdir(filepath.Join(call.Args[0], "duplicity-sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(call); !errors.Is(err, ErrInvalid) {
		t.Fatalf("repository containing a directory accepted: %v", err)
	}
}

func TestResolvedParentMustMatchOriginal(t *testing.T) {
	original, other := t.TempDir(), t.TempDir()
	before, err := os.Stat(original)
	if err != nil {
		t.Fatal(err)
	}
	if sameDirectory(original, other, before) || !sameDirectory(original, original, before) {
		t.Fatal("resolved directory identity was not checked")
	}
}

func TestReplacementRefusesNestedMounts(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "photos")
	file := filepath.Join(sub, "sentinel")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("preserve"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, mounted := range []string{root, sub, file} {
		_, err := snapshotOnMount(root, func(path string) bool {
			if mounted == sub && path == file {
				t.Fatal("walk descended into a mounted directory")
			}
			return path != mounted
		})
		if !errors.Is(err, ErrOccupied) {
			t.Errorf("mount at %s: %v", mounted, err)
		}
	}
	if _, err := snapshotTree(root); err != nil {
		t.Fatalf("plain directory refused: %v", err)
	}
}
