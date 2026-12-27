package exiftool

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/exiftool/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// TestToolResults maps what the tool reports in a run, also when it exits 0.
func TestToolResults(t *testing.T) {
	const created = `echo "    1 image files created"; `
	for _, tc := range []struct {
		name, script, path string
		want               contract.Code
		exit               int
	}{
		{"success", `echo new > "$out"; ` + created, "set", "", 0},
		{"unchanged copy", `echo new > "$out"; echo "    1 image files copied"`, "set", client.CodeNoChange, 2},
		{"unchanged strip", `echo new > "$out"; echo "    1 image files copied"`, "strip", "", 0},
		{"ignored tag on exit 0", `echo new > "$out"; ` + created + `echo "Warning: Tag 'Nope' is not defined" >&2`, "set", client.CodeTagInvalid, 2},
		{"warning about the file", `echo new > "$out"; ` + created + `echo "Warning: Bad IFD1 - /tmp/x/in.jpg" >&2`, "set", "", 0},
		{"no file on exit 0", created, "set", contract.Runtime, 1},
		{"no count on exit 0", `echo new > "$out"`, "set", contract.Runtime, 1},
		{"damaged file", `echo "Error: Corrupted JPEG image - x" >&2; exit 1`, "set", client.CodeInvalidFile, 2},
		{"damaged file in a warning", `echo "Warning: Corrupted PNG image - /tmp/x/in.jpg" >&2; echo "Error: Error writing output file - x" >&2; exit 1`, "set", client.CodeInvalidFile, 2},
		{"read-only format", `echo "Can't write TXT files" >&2; exit 1`, "set", client.CodeUnsupportedFormat, 2},
		{"unreadable file", `echo "Error: Error opening file - x" >&2; exit 1`, "set", client.CodePermissionDenied, 2},
		{"unknown failure", `echo boom >&2; exit 75`, "set", contract.Runtime, 1},
		{"time outside the track", `echo new > "$out"; echo "    1 image files copied"; echo "Warning: Time is too far beyond track in File:Geotime (ValueConvInv)" >&2`, "geotag", client.CodeTrackInvalid, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installFake(t, tc.script)
			dir := t.TempDir()
			photo, out := write(t, filepath.Join(dir, "-photo %d.jpg"), "photo"), filepath.Join(dir, "out.jpg")
			args, lists := []string{photo, out}, map[string][]string(nil)
			switch tc.path {
			case "set":
				lists = list("assign", "Artist=Ada")
			case "geotag":
				args = []string{photo, write(t, filepath.Join(dir, "[walk].gpx"), "track"), out}
			}
			call := provider.Call{Path: "exiftool " + tc.path, Args: args, Lists: lists, JSON: true, Printer: testPrinter(t)}
			// A dry run answers like the run, and leaves no output.
			call.Flags = flags("dry-run", "true")
			if got := verdict(t, call); got.Lead != tc.want || int(got.Exit) != tc.exit {
				t.Fatalf("dry run: got %+v, want %s with exit %d", got, tc.want, tc.exit)
			}
			if _, err := os.Lstat(out); err == nil {
				t.Fatal("a dry run wrote the output")
			}
			call.Flags = nil
			got := verdict(t, call)
			if got.Lead != tc.want || int(got.Exit) != tc.exit {
				t.Fatalf("got %+v, want %s with exit %d", got, tc.want, tc.exit)
			}
			if _, err := os.Lstat(out); (err == nil) != (tc.exit == 0) {
				t.Fatalf("published: %v", err == nil)
			}
			entries, err := os.ReadDir(dir)
			if data, readErr := os.ReadFile(photo); err != nil || readErr != nil || string(data) != "photo" || len(entries) > 3 {
				t.Fatalf("changed input or left files: %v", entries)
			}
		})
	}
}

func TestReadsRefuseDrift(t *testing.T) {
	photo := write(t, filepath.Join(t.TempDir(), "photo.jpg"), "photo")
	other := write(t, filepath.Join(t.TempDir(), "other.jpg"), "other")
	for _, tc := range []struct {
		name, script, path string
		args               []string
		want               contract.Code
	}{
		{"read", `echo '[{"SourceFile":"photo.jpg","IFD0:Artist":"Ada"}]'`, "read", []string{photo}, ""},
		{"read truncated JSON", `echo '[{"SourceFile":'`, "read", []string{photo}, contract.Runtime},
		{"read without a source", `echo '[{"A:B":1}]'`, "read", []string{photo}, contract.Runtime},
		{"read empty file", `echo '[{"SourceFile":"p","ExifTool:Error":"File is empty"}]'; exit 1`, "read", []string{photo}, client.CodeInvalidFile},
		{"format without the tag", `exit 0`, "format", []string{"$Artist", photo}, client.CodeTagNotFound},
		{"compare drift", `case "$*" in *-diff*) echo surprise;; *) echo '[]';; esac`, "compare", []string{photo, other}, contract.Runtime},
		{"compare equal", `case "$*" in *-diff*) printf '======== diff < a > b\n(no metadata differences)\n';; *) echo '[]';; esac`, "compare", []string{photo, other}, ""},
		{"list drift", `echo surprise`, "list", nil, contract.Runtime},
		{"list nothing", `printf 'Available X tags:\n  [empty list]\n'`, "list", nil, client.CodeTagNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installFake(t, tc.script)
			got := verdict(t, provider.Call{Path: "exiftool " + tc.path, Args: tc.args, JSON: true, Printer: testPrinter(t)})
			if got.Lead != tc.want {
				t.Fatalf("got %+v, want %q", got, tc.want)
			}
		})
	}
}

