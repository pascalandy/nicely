package exiftool

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/exiftool/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// refuses checks both modes of a command that writes, and the only mode of one that reads.
func refuses(t *testing.T, call provider.Call, want contract.Verdict, dir string) {
	t.Helper()
	switch strings.TrimPrefix(call.Path, "exiftool ") {
	case "read", "format", "compare", "list":
		if got := verdict(t, call); got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	default:
		providertest.Refuses(t, Provider, call, want, dir)
	}
}

func TestRefusalsInBothModes(t *testing.T) {
	installFake(t, "exit 9")
	dir := t.TempDir()
	photo := write(t, filepath.Join(dir, "photo.jpg"), "photo")
	kept := write(t, filepath.Join(dir, "kept.jpg"), "kept")
	link := filepath.Join(dir, "link.jpg")
	if err := os.Symlink(photo, link); err != nil {
		t.Fatal(err)
	}
	stolen := write(t, filepath.Join(dir, "stolen.json"), `[{"SourceFile":"*","HardLink":"x"}]`)
	other := write(t, filepath.Join(dir, "other.json"), `[{"SourceFile":"elsewhere.jpg","Artist":"Ada"}]`)
	out := filepath.Join(dir, "out.jpg")
	use := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	own := func(code contract.Code) contract.Verdict {
		return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
	}
	artist := list("assign", "Artist=Ada")
	for _, tc := range []struct {
		name, path string
		args       []string
		flags      map[string]string
		lists      map[string][]string
		want       contract.Verdict
	}{
		{"missing input", "set", []string{filepath.Join(dir, "no.jpg"), out}, nil, artist, own(client.CodeFileNotFound)},
		{"missing parent then dots", "set", []string{dir + "/no/../photo.jpg", out}, nil, artist, own(client.CodeFileNotFound)},
		{"folder input", "read", []string{dir}, nil, nil, use},
		{"occupied output", "set", []string{photo, kept}, nil, artist, own(contract.ConfirmationRequired)},
		{"output is the input", "set", []string{photo, photo}, flags("force", "true"), artist, use},
		{"output links to the input", "set", []string{photo, link}, flags("force", "true"), artist, use},
		{"other extension", "set", []string{photo, filepath.Join(dir, "out.png")}, nil, artist, use},
		{"no assignment", "set", []string{photo, out}, nil, nil, use},
		{"no equal sign", "set", []string{photo, out}, nil, list("assign", "Artist"), use},
		{"option as a tag", "set", []string{photo, out}, nil, list("assign", "json=x"), own(client.CodeTagInvalid)},
		{"file name", "set", []string{photo, out}, nil, list("assign", "System:FileName#=/tmp/x"), own(client.CodeTagInvalid)},
		{"wildcard write", "set", []string{photo, out}, nil, list("assign", "File*=x"), own(client.CodeTagInvalid)},
		{"append operator", "set", []string{photo, out}, nil, list("assign", "Keywords+=x"), own(client.CodeTagInvalid)},
		{"redirected tag", "copy", []string{kept, photo, out}, nil, list("tag", "Artist>FileName"), own(client.CodeTagInvalid)},
		{"option after a tag", "read", []string{photo}, nil, list("tag", "progress:x"), own(client.CodeTagInvalid)},
		{"strip group", "strip", []string{photo, out}, nil, list("group", "EXIF:all=x"), use},
		{"shift", "shift", []string{photo, out}, flags("by", "tomorrow"), nil, use},
		{"offset", "geotag", []string{photo, kept, out}, flags("utc-offset", "EST"), nil, use},
		{"sync", "geotag", []string{photo, kept, out}, flags("sync", "x"), nil, use},
		{"table reaches the file system", "import", []string{photo, stolen, out}, nil, nil, own(client.CodeTagInvalid)},
		{"table without the file", "import", []string{photo, other, out}, nil, nil, own(client.CodeImportInvalid)},
		{"table is no JSON", "import", []string{photo, kept, out}, nil, nil, own(client.CodeImportInvalid)},
		{"sidecar of a missing file", "sidecar", []string{filepath.Join(dir, "no.jpg"), filepath.Join(dir, "no.xmp")}, nil, nil, own(client.CodeFileNotFound)},
		{"sidecar of a folder", "sidecar", []string{dir, filepath.Join(dir, "no.xmp")}, nil, nil, use},
		{"sidecar extension", "sidecar", []string{photo, out}, nil, nil, use},
		{"create without tags", "create", []string{filepath.Join(dir, "new.xmp")}, nil, nil, use},
		{"name with a slash", "rename", []string{photo, dir}, flags("name-format", "%Y/%m"), nil, use},
		{"name without a code", "rename", []string{photo, dir}, flags("name-format", "photo"), nil, use},
		{"no backup", "restore", []string{photo, out}, nil, nil, own(client.CodeFileNotFound)},
		{"extension without recurse", "export", []string{photo}, flags("output", out), list("extension", "jpg"), use},
		{"ambiguous export output", "export", []string{photo}, flags("output", photo, "force", "true"), nil, use},
		{"several tags", "extract", []string{photo, "EXIF:All", out}, nil, nil, own(client.CodeTagInvalid)},
		{"code in a template", "format", []string{"${Artist;`id`}", photo}, nil, nil, use},
		{"same files", "compare", []string{photo, link}, nil, nil, use},
		{"group of the wrong kind", "list", nil, flags("kind", "languages", "group", "XMP"), nil, use},
		{"family of the wrong kind", "list", nil, flags("family", "2"), nil, use},
		{"family below 0", "list", nil, flags("kind", "groups", "family", "/"), nil, use},
		{"family over 8", "list", nil, flags("kind", "groups", "family", "9"), nil, use},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call := provider.Call{Path: "exiftool " + tc.path, Args: tc.args, Flags: tc.flags, Lists: tc.lists, Printer: testPrinter(t)}
			refuses(t, call, tc.want, dir)
		})
	}
	t.Run("PDF strip", func(t *testing.T) {
		t.Setenv("FAKE_KIND", "PDF")
		call := provider.Call{Path: "exiftool strip", Args: []string{photo, out}, Printer: testPrinter(t)}
		refuses(t, call, own(client.CodeUnsupportedFormat), dir)
	})
}

func TestMissingProgramInBothModes(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	photo := write(t, filepath.Join(dir, "photo.jpg"), "photo")
	for path, args := range map[string][]string{
		"read": {photo}, "strip": {photo, filepath.Join(dir, "out.jpg")}, "list": nil,
		"rename": {photo, dir}, "sidecar": {photo, filepath.Join(dir, "out.xmp")}, "database": {filepath.Join(dir, "out.xml")}, "dump": {photo, filepath.Join(dir, "out.html")},
	} {
		call := provider.Call{Path: "exiftool " + path, Args: args, Printer: testPrinter(t)}
		refuses(t, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	}
}
