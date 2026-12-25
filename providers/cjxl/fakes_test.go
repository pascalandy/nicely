package cjxl

import (
	"image"
	"image/color"
	"image/jpeg"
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
	version = "if [ \"$1\" = --version ]; then echo 'v0.13.0'; exit 0; fi\n"
	// stage sets out to the last argument, which is the staged output of cjxl.
	stage = "for a in \"$@\"; do out=\"$a\"; done\n"
	saves = "case \"$*\" in *--disable_output*) exit 0;; esac\n" + stage + `printf '\377\012data' > "$out"` + "\n"
	// gray answers the 2x1 opaque image of writePNG as PAM.
	gray = `printf 'P7\nWIDTH 2\nHEIGHT 1\nDEPTH 1\nMAXVAL 255\nTUPLTYPE GRAYSCALE\nENDHDR\n\007\007'` + "\n"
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

// tools puts fake programs alone on PATH. An empty script leaves its program out.
func tools(t *testing.T, cjxl, djxl string) {
	t.Helper()
	bin := t.TempDir()
	for name, script := range map[string]string{"cjxl": cjxl, "djxl": djxl} {
		if script == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+version+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
}

func writeFile(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeImage(t *testing.T, path string) string {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 2, 1))
	img.SetGray(0, 0, color.Gray{Y: 7})
	img.SetGray(1, 0, color.Gray{Y: 7})
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if filepath.Ext(path) == ".jpg" {
		err = jpeg.Encode(f, img, nil)
	} else {
		err = png.Encode(f, img)
	}
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func call(t *testing.T, verb string, flags map[string]string, args ...string) provider.Call {
	t.Helper()
	return provider.Call{Path: "cjxl " + verb, Args: args, Flags: flags, JSON: true, Printer: printer(t)}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, map[string]any) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(map[string]any)
	return registry(t).Decide(out), data
}

func mustRefuse(t *testing.T, c provider.Call, code contract.Code, exit contract.ExitCode) {
	t.Helper()
	if v, _ := run(t, c); v.Lead != code || v.Exit != exit {
		t.Fatalf("%s %v %v: got %+v, want %s with exit %d", c.Path, c.Args, c.Flags, v, code, exit)
	}
}
