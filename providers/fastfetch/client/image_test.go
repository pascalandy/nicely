package client

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"slices"
	"testing"
)

// TestWholeImages cuts a valid file of each format at every byte, and changes each size of its parts.
func TestWholeImages(t *testing.T) {
	picture := image.NewPaletted(image.Rect(0, 0, 9, 7), color.Palette{color.Black, color.White, color.Gray{Y: 90}})
	for i := range picture.Pix {
		picture.Pix[i] = uint8(i % 3)
	}
	var p, j, g bytes.Buffer
	if png.Encode(&p, picture) != nil || jpeg.Encode(&j, picture, nil) != nil || gif.EncodeAll(&g, &gif.GIF{Image: []*image.Paletted{picture, picture}, Delay: []int{1, 1}}) != nil {
		t.Fatal("no fixture")
	}
	body := append([]byte("WEBPVP8L"), 5, 0, 0, 0, 1, 2, 3, 4, 5, 0)
	webp := append(binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body))), body...)
	for name, data := range map[string][]byte{"png": p.Bytes(), "jpeg": j.Bytes(), "gif": g.Bytes(), "webp": webp} {
		if !isWholeImage(data) || !isWholeImage(append(bytes.Clone(data), "after the end"...)) {
			t.Errorf("%s: a whole image is refused", name)
		}
		for n := range data {
			if isWholeImage(data[:n]) {
				t.Errorf("%s: cut at %d of %d is accepted", name, n, len(data))
				break
			}
		}
		// A changed byte may give a wrong size, which must not stop the program.
		for at := range data {
			for _, value := range []byte{0, 3, 0xff} {
				bad := bytes.Clone(data)
				bad[at] = value
				isWholeImage(bad)
			}
		}
	}
	// A JPEG may hold fill bytes before a marker, also before one without a length.
	scan := bytes.LastIndex(j.Bytes(), []byte{0xff, 0xd9})
	if filled := slices.Concat(j.Bytes()[:scan], []byte{0xff, 0xff, 0xd0, 1, 2, 0xff}, j.Bytes()[scan:]); !isWholeImage(filled) {
		t.Error("jpeg: fill bytes are refused")
	}
	for name, change := range map[string]struct {
		data []byte
		at   int
	}{"png length": {p.Bytes(), 11}, "png checksum": {p.Bytes(), 30}, "jpeg length": {j.Bytes(), 4}, "webp length": {webp, 17}, "webp file length": {webp, 6}} {
		bad := bytes.Clone(change.data)
		bad[change.at] ^= 0x7f
		if isWholeImage(bad) {
			t.Errorf("%s: a wrong size is accepted", name)
		}
	}
	for _, text := range []string{"", "%!PS", "GIF8", "RIFF", "\xff\xd8\xff"} {
		if isWholeImage([]byte(text)) {
			t.Errorf("%q is accepted", text)
		}
	}
}
