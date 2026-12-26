package gifsicle

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

const (
	version = "if [ \"$1\" = --version ]; then echo 'LCDF Gifsicle 1.100'; exit 0; fi\n"
	// save copies the GIF of the variable MADE to the last argument.
	save = "for last; do :; done\n/bin/cat \"$MADE\" > \"$last\"\n"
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

// tool puts a fake gifsicle alone on PATH, or nothing for an empty script. The fake saves made.
func tool(t *testing.T, script string, made []byte) {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("MADE", put(t, filepath.Join(t.TempDir(), "made"), made))
	if script == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(bin, "gifsicle"), []byte("#!/bin/sh\n"+version+script), 0o700); err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, path string, data []byte) string {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

var table = color.Palette{color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}, color.RGBA{B: 255, A: 255}, color.RGBA{A: 255}}

// animation has frames of w by 4 pixels, one shared color table, and a delay of 100 ms. Each frame starts with its number.
func animation(t *testing.T, w int, frames ...int) []byte {
	t.Helper()
	g := &gif.GIF{Config: image.Config{ColorModel: table, Width: w, Height: 4}}
	for _, n := range frames {
		p := image.NewPaletted(image.Rect(0, 0, w, 4), table)
		p.Pix[0], p.Pix[1] = uint8(n), 3
		g.Image, g.Delay = append(g.Image, p), append(g.Delay, 10)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// narrowed makes the last frame one pixel narrower than its data.
func narrowed(raw []byte) []byte {
	data := bytes.Clone(raw)
	data[bytes.LastIndex(data, []byte("\x2c\x00\x00\x00\x00"))+5]--
	return data
}

func call(t *testing.T, verb string, flags map[string]string, args ...string) provider.Call {
	t.Helper()
	return provider.Call{Path: "gifsicle " + verb, Args: args, Flags: flags, JSON: true, Printer: printer(t)}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, map[string]any) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(map[string]any)
	return registry(t).Decide(out), data
}
