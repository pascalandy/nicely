package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/pascalandy/nicely/sdk/platform"
)

func TestStopWhileOriginalIsParked(t *testing.T) {
	for _, event := range []string{"cancel", "redirect"} {
		for _, conflict := range []bool{false, true} {
			name := event
			if conflict {
				name += "-conflict"
			}
			t.Run(name, func(t *testing.T) {
				call, manifest, dir := fakeClientCall(t, "echo 'Duplicity backup complete.'")
				alias := filepath.Join(t.TempDir(), "alias")
				other := t.TempDir()
				if err := os.Symlink(dir, alias); err != nil {
					t.Fatal(err)
				}
				call.Args[1] = filepath.Join(alias, "dest")
				p, err := Prepare(call)
				if err != nil {
					t.Fatal(err)
				}
				ctx, err := platform.PrepareOutputs(t.Context(), nil, call.Args[1])
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithCancel(ctx)
				defer cancel()
				var parked string
				installed, rollback := false, false
				tool := Client{Manifest: manifest, renameFn: func(from, to string) error {
					if from != p.Output {
						installed = installed || filepath.Base(from) == "result"
						rollback = rollback || from == parked
						return publishDir(from, to)
					}
					if err := publishDir(from, to); err != nil {
						return err
					}
					parked = to
					if event == "cancel" {
						cancel()
					} else {
						if err := os.Remove(alias); err != nil {
							t.Fatal(err)
						}
						if err := os.Symlink(other, alias); err != nil {
							t.Fatal(err)
						}
					}
					if conflict {
						if err := os.Mkdir(p.Output, 0o700); err != nil {
							t.Fatal(err)
						}
					}
					return nil
				}}
				_, bad, err := tool.Run(ctx, call, p)
				want := ErrOccupied
				if event == "cancel" {
					want = context.Canceled
				}
				if parked == "" || installed || !rollback || !errors.Is(err, want) || bad != nil {
					t.Fatalf("parked=%q installed=%t rollback=%t err=%v bad=%+v", parked, installed, rollback, err, bad)
				}
				if entries, err := os.ReadDir(other); err != nil || len(entries) != 0 {
					t.Fatalf("redirect target changed: %v %v", entries, err)
				}
				saved := p.Output
				var recovery *RecoveryError
				if conflict {
					if !errors.As(err, &recovery) || recovery.Backup != parked {
						t.Fatalf("missing recovery location: %v", err)
					}
					saved = recovery.Backup
					if entries, err := os.ReadDir(p.Output); err != nil || len(entries) != 0 {
						t.Fatalf("third-party directory changed: %v %v", entries, err)
					}
					entries, err := os.ReadDir(filepath.Dir(parked))
					if err != nil || len(entries) != 1 || entries[0].Name() != "old" {
						t.Fatalf("expected only old after cleanup: %v %v", entries, err)
					}
				} else if _, statErr := os.Lstat(filepath.Dir(parked)); !os.IsNotExist(statErr) {
					t.Fatalf("private work left behind: %v", statErr)
				}
				if data, err := os.ReadFile(filepath.Join(saved, "sentinel")); err != nil || string(data) != "original" {
					t.Fatalf("original not recoverable: %q %v", data, err)
				}
			})
		}
	}
}

func TestWalkParkedStopsWithinBatch(t *testing.T) {
	dir := t.TempDir()
	for i := range 130 {
		if err := os.WriteFile(filepath.Join(dir, strconv.Itoa(i)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	count := 0
	err := walkParked(ctx, dir, func(path string) (bool, error) {
		if path == dir {
			return true, nil
		}
		count++
		if count == 65 {
			cancel()
		}
		return false, nil
	})
	if !errors.Is(err, context.Canceled) || count != 65 {
		t.Fatalf("visited %d files, error %v", count, err)
	}
}
