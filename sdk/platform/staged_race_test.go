package platform

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestRealExclusiveRename(t *testing.T) {
	d := t.TempDir()
	for _, name := range []string{"stage", "original"} {
		if err := os.WriteFile(d+"/"+name, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := renameExclusive(d+"/stage", d+"/original"); !errors.Is(err, os.ErrExist) {
		t.Fatalf("exclusive rename: %v", err)
	}
	if data, err := os.ReadFile(d + "/original"); err != nil || string(data) != "original" {
		t.Fatalf("overwritten: %q %v", data, err)
	}
}

func TestRollbackKeepsSubstitution(t *testing.T) {
	d := t.TempDir()
	a, b := StagedFile{Stage: d + "/a", Path: d + "/out"}, StagedFile{Stage: d + "/b", Path: d + "/next"}
	for _, name := range []string{"a", "b", "other"} {
		if err := os.WriteFile(d+"/"+name, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ops := stageMoves{rename: func(from, to string) error {
		if from == b.Stage {
			return unix.EIO
		}
		if err := renameExclusive(from, to); err != nil {
			return err
		}
		return os.Rename(d+"/other", to)
	}, link: os.Link}
	if err := ops.publish(t.Context(), []StagedFile{a, b}); !errors.Is(err, unix.EIO) {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(a.Path); err != nil || string(data) != "other" {
		t.Fatalf("lost competing file: %q %v", data, err)
	}
}

func TestCancelAtPublication(t *testing.T) {
	for _, early := range []bool{true, false} {
		d := t.TempDir()
		files := []StagedFile{{Stage: d + "/a", Path: d + "/one"}, {Stage: d + "/b", Path: d + "/two"}}
		for _, f := range files {
			if err := os.WriteFile(f.Stage, []byte("result"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		if early {
			cancel()
		}
		ops := stageMoves{rename: func(from, to string) error { cancel(); return renameExclusive(from, to) }, link: os.Link}
		err := ops.publish(ctx, files)
		cancel()
		if early && !errors.Is(err, context.Canceled) || !early && err != nil {
			t.Fatalf("early=%t: %v", early, err)
		}
		for _, f := range files {
			_, err := os.Stat(f.Path)
			if early && !errors.Is(err, os.ErrNotExist) || !early && err != nil {
				t.Fatalf("early=%t: %v", early, err)
			}
		}
	}
}

func TestStagedCleanupWarnings(t *testing.T) {
	d := t.TempDir()
	a, b := StagedFile{Stage: d + "/a", Path: d + "/one"}, StagedFile{Stage: d + "/b", Path: d + "/two"}
	for _, path := range []string{a.Stage, a.Path, b.Stage} {
		if err := os.WriteFile(path, []byte("content"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a.Before = status(t, a.Path)
	ctx, err := PrepareOutputs(t.Context(), []string{a.Path, b.Path})
	if err != nil {
		t.Fatal(err)
	}
	ops := stageMoves{prepared: ctx.Value(outputKey{}).(*preparedOutputs), rename: func(from, to string) error {
		if from == b.Stage {
			return unix.ENOSYS
		}
		return renameExclusive(from, to)
	}, link: os.Link, remove: func(string) error { return unix.EPERM }}
	if err := ops.publish(ctx, []StagedFile{a, b}); err != nil {
		t.Fatal(err)
	}
	paths := CleanupPaths(ctx)
	if len(paths) != 2 || paths[0] != b.Stage || !strings.HasSuffix(paths[1], "-one") {
		t.Fatalf("leftovers: %v", paths)
	}
}

func TestRestoreLinkUnlinkFailure(t *testing.T) {
	d := t.TempDir()
	a, b := StagedFile{Stage: d + "/a", Path: d + "/original"}, StagedFile{Stage: d + "/b", Path: d + "/second"}
	for _, path := range []string{a.Stage, b.Stage, a.Path} {
		if err := os.WriteFile(path, []byte(path), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a.Before = status(t, a.Path)
	ctx, err := PrepareOutputs(t.Context(), []string{a.Path, b.Path})
	if err != nil {
		t.Fatal(err)
	}
	ops := stageMoves{prepared: ctx.Value(outputKey{}).(*preparedOutputs), rename: func(from, to string) error {
		if from == b.Stage {
			return unix.EIO
		}
		if strings.Contains(from, ".ncly-backup-") {
			return unix.ENOSYS
		}
		return renameExclusive(from, to)
	}, link: os.Link, remove: func(string) error { return unix.EPERM }}
	err = ops.publish(ctx, []StagedFile{a, b})
	var recovery *RecoveryError
	if !errors.As(err, &recovery) || !errors.Is(err, unix.EIO) || len(recovery.Backups) != 1 {
		t.Fatalf("missing leftover backup: %v", err)
	}
	for _, path := range []string{a.Path, recovery.Backups[0]} {
		if data, e := os.ReadFile(path); e != nil || string(data) != a.Path {
			t.Fatalf("%s: %q %v", path, data, e)
		}
	}
}
