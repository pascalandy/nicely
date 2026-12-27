package zbar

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
	providertest.DamagedFile(t, Provider, "zbar scan", buf.Bytes(), func(t *testing.T, data []byte) providertest.FileCase {
		dir := t.TempDir()
		fake(t, says(oneCode), "")
		c := provider.Call{Path: "zbar scan", Args: []string{write(t, dir+"/in.jpg", string(data))}, Printer: testPrinter(t)}
		return providertest.FileCase{Call: c, Protected: []string{dir}, AllowTrailing: "ZBar reads through the JPEG end marker and ignores the suffix"}
	})
}
