package buku

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/buku/client"
)

// TestPaths gives each path in the forms that a careless join changes, with and without a dry run.
func TestPaths(t *testing.T) {
	both := "[" + one + "," + two + "]"
	fakeTool(t, "", flags{"AFTER": both, "CONTENTS": "[" + two + "]"})
	dir := folder(t)
	t.Chdir(t.TempDir())
	if err := errors.Join(os.MkdirAll("real/deep", 0o700), os.Symlink("real/deep", "link")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"-in.html", "real/in.html"} {
		put(t, ".", name, "x")
	}
	for _, name := range []string{"-b.db", "real/b.db"} {
		put(t, ".", name, schema+"["+one+"]\n")
	}
	for _, dry := range []string{"true", "false"} {
		for _, input := range []string{"-in.html", "link/../in.html"} {
			put(t, dir, "b.db", schema+"["+one+"]\n")
			if v, data := run(t, request(t, dir, "import", []string{input}, flags{"dry-run": dry})); v.Exit != 0 || data["found"] != 1 {
				t.Errorf("%s, dry %s: %+v", input, dry, v)
			}
		}
		for _, database := range []string{"-b.db", "link/../b.db"} {
			call := request(t, dir, "add", []string{"https://example.com/b"}, flags{"title": "B", "dry-run": dry})
			call.Flags["database"] = database
			if v, _ := run(t, call); v.Exit != 0 {
				t.Errorf("%s, dry %s: %+v", database, dry, v)
			}
		}
	}
	holds(t, "real/b.db", schema+both+"\n")
	refuses(t, request(t, dir, "import", []string{"none/../-in.html"}, nil), client.CodeFileNotFound, dir)
	refuses(t, request(t, dir, "export", []string{"none/../a.md"}, nil), usage, ".")
	for output, file := range map[string]string{"-out.md": "-out.md", "link/../a.md": "real/a.md"} {
		for _, dry := range []string{"true", "false"} {
			put(t, dir, "b.db", schema+"["+two+"]\n")
			if v, _ := run(t, request(t, dir, "export", []string{output}, flags{"dry-run": dry})); v.Exit != 0 {
				t.Errorf("%s, dry %s: %+v", output, dry, v)
			}
			if _, err := os.Lstat(file); (err != nil) != (dry == "true") {
				t.Errorf("%s, dry %s: %v", file, dry, err)
			}
		}
	}
}

func TestLargeFiles(t *testing.T) {
	fakeTool(t, "", nil)
	dir, large := folder(t), filepath.Join(t.TempDir(), "large.db")
	put(t, filepath.Dir(large), "large.db", "")
	if err := os.Truncate(large, 256_000_001); err != nil {
		t.Fatal(err)
	}
	refuses(t, request(t, dir, "import", []string{large}, nil), usage, dir)
	refuses(t, request(t, dir, "list", nil, flags{"database": large}), usage, dir)
}

func TestEmptyNote(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	fakeTool(t, "", flags{"LOG": log, "AFTER": `[{"index":1,"uri":"https://example.com/a","title":"A","tags":"old","description":""}]`})
	dir := folder(t)
	v, data := run(t, request(t, dir, "update", []string{"1"}, flags{"note": ""}))
	if v.Exit != 0 || data["count"] != 1 {
		t.Errorf("%+v %v", v, data)
	}
}
