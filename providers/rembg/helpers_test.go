package rembg

import (
	"bytes"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
)

const version = "if [ \"$1\" = --version ]; then echo 2.0.98; exit 0; fi\n"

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

// tool puts a fake rembg alone on PATH, or nothing for an empty script. The fake saves made.
func tool(t *testing.T, script string, made []byte) {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("MADE", write(t, filepath.Join(t.TempDir(), "made"), made))
	if script == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(bin, "rembg"), []byte("#!/bin/sh\n"+version+script), 0o700); err != nil {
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
