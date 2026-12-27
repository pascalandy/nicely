package client

import (
	"encoding/hex"
	"os"
	"testing"
)

func TestDictzip(t *testing.T) {
	// One full-flush chunk containing "fruit", followed by an empty final block.
	data, err := hex.DecodeString("1f8b08040000000000030c00524108000100cbe301000d004a2b2acd2c01000000ffff030097d20ba005000000")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []byte{11, 13, 10, 14} {
		path := t.TempDir() + "/one.dict"
		data[22] = n
		if err := os.WriteFile(path+".dz", data, 0o600); err != nil {
			t.Fatal(err)
		}
		if expand(path, ".dz") != (n == 11 || n == 13) {
			t.Fatalf("chunk length %d", n)
		}
	}
}

func TestArticle(t *testing.T) {
	for _, tc := range []struct {
		data, sequence string
		valid          bool
	}{
		{"mété\x00", "", true},
		{"mété", "", false},
		{"été\x00summer", "mm", true},
		{"été", "mm", false},
		{"W\x00\x00\x00\x01\xff", "", true},
		{"W\x00\x00\x00\x02\xff", "", false},
		{"\xff", "W", true},
	} {
		if validArticle([]byte(tc.data), tc.sequence) != tc.valid {
			t.Errorf("%q %q", tc.data, tc.sequence)
		}
	}
}
