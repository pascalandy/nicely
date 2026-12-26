package exiftool

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/exiftool/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// TestStripArguments proves what each strip removes, and what it copies back.
func TestStripArguments(t *testing.T) {
	const kept = "-tagsFromFile @ -ColorSpaceTags -Orientation"
	for _, tc := range []struct {
		name   string
		flags  map[string]string
		lists  map[string][]string
		want   string
		absent string
	}{
		{"default", nil, nil, "-all= " + kept, ""},
		{"everything", flags("everything", "true"), nil, "-all=", "-tagsFromFile"},
		{"everything but one", flags("everything", "true"), list("keep", "Artist"), "-all= -tagsFromFile @ -All:Artist", "-Orientation"},
		{"GPS", nil, list("group", "gps"), "-gps:all= -*GPS*= -*LocationInformation*=", "-tagsFromFile"},
		{"XMP", nil, list("group", "XMP"), "-XMP:all=", "GPS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			log := filepath.Join(dir, "log")
			installFake(t, `echo "$*" > '`+log+`'; echo new > "$out"; echo "    1 image files created"`)
			photo := write(t, filepath.Join(dir, "photo.jpg"), "photo")
			got := verdict(t, provider.Call{Path: "exiftool strip", Args: []string{photo, filepath.Join(dir, "out.jpg")}, Flags: tc.flags, Lists: tc.lists, JSON: true, Printer: testPrinter(t)})
			words, err := os.ReadFile(log)
			if got.Lead != "" || err != nil || !strings.Contains(string(words), " "+tc.want+" -o ") || tc.absent != "" && strings.Contains(string(words), tc.absent) {
				t.Fatalf("got %+v %q %v", got, words, err)
			}
		})
	}
}

// TestPositionLeft refuses a result that still holds a position, unless the caller keeps one.
func TestPositionLeft(t *testing.T) {
	installFake(t, `echo new > "$out"; echo "    1 image files created"`)
	for _, tc := range []struct {
		name, left string
		lists      map[string][]string
		want       contract.Code
	}{
		{"track in the data", `,"Track3:GPSLatitude":45`, nil, client.CodePositionLeft},
		{"group GPS", `,"XMP-exif:GPSLatitude":45`, list("group", "GPS"), client.CodePositionLeft},
		{"only a summary", `,"Composite:GPSPosition":"45, 73"`, nil, ""},
		{"another group", `,"GPS:GPSLatitude":45`, list("group", "XMP"), ""},
		{"kept by the caller", `,"GPS:GPSLatitude":45`, list("keep", "GPS:All"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("FAKE_POSITION", tc.left)
			dir := t.TempDir()
			photo, out := write(t, filepath.Join(dir, "photo.jpg"), "photo"), filepath.Join(dir, "out.jpg")
			for _, dry := range []string{"true", "false"} {
				got := verdict(t, provider.Call{Path: "exiftool strip", Args: []string{photo, out}, Flags: flags("dry-run", dry), Lists: tc.lists, JSON: true, Printer: testPrinter(t)})
				if _, err := os.Lstat(out); got.Lead != tc.want || (err == nil) != (tc.want == "" && dry == "false") {
					t.Fatalf("dry run %s: got %+v, published %v", dry, got, err == nil)
				}
			}
		})
	}
}

