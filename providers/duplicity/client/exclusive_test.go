package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestConcurrentCreationWinsEveryMove(t *testing.T) {
	for _, step := range []string{"create", "install", "rollback"} {
		for _, kind := range []string{"empty-directory", "file"} {
			t.Run(step+"/"+kind, func(t *testing.T) {
				call, manifest, dir := fakeClientCall(t, "echo 'Duplicity backup complete.'")
				if step == "create" {
					call.Args[1] = filepath.Join(dir, "absent")
				}
				p, err := Prepare(call)
				if err != nil {
					t.Fatal(err)
				}
				move := publishDir
				var concurrent fs.FileInfo
				tool := Client{Manifest: manifest, renameFn: func(from, to string) error {
					if to == p.Output && step == "rollback" && filepath.Base(from) == "result" {
						return fs.ErrPermission
					}
					if to == p.Output && concurrent == nil {
						// Simulate a writer taking the name, including a former empty reservation.
						if err := os.Rename(to, filepath.Join(dir, "reservation")); err != nil && !errors.Is(err, fs.ErrNotExist) {
							t.Fatal(err)
						}
						if kind == "empty-directory" {
							err = os.Mkdir(to, 0o700)
						} else {
							err = os.WriteFile(to, []byte("other writer"), 0o600)
						}
						if err != nil {
							t.Fatal(err)
						}
						concurrent, err = os.Lstat(to)
						if err != nil {
							t.Fatal(err)
						}
					}
					return move(from, to)
				}}
				_, bad, err := tool.Run(t.Context(), call, p)
				current, statErr := os.Lstat(p.Output)
				if bad != nil || concurrent == nil || statErr != nil || !os.SameFile(concurrent, current) {
					t.Fatalf("concurrent entry lost: run=%v bad=%v stat=%v", err, bad, statErr)
				}
				if kind == "file" {
					if data, err := os.ReadFile(p.Output); err != nil || string(data) != "other writer" {
						t.Fatalf("concurrent bytes changed: %q %v", data, err)
					}
				} else if entries, err := os.ReadDir(p.Output); err != nil || len(entries) != 0 {
					t.Fatalf("concurrent directory changed: %v %v", entries, err)
				}
				if step == "create" {
					if !errors.Is(err, ErrOccupied) {
						t.Fatalf("expected occupied destination: %v", err)
					}
					return
				}
				var recovery *RecoveryError
				if !errors.As(err, &recovery) {
					t.Fatalf("missing recovery path: %v", err)
				}
				data, err := os.ReadFile(filepath.Join(recovery.Backup, "sentinel"))
				if err != nil || string(data) != "original" {
					t.Fatalf("original not recoverable: %q %v", data, err)
				}
			})
		}
	}
}

func TestReplacementPathCannotDependOnDestination(t *testing.T) {
	call, _, dir := fakeClientCall(t, "exit 1")
	dest := call.Args[1]
	external := filepath.Join(dir, "outside")
	for path, target := range map[string]string{
		filepath.Join(dest, "via"): "..",
		external:                   filepath.Join(dest, "via"),
	} {
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
	}
	for _, parent := range []string{filepath.Join(dest, "via"), external} {
		call.Args[1] = filepath.Join(parent, "dest")
		if _, err := Prepare(call); !errors.Is(err, ErrInvalid) {
			t.Errorf("self-dependent path accepted: %q %v", call.Args[1], err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(dest, "sentinel")); err != nil || string(data) != "original" {
		t.Fatalf("changed before publication: %q %v", data, err)
	}
}

func TestStableAliasSurvivesReplacement(t *testing.T) {
	call, manifest, dir := fakeClientCall(t, "echo 'Duplicity backup complete.'")
	alias := filepath.Join(t.TempDir(), "stable")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	call.Args[1] = filepath.Join(alias, "dest")
	p, err := Prepare(call)
	if err != nil {
		t.Fatal(err)
	}
	tool := Client{Manifest: manifest}
	if _, bad, err := tool.Run(t.Context(), call, p); err != nil || bad != nil {
		t.Fatalf("stable alias refused: %v %+v", err, bad)
	}
	if data, err := os.ReadFile(filepath.Join(call.Args[1], "duplicity-test")); err != nil || string(data) != "fixture" {
		t.Fatalf("requested path inaccessible: %q %v", data, err)
	}
}
