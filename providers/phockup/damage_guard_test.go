package phockup

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	providertest.DamagedFile(t, Provider, "phockup copy", buf.Bytes(), func(t *testing.T, data []byte) providertest.FileCase {
		c, _, dir := setup(t, plan+`/bin/cp "$1/a" "$2/2024/a"`)
		if err := os.WriteFile("-in/a", data, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(os.Getenv("PATH")+"/exiftool", []byte(strings.Replace(exif, "video/mp4", "image/png", 1)), 0o700); err != nil {
			t.Fatal(err)
		}
		return providertest.FileCase{Call: c, Protected: []string{dir}}
	})
}
