package pdfcpu

import (
	"bytes"
	"image"
	"image/jpeg"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	providertest.DamagedFile(t, Provider, "pdfcpu import", buf.Bytes(), func(t *testing.T, data []byte) providertest.FileCase {
		dir := t.TempDir()
		tool(t, `if [ "$1" = import ]; then for a; do case "$a" in *.pdf) out=$a;; esac; done; write 1; exit 0; fi`)
		c := provider.Call{Path: "pdfcpu import", Args: []string{dir + "/out.pdf", put(t, dir+"/in.jpg", string(data))}, Printer: printer(t)}
		return providertest.FileCase{Call: c, Protected: []string{dir}, AllowTrailing: "JPEG import decodes the first image and permits appended image data"}
	})
}
