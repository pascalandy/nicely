package platform

import (
	"errors"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestReservedPublication(t *testing.T) {
	for _, scenario := range []string{"new", "set", "rollback", "earlier creator", "failed move", "edit reservation"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			write := func(path, value string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			a, b := StagedFile{Stage: dir + "/a", Path: dir + "/one"}, StagedFile{Stage: dir + "/b", Path: dir + "/two"}
			files := []StagedFile{a}
			write(a.Stage, "first")
			if scenario == "set" || scenario == "rollback" {
				write(b.Stage, "second")
				write(a.Path, "original one")
				write(b.Path, "original two")
				a.Before = status(t, a.Path)
				b.Before = status(t, b.Path)
				files = []StagedFile{a, b}
			}
			moves := 0
			ops := stageMoves{
				rename: func(string, string) error { return unix.ENOTSUP },
				link: func(_, path string) error {
					if scenario == "earlier creator" {
						write(path, "other")
					}
					return unix.ENOTSUP
				},
				replace: func(from, to string) error {
					moves++
					if data, err := os.ReadFile(to); err != nil || len(data) != 0 {
						t.Fatalf("expected reservation: %q %v", data, err)
					}
					if scenario == "edit reservation" {
						write(to, "other")
						return unix.EIO
					}
					if scenario == "failed move" || scenario == "rollback" && from == b.Stage {
						return unix.EIO
					}
					return os.Rename(from, to)
				},
			}
			err := ops.publish(t.Context(), files)
			want := map[string]string{}
			switch scenario {
			case "new":
				want[a.Path] = "first"
			case "set":
				want[a.Path] = "first"
				want[b.Path] = "second"
			case "earlier creator":
				if !errors.Is(err, ErrOutputChanged) || !errors.Is(err, os.ErrExist) || moves != 0 {
					t.Fatalf("racing creator: %v, moves %d", err, moves)
				}
				want[a.Path] = "other"
			case "rollback":
				if !errors.Is(err, unix.EIO) || moves != 6 {
					t.Fatalf("rollback: %v, moves %d", err, moves)
				}
				want[a.Path] = "original one"
				want[b.Path] = "original two"
			case "failed move", "edit reservation":
				if !errors.Is(err, unix.EIO) {
					t.Fatalf("failed move: %v", err)
				}
				if scenario == "edit reservation" {
					want[a.Path] = "other"
				}
			}
			if (scenario == "new" || scenario == "set") && err != nil {
				t.Fatal(err)
			}
			for path, value := range want {
				if data, err := os.ReadFile(path); err != nil || string(data) != value {
					t.Errorf("%s: %q %v", path, data, err)
				}
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				path := dir + "/" + e.Name()
				if _, ok := want[path]; !ok && path != a.Stage && path != b.Stage {
					t.Errorf("unexpected file: %s", path)
				}
			}
		})
	}
}

func TestEmptyReservationRejectsContent(t *testing.T) {
	path := t.TempDir() + "/reserved"
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	before := status(t, path)
	if err := os.WriteFile(path, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
	if Unchanged(before, status(t, path)) {
		t.Fatal("nonempty file matched empty reservation")
	}
}

func TestReservationRetainsLinkError(t *testing.T) {
	dir := t.TempDir()
	ops := stageMoves{rename: func(string, string) error { return unix.EINVAL }, link: func(string, string) error { return unix.EPERM }}
	err := ops.moveNew(dir+"/stage", dir+"/missing/out")
	if !errors.Is(err, unix.EPERM) || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("want link and reservation errors, got %v", err)
	}
}

func TestReservationBeforeRename(t *testing.T) {
	for _, kind := range []string{"written", "mode changed", "unreadable", "cleanup unreadable"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			from, to := dir+"/stage", dir+"/out"
			if err := os.WriteFile(from, []byte("result"), 0o600); err != nil {
				t.Fatal(err)
			}
			calls, renames := 0, 0
			ops := stageMoves{
				rename: func(string, string) error { return unix.ENOTSUP },
				link:   func(string, string) error { return unix.ENOTSUP },
				lstat: func(path string) (os.FileInfo, error) {
					calls++
					switch kind {
					case "written":
						if err := os.WriteFile(path, []byte("other"), 0o600); err != nil {
							t.Fatal(err)
						}
					case "mode changed":
						if err := os.Chmod(path, 0o400); err != nil {
							t.Fatal(err)
						}
					case "unreadable":
						return nil, unix.EIO
					case "cleanup unreadable":
						if calls == 2 {
							return nil, unix.EIO
						}
					}
					return os.Lstat(path)
				},
				replace: func(a, b string) error {
					renames++
					if kind == "cleanup unreadable" {
						return unix.EACCES
					}
					return os.Rename(a, b)
				},
			}
			err := ops.moveNew(from, to)
			expected := ""
			if kind == "written" {
				expected = "other"
			}
			if kind == "cleanup unreadable" {
				if renames != 1 || !errors.Is(err, unix.EACCES) {
					t.Fatalf("rename failure lost: %v", err)
				}
			} else if renames != 0 {
				t.Fatal("unexpected rename")
			}
			if strings.HasSuffix(kind, "unreadable") {
				if !errors.Is(err, unix.EIO) || errors.Is(err, ErrOutputChanged) || !strings.Contains(err.Error(), to) {
					t.Fatalf("unreported inspection failure: %v", err)
				}
			} else if !errors.Is(err, ErrOutputChanged) {
				t.Fatalf("missing conflict: %v", err)
			}
			if data, e := os.ReadFile(to); e != nil || string(data) != expected {
				t.Fatalf("reservation: %q %v", data, e)
			}
		})
	}
}

func TestReservationAlreadyWrittenBeforeStat(t *testing.T) {
	path := t.TempDir() + "/reserved"
	if err := os.WriteFile(path, []byte("early"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (stageMoves{}).checkReservation(path, status(t, path)); !errors.Is(err, ErrOutputChanged) {
		t.Fatal(err)
	}
}
