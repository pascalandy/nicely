package ddrescue

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// The fake ddrescue saves its options in the file seen, then runs a body with the files in $in, $out, and $map.
const (
	head     = "# Mapfile. Created by GNU ddrescue version 1.30\\n# Command line: ddrescue secret\\nplace\\n# Start time:   2026-12-30 13:35:58\\n# Current time: 2026-12-30 13:35:59\\n0x0 + 1\\n"
	allGood  = "/bin/cat \"$in\" > \"$out\"; printf '" + head + "0x0 0x400 +\\n' > \"$map\""
	badTail  = "/usr/bin/head -c 512 \"$in\" > \"$out\"; printf '" + head + "0x0 0x200 +\\n0x200 0x100 -\\n0x300 0x100 *\\n' > \"$map\""
	onlyMap  = "printf '" + head + "0x0 0x200 +\\n0x200 0x200 ?\\n' > \"$map\""
	markTail = "{ /usr/bin/head -c 512 \"$out\"; i=0; while [ $i -lt 128 ]; do printf 'BAD!'; i=$((i+1)); done; } > \"$out.new\"; /bin/mv \"$out.new\" \"$out\""
)

func fake(t *testing.T, version, body string) string {
	t.Helper()
	bin := t.TempDir()
	seen := filepath.Join(bin, "seen")
	script := "#!/bin/sh\n[ \"$1\" = --version ] && { echo 'GNU ddrescue " + version + "'; exit 0; }\n: > '" + seen + "'\nwhile [ \"$1\" != -- ]; do printf '%s ' \"$1\" >> '" + seen + "'; shift; done\nin=$2 out=$3 map=$4\nprintf '%s' \"-- $in\" >> '" + seen + "'\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "ddrescue"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return seen
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const halfMap = "0 + 1\n0 512 +\n512 512 -\n"

var source = strings.Repeat("0123456789abcdef", 64)

// folder makes the files of a half finished rescue, and works in their folder.
func folder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	write(t, "in", source)
	write(t, "half", source[:512])
	write(t, "half.map", halfMap)
	write(t, "zeros", source[:512]+strings.Repeat("\x00", 512))
	write(t, "mark", "BAD!")
	return dir
}

func call(t *testing.T, command string, flags map[string]string) provider.Call {
	t.Helper()
	words := strings.Fields(command)
	c := provider.Call{Path: "ddrescue " + words[0], Args: words[1:], Flags: map[string]string{}, JSON: true, Printer: testPrinter(t)}
	maps.Copy(c.Flags, flags)
	if status, ok := flags["status"]; ok {
		delete(c.Flags, "status")
		c.Lists = map[string][]string{"status": strings.Split(status, ",")}
	}
	return c
}

func run(t *testing.T, c provider.Call) contract.Outcome {
	t.Helper()
	return Provider.Handlers[c.Path](t.Context(), c)
}

type flags = map[string]string

// snapshot reads each file below a folder, so a file that stays behind shows too.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() && entry.Name() != "locked" {
			files[path] = read(t, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
