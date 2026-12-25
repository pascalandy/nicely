package pdftk

import (
	"bytes"
	"maps"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

// writers holds one valid call of each command that writes one file, x. Want is a line of the file.
var writers = []struct {
	verb  string
	flags flags
	args  string
	key   string
	value any
	want  string
}{
	{"rewrite", nil, "form.pdf x", "xfa", true, "field name old"},
	{"rewrite", flags{"uncompress": "true", "drop-xfa": "true", "drop-xmp": "true"}, "form.pdf x", "xmp", false, "field name old"},
	{"rewrite", flags{"compress": "true"}, "a.pdf x", "compressed_streams", 1, "/FlateDecode"},
	{"rewrite", flags{"flatten": "true"}, "form.pdf x", "fields", 0, "page 0"},
	{"rewrite", flags{"need-appearances": "true"}, "form.pdf x", "need_appearances", true, "/NeedAppearances true"},
	{"cat", nil, "x a.pdf b.pdf", "pages", 5, "page 90"},
	{"shuffle", nil, "x b.pdf", "inputs", 1, "page 90"},
	{"rotate", nil, "a.pdf x 2east", "rotated_pages", 1, "page 90"},
	{"background", nil, "a.pdf b.pdf x", "layer_pages", 1, "/Subtype /Form"},
	{"stamp", flags{"each-page": "true"}, "a.pdf b.pdf x", "layer_pages", 2, "/Subtype /Form"},
	{"encrypt", flags{"owner-password-file": "own.txt"}, "a.pdf x", "revision", 4, "lock own none"},
	{"encrypt", flags{"owner-password-file": "own.txt", "user-password-file": "usr.txt"}, "a.pdf x", "permissions", -3904, "lock own usr"},
	{"decrypt", flags{"password-file": "own.txt"}, "locked.pdf x", "restricted_input", false, "page 0"},
	{"decrypt", flags{"password-file": "usr.txt"}, "locked.pdf x", "restricted_input", true, "page 0"},
	{"fill-form", flags{"drop-xfa": "true"}, "form.pdf values.fdf x", "changed_fields", 1, "field name new"},
	{"fill-form", flags{"flatten": "true"}, "form.pdf values.fdf x", "fields", 1, "page 0"},
	{"generate-fdf", nil, "form.pdf x", "fields", 1, "%FDF-1.2"},
	{"export-info", nil, "form.pdf x", "bookmark_count", 1, "BookmarkTitle: Start"},
	{"export-info", flags{"entities": "true"}, "form.pdf x", "pages", 1, "InfoValue: Old"},
	{"update-info", nil, "a.pdf new.txt x", "changed_parts", 1, "info Title New"},
	{"update-info", flags{"entities": "true"}, "a.pdf new.txt x", "changed_parts", 1, "info Title New"},
	{"attach", flags{"page": "end"}, "full.pdf x new.txt", "attachments", 3, "attach new.txt fresh"},
	{"attach", flags{"relation": "Data"}, "a.pdf x new.txt", "attachments", 1, "/AFRelationship /Data"},
}

func with(f flags, name string) flags {
	f = maps.Clone(f)
	if f == nil {
		f = flags{}
	}
	f[name] = "true"
	return f
}

func TestWriters(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for name, value := range map[string]string{"JAVA_TOOL_OPTIONS": "-Dx=y", "_JAVA_OPTIONS": "-Dx=y", "JDK_JAVA_OPTIONS": "-Dx=y"} {
		t.Setenv(name, value)
	}
	for _, tc := range writers {
		t.Run(tc.verb, func(t *testing.T) {
			tool(t, "")
			t.Setenv("TMPDIR", t.TempDir())
			dir := folderOf(t)
			before := names(t, dir)
			args := strings.Fields(tc.args)
			v, data := run(t, newCall(t, tc.verb, with(tc.flags, "dry-run"), args...))
			if v.Exit != 0 || data["overwrite"] != false || data[tc.key] != tc.value || names(t, dir) != before {
				t.Fatalf("dry run: %+v %v", v, data)
			}
			v, data = run(t, newCall(t, tc.verb, tc.flags, args...))
			if v.Exit != 0 || data[tc.key] != tc.value || data["output"] != "x" {
				t.Fatalf("%+v %v", v, data)
			}
			raw := readFile(t, "x")
			info, err := os.Stat("x")
			if err != nil || info.Mode().Perm() != 0o600 || data["bytes_written"] != int64(len(raw)) || !strings.Contains(raw, tc.want+"\n") {
				t.Errorf("%v %v %q", err, data, raw)
			}
			if left := names(t, os.Getenv("TMPDIR")); left != "" || names(t, dir) != before+" x" {
				t.Errorf("files stay: %q %q", left, names(t, dir))
			}
		})
	}
}

func TestReports(t *testing.T) {
	tool(t, "")
	folderOf(t)
	for verb, want := range map[string]struct {
		file, key, text string
		value           int
	}{
		"info":        {"form.pdf", "bookmark_count", "Pages: 1. Bookmarks: 1.\nTitle: Old\n1 1 Start\n", 1},
		"fields":      {"form.pdf", "filled", "Form fields: 1.\nText name: old\n", 1},
		"annotations": {"a.pdf", "links", "Annotations: 1.\n1 Link https://example.com/\n", 1},
	} {
		var out bytes.Buffer
		call := newCall(t, verb, nil, want.file)
		call.JSON, call.Stdout = false, &out
		v, data := run(t, call)
		if v.Exit != 0 || data[want.key] != want.value || strings.ReplaceAll(out.String(), `"`, "") != want.text {
			t.Errorf("%s: %+v %v %q", verb, v, data, out.String())
		}
	}
}

func TestText(t *testing.T) {
	tool(t, "")
	dir := folderOf(t)
	for _, tc := range []struct {
		verb, args string
		flags      flags
		want       []string
	}{
		{"rewrite", "owned.pdf x", flags{"dry-run": "true"}, []string{`Would write "x". Pages: 1.`, "owner password on the input"}},
		{"fill-form", "form.pdf values.fdf x", nil, []string{`Wrote "x". Pages: 1.`, "Fields with a new value: 1."}},
		{"burst", "a.pdf " + dir + "/folder", flags{"dry-run": "true"}, []string{`Files to save in "` + dir + `/folder": 3.`, "pg_0003.pdf"}},
		{"unpack", "twin.pdf folder", nil, []string{`Files saved in "folder": 1.`, "one.txt", "did not save: 1."}},
	} {
		var out bytes.Buffer
		call := newCall(t, tc.verb, tc.flags, strings.Fields(tc.args)...)
		call.JSON, call.Stdout = false, &out
		if v, _ := run(t, call); v.Exit != 0 {
			t.Errorf("%s: %+v", tc.verb, v)
		}
		for _, want := range tc.want {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%s: %q lacks %q", tc.verb, out.String(), want)
			}
		}
	}
}

