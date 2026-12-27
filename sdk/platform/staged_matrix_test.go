package platform

import (
	"errors"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// Each existing file takes a backup move then an install. A new file takes just the install.
// Fail each move in turn, including the fallback link, and check all original bytes.
func TestPublicationMatrix(t *testing.T) {
	for _, tc := range []struct {
		name     string
		count    int
		existing bool
		fault    string
		position int
	}{
		{"single new", 1, false, "", 0},
		{"single existing", 1, true, "", 0},
		{"single rename", 1, false, "rename", 1},
		{"single link", 1, false, "link", 1},
		{"single replacement", 1, true, "replace", 1},
		{"same stage", 2, false, "same-stage", 0},
		{"new set", 2, false, "", 0},
		{"existing set", 2, true, "", 0},
		{"relative link", 1, true, "symlink", 0},
		{"retarget", 1, true, "retarget", 0},
		{"hard links", 2, true, "hardlink", 0},
		{"duplicate", 2, false, "duplicate", 0},
		{"long name", 2, true, "long", 0},
		{"fallback", 2, true, "fallback", 0},
		{"first conflict", 2, true, "conflict", 0},
		{"second conflict", 2, true, "conflict", 1},
		{"first create", 2, false, "conflict", 0},
		{"second create", 2, false, "conflict", 1},
		{"backup unlink", 2, true, "unlink", 0},
		{"second backup unlink", 2, true, "unlink", 1},
		{"restore rename", 2, true, "restore", 0},
		{"restore link", 2, true, "restore-link", 0},
		{"first backup", 2, true, "rename", 1},
		{"first install", 2, true, "rename", 2},
		{"second backup", 2, true, "rename", 3},
		{"second install", 2, true, "rename", 4},
		{"first backup link", 2, true, "link", 1},
		{"first install link", 2, true, "link", 2},
		{"second backup link", 2, true, "link", 3},
		{"second install link", 2, true, "link", 4},
		{"first new rename", 2, false, "rename", 1},
		{"second new rename", 2, false, "rename", 2},
		{"first new link", 2, false, "link", 1},
		{"second new link", 2, false, "link", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := t.TempDir()
			write := func(path, data string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			files := make([]StagedFile, tc.count)
			paths := make([]string, tc.count)
			for i := range files {
				base := []string{"one", "two"}[i]
				if tc.fault == "long" && i == 0 {
					base = strings.Repeat("a", 250)
				}
				path := d + "/" + base
				if tc.fault == "duplicate" {
					path = d + "/one"
				}
				files[i] = StagedFile{Stage: d + "/stage" + base[:1], Path: path}
				if tc.fault == "same-stage" && i == 1 {
					files[i].Stage = files[0].Stage
				}
				paths[i] = path
				write(files[i].Stage, "result")
				if tc.existing {
					if tc.fault == "hardlink" && i == 1 {
						if err := os.Link(files[0].Path, path); err != nil {
							t.Fatal(err)
						}
					} else {
						write(path, "original")
					}
				}
			}
			if tc.fault == "symlink" || tc.fault == "retarget" {
				paths[0] = d + "/choice"
				if err := os.Symlink("one", paths[0]); err != nil {
					t.Fatal(err)
				}
			}
			ctx, err := PrepareOutputs(t.Context(), paths)
			if err != nil {
				t.Fatal(err)
			}
			for i := range files {
				if tc.existing {
					files[i].Before = status(t, files[i].Path)
				}
			}
			if tc.fault == "retarget" {
				if err := os.Remove(paths[0]); err != nil {
					t.Fatal(err)
				}
				write(paths[0], "other")
			}
			if tc.fault == "conflict" {
				write(paths[tc.position], "other")
			}
			moves := 0
			ops := stageMoves{prepared: ctx.Value(outputKey{}).(*preparedOutputs), replace: func(a, b string) error {
				if tc.fault == "replace" {
					return unix.EIO
				}
				return os.Rename(a, b)
			}, rename: func(a, b string) error {
				moves++
				if tc.fault == "restore" || tc.fault == "restore-link" {
					if a == files[1].Stage {
						return unix.EIO
					}
					if b == files[0].Path && strings.Contains(a, ".ncly-backup-") {
						if tc.fault == "restore-link" {
							return unix.ENOSYS
						}
						return unix.EIO
					}
				}
				if tc.fault == "rename" && moves == tc.position {
					return unix.EIO
				}
				if tc.fault == "link" || tc.fault == "fallback" || tc.fault == "unlink" {
					return unix.ENOSYS
				}
				return renameExclusive(a, b)
			}, link: func(a, b string) error {
				if tc.fault == "restore-link" || tc.fault == "link" && moves == tc.position {
					return unix.EIO
				}
				return os.Link(a, b)
			}, remove: func(path string) error {
				if tc.fault == "unlink" && path == files[tc.position].Path {
					return unix.EPERM
				}
				return os.Remove(path)
			}}
			err = ops.publish(ctx, files)
			success := tc.fault == "" || tc.fault == "symlink" || tc.fault == "hardlink" || tc.fault == "long" || tc.fault == "fallback"
			if (tc.fault == "duplicate" || tc.fault == "same-stage") && moves != 0 {
				t.Fatalf("moved %d files before rejecting duplicate", moves)
			}
			if (err == nil) != success {
				t.Fatalf("publication: %v", err)
			}
			if tc.fault == "unlink" || strings.HasPrefix(tc.fault, "restore") {
				var recovery *RecoveryError
				if !errors.As(err, &recovery) || len(recovery.Backups) != 1 || !strings.Contains(err.Error(), recovery.Backups[0]) {
					t.Fatalf("missing recovery path: %v", err)
				}
				if b, e := os.ReadFile(recovery.Backups[0]); e != nil || string(b) != "original" {
					t.Fatalf("backup %q %v", b, e)
				}
			}
			for i, f := range files {
				want := "original"
				if success {
					want = "result"
				} else if tc.fault == "conflict" && i == tc.position {
					want = "other"
				} else if !tc.existing || strings.HasPrefix(tc.fault, "restore") && i == 0 {
					want = ""
				}
				b, e := os.ReadFile(f.Path)
				if string(b) != want || want == "" && !errors.Is(e, os.ErrNotExist) {
					t.Errorf("%s: got %q %v want %q", f.Path, b, e, want)
				}
			}
		})
	}
}
