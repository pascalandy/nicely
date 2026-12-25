package libheif

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestOutputs(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	input := writeFile(t, filepath.Join(t.TempDir(), "a.heic"), "x")
	if err := os.Chmod(input, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ verb, script, output, want, from string }{
		{"convert", "", "x.jpeg", "x.jpeg", "image.jpg"},
		{"convert", "", "x.PNG", "x.PNG", "image.png"},
		{"convert", "", "x.tiff", "x.tiff", "image.tif"},
		{"convert", "", "x.webp", "x.webp", "image.webp"},
		{"convert", "", "x.y4m", "x.y4m", "image.y4m"},
		{"convert", two, "x.b.png", "x.b-1.png x.b-2.png", "image.png"},
		{"frames", two, "x.png", "x-1.png x-2.png", "image.png"},
		{"tiles", two, "x.png", "x-1.png x-2.png", "image.png"},
		{"auxiliary", depth, "x.png", "x-depth.png", "image.png"},
		{"exif", meta, "x", "x", "image.exif"},
		{"exif", `put image-10.exif; put image-9.exif`, "x.e", "x-10.e x-9.e", "image.exif"},
		{"xmp", meta, "x.xmp", "x.xmp", "image.xmp"},
		{"item", meta, "x.txt", "x.txt", ""},
	} {
		tool(t, tc.script)
		dir := t.TempDir()
		output, count := filepath.Join(dir, tc.output), len(strings.Fields(tc.want))
		v, data := run(t, newCall(t, tc.verb, flags{"dry-run": "true"}, input, output))
		if v.Exit != 0 || data["overwrite"] != false || data["files"] != count || names(t, dir) != "" {
			t.Errorf("dry run of %s: %+v %v", tc.want, v, data)
		}
		v, data = run(t, newCall(t, tc.verb, nil, input, output))
		if v.Exit != 0 || data["files"] != count || names(t, dir) != tc.want {
			t.Fatalf("%s: %+v %v, left %s", tc.want, v, data, names(t, dir))
		}
		want := []byte("data\n")
		if tc.from != "" {
			want, _ = os.ReadFile("client/testdata/" + tc.from)
		}
		for name := range strings.FieldsSeq(tc.want) {
			got, err := os.ReadFile(filepath.Join(dir, name))
			info, statErr := os.Stat(filepath.Join(dir, name))
			if err != nil || statErr != nil || !bytes.Equal(got, want) || len(want) == 0 || info.Mode().Perm() != 0o600 {
				t.Errorf("%s: wrong content or mode", name)
			}
		}
		if data["bytes_written"] != int64(count*len(want)) {
			t.Errorf("%s: %v", tc.want, data)
		}
		if strings.HasPrefix(tc.from, "image.") && tc.verb != "exif" && tc.verb != "xmp" && (data["width"] != 64 || data["height"] != 48) {
			t.Errorf("%s: %v", tc.want, data)
		}
	}
	if left := names(t, os.Getenv("TMPDIR")); left != "" {
		t.Errorf("a private folder stays: %s", left)
	}
}

func TestOptionsReachTheTool(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.heic"), "x")
	for _, tc := range []struct {
		verb, output, want string
		flags              flags
	}{
		{"convert", "x.jpg", "--quality=80 --decoder=aom --chroma-upsampling=nn --transparency-composition-mode=white -- ", flags{"quality": "80", "decoder": "aom", "chroma-upsampling": "nn", "background": "white"}},
		{"convert", "x.webp", "--quality=100 -- ", flags{"quality": "100"}},
		{"convert", "x.png", "--png-compression-level=9 -- ", flags{"png-compression-level": "9"}},
		{"frames", "f.png", "--sequence --ignore-editlist -- ", nil},
		{"tiles", "t.png", "--tiles -- ", nil},
	} {
		tool(t, `case "$all" in '`+tc.want+`'*) ;; *) exit 8;; esac`)
		if v, _ := run(t, newCall(t, tc.verb, tc.flags, input, dir+"/"+tc.output)); v.Exit != 0 {
			t.Errorf("%s: %+v", tc.want, v)
		}
	}
}

