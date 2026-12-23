package ghostscript

import (
	"bytes"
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

func testPrinter(t *testing.T) *i18n.Printer {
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
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// installFakeGS puts an executable gs first on PATH. Its --version answers like gs 10.08.0, and body
// runs for every other call. The script calls only shell builtins and absolute paths, because PATH holds only it.
func installFakeGS(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo 10.08.0; exit 0; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "gs"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func writeFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

// pdfInput writes a file that starts like a PDF document, which passes the content check before gs runs.
func pdfInput(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "doc.pdf")
	writeFile(t, path, []byte("%PDF-1.4\n%%EOF\n"))
	return path
}

// outputPicker is the shell loop that finds the -sOutputFile of a gs call, shared by the fake programs.
const outputPicker = `out=""
for a in "$@"; do case "$a" in -sOutputFile=*) out="${a#-sOutputFile=}" ;; esac; done
`

// pngBytes encodes a small image as the bytes of a complete PNG file.
func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// dataOf returns the answer data of a successful outcome as a map.
func dataOf(t *testing.T, got contract.Outcome) map[string]any {
	t.Helper()
	data, ok := got.Data.(map[string]any)
	if !ok {
		t.Fatalf("outcome data = %T, want a map", got.Data)
	}
	return data
}

// run calls the handler of one command path directly and returns its outcome.
func run(t *testing.T, call provider.Call) contract.Outcome {
	t.Helper()
	handler, ok := Provider.Handlers[call.Path]
	if !ok {
		t.Fatalf("no handler for %q", call.Path)
	}
	return handler(t.Context(), call)
}