func TestFolders(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	tool(t, "")
	folderOf(t)
	for _, tc := range []struct {
		verb, input string
		flags       flags
		names, file string
		want        string
		lost        any
	}{
		{"burst", "b.pdf", flags{"pattern": "p-%02d.pdf"}, "p-01.pdf p-02.pdf", "p-02.pdf", "%PDF-1.4\npage 90\n%%EOF\n", nil},
		{"unpack", "full.pdf", nil, "one.txt two.txt", "two.txt", "second\n", 0},
		{"unpack", "a.pdf", nil, "", "", "", 0},
	} {
		dir := t.TempDir()
		v, data := run(t, newCall(t, tc.verb, with(tc.flags, "dry-run"), tc.input, dir))
		if v.Exit != 0 || names(t, dir) != "" || strings.Join(data["files"].([]string), " ") != tc.names {
			t.Errorf("dry run of %s: %+v %v", tc.verb, v, data)
		}
		v, data = run(t, newCall(t, tc.verb, tc.flags, tc.input, dir))
		if v.Exit != 0 || names(t, dir) != tc.names || data["lost_files"] != tc.lost {
			t.Errorf("%s: %+v %v %s", tc.verb, v, data, names(t, dir))
		}
		if tc.file == "" {
			continue
		}
		if info, err := os.Stat(dir + "/" + tc.file); err != nil || info.Mode().Perm() != 0o600 || readFile(t, dir+"/"+tc.file) != tc.want {
			t.Errorf("%s: %v %v", tc.file, err, info)
		}
	}
}

func TestPaths(t *testing.T) {
	tool(t, "")
	folderOf(t)
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ input, output, file string }{
		{"-a.pdf", "-x", "-x"},
		{"-", "output", "output"},
		{"A=b", "PROMPT", "PROMPT"},
		{"link/../a.pdf", "link/../y", "real/y"},
	} {
		writeFile(t, tc.input, documents["a.pdf"])
		for _, dry := range []string{"true", "false"} {
			if v, _ := run(t, newCall(t, "rewrite", flags{"dry-run": dry}, tc.input, tc.output)); v.Exit != 0 {
				t.Errorf("%s, dry run %s: %+v", tc.output, dry, v)
			}
			if _, err := os.Stat(tc.file); (err == nil) != (dry == "false") {
				t.Errorf("%s, dry run %s: %v", tc.file, dry, err)
			}
		}
	}
}
