package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestCheckMount(t *testing.T) {
	points := []string{"/", "/data", "/data/work/bind", "/data/work/a b"}
	for _, tc := range []struct {
		name        string
		folder      bool
		item, trash string
		want        error
	}{
		{"one mount", true, "/data/work/in", "/data/home", nil},
		{"folder on another mount", true, "/data/work/bind/in", "/data/home", errNoTrash},
		{"file on another mount", false, "/data/work/bind/in", "/data/home", nil},
		{"mounted item", false, "/data/work/bind", "/data/home", errProtected},
		{"folder that holds a mount", true, "/data/work", "/data/home", errProtected},
		{"same start of a name", true, "/data/work/bin", "/data/home", nil},
	} {
		if err := checkMount(tc.folder, tc.item, tc.trash, points); !errors.Is(err, tc.want) {
			t.Fatalf("%s: got %v", tc.name, err)
		}
	}
	if found, err := mountPoints(); err != nil || mountOf("/", found) != "/" {
		t.Fatalf("got %v %v", found, err)
	}
}

// TestTimeLimit proves that a trash-put without an end stops, and that the file stays.
func TestTimeLimit(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root)
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	note, started := filepath.Join(root, "note"), filepath.Join(root, "started")
	fake := "#!/bin/sh\n[ \"$1\" = --version ] && { echo 0.24.5.26; exit; }\n: > '" + started + "'\nwhile :; do :; done\n"
	for path, text := range map[string]string{note: "note", filepath.Join(root, "trash-put"): fake} {
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	manifest, err := os.ReadFile("../manifest.toml")
	if err != nil {
		t.Fatal(err)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	target, err := inspect(note, false)
	if err != nil {
		t.Fatal(err)
	}
	const limit = 2 * time.Second
	start := time.Now()
	_, err = Client{Manifest: manifest, Limit: limit}.Put(t.Context(), provider.Call{}, Request{Path: note}, target)
	var wrapped *WrapOutcomeError
	want := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	if !errors.As(err, &wrapped) || m.Registry().Decide(wrapped.Outcome) != want || time.Since(start) < limit {
		t.Fatalf("got %v after %s", err, time.Since(start))
	}
	for _, path := range []string{note, started} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLimitOfTheFallback(t *testing.T) {
	const size = 90 * copyPerSec
	if got := (Client{}).limit(Request{}, size); got != moveLimit {
		t.Fatalf("got %s", got)
	}
	if got := (Client{}).limit(Request{HomeFallback: true}, size); got != moveLimit+90*time.Second {
		t.Fatalf("got %s", got)
	}
}

func TestParseTrashed(t *testing.T) {
	const folder = "/home/me/.local/share/Trash"
	const newlineFolder = "/home/me/my\ndata/Trash"
	for _, tc := range []struct {
		name    string
		operand string
		stderr  string
		want    Trashed
	}{
		{
			name:    "marker text inside filename",
			operand: "/work/trash-put: .trashinfo created as note",
			stderr: "trash-put: trying trash dir: " + folder + " from volume: /\n" +
				"trash-put: .trashinfo created as " + folder + "/info/trash-put: .trashinfo created as note.trashinfo.\n" +
				"trash-put: '/work/trash-put: .trashinfo created as note' trashed in " + folder + "\n",
			want: Trashed{
				Folder: folder,
				Path:   folder + "/files/trash-put: .trashinfo created as note",
				Record: folder + "/info/trash-put: .trashinfo created as note.trashinfo",
			},
		},
		{
			name:    "multiline marker text inside filename",
			operand: "/work/foo\ntrash-put: .trashinfo created as bar",
			stderr: "trash-put: .trashinfo created as " + folder + "/info/foo\ntrash-put: .trashinfo created as bar.trashinfo.\n" +
				"trash-put: '/work/foo\ntrash-put: .trashinfo created as bar' trashed in " + folder + "\n",
			want: Trashed{
				Folder: folder,
				Path:   folder + "/files/foo\ntrash-put: .trashinfo created as bar",
				Record: folder + "/info/foo\ntrash-put: .trashinfo created as bar.trashinfo",
			},
		},
		{
			name:    "newline in trash folder",
			operand: "/work/note",
			stderr: "trash-put: .trashinfo created as " + newlineFolder + "/info/note.trashinfo.\n" +
				"trash-put: '/work/note' trashed in " + newlineFolder + "\n",
			want: Trashed{
				Folder: newlineFolder,
				Path:   newlineFolder + "/files/note",
				Record: newlineFolder + "/info/note.trashinfo",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseTrashed(tc.operand, []byte(tc.stderr))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestVerifyRecord(t *testing.T) {
	const homeTrash = "/home/me/.local/share/Trash"
	const volTrashDash = "/mnt/vol/.Trash-1000"
	const volTrashSlash = "/mnt/vol/.Trash/1000"
	for _, tc := range []struct {
		name    string
		operand string
		folder  string
		record  string
	}{
		{
			name:    "valid absolute path",
			operand: "/work/note.txt",
			folder:  homeTrash,
			record:  "[Trash Info]\nPath=/work/note.txt\nDeletionDate=2026-12-25T00:00:00\n",
		},
		{
			name:    "encoded spaces plus percent newline",
			operand: "/work/a + b % 100\nline",
			folder:  homeTrash,
			record:  "[Trash Info]\nPath=/work/a%20+%20b%20%25%20100%0Aline\nDeletionDate=2026-12-25T00:00:00\n",
		},
		{
			name:    "encoded plus as %2B",
			operand: "/work/a+b",
			folder:  homeTrash,
			record:  "[Trash Info]\nPath=/work/a%2Bb\nDeletionDate=2026-12-25T00:00:00\n",
		},
		{
			name:    "valid volume-relative Trash-uid",
			operand: "/mnt/vol/sub/note",
			folder:  volTrashDash,
			record:  "[Trash Info]\nPath=sub/note\nDeletionDate=2026-12-25T00:00:00\n",
		},
		{
			name:    "valid volume-relative Trash/uid",
			operand: "/mnt/vol/note",
			folder:  volTrashSlash,
			record:  "[Trash Info]\nPath=note\nDeletionDate=2026-12-25T00:00:00\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := verifyRecord(tc.operand, tc.folder, []byte(tc.record)); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestVerifyRecordSymlinkedVolumeTop(t *testing.T) {
	root := t.TempDir()
	realVol := filepath.Join(root, "real")
	linkVol := filepath.Join(root, "link")
	if err := os.Mkdir(realVol, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realVol, linkVol); err != nil {
		t.Fatal(err)
	}
	realEval, err := filepath.EvalSymlinks(realVol)
	if err != nil {
		t.Fatal(err)
	}
	rec := []byte("[Trash Info]\nPath=sub/note\nDeletionDate=2026-12-25T00:00:00\n")
	if err := verifyRecord(filepath.Join(realEval, "sub/note"), filepath.Join(linkVol, ".Trash-1000"), rec); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestInspectLogicalWorkingDirectory(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", root)
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	sub := filepath.Join(root, "real", "sub")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(sub, alias); err != nil {
		t.Fatal(err)
	}
	t.Chdir(alias)
	t.Setenv("PWD", alias)
	for _, name := range []string{"note", "../up", "../../up"} {
		if err := os.WriteFile(name, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("note", "link"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"note", "../up", "link"} {
		got, err := inspect(name, false)
		if want := filepath.Join(sub, name); err != nil || got.Operand != want {
			t.Errorf("inspect(%q) = %q, %v, want %q", name, got.Operand, err, want)
		}
	}
}

func TestDifferentParentsWithIdenticalEntries(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"first/sub", "second/sub"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(filepath.Join(root, "first/sub"))
	if err := os.WriteFile("../up", []byte("same"), 0o600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(root, "second")
	if err := os.Link("../up", filepath.Join(other, "up")); err != nil {
		t.Fatal(err)
	}
	if _, err := checkedDirectory("../", other+"/sub/../"); !errors.Is(err, errProtected) {
		t.Fatalf("different parents accepted for hard-linked entries: %v", err)
	}
}