func TestPaths(t *testing.T) {
	tool(t, `[ -f "$in" ] || exit 8`+"\n"+meta)
	t.Chdir(t.TempDir())
	for _, dir := range []string{"-in", "real/deep"} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ verb, input, output, file string }{
		{"convert", "-in/a.heic", "-x.png", "-x.png"},
		{"convert", "link/../a.heic", "link/../y.png", "real/y.png"},
		{"item", "link/../a.heic", "link/../z", "real/z"},
		{"item", "-a.heic", "a b", "a b"},
	} {
		writeFile(t, tc.input, "x")
		if v, _ := run(t, newCall(t, tc.verb, flags{"dry-run": "true"}, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("dry run of %s: %+v", tc.output, v)
		}
		if _, err := os.Stat(tc.file); err == nil {
			t.Errorf("the dry run wrote %s", tc.file)
		}
		if v, _ := run(t, newCall(t, tc.verb, nil, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("%s: %+v", tc.output, v)
		}
		if _, err := os.Stat(tc.file); err != nil {
			t.Error(err)
		}
	}
	missing := newCall(t, "convert", nil, "-a.heic", "none/../z.png")
	providertest.Refuses(t, Provider, missing, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, "real")
}

// TestForce replaces a file, keeps the mode of the old one, and leaves the unnumbered neighbor alone.
func TestForce(t *testing.T) {
	tool(t, two)
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(t.TempDir(), "a.heic"), "x")
	writeFile(t, dir+"/x.png", "neighbor")
	writeFile(t, dir+"/x-2.png", "old")
	if v, data := run(t, newCall(t, "convert", flags{"force": "true", "dry-run": "true"}, input, dir+"/x.png")); v.Exit != 0 || data["overwrite"] != true {
		t.Errorf("%+v %v", v, data)
	} else if pending, _ := data["pending_checks"].([]provider.PendingCheck); len(pending) != 2 || pending[0].ID != "publication.rename" || pending[1].ID != "publication.link" {
		t.Errorf("%+v", pending)
	}
	if v, _ := run(t, newCall(t, "convert", flags{"force": "true"}, input, dir+"/x.png")); v.Exit != 0 {
		t.Errorf("%+v", v)
	}
	kept, _ := os.ReadFile(dir + "/x.png")
	replaced, _ := os.ReadFile(dir + "/x-2.png")
	if string(kept) != "neighbor" || !bytes.HasPrefix(replaced, []byte("\x89PNG")) || names(t, dir) != "x-1.png x-2.png x.png" {
		t.Errorf("%q %q %s", kept, replaced[:3], names(t, dir))
	}
}

// TestConfirm answers the prompt for the second file while the first one is new.
func TestConfirm(t *testing.T) {
	tool(t, two)
	for answer, want := range map[string]contract.ExitCode{"y\n": 0, "n\n": contract.ExitUsage} {
		dir := t.TempDir()
		input := writeFile(t, filepath.Join(t.TempDir(), "a.heic"), "x")
		writeFile(t, dir+"/x-2.png", "old")
		call := newCall(t, "convert", nil, input, dir+"/x.png")
		call.JSON, call.Mode, call.Stdin, call.Stdout = false, contract.Interactive, strings.NewReader(answer), new(bytes.Buffer)
		v, _ := run(t, call)
		got, _ := os.ReadFile(dir + "/x-2.png")
		lead := contract.Code("")
		if want != 0 {
			lead = contract.ConfirmationRequired
		}
		if v.Exit != want || v.Lead != lead || (string(got) == "old") != (want != 0) || (names(t, dir) == "x-2.png") != (want != 0) {
			t.Errorf("%q: %+v, left %s", answer, v, names(t, dir))
		}
	}
}
