package client

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"testing"
)

func TestTIFFInputs(t *testing.T) {
	var plan struct{ Fixtures map[string][]byte }
	data, err := os.ReadFile("../live.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &plan); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ok.dng", "ok.tiff"} {
		b := plan.Fixtures[name]
		if !validPhoto(name, b) {
			t.Fatal(name)
		}
		for i := range b {
			if validPhoto(name, b[:i]) {
				t.Fatalf("%s accepted prefix %d", name, i)
			}
		}
		binary.LittleEndian.PutUint32(b[10+12*int(binary.LittleEndian.Uint16(b[8:])):], 8)
		if validPhoto(name, b) {
			t.Fatal("cyclic directory")
		}
	}
	for _, name := range []string{"cut.dng", "short.tiff"} {
		if validPhoto(name, plan.Fixtures[name]) {
			t.Fatal(name)
		}
	}
}

func TestTileBounds(t *testing.T) {
	tiles := tags{256: {32}, 257: {16}, 258: {8}, 322: {16}, 323: {16}, 324: {200, 456}, 325: {256, 256}}
	if !tiles.complete(712) || tiles.complete(711) {
		t.Fatal("last tile extent")
	}
	tiles[325] = []uint32{256}
	if tiles.complete(712) {
		t.Fatal("missing tile count")
	}
}

func TestUncompressedCounts(t *testing.T) {
	for name, image := range map[string]tags{
		"default one bit":     {256: {9}, 257: {3}, 273: {100}, 279: {6}},
		"planar strips":       {256: {9}, 257: {3}, 258: {8, 16}, 277: {2}, 284: {2}, 278: {2}, 273: {100, 118, 127, 163}, 279: {18, 9, 36, 18}},
		"padded planar tiles": {256: {17}, 257: {13}, 258: {8, 16}, 277: {2}, 284: {2}, 322: {16}, 323: {16}, 324: {100, 356, 612, 1124}, 325: {256, 256, 512, 512}},
	} {
		t.Run(name, func(t *testing.T) {
			if !image.complete(1636) {
				t.Fatal("rejected complete image")
			}
			counts := image[279]
			if counts == nil {
				counts = image[325]
			}
			for i := range counts {
				counts[i]--
				if image.complete(1636) {
					t.Errorf("accepted short block %d", i)
				}
				counts[i]++
			}
		})
	}
	if (tags{256: {9}, 257: {3}, 258: {0}, 273: {100}, 279: {6}}).complete(106) {
		t.Error("accepted zero BitsPerSample")
	}
}
