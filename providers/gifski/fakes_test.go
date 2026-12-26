package gifski

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

const (
	version      = "if [ \"$1\" = --version ]; then echo 'gifski 1.34.0'; exit 0; fi\n"
	probeVersion = "if [ \"$1\" = -version ]; then echo 'ffprobe version n9.1 Copyright'; exit 0; fi\n"
	// save copies the GIF of the variable MADE to the value of --output.
	save = "for a; do case \"$a\" in --output=*) /bin/cat \"$MADE\" > \"${a#*=}\";; esac; done\n"
)

type flags = map[string]string

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// tool puts a fake gifski and a fake ffprobe alone on PATH, or nothing for an empty script. The fake gifski saves made.
func tool(t *testing.T, script string, made []byte) {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("MADE", put(t, filepath.Join(t.TempDir(), "made"), made))
	if script == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(bin, "gifski"), []byte("#!/bin/sh\n"+version+script), 0o700); err != nil {
		t.Fatal(err)
	}
	probe(t, says(`"width":40,"height":30`))
}

// probe replaces the fake ffprobe of tool. An empty script removes it.
func probe(t *testing.T, script string) {
	t.Helper()
	path := filepath.Join(os.Getenv("PATH"), "ffprobe")
	err := os.Remove(path)
	if script != "" {
		err = os.WriteFile(path, []byte("#!/bin/sh\n"+probeVersion+script), 0o700)
	}
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// says prints the report of ffprobe about one stream.
func says(stream string) string { return "echo '{\"streams\":[{" + stream + "}]}'\n" }

func put(t *testing.T, path string, data []byte) string {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func still(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// with adds a chunk after the header chunk of a PNG.
func with(raw []byte, name string, data []byte) []byte {
	const header = 8 + 25
	body := append([]byte(name), data...)
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	chunk = binary.BigEndian.AppendUint32(append(chunk, body...), crc32.ChecksumIEEE(body))
	return append(append(append([]byte{}, raw[:header]...), chunk...), raw[header:]...)
}

// moving is a GIF with one frame per delay. A loop of -1 plays once.
func moving(t *testing.T, w, h, loop int, delays ...int) []byte {
	t.Helper()
	g := gif.GIF{LoopCount: loop, Delay: delays}
	for range delays {
		g.Image = append(g.Image, image.NewPaletted(image.Rect(0, 0, w, h), color.Palette{color.Black, color.NRGBA{0x12, 0xfe, 0x34, 0xff}}))
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, &g); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	if len(delays) > 1 || loop < 0 {
		return raw
	}
	// gifski writes the repeat of a single frame too, and the encoder of Go does not.
	const header = 13
	repeat := append([]byte("\x21\xff\x0bNETSCAPE2.0\x03\x01"), byte(loop), byte(loop>>8), 0)
	return append(append(bytes.Clone(raw[:header]), repeat...), raw[header:]...)
}

// y4m is a video of 3 x 3 pixels with two frames. format is empty or a word such as " C422".
func y4m(format string, size int) []byte {
	frame := "FRAME\n" + strings.Repeat("\x80", size)
	return []byte("YUV4MPEG2 W3 H3 F10:1" + format + "\n" + frame + frame)
}

func call(t *testing.T, verb string, f flags, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if f == nil {
		f = flags{}
	}
	return provider.Call{Path: "gifski " + verb, Args: args, Flags: f, JSON: true, Printer: bundle.Printer("en")}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := write(t.Context(), c)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
}
