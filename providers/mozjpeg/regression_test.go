package mozjpeg

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestInvalidMedia(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ verb, diagnostic string }{
		{"encode", "Empty input file"}, {"optimize", "Empty input file"}, {"encode", "Not a PPM/PGM file"}, {"encode", "Unable to read PNG file: Read Error"}, {"rotate", "jpegtran: transformation is not perfect"},
	} {
		script := "echo '" + tc.diagnostic + "' >&2; exit 1"
		tools(t, script, script)
		in := writeFile(t, filepath.Join(dir, "input"), "")
		args := []string{in, filepath.Join(dir, "out.jpg")}
		if tc.verb == "rotate" {
			args = append(args, "90")
		}
		providertest.Refuses(t, Provider, call(t, tc.verb, nil, args...), contract.Verdict{Lead: "MOZJPEG_INVALID_MEDIA", Exit: 2}, dir)
	}
}

func TestPublication(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/child", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/child", "link"); err != nil {
		t.Fatal(err)
	}
	writeImage(t, "real/in.png")
	writeImage(t, "-in.png")
	jpg := writeImage(t, "reference.jpg")
	script := "case \"$4\" in -outfile) /bin/cp reference.jpg \"$5\";; *) exit 0;; esac"
	tools(t, script, "")
	for _, pair := range [][2]string{{"missing/../-in.png", "out.jpg"}, {"-in.png", "missing/../out.jpg"}} {
		providertest.Refuses(t, Provider, call(t, "encode", nil, pair[0], pair[1]), contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, ".")
	}
	providertest.Refuses(t, Provider, call(t, "encode", nil, "-in.png", jpg), contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}, ".")
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for _, pair := range [][2]string{{"link/../in.png", "link/../out.jpg"}, {"-in.png", "-out.jpg"}} {
		for _, dry := range []bool{true, false} {
			flags := map[string]string{}
			if dry {
				flags["dry-run"] = "true"
			}
			c := call(t, "encode", flags, pair[0], pair[1])
			var buf bytes.Buffer
			c.JSON, c.Stdout = false, &buf
			v, _ := run(t, c)
			if v.Exit != 0 {
				t.Fatal(v)
			}
			info, err := os.Stat(pair[1])
			if dry {
				if !os.IsNotExist(err) || buf.String() != "Would write "+strconv.Quote(pair[1])+" from "+strconv.Quote(pair[0])+"\n" {
					t.Fatalf("%q %v", buf.String(), err)
				}
			} else if err != nil || info.Mode().Perm() != 0o600 || !strings.HasPrefix(buf.String(), "Wrote "+strconv.Quote(pair[1])+" (") {
				t.Fatalf("%q %v %v", buf.String(), info, err)
			}
		}
	}
}

func TestNamesake(t *testing.T) {
	tools(t, "exit 0", "")
	bin := filepath.Join(os.Getenv("PATH"), "cjpeg")
	writeFile(t, bin, "#!/bin/sh\necho libjpeg-turbo version 4.1.5\n")
	dir := t.TempDir()
	in := writeImage(t, filepath.Join(dir, "in.png"))
	c := call(t, "encode", nil, in, filepath.Join(dir, "out.jpg"))
	if out := handle(t.Context(), c); len(out.Errors) != 1 || out.Errors[0].Message != c.Printer.T("mozjpeg.error.program") {
		t.Fatal(out.Errors)
	}
	providertest.Refuses(t, Provider, call(t, "encode", nil, in, filepath.Join(dir, "out.jpg")), contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
}

func TestTransformBounds(t *testing.T) {
	dir := t.TempDir()
	var b bytes.Buffer
	img := image.NewGray(image.Rect(0, 0, 24, 16))
	for i := range img.Pix {
		img.Pix[i] = 128
	}
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	in := writeFile(t, filepath.Join(dir, "in.jpg"), b.String())
	out := filepath.Join(dir, "out.jpg")
	tools(t, "", "if [ \"$4\" = -outfile ]; then /bin/cp \"$6\" \"$5\"; fi")
	for _, tc := range [][2]string{{"rotate", "45"}, {"flip", "diagonal"}, {"crop", "8x8+1+0"}, {"crop", "32x16+0+0"}, {"wipe", "8x16+0+0"}, {"wipe", "16x16+16+0"}} {
		providertest.Refuses(t, Provider, call(t, tc[0], nil, in, out, tc[1]), contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
	}
	for _, flags := range []map[string]string{{"dry-run": "true"}, nil} {
		v, _ := run(t, call(t, "wipe", flags, in, out, "8x16+16+0"))
		if v.Exit != 0 {
			t.Fatal(v)
		}
	}
}
