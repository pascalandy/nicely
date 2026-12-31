package client

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"testing"
)

// Like libarchive, use a ZIP64 trailer with small sizes, zero local sizes
// and a wide data descriptor even though the central entry fits in ZIP32.
func TestZIP64Directory(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("a.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write([]byte("<a/>")); err != nil {
		t.Fatal(err)
	}
	if err = zw.Close(); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	if n, err := verifyZIPStructure(raw); err != nil || n != 1 {
		t.Fatalf("ZIP32: %d %v", n, err)
	}
	le := binary.LittleEndian
	old := len(raw) - 22
	cd := int(le.Uint32(raw[old+16:]))
	// Repacking an entry can retain version 4.5 with a 32-bit descriptor.
	le.PutUint16(raw[4:], 45)
	le.PutUint16(raw[cd+6:], 45)
	if n, err := verifyZIPStructure(raw); err != nil || n != 1 {
		t.Fatalf("repacked ZIP32: %d %v", n, err)
	}
	data := bytes.Clone(raw[:cd-8])
	data = le.AppendUint64(data, uint64(le.Uint32(raw[cd-8:])))
	data = le.AppendUint64(data, uint64(le.Uint32(raw[cd-4:])))
	le.PutUint16(data[4:], 45)
	start := len(data)
	data = append(data, raw[cd:old]...)
	le.PutUint16(data[start+6:], 45)
	end := len(data)
	data = le.AppendUint32(data, 0x06064b50)
	data = le.AppendUint64(data, 44)
	data = le.AppendUint16(data, 45)
	data = le.AppendUint16(data, 45)
	for _, v := range []uint64{0, 1, 1, uint64(end - start), uint64(start)} {
		data = le.AppendUint64(data, v)
	}
	locator := len(data)
	data = le.AppendUint32(data, 0x07064b50)
	data = le.AppendUint32(data, 0)
	data = le.AppendUint64(data, uint64(end))
	data = le.AppendUint32(data, 1)
	classic := len(data)
	data = append(data, raw[old:]...)
	le.PutUint32(data[classic+16:], uint32(start))
	if n, err := verifyZIPStructure(data); err != nil || n != 1 {
		t.Fatalf("ZIP64: %d %v", n, err)
	}
	for _, off := range []int{start - 1, end, end + 4, end + 16, end + 24, end + 32, end + 40, end + 48, locator + 4, locator + 8, locator + 15, locator + 16, classic + 16} {
		data[off] ^= 1
		if _, err := verifyZIPStructure(data); err == nil {
			t.Fatalf("accepted mutation at %d", off)
		}
		data[off] ^= 1
	}
	for i := classic + 8; i < classic+20; i++ {
		data[i] = 0xff
	}
	if n, err := verifyZIPStructure(data); err != nil || n != 1 {
		t.Fatalf("ZIP64 sentinels: %d %v", n, err)
	}
}

func TestZIP64CentralEntry(t *testing.T) {
	le := binary.LittleEndian
	const sentinel = 0xffffffff
	extra := []byte{1, 0, 16, 0}
	extra = le.AppendUint64(extra, 1<<33)
	extra = le.AppendUint64(extra, 1<<34)
	u, c, o, err := centralSizes(extra, sentinel, 7, sentinel)
	if err != nil || u != 1<<33 || c != 7 || o != 1<<34 {
		t.Fatalf("ZIP64 entry: %d %d %d %v", u, c, o, err)
	}
	if _, _, _, err := centralSizes(extra, sentinel, sentinel, sentinel); err == nil {
		t.Fatal("accepted missing offset")
	}
	if _, _, _, err := centralSizes(extra[:19], sentinel, 7, sentinel); err == nil {
		t.Fatal("accepted truncated extra field")
	}
}
