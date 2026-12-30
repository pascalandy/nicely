package duplicity

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/duplicity/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestRetentionConcurrentInPlaceAndNestedChangesRefused(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	cases := []struct {
		name  string
		setup func(t *testing.T, dest string) string
		check func(t *testing.T, dest string)
	}{
		{
			name: "top-level-same-length-edit",
			setup: func(t *testing.T, dest string) string {
				f := filepath.Join(dest, "sentinel")
				if err := os.WriteFile(f, []byte("before"), 0o600); err != nil {
					t.Fatal(err)
				}
				return `printf 'after!' > "` + f + `"`
			},
			check: func(t *testing.T, dest string) {
				data, err := os.ReadFile(filepath.Join(dest, "sentinel"))
				if err != nil || string(data) != "after!" {
					t.Fatalf("modified sentinel lost: %q %v", data, err)
				}
			},
		},
		{
			name: "nested-same-length-edit",
			setup: func(t *testing.T, dest string) string {
				sub := filepath.Join(dest, "sub")
				if err := os.Mkdir(sub, 0o700); err != nil {
					t.Fatal(err)
				}
				f := filepath.Join(sub, "deep.txt")
				if err := os.WriteFile(f, []byte("123456"), 0o600); err != nil {
					t.Fatal(err)
				}
				return `printf '654321' > "` + f + `"`
			},
			check: func(t *testing.T, dest string) {
				data, err := os.ReadFile(filepath.Join(dest, "sub", "deep.txt"))
				if err != nil || string(data) != "654321" {
					t.Fatalf("modified nested file lost: %q %v", data, err)
				}
			},
		},
		{
			name: "nested-add-file",
			setup: func(t *testing.T, dest string) string {
				sub := filepath.Join(dest, "sub")
				if err := os.Mkdir(sub, 0o700); err != nil {
					t.Fatal(err)
				}
				return `printf 'new' > "` + filepath.Join(sub, "extra.txt") + `"`
			},
			check: func(t *testing.T, dest string) {
				data, err := os.ReadFile(filepath.Join(dest, "sub", "extra.txt"))
				if err != nil || string(data) != "new" {
					t.Fatalf("added nested file lost: %q %v", data, err)
				}
			},
		},
		{
			name: "nested-remove-file",
			setup: func(t *testing.T, dest string) string {
				sub := filepath.Join(dest, "sub")
				if err := os.Mkdir(sub, 0o700); err != nil {
					t.Fatal(err)
				}
				f := filepath.Join(sub, "deep.txt")
				if err := os.WriteFile(f, []byte("gone"), 0o600); err != nil {
					t.Fatal(err)
				}
				keep := filepath.Join(dest, "sentinel")
				if err := os.WriteFile(keep, []byte("keep"), 0o600); err != nil {
					t.Fatal(err)
				}
				return `/bin/rm "` + f + `"`
			},
			check: func(t *testing.T, dest string) {
				data, err := os.ReadFile(filepath.Join(dest, "sentinel"))
				if err != nil || string(data) != "keep" {
					t.Fatalf("destination replaced after nested removal: %q %v", data, err)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "kept")
			if err := os.Mkdir(dest, 0o700); err != nil {
				t.Fatal(err)
			}
			mutate := tc.setup(t, dest)
			c, _ := fixture(t, mutate+"\necho 'Duplicity backup complete.'")
			c.Path = "duplicity cleanup"
			c.Args = []string{c.Args[0], dest}
			c.Flags["force"] = "true"
			c.Stdout = &bytes.Buffer{}
			out := handle(t.Context(), c)
			v := reg.Decide(out)
			if v.Lead != "DUPLICITY_OCCUPIED" || v.Exit != 2 {
				t.Fatalf("expected DUPLICITY_OCCUPIED/2, got %+v", v)
			}
			tc.check(t, dest)
		})
	}
	// Existing destination containing a FIFO is refused before execution.
	c, dir := fixture(t, "echo 'Duplicity backup complete.'")
	fifoDir := filepath.Join(dir, "with-fifo")
	if err := os.Mkdir(fifoDir, 0o700); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(fifoDir, "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	c.Path = "duplicity cleanup"
	c.Args = []string{c.Args[0], fifoDir}
	c.Flags["force"] = "true"
	var fifoBuf bytes.Buffer
	c.Stdout = &fifoBuf
	out := handle(t.Context(), c)
	if v := reg.Decide(out); v.Lead != "DUPLICITY_OCCUPIED" || v.Exit != 2 || fifoBuf.Len() != 0 {
		t.Fatalf("expected silent DUPLICITY_OCCUPIED/2 for FIFO destination, got %+v stdout=%q", v, fifoBuf.String())
	}
	if info, err := os.Lstat(fifo); err != nil || info.Mode().Type() != fs.ModeNamedPipe {
		t.Fatalf("FIFO must remain intact: %v %v", info, err)
	}
}

func TestRecoveryErrorOutcomeReportsBackupPath(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	c, _ := fixture(t, "exit 1")
	backup := "/tmp/.ncly-duplicity-123/old"
	want := provider.DisplayPath(backup)
	for _, jsonMode := range []bool{false, true} {
		c.JSON = jsonMode
		out := failure(c, &client.RecoveryError{Backup: backup, Err: errors.New("rename failed")})
		v := reg.Decide(out)
		if v.Lead != contract.Runtime || v.Exit != 1 {
			t.Fatalf("json=%v expected RUNTIME/1, got %+v", jsonMode, v)
		}
		if len(out.Errors) != 1 || !strings.Contains(out.Errors[0].Message, want) || !strings.Contains(out.Errors[0].Hint, want) {
			t.Fatalf("json=%v expected backup path %q in message and hint, got %+v", jsonMode, want, out.Errors)
		}
		plain := failure(c, errors.New("publish failed"))
		if pv := reg.Decide(plain); pv.Lead != contract.Runtime || pv.Exit != 1 {
			t.Fatalf("json=%v expected RUNTIME/1 on publish failure after rollback, got %+v", jsonMode, pv)
		}
	}
}
