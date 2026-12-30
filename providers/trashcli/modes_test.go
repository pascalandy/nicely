package trashcli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestOutputModes(t *testing.T) {
	dir := fake(t, "echo child-stdout-noise\n"+moves)
	note, absent := write(t, filepath.Join(dir, "note"), "note"), filepath.Join(dir, "absent")
	for _, tc := range []struct {
		name, path string
		flags      []string
	}{
		{"dry-run", note, []string{"dry-run"}},
		{"ignore-missing", absent, []string{"ignore-missing"}},
		{"trashed", note, []string{"force"}},
	} {
		t.Run("json-"+tc.name, func(t *testing.T) {
			var outBuf bytes.Buffer
			call := put(t, tc.path, tc.flags...)
			call.Stdout = &outBuf
			if out := handlePut(t.Context(), call); len(out.Errors) != 0 || outBuf.Len() != 0 {
				t.Fatalf("got %+v stdout=%q", out, outBuf.String())
			}
		})
	}
	hDir := fake(t, moves)
	hNote, hAbsent := write(t, filepath.Join(hDir, "note"), "note"), filepath.Join(hDir, "absent")
	for _, tc := range []struct {
		name, path, want string
		flags            []string
	}{
		{"dry-run", hNote, "Planned move of ", []string{"dry-run"}},
		{"ignore-missing", hAbsent, "does not exist.", []string{"ignore-missing"}},
		{"trashed", hNote, "Moved ", []string{"force"}},
	} {
		t.Run("human-"+tc.name, func(t *testing.T) {
			var outBuf bytes.Buffer
			call := put(t, tc.path, tc.flags...)
			call.JSON, call.Stdout = false, &outBuf
			if out := handlePut(t.Context(), call); len(out.Errors) != 0 || !strings.Contains(outBuf.String(), tc.want) {
				t.Fatalf("got %+v stdout=%q", out, outBuf.String())
			}
		})
	}
}

func TestDryRunPaths(t *testing.T) {
	t.Chdir(fake(t, "exit 9"))
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "through"); err != nil {
		t.Fatal(err)
	}
	write(t, "x", "wrong")
	write(t, "real/x", "right")
	write(t, "-dash", "dash")
	for _, tc := range []struct{ path, file, want string }{
		{"-dash", "-dash", "dash"},
		{"through/../x", "real/x", "right"},
	} {
		out := handlePut(t.Context(), put(t, tc.path, "dry-run"))
		if len(out.Errors) != 0 {
			t.Fatalf("%q: %+v", tc.path, out)
		}
		d := out.Data.(fields)
		p, ok := d["pending_checks"].([]provider.PendingCheck)
		if d["kind"] != "file" || d["missing"] != false || d["dry_run"] != true ||
			d["confirmation_required"] != true || !ok || len(p) != 1 || p[0].ID != "trash.move" {
			t.Fatalf("%q: %+v", tc.path, d)
		}
		if got, err := os.ReadFile(tc.file); err != nil || string(got) != tc.want {
			t.Fatalf("%q: %q %v", tc.path, got, err)
		}
	}
	if got, err := os.ReadFile("x"); err != nil || string(got) != "wrong" {
		t.Fatalf("unrelated file changed: %q %v", got, err)
	}
}
