package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/platform"
)

func TestLateAdditionDuringInspection(t *testing.T) {
	call, _, dir := fakeClientCall(t, "exit 1")
	dest := call.Args[1]
	for _, name := range []string{"a", "z"} {
		if err := os.Mkdir(filepath.Join(dest, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	p, err := Prepare(call)
	if err != nil {
		t.Fatal(err)
	}
	w, err := newWorkspace(dir, p.Output)
	if err != nil {
		t.Fatal(err)
	}
	defer w.close()
	stage := filepath.Join(w.path, "result")
	if err := os.Mkdir(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	added := filepath.Join(dest, "a", "new")
	inspect := func(path string, before map[string]treeEntry) bool {
		current, err := snapshotOnMount(path, func(next string) bool {
			if next == filepath.Join(dest, "z") {
				if err := os.WriteFile(added, []byte("late"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			return true
		})
		if err != nil || len(current) != len(before) {
			t.Fatalf("unexpected scan result: %v", err)
		}
		for rel, entry := range before {
			if !platform.Unchanged(entry.info, current[rel].info) {
				t.Fatalf("scan already detected a change at %s", rel)
			}
		}
		return true
	}
	err = (Client{}).publish(t.Context(), w, p, inspect)
	if !errors.Is(err, ErrOccupied) {
		t.Fatalf("stale inspection allowed installation: %v", err)
	}
	for name, want := range map[string]string{added: "late", filepath.Join(dir, "dest", "sentinel"): "original"} {
		if data, err := os.ReadFile(name); err != nil || string(data) != want {
			t.Fatalf("not restored: %s %q %v", name, data, err)
		}
	}
}

func TestParkedChangesAndRecovery(t *testing.T) {
	for _, change := range []string{"unchanged", "new file", "edited file", "changed mode", "conflicting rollback"} {
		t.Run(change, func(t *testing.T) {
			call, manifest, _ := fakeClientCall(t, "echo 'Duplicity backup complete.'")
			p, err := Prepare(call)
			if err != nil {
				t.Fatal(err)
			}
			installed := false
			tool := Client{Manifest: manifest, renameFn: func(from, to string) error {
				if filepath.Base(from) == "result" {
					installed = true
				}
				if err := publishDir(from, to); err != nil {
					return err
				}
				if from != p.Output {
					return nil
				}
				switch change {
				case "new file", "conflicting rollback":
					if err := os.WriteFile(filepath.Join(to, "late"), []byte("late"), 0o600); err != nil {
						t.Fatal(err)
					}
					if change == "conflicting rollback" {
						if err := os.Mkdir(p.Output, 0o700); err != nil {
							t.Fatal(err)
						}
					}
				case "edited file":
					if err := os.WriteFile(filepath.Join(to, "sentinel"), []byte("modified"), 0o600); err != nil {
						t.Fatal(err)
					}
				case "changed mode":
					if err := os.Chmod(to, 0o750); err != nil {
						t.Fatal(err)
					}
				}
				return nil
			}}
			_, bad, err := tool.Run(t.Context(), call, p)
			if bad != nil || installed != (change == "unchanged") {
				t.Fatalf("installed=%t outcome=%+v error=%v", installed, bad, err)
			}
			if change == "unchanged" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, ErrOccupied) {
				t.Fatalf("missing conflict: %v", err)
			}
			saved := p.Output
			if change == "conflicting rollback" {
				var recovery *RecoveryError
				if !errors.As(err, &recovery) || filepath.Base(recovery.Backup) != "old" {
					t.Fatalf("missing recovery location: %v", err)
				}
				saved = recovery.Backup
				if entries, err := os.ReadDir(p.Output); err != nil || len(entries) != 0 {
					t.Fatalf("third-party directory changed: %v %v", entries, err)
				}
			}
			want := "original"
			if change == "edited file" {
				want = "modified"
			}
			if data, err := os.ReadFile(filepath.Join(saved, "sentinel")); err != nil || string(data) != want {
				t.Fatalf("original: %q %v", data, err)
			}
			if change == "new file" || change == "conflicting rollback" {
				if data, err := os.ReadFile(filepath.Join(saved, "late")); err != nil || string(data) != "late" {
					t.Fatalf("late addition: %q %v", data, err)
				}
			}
		})
	}
}
