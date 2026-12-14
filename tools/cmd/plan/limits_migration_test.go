package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/pascalandy/nicely/tools/cmd/distill/migration"
)

// Pin the exception to the converter's exact output from each verified legacy decision.
func TestLimitsMigration(t *testing.T) {
	files := map[string]string{}
	for _, name := range []string{"autoeditor", "ffmpeg", "handbrake", "mpv", "qpdf"} {
		provider := os.DirFS(filepath.Join("../../../providers", name))
		data, err := fs.ReadFile(provider, "source-progress.toml")
		if os.IsNotExist(err) {
			data, err = fs.ReadFile(provider, "progress.toml")
		}
		if err != nil {
			t.Fatal(err)
		}
		out, err := migration.Convert(name, fstest.MapFS{"progress.toml": {Data: data}})
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range []string{"inventory.toml", "source-progress.toml"} {
			if len(out[file]) <= 10000 {
				t.Fatalf("unexpected size: %s/%s", name, file)
			}
			files["providers/"+name+"/"+file] = string(out[file])
		}
	}
	if len(files) != len(migrationDigests) {
		t.Fatal("unexpected migration size exceptions")
	}
	root := limitsRepository(t, nil)
	for name, data := range files {
		write(t, filepath.Join(root, name), data)
	}
	limitsTestGit(t, root, "add", ".")
	assertLimits(t, root, nil)
	assertLimits(t, root, nil, "--base", "HEAD")
	limitsTestGit(t, root, "commit", "-qm", "Verified migration")
	const original = "providers/qpdf/inventory.toml"
	const renamed = "providers/qpdf/migration.json"
	limitsTestGit(t, root, "mv", original, renamed)
	assertLimits(t, root, []string{renamed + " holds"})
	limitsTestGit(t, root, "mv", renamed, original)
	var want []string
	for name, data := range files {
		write(t, filepath.Join(root, name), "!"+data[1:])
		for _, bad := range []string{data[:len(data)-1], data + "x", "\x00" + data[1:]} {
			if !exceedsLimit(change{path: name, old: []byte(data), new: []byte(bad)}, 10000) {
				t.Fatalf("accepted changed %s", name)
			}
		}
		want = append(want, name+" holds")
	}
	assertLimits(t, root, nil)
	assertLimits(t, root, want, "--base", "HEAD")
	limitsTestGit(t, root, "add", ".")
	assertLimits(t, root, want)
	for _, name := range []string{"providers/other/inventory.toml", "providers/qpdf/client/inventory.toml", "providers/qpdf/migration.json", "providers/qpdf/selection.toml", "providers/qpdf/source-progress.toml", "providers/ffmpeg/inventory.toml"} {
		r := limitsRepository(t, nil)
		write(t, filepath.Join(r, name), files["providers/qpdf/inventory.toml"])
		limitsTestGit(t, r, "add", ".")
		assertLimits(t, r, []string{name + " holds"})
	}
	r := limitsRepository(t, nil)
	write(t, filepath.Join(r, "providers/qpdf/inventory.toml"), string(bytes.Repeat([]byte{0}, 10001)))
	limitsTestGit(t, r, "add", ".")
	assertLimits(t, r, []string{"providers/qpdf/inventory.toml holds"})
}
