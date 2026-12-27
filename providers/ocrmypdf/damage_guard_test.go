package ocrmypdf

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	providertest.DamagedFile(t, Provider, "ocrmypdf process", buf.Bytes(), func(t *testing.T, b []byte) providertest.FileCase {
		c, dir := fixture(t)
		tools(t, "for last; do :; done; printf '%s\\n' '%PDF-1.7' xref startxref 9 '%%EOF' > \"$last\"", "")
		if err := os.WriteFile(c.Args[0], b, 0o600); err != nil {
			t.Fatal(err)
		}
		return providertest.FileCase{Call: c, Protected: []string{dir}, Refusal: contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}}
	})
}
