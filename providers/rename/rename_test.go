package rename

import (
	"bytes"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

// TestCommands proves the publication with the fake. TestReal runs the same cases on the installed tool.
func TestCommands(t *testing.T) {
	useFake(t, "", "")
	commands(t)
}

func commands(t *testing.T) {
	two := map[string]string{"a.jpeg": "A", "-b.jpeg": "", "keep.txt": "K"}
	all := []string{"a.jpeg", "-b.jpeg", "keep.txt"}
	t.Run("preview", func(t *testing.T) {
		inFolder(t, map[string]string{"a.jpeg": "A", "-b.jpeg": "", "keep.txt": "K", "a.jpg": "old"})
		got := done(t, "preview", jpg(), all...)
		wants(t, got, map[string]any{"changed": 2, "unchanged": 1, "occupied": 1})
		if c := got["changes"].([]fields)[1]; c["from"] != "-b.jpeg" || c["to"] != "-b.jpg" {
			t.Errorf("a leading dash changes the path: %v", c)
		}
		holds(t, map[string]string{"a.jpeg": "A", "-b.jpeg": "", "keep.txt": "K", "a.jpg": "old"})
	})
	t.Run("apply", func(t *testing.T) {
		inFolder(t, two)
		wants(t, done(t, "apply", jpg("dry-run"), all...), map[string]any{"dry_run": true, "changed": 2, "overwrite": false})
		holds(t, two)
		wants(t, done(t, "apply", jpg(), all...), map[string]any{"changed": 2, "unchanged": 1})
		holds(t, map[string]string{"a.jpg": "A", "-b.jpg": "", "keep.txt": "K"})
		wants(t, done(t, "apply", jpg(), "a.jpg"), map[string]any{"changed": 0, "unchanged": 1})
	})
	t.Run("copy", func(t *testing.T) {
		inFolder(t, two)
		wants(t, done(t, "copy", jpg(), all...), map[string]any{"changed": 2})
		holds(t, map[string]string{"a.jpeg": "A", "-b.jpeg": "", "keep.txt": "K", "a.jpg": "A", "-b.jpg": ""})
		first, _ := os.Stat("a.jpeg")
		second, _ := os.Stat("a.jpg")
		if os.SameFile(first, second) || second.Mode().Perm() != 0o600 {
			t.Errorf("the copy shares its file, or shows a private file: %v", second.Mode())
		}
	})
	t.Run("link", func(t *testing.T) {
		inFolder(t, two)
		wants(t, done(t, "link", jpg(), all...), map[string]any{"changed": 2})
		first, _ := os.Stat("a.jpeg")
		second, err := os.Stat("a.jpg")
		if err != nil || !os.SameFile(first, second) {
			t.Errorf("no hard link: %v", err)
		}
	})
	t.Run("replace", func(t *testing.T) {
		start := map[string]string{"a.jpeg": "A", "b.jpeg": "B", "c.jpeg": "C", "a.jpg": "old", "b.jpg": "old b", "b.jpg.~4~": "older"}
		inFolder(t, start)
		files := []string{"a.jpeg", "b.jpeg", "c.jpeg"}
		wants(t, done(t, "replace", jpg("force", "dry-run"), files...), map[string]any{"overwrite": true, "backups": 2, "numbered": true})
		holds(t, start)
		wants(t, done(t, "replace", jpg("force"), files...), map[string]any{"changed": 3, "backups": 2, "numbered": true})
		holds(t, map[string]string{"a.jpg": "A", "b.jpg": "B", "c.jpg": "C", "a.jpg.~1~": "old", "b.jpg.~4~": "older", "b.jpg.~5~": "old b"})
	})
	t.Run("suffix", func(t *testing.T) {
		inFolder(t, map[string]string{"a.jpeg": "A", "a.jpg": "old"})
		f := jpg("force")
		f["backup-suffix"] = ".bak"
		wants(t, done(t, "replace", f, "a.jpeg"), map[string]any{"backups": 1, "numbered": false})
		holds(t, map[string]string{"a.jpg": "A", "a.jpg.bak": "old"})
	})
	t.Run("folders", func(t *testing.T) {
		dir := inFolder(t, map[string]string{"x y/a.jpeg": "1", "z/a.jpeg": "2"})
		wants(t, done(t, "apply", jpg(), "x y/a.jpeg", dir+"/z/a.jpeg"), map[string]any{"changed": 2})
		t.Chdir("x y")
		holds(t, map[string]string{"a.jpg": "1"})
		t.Chdir("../z")
		holds(t, map[string]string{"a.jpg": "2"})
	})
}

func TestText(t *testing.T) {
	useFake(t, "", "")
	inFolder(t, map[string]string{"a.jpeg": "A", "b.jpeg": "B", "b.jpg": "old"})
	for _, tc := range []struct {
		verb  string
		flags flags
		want  string
	}{
		{"preview", jpg(), "\"a.jpeg\" -> \"a.jpg\"\n\"b.jpeg\" -> \"b.jpg\" (this file exists)\n2 files would change, 0 unchanged.\n"},
		{"replace", jpg("force", "dry-run"), "\"a.jpeg\" -> \"a.jpg\"\n\"b.jpeg\" -> \"b.jpg\" (backup: \"b.jpg.~1~\")\nPlanned change of 2 files, 0 unchanged.\n"},
	} {
		var stdout bytes.Buffer
		call := newCall(t, tc.verb, tc.flags, "a.jpeg", "b.jpeg")
		call.JSON, call.Stdout = false, &stdout
		if out := run(t, call); len(out.Errors) != 0 || stdout.String() != tc.want {
			t.Errorf("%s: %+v %q", tc.verb, out.Errors, stdout.String())
		}
	}
}
