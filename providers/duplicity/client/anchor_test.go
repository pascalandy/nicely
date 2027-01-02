package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRestoreRepositoryIdentity(t *testing.T) {
	for _, event := range []string{"before-read", "before-publication"} {
		t.Run(event, func(t *testing.T) {
			call, manifest, parent := fakeClientCall(t, `for last in "$@"; do :; done
printf restored > "$last/item"
echo 'Duplicity backup complete.'`)
			call.Path = "duplicity restore"
			call.Args[1] = filepath.Join(parent, "restored")
			p, err := Prepare(call)
			if err != nil {
				t.Fatal(err)
			}
			saved := filepath.Join(parent, "original")
			if event == "before-read" {
				if err := os.Rename(p.Repository, saved); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(p.Repository, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(p.Repository, "duplicity-test"), []byte("other"), 0o600); err != nil {
					t.Fatal(err)
				}
			} else {
				path := filepath.Join(os.Getenv("PATH"), "duplicity")
				body := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'duplicity 3.2.2'; exit 0; fi\n" +
					`for last in "$@"; do :; done
printf restored > "$last/item"
printf changed > "` + filepath.Join(p.Repository, "duplicity-test") + `"
echo 'Duplicity backup complete.'`
				if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			_, bad, err := (Client{Manifest: manifest}).Run(t.Context(), call, p)
			if !errors.Is(err, ErrInvalid) || bad != nil {
				t.Fatalf("changed repository accepted: %v %+v", err, bad)
			}
			if _, err := os.Lstat(p.Output); !os.IsNotExist(err) {
				t.Fatalf("output published: %v", err)
			}
		})
	}
}

func TestMovedParentAndReusedName(t *testing.T) {
	for _, conflict := range []bool{false, true} {
		name := "restored"
		if conflict {
			name = "recovery"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			a, c := filepath.Join(root, "A"), filepath.Join(root, "C")
			dest := filepath.Join(a, "dest")
			if err := os.MkdirAll(dest, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dest, "item"), []byte("original"), 0o600); err != nil {
				t.Fatal(err)
			}
			original, err := os.Stat(dest)
			if err != nil {
				t.Fatal(err)
			}
			w, err := newWorkspace(a, dest)
			if err != nil {
				t.Fatal(err)
			}
			old := filepath.Join(w.path, "old")
			if err := w.move(dest, old); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(a, c); err != nil {
				t.Fatal(err)
			}
			foreign := filepath.Join(w.path, "cache")
			if err := os.MkdirAll(foreign, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(foreign, "item"), []byte("foreign"), 0o600); err != nil {
				t.Fatal(err)
			}
			if w.attached() {
				t.Fatal("reused parent accepted")
			}
			saved := filepath.Join(c, "dest")
			if conflict {
				if err := os.Mkdir(saved, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			err = w.move(old, dest)
			if conflict {
				if !errors.Is(err, os.ErrExist) {
					t.Fatalf("expected exclusive conflict: %v", err)
				}
				recovery := &RecoveryError{Err: err}
				w.finish(&Result{}, recovery, original)
				if entries, err := os.ReadDir(saved); err != nil || len(entries) != 0 {
					t.Fatalf("third party changed: %v %v", entries, err)
				}
				saved = recovery.Backup
				if saved == "" || saved == old {
					t.Fatalf("wrong recovery location: %q", saved)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				w.finish(&Result{}, ErrOccupied, original)
				if _, err := os.Stat(filepath.Join(c, filepath.Base(w.path))); !os.IsNotExist(err) {
					t.Fatalf("private work remained: %v", err)
				}
			}
			for path, want := range map[string]string{saved: "original", foreign: "foreign"} {
				if data, err := os.ReadFile(filepath.Join(path, "item")); err != nil || string(data) != want {
					t.Fatalf("wrong data at %q: %q %v", path, data, err)
				}
			}
		})
	}
}

func TestUnverifiedRecoveryIsNotAdvertised(t *testing.T) {
	parent := t.TempDir()
	w, err := newWorkspace(parent, filepath.Join(parent, "dest"))
	if err != nil {
		t.Fatal(err)
	}
	defer w.close()
	original, err := os.Stat(parent)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.work.Mkdir("old", 0o700); err != nil {
		t.Fatal(err)
	}
	if path := w.location(original); path != "" {
		t.Fatalf("unrelated directory reported as backup: %s", path)
	}
}
