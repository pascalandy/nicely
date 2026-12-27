package platform

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestExclusiveMoves(t *testing.T) {
	for _, tc := range []struct {
		name         string
		rename, link error
		want         error
	}{
		{"no hard links", nil, unix.EPERM, nil},
		{"link fallback", unix.ENOSYS, nil, nil},
		{"no primitive", unix.ENOTSUP, unix.EPERM, nil},
		{"vfat", unix.EINVAL, unix.EPERM, nil},
		{"race", fs.ErrExist, nil, fs.ErrExist},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			f := StagedFile{Stage: dir + "/stage", Path: dir + "/new"}
			if err := os.WriteFile(f.Stage, []byte("new"), 0o600); err != nil {
				t.Fatal(err)
			}
			ops := stageMoves{
				rename: func(a, b string) error {
					if tc.rename != nil {
						return tc.rename
					}
					return os.Rename(a, b)
				},
				link: func(a, b string) error {
					if tc.link != nil {
						return tc.link
					}
					return os.Link(a, b)
				},
			}
			if err := ops.publish(t.Context(), []StagedFile{f}); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			data, err := os.ReadFile(f.Path)
			if tc.want == nil && string(data) != "new" || tc.want != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("destination: %q %v", data, err)
			}
		})
	}
}

func TestStagedRecovery(t *testing.T) {
	for _, blockRestore := range []bool{false, true} {
		dir := t.TempDir()
		stage := t.TempDir()
		first := StagedFile{Stage: stage + "/one", Path: dir + "/old"}
		second := StagedFile{Stage: stage + "/two", Path: dir + "/next"}
		for path, data := range map[string]string{first.Path: "original", first.Stage: "edited", second.Stage: "second"} {
			if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		first.Before = status(t, first.Path)
		ops := stageMoves{
			rename: func(a, b string) error {
				if a == second.Stage || blockRestore && strings.Contains(a, ".ncly-backup-") {
					return unix.ENOTSUP
				}
				return os.Rename(a, b)
			},
			link: func(string, string) error { return unix.EIO },
		}
		err := ops.publish(t.Context(), []StagedFile{first, second})
		if !errors.Is(err, unix.EIO) {
			t.Fatalf("missing install failure: %v", err)
		}
		if e := os.RemoveAll(stage); e != nil {
			t.Fatal(e)
		}
		path := first.Path
		var recovery *RecoveryError
		if errors.As(err, &recovery) != blockRestore {
			t.Fatalf("restore blocked=%t: %v", blockRestore, err)
		}
		if blockRestore {
			if len(recovery.Backups) != 1 || !strings.HasSuffix(recovery.Backups[0], "-old") || !strings.Contains(err.Error(), recovery.Backups[0]) {
				t.Fatalf("missing backup path: %v", err)
			}
			path = recovery.Backups[0]
		}
		if data, readErr := os.ReadFile(path); readErr != nil || string(data) != "original" {
			t.Fatalf("original lost: %q %v", data, readErr)
		}
	}
}
