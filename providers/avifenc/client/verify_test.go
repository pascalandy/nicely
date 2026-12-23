package client

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// box builds one sized ISO BMFF box.
func box(kind string, payload []byte) []byte {
	b := make([]byte, 8, 8+len(payload))
	binary.BigEndian.PutUint32(b[:4], uint32(8+len(payload)))
	copy(b[4:8], kind)
	return append(b, payload...)
}

func ftyp(major string, compat ...string) []byte {
	p := []byte(major + "\x00\x00\x00\x00")
	for _, c := range compat {
		p = append(p, c...)
	}
	return box("ftyp", p)
}

func stillAVIF() []byte {
	return bytes.Join([][]byte{ftyp("avif", "avif", "mif1"), box("meta", make([]byte, 4)), box("mdat", []byte("payload"))}, nil)
}

func TestVerifyAVIFAcceptsCompleteFiles(t *testing.T) {
	cases := map[string][]byte{
		"still":    stillAVIF(),
		"sequence": bytes.Join([][]byte{ftyp("avis", "avis", "msf1"), box("moov", make([]byte, 8)), box("mdat", []byte("frames"))}, nil),
	}
	for name, data := range cases {
		if err := VerifyAVIF(bytes.NewReader(data)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestVerifyAVIFRefusesIncompleteAndForeignFiles(t *testing.T) {
	still := stillAVIF()
	cases := map[string][]byte{
		"empty":            {},
		"truncated mdat":   still[:len(still)-3],
		"truncated header": still[:len(still)-len(box("mdat", []byte("payload")))+3],
		"no meta or moov":  bytes.Join([][]byte{ftyp("avif", "avif"), box("mdat", []byte("payload"))}, nil),
		"wrong brand":      bytes.Join([][]byte{ftyp("mp42", "isom"), box("meta", make([]byte, 4))}, nil),
		"not first":        bytes.Join([][]byte{box("meta", make([]byte, 4)), ftyp("avif", "avif")}, nil),
		"trailing bytes":   append(append([]byte{}, still...), 0x00, 0x01, 0x02),
		"zero-length box":  append(append([]byte{}, ftyp("avif", "avif")...), 0, 0, 0, 0, 'm', 'e', 't', 'a'),
		"plain text":       []byte("not an image at all"),
	}
	for name, data := range cases {
		if err := VerifyAVIF(bytes.NewReader(data)); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
}

func TestVerifyAVIFAcceptsLargeSize(t *testing.T) {
	payload := []byte("payload")
	b := make([]byte, 16)
	binary.BigEndian.PutUint32(b[:4], 1)
	copy(b[4:8], "mdat")
	binary.BigEndian.PutUint64(b[8:16], uint64(16+len(payload)))
	data := bytes.Join([][]byte{ftyp("avif", "avif"), box("meta", make([]byte, 4)), append(b, payload...)}, nil)
	if err := VerifyAVIF(bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
}

func TestIsAVIFBrandSkipsMinorVersion(t *testing.T) {
	// The minor version holds the bytes "avif", which must not count as a brand.
	if isAVIFBrand([]byte("mp42" + "avif" + "isom")) {
		t.Fatal("minor version read as a brand")
	}
}
