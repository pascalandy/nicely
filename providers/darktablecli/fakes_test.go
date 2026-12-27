package darktablecli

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
	"github.com/pascalandy/nicely/sdk/provider"
)

const version = "if [ \"$1\" = --version ]; then echo darktable 5.6.2; exit 0; fi\n"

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

// tool puts a fake darktable-cli alone on PATH, or nothing for an empty script. The fake saves made.
func tool(t *testing.T, script string, made []byte) {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("MADE", write(t, filepath.Join(t.TempDir(), "made"), made))
	if script == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(bin, "darktable-cli"), []byte("#!/bin/sh\n"+version+script), 0o700); err != nil {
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

func source(t *testing.T, w int) []byte { return encode(t, image.NewNRGBA(image.Rect(0, 0, w, 2))) }

func call(t *testing.T, flags map[string]string, args ...string) provider.Call {
	t.Helper()
	return provider.Call{Path: "darktablecli export", Args: args, Flags: flags, JSON: true, Printer: printer(t)}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, map[string]any) {
	t.Helper()
	out := export(t.Context(), c)
	data, _ := out.Data.(map[string]any)
	return registry(t).Decide(out), data
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}
