package libheif

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/libheif/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusals(t *testing.T) {
	tool(t, meta+"\n"+depth)
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.png"), "x")
	for _, name := range []string{"old.png", "old-depth.png", "old"} {
		writeFile(t, filepath.Join(dir, name), "old")
	}
	if err := os.Symlink(input, filepath.Join(dir, "alias.png")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "folder.png"), 0o700); err != nil {
		t.Fatal(err)
	}
	usage := contract.UsageInvalid
	for name, tc := range map[string]struct {
		verb, input, output string
		flags               flags
		code                contract.Code
	}{
		"missing input":       {"convert", "none", "x.png", nil, usage},
		"folder input":        {"exif", ".", "x", nil, usage},
		"extension":           {"convert", "a.png", "x.gif", nil, usage},
		"no extension":        {"frames", "a.png", "x", nil, usage},
		"high quality":        {"convert", "a.png", "x.jpg", flags{"quality": "101"}, usage},
		"negative quality":    {"convert", "a.png", "x.webp", flags{"quality": "-1"}, usage},
		"quality of PNG":      {"convert", "a.png", "x.png", flags{"quality": "80"}, usage},
		"high compression":    {"convert", "a.png", "x.png", flags{"png-compression-level": "10"}, usage},
		"low compression":     {"convert", "a.png", "x.png", flags{"png-compression-level": "-1"}, usage},
		"compression of JPEG": {"convert", "a.png", "x.jpg", flags{"png-compression-level": "1"}, usage},
		"background of PNG":   {"convert", "a.png", "x.png", flags{"background": "white"}, usage},
		"no folder":           {"convert", "a.png", "none/x.png", nil, usage},
		"folder output":       {"convert", "a.png", "folder.png", flags{"force": "true"}, usage},
		"input as output":     {"convert", "a.png", "a.png", flags{"force": "true"}, usage},
		"link to input":       {"convert", "a.png", "alias.png", flags{"force": "true"}, usage},
		"occupied":            {"exif", "a.png", "old", nil, contract.ConfirmationRequired},
		"occupied item":       {"item", "a.png", "old", nil, contract.ConfirmationRequired},
		"occupied addition":   {"auxiliary", "a.png", "old.png", nil, contract.ConfirmationRequired},
	} {
		t.Run(name, func(t *testing.T) {
			call := newCall(t, tc.verb, tc.flags, dir+"/"+tc.input, dir+"/"+tc.output)
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
	for _, kind := range []string{"", "a\nb"} {
		call := newCall(t, "item", nil, input, kind, dir+"/x")
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: usage, Exit: contract.ExitUsage}, dir)
	}
}

func TestToolRefusals(t *testing.T) {
	bad := contract.Verdict{Lead: client.CodeInputInvalid, Exit: contract.ExitUsage}
	part := contract.Verdict{Lead: client.CodePartMissing, Exit: contract.ExitUsage}
	decoder := contract.Verdict{Lead: client.CodeDecoderMissing, Exit: contract.ExitUsage}
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for name, tc := range map[string]struct {
		verb, script string
		want         contract.Verdict
	}{
		"kind":               {"convert", `echo 'Input file does not appear to start with a valid box length.' >&2; exit 1`, bad},
		"damaged":            {"convert", `echo 'Could not decode image: Invalid input: Unexpected end of file' >&2; exit 1`, bad},
		"feature":            {"convert", `echo 'Could not decode image: Unsupported feature: Unspecified' >&2; exit 1`, bad},
		"lost tile":          {"convert", `put "image.$ext" 'Written to'; echo 'Warning: Invalid input: Unexpected end of file: Extent in iloc box' >&2; exit 0`, bad},
		"lost layer":         {"tiles", `put "image.$ext" 'Written to'; echo 'Warning: Decoder plugin generated an error: Unspecified' >&2; exit 0`, bad},
		"limit":              {"convert", `echo 'Could not decode image: Memory allocation error: Security limit exceeded: Image size' >&2; exit 1`, bad},
		"Exif stops JPEG":    {"convert", `echo 'Invalid EXIF data (offset too large)' >&2; echo 'could not write image' >&2; : > "$out"; exit 0`, bad},
		"damaged Exif":       {"exif", `put "image.$ext" 'Written to'; echo 'Invalid EXIF metadata, offset out of range.' >&2; exit 1`, bad},
		"no Exif frame":      {"exif", `echo 'not an Exif block' > "$dir/image.exif"`, bad},
		"cut XMP":            {"xmp", `echo '<a><b>' > "$dir/image.xmp"`, bad},
		"decoder":            {"convert", `echo 'Could not decode image: Error while loading plugin: Unspecified: No decoder with that ID found.' >&2; exit 1`, decoder},
		"no sequence":        {"frames", `echo 'File contains no image sequence' >&2; exit 1`, part},
		"no auxiliary":       {"auxiliary", ``, part},
		"no Exif":            {"exif", ``, part},
		"no XMP":             {"xmp", ``, part},
		"no item":            {"item", ``, part},
		"empty item":         {"item", `: > mime-item.data`, part},
		"side":               {"convert", `echo 'Maximum supported image dimension is 65500 pixels' >&2; echo 'could not write image' >&2; exit 0`, usage},
		"unknown exit":       {"convert", `echo 'odd' >&2; exit 3`, failed},
		"unknown write":      {"convert", `echo 'could not write image' >&2; exit 0`, failed},
		"help":               {"convert", `echo 'Usage: heif-dec' >&2; exit 0`, failed},
		"no file":            {"convert", `echo "Written to $out"; exit 0`, failed},
		"unnamed file":       {"convert", `put other.jpg`, failed},
		"one name for two":   {"auxiliary", depth + "\n" + depth, failed},
		"empty file":         {"convert", `: > "$out"; echo "Written to $out"; exit 0`, failed},
		"other content":      {"convert", `echo other > "$out"; echo "Written to $out"; exit 0`, failed},
		"cut file":           {"tiles", `/usr/bin/head -c 500 "$DATA/image.$ext" > "$out"; echo "Written to $out"; exit 0`, failed},
		"second file is cut": {"frames", `put "image-1.$ext" 'Written to'; echo x > "$dir/image-2.$ext"; echo "Written to $dir/image-2.$ext"; exit 0`, failed},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			dir := t.TempDir()
			input := writeFile(t, filepath.Join(dir, "a.heic"), "x")
			old := writeFile(t, filepath.Join(dir, "x.jpg"), "old")
			providertest.Refuses(t, Provider, newCall(t, tc.verb, flags{"force": "true"}, input, old), tc.want, dir)
		})
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.heic"), "x")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for _, verb := range []string{"convert", "frames", "tiles", "auxiliary", "exif", "xmp", "item"} {
		providertest.Refuses(t, Provider, newCall(t, verb, nil, input, filepath.Join(dir, "x.png")), want, dir)
	}
	if v, _ := run(t, newCall(t, "decoders", nil)); v.Lead != want.Lead || v.Exit != want.Exit {
		t.Errorf("%+v", v)
	}
}
