package deface

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestMediaRestrictions(t *testing.T) {
	c := setup(t)
	fake(t, "exit 1")
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(name, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, im := range map[string]image.Image{
		"gray.png":  image.NewGray(image.Rect(0, 0, 2, 2)),
		"alpha.png": image.NewNRGBA(image.Rect(0, 0, 2, 2)),
		"large.png": image.NewYCbCr(image.Rect(0, 0, 4001, 4000), image.YCbCrSubsampleRatio420),
	} {
		var b bytes.Buffer
		if err := png.Encode(&b, im); err != nil {
			t.Fatal(err)
		}
		write(name, b.Bytes())
	}
	rgb, err := os.ReadFile("red.png")
	if err != nil {
		t.Fatal(err)
	}
	write("upper.PNG", rgb)
	animation := []byte("\x00\x00\x00\x08acTL\x00\x00\x00\x01\x00\x00\x00\x00")
	animation = binary.BigEndian.AppendUint32(animation, crc32.ChecksumIEEE(animation[4:]))
	write("animated.png", bytes.Join([][]byte{rgb[:33], animation, rgb[33:]}, nil))
	for _, tc := range []struct {
		src, dst string
		flags    map[string]string
		code     contract.Code
	}{
		{"gray.png", "out.png", nil, "DEFACE_INPUT"},
		{"alpha.png", "out.png", nil, "DEFACE_INPUT"},
		{"large.png", "out.png", nil, "DEFACE_INPUT"},
		{"animated.png", "out.png", nil, "DEFACE_INPUT"},
		{"upper.PNG", "out.png", nil, "DEFACE_INPUT"},
		{"red.png", "out.mp4", nil, "DEFACE_OUTPUT"},
		{"red.png", "out.PNG", nil, "DEFACE_OUTPUT"},
		{"red.png", "out.png", map[string]string{"threshold": "-0.1"}, "DEFACE_INPUT"},
		{"red.png", "out.png", map[string]string{"keep-metadata": "true"}, "DEFACE_INPUT"},
		{"clip.mp4", "out.mp4", map[string]string{"keep-metadata": "true"}, "DEFACE_INPUT"},
		{"portrait.png", "out.png", map[string]string{"replacement": "red.png"}, "DEFACE_INPUT"},
		{"portrait.png", "out.png", map[string]string{"style": "image", "replacement": "alpha.png"}, "DEFACE_INPUT"},
		{"portrait.png", "red.png", map[string]string{"style": "image", "replacement": "red.png"}, "DEFACE_OUTPUT"},
	} {
		c.Args = []string{tc.src, tc.dst}
		c.Flags = tc.flags
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.code, Exit: 2}, ".")
	}
}

func TestUnsupportedTracks(t *testing.T) {
	c := setup(t)
	fake(t, "exit 1")
	raw, err := os.ReadFile("clip.mp4")
	if err != nil {
		t.Fatal(err)
	}
	for old, repl := range map[string]string{"avc1": "hvc1", "mp4a": "ac-3", "free": "moof", "url \x00\x00\x00\x01": "url \x00\x00\x00\x00"} {
		data := bytes.ReplaceAll(raw, []byte(old), []byte(repl))
		if bytes.Equal(raw, data) {
			t.Fatal(old)
		}
		if err := os.WriteFile("unsupported.mp4", data, 0o600); err != nil {
			t.Fatal(err)
		}
		c.Args = []string{"unsupported.mp4", "out.mp4"}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DEFACE_INPUT", Exit: 2}, ".")
	}
}

func TestVerboseProgress(t *testing.T) {
	c := setup(t)
	c.Args = []string{"red.png", "out.png"}
	fake(t, "/bin/head -c 1100000 /dev/zero\n"+save)
	if got := mask(t.Context(), c); len(got.Errors) != 0 {
		t.Fatal(got.Errors)
	}
}