func TestTruncatedReportsAreNotPublished(t *testing.T) {
	photo := write(t, filepath.Join(t.TempDir(), "photo.jpg"), "photo")
	for format, text := range map[string]string{"json": `[{"a":`, "xml": "<a><b>", "html": "<table><tr>", "php": "Array(", "csv": "SourceFile,A"} {
		installFake(t, "printf '%s' '"+text+"'")
		out := filepath.Join(t.TempDir(), "out")
		got := verdict(t, provider.Call{Path: "exiftool export", Args: []string{photo}, Flags: flags("format", format, "output", out), JSON: true, Printer: testPrinter(t)})
		if _, err := os.Lstat(out); got.Lead != contract.Runtime || err == nil {
			t.Fatalf("%s: got %+v", format, got)
		}
	}
}

func TestOutputConflict(t *testing.T) {
	dir := t.TempDir()
	photo, out := write(t, filepath.Join(dir, "photo.jpg"), "photo"), write(t, filepath.Join(dir, "out.jpg"), "old")
	installFake(t, `echo new > "$out"; /bin/rm "`+out+`"; echo other > "`+out+`.new"; /bin/mv "`+out+`.new" "`+out+`"; echo "    1 image files created"`)
	got := verdict(t, provider.Call{Path: "exiftool set", Args: []string{photo, out}, Flags: flags("force", "true"), Lists: list("assign", "Artist=Ada"), JSON: true, Printer: testPrinter(t)})
	if data, err := os.ReadFile(out); got.Lead != client.CodeOutputConflict || got.Exit != contract.ExitRuntime || err != nil || string(data) != "other\n" {
		t.Fatalf("got %+v %q", got, data)
	}
}

// TestEarlyChange lets another program write the output while ExifTool still reads the input.
func TestEarlyChange(t *testing.T) {
	for path, words := range map[string][]string{
		"set": {"photo.jpg", "out.jpg"}, "strip": {"photo.jpg", "out.jpg"}, "copy": {"other.jpg", "photo.jpg", "out.jpg"}, "restore": {"photo.jpg", "out.jpg"},
		"rename": {"photo.jpg", "."}, "sidecar": {"photo.jpg", "out.xmp"}, "extract": {"photo.jpg", "ThumbnailImage", "out.jpg"},
	} {
		t.Run(path, func(t *testing.T) {
			t.Chdir(t.TempDir())
			for _, name := range []string{"photo.jpg", "photo.jpg_original", "other.jpg", "out.jpg", "out.xmp"} {
				write(t, name, "old")
			}
			target := words[len(words)-1]
			if path == "rename" {
				target = "out.jpg"
			}
			t.Setenv("FAKE_LATE", target)
			if path == "sidecar" {
				t.Setenv("FAKE_KIND", "XMP")
			}
			installFake(t, `for w in "$@"; do case "$w" in -FileName=*) printf old > "${w#-FileName=}"; exit 0;; esac; done; case "$*" in *-j*) echo '[{"SourceFile":"x","IFD1:ThumbnailImage":"(Binary)"}]';; *-p*) echo out;; *) [ -z "$out" ] || echo new > "$out"; echo "    1 image files created";; esac`)
			got := verdict(t, provider.Call{Path: "exiftool " + path, Args: words, Flags: flags("force", "true"), Lists: map[string][]string{"assign": {"Artist=Ada"}}, JSON: true, Printer: testPrinter(t)})
			if data, err := os.ReadFile(target); got.Lead != client.CodeOutputConflict || err != nil || string(data) != "late\n" {
				t.Fatalf("got %+v %q %v", got, data, err)
			}
		})
	}
}

func TestReadEmptySearch(t *testing.T) {
	dir := t.TempDir()
	installFake(t, "echo '[]'")
	c := provider.Call{Path: "exiftool read", Args: []string{dir}, Flags: flags("recurse", "true"), JSON: true, Printer: testPrinter(t)}
	if got := verdict(t, c); got.Exit != 0 {
		t.Fatalf("empty folder: %+v", got)
	}
}
