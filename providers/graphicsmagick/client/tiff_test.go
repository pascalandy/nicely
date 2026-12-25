package client

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
)

// byteOrder reads and appends numbers.
type byteOrder interface {
	binary.ByteOrder
	binary.AppendByteOrder
}

// twoPages makes a TIFF file with two pages. The first one names a path, and the second one a short name in its entry.
func twoPages(order byteOrder, mark string) []byte {
	entry := func(page, tag uint16, count uint32, value []byte) []byte {
		b := order.AppendUint16(nil, page)
		b = order.AppendUint16(order.AppendUint16(b, tag), typeText)
		return append(order.AppendUint32(b, count), value...)
	}
	data := order.AppendUint32([]byte(mark), 8)
	data = append(data, entry(1, tagDocumentName, 8, order.AppendUint32(nil, 26))...)
	data = append(order.AppendUint32(data, 34), "/tmp/x1\x00"...)
	data = append(data, entry(1, tagDocumentName, 3, []byte("/t\x00\x00"))...)
	return order.AppendUint32(data, 0)
}

func TestRenameDocument(t *testing.T) {
	for mark, order := range map[string]byteOrder{"II*\x00": binary.LittleEndian, "MM\x00*": binary.BigEndian} {
		data := twoPages(order, mark)
		size := len(data)
		if err := renameDocument(data); err != nil || len(data) != size || bytes.Contains(data, []byte("/t")) || !bytes.Contains(data, []byte("image\x00\x00\x00")) || !bytes.Contains(data, []byte("im\x00\x00")) {
			t.Errorf("%q: %v %q", mark, err, data)
		}
		for cut := range size {
			if err := renameDocument(slices.Clone(twoPages(order, mark)[:cut])); err == nil {
				t.Errorf("%q cut at %d passed", mark, cut)
			}
		}
	}
	loop := twoPages(binary.LittleEndian, "II*\x00")
	binary.LittleEndian.PutUint32(loop[len(loop)-4:], 8)
	if err := renameDocument(loop); err == nil {
		t.Error("a loop of pages passed")
	}
}
