package client

import (
	"encoding/binary"
	"errors"
	"testing"
)

// tiff builds two pages of one byte each. Each page has a strip and a value outside its entry.
func tiff(order binary.AppendByteOrder, mark string) []byte {
	data := order.AppendUint32([]byte(mark), 8)
	for page := range 2 {
		base := uint32(8 + 52*page)
		data = order.AppendUint16(data, 3)
		for _, entry := range [][4]uint32{{273, 4, 1, base + 50}, {279, 4, 1, 1}, {282, 5, 1, base + 42}} {
			data = order.AppendUint16(data, uint16(entry[0]))
			data = order.AppendUint16(data, uint16(entry[1]))
			data = order.AppendUint32(data, entry[2])
			data = order.AppendUint32(data, entry[3])
		}
		next := base + 52
		if page == 1 {
			next = 0
		}
		data = order.AppendUint32(data, next)
		data = append(data, make([]byte, 10)...)
	}
	return data
}

func TestContainers(t *testing.T) {
	jpeg := "\xff\xd8\xff\xe0\x00\x04\xff\xd9\xff\xda\x00\x02a\xff\x00b\xff\xd0c\xff\xd9"
	gif := "GIF89a\x01\x00\x01\x00\x80\x00\x00abcdef\x21\xf9\x01\x3b\x00\x2c\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02;;\x00\x3b"
	bmp := "BM\x08\x00\x00\x00ab"
	for name, tc := range map[string]struct {
		format, valid string
		// slack counts the last bytes whose loss cuts no declared part.
		slack int
	}{
		"jpeg":          {"jpeg", jpeg, 0},
		"gif":           {"gif", gif, 0},
		"bmp":           {"bmp", bmp, 0},
		"little endian": {"tiff", string(tiff(binary.LittleEndian, "II*\x00")), 1},
		"big endian":    {"tiff", string(tiff(binary.BigEndian, "MM\x00*")), 1},
	} {
		t.Run(name, func(t *testing.T) {
			complete := containers[tc.format]
			if !complete([]byte(tc.valid)) {
				t.Fatal("refused a complete file")
			}
			for cut := range len(tc.valid) - tc.slack {
				if complete([]byte(tc.valid[:cut])) {
					t.Errorf("accepted a file cut at byte %d of %d", cut, len(tc.valid))
				}
			}
			if tc.format != "bmp" && !complete([]byte(tc.valid+"more")) {
				t.Error("refused bytes after the end")
			}
		})
	}
	loop := tiff(binary.LittleEndian, "II*\x00")
	binary.LittleEndian.PutUint32(loop[8+52+38:], 8)
	if tiffComplete(loop) {
		t.Error("accepted a chain of pages that never ends")
	}
	header := "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x00\x00\x00\x00"
	if !pngHeaderIntact([]byte(header+"\x3a\x7e\x9b\x55")) || pngHeaderIntact([]byte(header+"\x3a\x7e\x9b\x56")) {
		t.Error("the checksum of the PNG header has no effect")
	}
	if bmpComplete([]byte("BM\x07\x00\x00\x00ab")) {
		t.Error("accepted a BMP with another declared size")
	}
}

func TestStderrRules(t *testing.T) {
	for _, rule := range stderrRules {
		var path *PathError
		var usage *UsageError
		err := mapStderr("x", 1, []byte("ERROR: "+rule.pattern+" (x)"))
		refused := errors.As(err, &path) && path.Code == rule.code
		if tooLarge := errors.As(err, &usage) && usage.Field == "size"; !refused && !tooLarge {
			t.Errorf("%q gave %v", rule.pattern, err)
		}
	}
}