// TestDamagedInput refuses a cut file that ExifTool copies without a word.
func TestDamagedInput(t *testing.T) {
	installFake(t, `echo new > "$out"; echo "    1 image files created"`)
	for warning, want := range map[string]contract.Code{
		"Warning: JPEG format error": client.CodeInvalidFile,
		"Warning: [minor] Odd offset for IFD0 tag\nWarning: JPEG format error": client.CodeInvalidFile,
		"Warning: Corrupted PNG image":                                         client.CodeInvalidFile,
		"Warning: Truncated 'mdat' data (missing 22643 bytes)":                 client.CodeInvalidFile,
		"Warning: IFD0:StripOffsets+StripByteCounts runs past end of file":     client.CodeInvalidFile,
		"Warning: Invalid xref table":                                          client.CodeInvalidFile,
		"Warning: Invalid PNG chunk size":                                      client.CodeInvalidFile,
		"Warning: Bad CRC for IDAT chunk":                                      client.CodeInvalidFile,
		"Warning: Incorrect RIFF chunk size 36 vs. 10008":                      client.CodeInvalidFile,
		"Warning: Invalid atom size":                                           client.CodeInvalidFile,
		"Warning: [minor] Skipped unknown 64 bytes after JPEG DQT segment":     client.CodeInvalidFile,
		"Warning: [minor] Skipped unknown 2 bytes after JPEG APP1 segment":     "",
		"Warning: Bad IFD0 directory":                                          client.CodeInvalidFile,
		"Warning: [minor] Possibly truncated MakerNotes":                       "",
		"Warning: Missing required JPEG ExifIFD tag 0xa002":                    "",
	} {
		t.Setenv("FAKE_WARNING", warning)
		dir := t.TempDir()
		photo := write(t, filepath.Join(dir, "photo.jpg"), "photo")
		// Each command that reads a photo in order to write refuses the same damage.
		write(t, photo+"_original", "old")
		other := write(t, filepath.Join(dir, "other.jpg"), "other")
		for path, call := range map[string]provider.Call{
			"set":     {Args: []string{photo, filepath.Join(dir, "set.jpg")}, Lists: list("assign", "Artist=Ada")},
			"copy":    {Args: []string{photo, other, filepath.Join(dir, "copy.jpg")}},
			"rename":  {Args: []string{photo, dir}},
			"restore": {Args: []string{photo, filepath.Join(dir, "restore.jpg")}},
			"sidecar": {Args: []string{photo, filepath.Join(dir, "side.xmp")}},
		} {
			call.Path, call.JSON, call.Printer = "exiftool "+path, true, testPrinter(t)
			if got := verdict(t, call); (want != "" || path == "set") && got.Lead != want {
				t.Errorf("%s, %q: got %+v, want %q", path, warning, got, want)
			}
		}
	}
}

// TestRenameWithoutDate tells a cut photo from a complete one that holds no date.
func TestRenameWithoutDate(t *testing.T) {
	installFake(t, "exit 0")
	for warning, want := range map[string]contract.Code{"Warning: JPEG format error": client.CodeInvalidFile, "": client.CodeTagNotFound} {
		t.Setenv("FAKE_WARNING", warning)
		dir := t.TempDir()
		photo := write(t, filepath.Join(dir, "photo.jpg"), "photo")
		call := provider.Call{Path: "exiftool rename", Args: []string{photo, dir}, Printer: testPrinter(t)}
		refuses(t, call, contract.Verdict{Lead: want, Exit: contract.ExitUsage}, dir)
	}
}

// TestSameImageOfAnotherType accepts the type that a first write of tags gives.
func TestSameImageOfAnotherType(t *testing.T) {
	for kind, minor := range map[string]bool{"WEBP (lossless)": false, "JXL Codestream": true} {
		dir := t.TempDir()
		log := filepath.Join(dir, "log")
		t.Setenv("FAKE_KIND", kind)
		installFake(t, `echo "$*" > '`+log+`'; echo new > "$out"; echo "    1 image files created"`)
		photo := write(t, filepath.Join(dir, "photo.x"), "photo")
		got := verdict(t, provider.Call{Path: "exiftool set", Args: []string{photo, filepath.Join(dir, "out.x")}, Lists: list("assign", "Artist=Ada"), JSON: true, Printer: testPrinter(t)})
		if words, err := os.ReadFile(log); got.Lead != "" || err != nil || strings.Contains(string(words), " -m ") != minor {
			t.Errorf("%s: got %+v %q %v", kind, got, words, err)
		}
	}
}

// TestRenamedFile refuses a date that gives a hidden name.
func TestRenamedFile(t *testing.T) {
	dir := t.TempDir()
	photo := write(t, filepath.Join(dir, "photo.jpg"), "photo")
	installFake(t, "echo .2024")
	got := verdict(t, provider.Call{Path: "exiftool rename", Args: []string{photo, dir}, Flags: flags("name-format", ".%Y"), JSON: true, Printer: testPrinter(t)})
	if entries, err := os.ReadDir(dir); got.Lead != contract.UsageInvalid || err != nil || len(entries) != 1 {
		t.Fatalf("got %+v %v", got, entries)
	}
}

func TestFormatOf(t *testing.T) {
	for path, want := range map[string][2]string{
		"a.json": {"json", "json"}, "a.CSV": {"csv", "csv"}, "a.b/out": {"csv", "json"}, "a.jpg": {"csv", "json"},
		"a.xml": {"xml", "json"}, "a.tab": {"tab", "json"}, "a.tsv": {"tab", "json"}, "a.txt": {"text", "json"}, "a.text": {"text", "json"},
	} {
		if got := [2]string{formatOf(path, exportFormats, "csv"), formatOf(path, importFormats, "json")}; got != want {
			t.Errorf("%s: got %v, want %v", path, got, want)
		}
	}
}
