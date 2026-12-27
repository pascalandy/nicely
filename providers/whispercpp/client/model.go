package client

import (
	"bufio"
	"encoding/binary"
	"io"
	"os"
)

// Read the GGML directory interleaved with the weights. Seek over tensor
// payloads so a dry run does not load a multi-gigabyte model.
func validModel(path string, multilingual bool) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return false
	}
	var h [14]uint32
	if binary.Read(f, le, &h) != nil || h[0] != 0x67676d6c || h[1] < 51864 || h[1] > 51866 || multilingual && h[1] < 51865 {
		return false
	}
	for _, v := range h[2:11] {
		if v == 0 || v > 65536 {
			return false
		}
	}
	if (h[10] != 80 && h[10] != 128) || h[11]%1000 > 40 || h[3] != h[7] || h[3]%h[4] != 0 || h[7]%h[8] != 0 || h[12] != h[10] || h[13] != 201 {
		return false
	}
	if _, err = f.Seek(int64(h[12])*201*4, io.SeekCurrent); err != nil {
		return false
	}
	r := bufio.NewReader(f)
	var vocab uint32
	if binary.Read(r, le, &vocab) != nil || vocab == 0 || vocab > h[1] {
		return false
	}
	for range vocab {
		var n uint32
		if binary.Read(r, le, &n) != nil || !skip(r, int(n)) {
			return false
		}
	}
	_, err = f.Seek(-int64(r.Buffered()), io.SeekCurrent)
	if err != nil {
		return false
	}
	// Eleven global tensors, fifteen per encoder and twenty-four per decoder block.
	tensors := 11 + 15*int(h[5]) + 24*int(h[9])
	var pos int64
	for range tensors {
		var desc [3]uint32
		if binary.Read(f, le, &desc) != nil || desc[0] < 1 || desc[0] > 3 || desc[1] == 0 || desc[1] > 1024 {
			return false
		}
		dims := make([]uint32, desc[0])
		if binary.Read(f, le, dims) != nil {
			return false
		}
		elements := int64(1)
		for _, d := range dims {
			if d == 0 || d > 65536 {
				return false
			}
			elements *= int64(d)
		}
		size := tensorSize(desc[2], elements)
		if size == 0 {
			return false
		}
		pos, err = f.Seek(int64(desc[1])+size, io.SeekCurrent)
		if err != nil || pos > st.Size() {
			return false
		}
	}
	return pos == st.Size()
}

func tensorSize(kind uint32, n int64) int64 {
	switch kind {
	case 0:
		return 4 * n
	case 1, 30:
		return 2 * n
	case 2, 3, 6, 7, 8:
		if n%32 == 0 {
			return n / 32 * map[uint32]int64{2: 18, 3: 20, 6: 22, 7: 24, 8: 34}[kind]
		}
	case 10, 11, 12, 13, 14, 15:
		if n%256 == 0 {
			return n / 256 * [...]int64{84, 110, 144, 176, 210, 292}[kind-10]
		}
	}
	return 0
}
