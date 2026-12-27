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
