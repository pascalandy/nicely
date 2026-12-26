package kepubify

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/kepubify/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestConvert(t *testing.T) {
	tool(t, "")
	t.Setenv("TMPDIR", t.TempDir())
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	source := t.TempDir()
	input := book(t, filepath.Join(source, "a.epub"))
	kepub := edited(t, "testdata/plain.real", filepath.Join(source, "k.kepub.epub"), nil)
	for _, tc := range []struct {
		input, want string
		flags       flags
		lists       lists
		data        fields
	}{
		{input, "plain", nil, nil, fields{"documents": 3, "kobo_spans": 6, "typographic_marks": 0, "css_documents": 0, "title_page_added": true, "reprocessed": false}},
		{input, "smart", flags{"smarten-punctuation": "true"}, nil, fields{"typographic_marks": 5}},
		{input, "css", nil, lists{"css": {"p{color:red}"}}, fields{"css_documents": 3, "hyphenation_on": false}},
		{input, "on", flags{"hyphenation": "on"}, nil, fields{"hyphenation_on": true, "hyphenation_off": false}},
		{input, "off", flags{"hyphenation": "off"}, nil, fields{"hyphenation_on": false, "hyphenation_off": true}},
		{input, "replace", nil, lists{"replace": {"river|stream", "stream|brook"}}, fields{"replacements": 4, "kobo_spans": 6, "title_page_added": true}},
		{kepub, "redo", flags{"reprocess-kepub": "true"}, lists{"css": {"p{color:red}"}}, fields{"reprocessed": true, "documents": 4, "css_documents": 4, "title_page_added": false}},
	} {
		dir := t.TempDir()
		output, dry := filepath.Join(dir, "x.kepub.epub"), flags{"dry-run": "true"}
		for name, value := range tc.flags {
			dry[name] = value
		}
		check := func(mode string, v contract.Verdict, data fields) {
			for key, value := range tc.data {
				if v.Exit != 0 || data[key] != value {
					t.Errorf("%s of %s: %s: %+v %v", mode, tc.want, key, v, data)
				}
			}
		}
		v, data := run(t, newCall(t, dry, tc.lists, tc.input, output))
		check("dry run", v, data)
		if data["overwrite"] != false || names(t, dir) != "" {
			t.Errorf("dry run of %s left %q", tc.want, names(t, dir))
		}
		v, data = run(t, newCall(t, tc.flags, tc.lists, tc.input, output))
		check("run", v, data)
		got, _ := os.ReadFile(output)
		want, err := os.ReadFile("testdata/" + tc.want + ".real")
		if err != nil || !bytes.Equal(got, want) || data["bytes_written"] != int64(len(want)) {
			t.Fatalf("%s: %+v %v", tc.want, v, data)
		}
		if info, err := os.Stat(output); err != nil || info.Mode().Perm() != 0o600 || names(t, dir) != "x.kepub.epub" {
			t.Errorf("%s: wrong mode or leftover files: %s", tc.want, names(t, dir))
		}
	}
	if left := names(t, os.Getenv("TMPDIR")); left != "" {
		t.Errorf("a dry run left %s", left)
	}
}

func TestPaths(t *testing.T) {
	tool(t, "")
	raw, err := os.ReadFile("testdata/book.epub")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	for _, dir := range []string{"-in", "real/deep"} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ input, output, file string }{
		{"-in/a.epub", "-x.kepub.epub", "-x.kepub.epub"},
		{"-b.zip", "-in/$(x) y.kepub", "-in/$(x) y.kepub"},
		{"link/../c.epub", "link/../z.kepub.epub", "real/z.kepub.epub"},
	} {
		writeFile(t, tc.input, string(raw))
		if v, _ := run(t, newCall(t, flags{"dry-run": "true"}, nil, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("dry run of %s: %+v", tc.output, v)
		}
		if _, err := os.Stat(tc.file); err == nil {
			t.Errorf("the dry run wrote %s", tc.file)
		}
		if v, _ := run(t, newCall(t, nil, nil, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("%s: %+v", tc.output, v)
		}
		if _, err := os.Stat(tc.file); err != nil {
			t.Error(err)
		}
	}
	missing := newCall(t, nil, nil, "-in/a.epub", "none/../z.kepub.epub")
	providertest.Refuses(t, Provider, missing, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, "real")
}

// TestMissingChapter converts a book that already lacks a chapter, and says so.
func TestMissingChapter(t *testing.T) {
	dir := t.TempDir()
	lost := edits{"OEBPS/two.xhtml": gone}
	input := edited(t, "testdata/book.epub", filepath.Join(dir, "a.epub"), lost)
	made := edited(t, "testdata/plain.real", filepath.Join(t.TempDir(), "made"), lost)
	tool(t, `DATA='`+filepath.Dir(made)+`'; name=made; /bin/cp "$DATA/made" "$DATA/made.real"`)
	var stdout bytes.Buffer
	call := newCall(t, nil, nil, input, filepath.Join(dir, "x.kepub.epub"))
	v, data := run(t, call)
	if v.Exit != 0 || data["missing_documents"] != 1 || data["documents"] != 2 {
		t.Errorf("%+v %v", v, data)
	}
	call = newCall(t, flags{"dry-run": "true"}, nil, input, filepath.Join(dir, "y.kepub.epub"))
	call.JSON, call.Stdout = false, &stdout
	if v, _ := run(t, call); v.Exit != 0 || !strings.Contains(stdout.String(), "does not hold: 1.") {
		t.Errorf("%+v %q", v, stdout.String())
	}
}

func TestCompetingWriter(t *testing.T) {
	dir := t.TempDir()
	input, output := book(t, filepath.Join(t.TempDir(), "a.epub")), filepath.Join(dir, "x.kepub.epub")
	tool(t, `echo other > '`+output+`.new'; /bin/mv -f '`+output+`.new' '`+output+`'`)
	if v, _ := run(t, newCall(t, nil, nil, input, output)); v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
		t.Errorf("new output: %+v", v)
	}
	if v, _ := run(t, newCall(t, flags{"force": "true"}, nil, input, output)); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Errorf("replaced output: %+v", v)
	}
	if raw, _ := os.ReadFile(output); string(raw) != "other\n" || names(t, dir) != "x.kepub.epub" {
		t.Errorf("the other writer lost its file: %q", raw)
	}
	// This writer keeps the file, and changes only its text.
	tool(t, `echo more >> '`+output+`'`)
	if v, _ := run(t, newCall(t, flags{"force": "true", "dry-run": "true"}, nil, input, output)); v.Exit != 0 {
		t.Errorf("a dry run saves nothing, so it has no conflict: %+v", v)
	}
	if v, _ := run(t, newCall(t, flags{"force": "true"}, nil, input, output)); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Errorf("output changed in place: %+v", v)
	}
	if raw, _ := os.ReadFile(output); string(raw) != "other\nmore\nmore\n" || names(t, dir) != "x.kepub.epub" {
		t.Errorf("the other writer lost its text: %q", raw)
	}
	tool(t, "")
	if v, data := run(t, newCall(t, flags{"force": "true"}, nil, input, output)); v.Exit != 0 || data["documents"] != 3 {
		t.Errorf("replacement: %+v", v)
	}
}

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		signal os.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		dir, marker := t.TempDir(), filepath.Join(t.TempDir(), "started")
		output := writeFile(t, filepath.Join(dir, "x.kepub.epub"), "old")
		tool(t, `: > '`+marker+`'; exec /bin/sleep 60`)
		call := newCall(t, flags{"force": "true"}, nil, book(t, filepath.Join(dir, "a.epub")), output)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return convert(ctx, call)
		})
	}
}
