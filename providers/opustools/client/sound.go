package client

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"math"
)

// readSound compares a file of opusdec with the plan, reads every sample, and gives the highest one. Full scale is 1.
func readSound(file io.Reader, want Decoded, wav bool) (float64, error) {
	r := bufio.NewReaderSize(file, 1<<16)
	if wav {
		if err := readHeader(r, want); err != nil {
			return 0, err
		}
	}
	peak := 0.0
	sample := make([]byte, want.Bits/8)
	for range want.Frames * int64(want.Channels) {
		if _, err := io.ReadFull(r, sample); err != nil {
			return 0, errDrift
		}
		value := 0.0
		if want.Bits == 32 {
			value = float64(math.Float32frombits(binary.LittleEndian.Uint32(sample)))
		} else {
			value = float64(int16(binary.LittleEndian.Uint16(sample))) / 32768
		}
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return 0, errDrift
		}
		peak = max(peak, math.Abs(value))
	}
	if _, err := r.ReadByte(); !errors.Is(err, io.EOF) {
		return 0, errDrift
	}
	return peak, nil
}

// readHeader reads the two chunks before the samples. A layout with more than two channels or with floats has the long form.
func readHeader(r io.Reader, want Decoded) error {
	head := make([]byte, 20)
	if _, err := io.ReadFull(r, head); err != nil {
		return errDrift
	}
	size := binary.LittleEndian.Uint32(head[16:])
	if string(head[:4]) != "RIFF" || string(head[8:16]) != "WAVEfmt " || size != 16 && size != 40 {
		return errDrift
	}
	rest := make([]byte, size+8)
	if _, err := io.ReadFull(r, rest); err != nil {
		return errDrift
	}
	word := func(at uint32) int { return int(binary.LittleEndian.Uint16(rest[at:])) }
	long := func(b []byte) int64 { return int64(binary.LittleEndian.Uint32(b)) }
	kind := word(0)
	if kind == 0xfffe && size == 40 {
		kind = word(24)
	}
	wantKind := 1
	if want.Bits == 32 {
		wantKind = 3
	}
	data := want.Frames * int64(want.Channels*want.Bits/8)
	if kind != wantKind || word(2) != want.Channels || long(rest[4:]) != int64(want.Rate) || word(14) != want.Bits ||
		string(rest[size:size+4]) != "data" || long(rest[size+4:]) != data || long(head[4:]) != data+20+int64(size) {
		return errDrift
	}
	return nil
}
