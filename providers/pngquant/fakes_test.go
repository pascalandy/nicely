package pngquant

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

const (
	version = "if [ \"$1\" = --version ]; then echo 3.0.3; exit 0; fi\n"
	// save copies the image of the variable MADE to the value of --output.
	save = "while [ \"$1\" != --output ]; do shift; done\nif [ \"$2\" = - ]; then /bin/cat \"$MADE\"; else /bin/cat \"$MADE\" > \"$2\"; fi\n"
	// grade prints on stdout under --verbose, as pngquant does, also in front of an image there.
	grade = "case \"$*\" in *--verbose*) last=; for last; do :; done; printf '%s:\n' \"$last\"; echo '  mapped image to new colors...MSE=30.867 (Q=22)';; esac\n"
)

func printer(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// tool puts a fake pngquant alone on PATH, or nothing for an empty script. The fake saves made.
func tool(t *testing.T, script string, made []byte) {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("MADE", write(t, filepath.Join(t.TempDir(), "made"), made))
	if script == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(bin, "pngquant"), []byte("#!/bin/sh\n"+version+script), 0o700); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path string, data []byte) string {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func encode(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// source is an image without a palette, and small is one with colors entries.
func source(t *testing.T, w int) []byte { return encode(t, image.NewNRGBA(image.Rect(0, 0, w, 2))) }

func small(t *testing.T, w, colors int) []byte {
	palette := make(color.Palette, colors)
	for i := range palette {
		palette[i] = color.NRGBA{R: uint8(i), A: 255}
	}
	return encode(t, image.NewPaletted(image.Rect(0, 0, w, 2), palette))
}

// with adds a chunk after the header chunk.
func with(raw []byte, name string, data []byte) []byte {
	const header = 8 + 25
	body := append([]byte(name), data...)
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	chunk = binary.BigEndian.AppendUint32(append(chunk, body...), crc32.ChecksumIEEE(body))
	return append(append(append([]byte{}, raw[:header]...), chunk...), raw[header:]...)
}

func call(t *testing.T, flags map[string]string, args ...string) provider.Call {
	t.Helper()
	return provider.Call{Path: "pngquant compress", Args: args, Flags: flags, JSON: true, Printer: printer(t)}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, map[string]any) {
	t.Helper()
	out := compress(t.Context(), c)
	data, _ := out.Data.(map[string]any)
	return registry(t).Decide(out), data
}
