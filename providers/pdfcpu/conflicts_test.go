package pdfcpu

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/pdfcpu/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// photo gives a small JPEG, and the same one with less of its picture before the end mark.
func photo(t *testing.T) (whole, damaged string) {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 64, 64))
	for i := range img.Pix {
		img.Pix[i] = byte(i * i)
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.String(), b.String()[:b.Len()/2] + "\xff\xd9"
}

func TestOutputIsNoInput(t *testing.T) {
	// The import of an image names its output first, and the last path is the image itself.
	tool(t, `[ "$1" != import ] || exit 0`)
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	pdf, locked := put(t, at("in.pdf"), sample), put(t, at("locked.pdf"), "%PDF-1.7 3 true\n%%EOF\n")
	word, other := put(t, at("word"), "a\n"), put(t, at("other"), "b\n")
	picture, mark := put(t, at("a.png"), "x"), put(t, at("mark.pdf"), sample)
	drawn := put(t, at("page.json"), `{"pages":{"1":{"content":{"image":[{"src":"`+picture+`"}]}}}}`)
	for name, tc := range map[string]struct {
		path  string
		args  []string
		flags flags
	}{
		"decrypt":         {"decrypt", []string{locked, word}, flags{"password-file": word}},
		"owner password":  {"changeupw", []string{locked, word}, flags{"owner-password-file": word, "user-password-file": other, "new-password-file": other}},
		"user password":   {"changeopw", []string{locked, word}, flags{"owner-password-file": other, "user-password-file": word, "new-password-file": other}},
		"new password":    {"changeupw", []string{locked, word}, flags{"owner-password-file": other, "user-password-file": other, "new-password-file": word}},
		"permissions":     {"permissions set", []string{locked, word}, flags{"owner-password-file": word, "permissions": "all"}},
		"stamp image":     {"stamp add", []string{pdf, picture}, flags{"image": picture}},
		"watermark PDF":   {"watermark add", []string{pdf, mark}, flags{"pdf": mark}},
		"image of create": {"create", []string{drawn, picture}, nil},
		"capital folder":  {"create", []string{put(t, at("folder.json"), `{"Dirs":{"D":"`+dir+`"},"Files":{"F":"$D/a.png"},"pages":{"1":{"content":{"image":[{"src":"$F"}]}}}}`), picture}, nil},
		"capital source":  {"create", []string{put(t, at("capital.json"), `{"pages":{"1":{"content":{"image":[{"Src":"`+picture+`"}]}}}}`), picture}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			set := flags{"force": "true"}
			for key, value := range tc.flags {
				set[key] = value
			}
			call := provider.Call{Path: "pdfcpu " + tc.path, Args: tc.args, Flags: set, Printer: printer(t)}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
		})
	}
}

func TestCompetingWriter(t *testing.T) {
	for name, act := range map[string]string{"in place": `echo more >> "$OUT"`, "same size and time": `/usr/bin/touch -r "$OUT" t; printf 'mor\n' > "$OUT"; /usr/bin/touch -r t "$OUT"`, "new file": `echo more > "$OUT.new"; /bin/mv -f "$OUT.new" "$OUT"`} {
		for command, args := range map[string][]string{"optimize": {"in.pdf", "old"}, "bookmarks export": {"in.pdf", "old"}} {
			t.Run(command+" "+name, func(t *testing.T) {
				t.Chdir(t.TempDir())
				put(t, "in.pdf", sample)
				put(t, "old", "old\n")
				t.Setenv("OUT", "old")
				tool(t, `case "$1 $2" in optimize*) `+act+`;; 'bookmarks export') `+act+`; echo '{"bookmarks":[{"title":"a","page":1}]}' > "$out"; exit 0;; esac`)
				got := registry(t).Decide(outcome(t, provider.Call{Path: "pdfcpu " + command, Args: args, Flags: flags{"force": "true"}, JSON: true}))
				if raw, _ := os.ReadFile("old"); got.Lead != client.CodeOutputConflict || got.Exit != contract.ExitRuntime || string(raw) == "old\n" || !strings.Contains(string(raw), "mor") {
					t.Errorf("%+v %q", got, raw)
				}
			})
		}
	}
	t.Run("new output", func(t *testing.T) {
		t.Chdir(t.TempDir())
		put(t, "in.pdf", sample)
		tool(t, `case "$1" in optimize) echo other > new;; esac`)
		for force, want := range map[string]contract.Code{"true": client.CodeOutputConflict, "false": contract.ConfirmationRequired} {
			_ = os.Remove("new")
			got := registry(t).Decide(outcome(t, provider.Call{Path: "pdfcpu optimize", Args: []string{"in.pdf", "new"}, Flags: flags{"force": force}, JSON: true}))
			if raw, _ := os.ReadFile("new"); got.Lead != want || string(raw) != "other\n" {
				t.Errorf("force %s: %+v %q", force, got, raw)
			}
		}
	})
}

func TestDamagedPictures(t *testing.T) {
	whole, damaged := photo(t)
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	pdf, cut, picture := put(t, at("in.pdf"), sample), put(t, at("a.jpg"), damaged), put(t, at("a.png"), "x")
	drawn := put(t, at("page.json"), `{"pages":{"1":{"content":{"image":[{"src":"`+cut+`"}]}}}}`)
	for name, tc := range map[string]struct {
		extra, path string
		args        []string
		flags       flags
	}{
		"photo":           {"", "import", []string{at("out"), cut}, nil},
		"no end":          {"", "import", []string{at("out"), put(t, at("b.jpg"), whole[:len(whole)-2])}, nil},
		"other height":    {"", "import", []string{at("out"), put(t, at("c.jpg"), strings.Replace(whole, "\x08\x00\x40\x00\x40", "\x08\x01\x90\x00\x40", 1))}, nil},
		"stamp":           {"", "stamp add", []string{pdf, at("out")}, flags{"image": cut}},
		"capital create":  {"", "create", []string{put(t, at("capital.json"), `{"Dirs":{"d":"`+dir+`"},"FILES":{"f":"$d/a.jpg"},"pages":{"1":{"content":{"image":[{"SRC":"$f"}]}}}}`), at("out")}, nil},
		"create":          {"", "create", []string{drawn, at("out")}, nil},
		"PNG":             {says("import", "import images: create decoded image resources: unexpected EOF"), "import", []string{at("out"), picture}, nil},
		"TIFF":            {says("import", "create TIFF image resources: decode TIFF image at offset 8: EOF"), "import", []string{at("out"), picture}, nil},
		"damaged content": {says("optimize", "page 6: read page dict: content stream obj#22: page 6 content decode: zlib: invalid header"), "optimize", []string{pdf, at("out")}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.extra)
			want := client.CodeInvalidData
			if tc.path == "optimize" {
				want = client.CodeInvalidPDF
			}
			call := provider.Call{Path: "pdfcpu " + tc.path, Args: tc.args, Flags: tc.flags, Printer: printer(t)}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: want, Exit: contract.ExitUsage}, dir)
		})
	}
}
