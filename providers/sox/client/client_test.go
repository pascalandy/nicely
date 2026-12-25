package client

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"slices"
	"strings"
	"testing"
)

func oggPage(number uint32, last bool, body string) []byte {
	page := make([]byte, 28)
	copy(page, "OggS")
	if last {
		page[5] = 4
	}
	binary.LittleEndian.PutUint32(page[18:], number)
	page[26], page[27] = 1, byte(len(body))
	page = append(page, body...)
	sum, table := uint32(0), oggTable()
	for _, b := range page {
		sum = sum<<8 ^ table[byte(sum>>24)^b]
	}
	binary.LittleEndian.PutUint32(page[22:], sum)
	return page
}

func TestOgg(t *testing.T) {
	first, last := oggPage(0, false, "one"), oggPage(1, true, "two")
	flipped := slices.Clone(last)
	flipped[len(flipped)-1] ^= 1
	for name, tc := range map[string]struct {
		data []byte
		want state
	}{
		"whole":     {slices.Concat(first, last), whole},
		"cut page":  {slices.Concat(first, last[:len(last)-1]), damaged},
		"no end":    {first, damaged},
		"hole":      {slices.Concat(first, oggPage(2, true, "x")), damaged},
		"flip":      {slices.Concat(first, flipped), damaged},
		"no header": {[]byte("text"), damaged},
	} {
		if got := checkOgg(bufio.NewReader(bytes.NewReader(tc.data))); got != tc.want {
			t.Errorf("%s: got %d", name, got)
		}
	}
}

// mp3Frame makes a frame of 417 bytes: MPEG-1 layer III, 128 kbit/s, 44100 Hz.
func mp3Frame(text string) string {
	return "\xff\xfb\x90\x00" + strings.Repeat("\x00", 32) + text + strings.Repeat("\x00", 417-36-len(text))
}

func TestMPEG(t *testing.T) {
	frame, info := mp3Frame(""), mp3Frame("Info\x00\x00\x00\x01\x00\x00\x00\x02")
	for name, tc := range map[string]struct {
		data string
		want state
	}{
		"plain":           {frame + frame, unknown},
		"declared":        {info + frame + frame, whole},
		"tags":            {"ID3\x03\x00\x00\x00\x00\x00\x02xx" + info + frame + frame + "TAG" + strings.Repeat(" ", 125), whole},
		"lost a frame":    {info + frame, damaged},
		"cut":             {frame + frame[:300], damaged},
		"cut in a header": {frame + "\xff\xfb", damaged},
		"hole":            {frame + frame[:300] + frame + frame + frame, damaged},
		"zeros":           {frame + strings.Repeat("\x00", 300) + frame + frame, damaged},
		"cut tag":         {"ID3\x03\x00\x00\x00\x00\x7f\x7fxx", damaged},
	} {
		if got := checkMPEG(bufio.NewReader(strings.NewReader(tc.data))); got != tc.want {
			t.Errorf("%s: got %d", name, got)
		}
	}
}

func TestCAF(t *testing.T) {
	chunk := func(name string, size int64, body string) string {
		return name + string(binary.BigEndian.AppendUint64(nil, uint64(size))) + body
	}
	for name, tc := range map[string]struct {
		data string
		want state
	}{
		"whole":    {"caff\x00\x01\x00\x00" + chunk("desc", 2, "ab") + chunk("data", 3, "abc"), whole},
		"cut":      {"caff\x00\x01\x00\x00" + chunk("data", 9, "abc"), damaged},
		"open":     {"caff\x00\x01\x00\x00" + chunk("data", -1, "abc"), unknown},
		"tail":     {"caff\x00\x01\x00\x00" + chunk("data", 3, "abc") + "free", whole},
		"no sound": {"caff\x00\x01\x00\x00" + "desc", damaged},
	} {
		if got := checkCAF(bufio.NewReader(strings.NewReader(tc.data)), int64(len(tc.data))); got != tc.want {
			t.Errorf("%s: got %d", name, got)
		}
	}
}

func TestPartPath(t *testing.T) {
	for pattern, want := range map[string]string{
		"a.wav": "a007.wav", "a%n.wav": "a07.wav", "%1n-a.wav": "7-a.wav", "d%4n/a%4n.wav": "d%4n/a0007.wav", "a": "a007", "a.b/c": "a.b/c007",
	} {
		if got := partPath(pattern, 7); got != want {
			t.Errorf("%s: got %s, want %s", pattern, got, want)
		}
	}
}

func TestSplit(t *testing.T) {
	for text, want := range map[string][]string{
		"bass 6": {"bass", "6"}, ` a "b c"  'd "e' `: {"a", "b c", `d "e`}, `a ""`: {"a", ""}, "": nil,
	} {
		if got, ok := split(text); !ok || !slices.Equal(got, want) {
			t.Errorf("%q: got %q", text, got)
		}
	}
	if _, ok := split(`a "b`); ok {
		t.Error("an open quote passed")
	}
}

func TestMeter(t *testing.T) {
	data := binary.LittleEndian.AppendUint32(nil, 1<<30)
	data = append(data, data...)
	m := newMeter()
	for _, part := range [][]byte{data[:3], data[3:7], data[7:]} {
		if n, err := m.Write(part); n != len(part) || err != nil {
			t.Fatal(n, err)
		}
	}
	if m.count != 2 || m.peak != 0.5 || m.rms() != 0.5 {
		t.Errorf("got %+v", m)
	}
}

func TestOrder(t *testing.T) {
	for _, tc := range []struct {
		name    string
		layout  layout
		writing bool
		ok      bool
	}{
		{"al", layout{flipBits: true}, true, true},
		{"la", layout{flipBits: true}, true, false},
		{"la", layout{flipHalfs: true}, true, true},
		{"vox", layout{flipHalfs: true}, true, false},
		{"vox", layout{flipHalfs: true}, false, true},
		{"s16", layout{flipBits: true}, true, false},
		{"s16", layout{endian: "big"}, true, true},
		{"u8", layout{endian: "big"}, true, false},
		{"raw", layout{endian: "big", bits: 24}, false, true},
		{"wav", layout{endian: "big"}, true, true},
		{"flac", layout{endian: "big"}, true, false},
	} {
		f, _ := pickFormat("", tc.name)
		if err := f.checkOrder(tc.layout, tc.writing); (err == nil) != tc.ok {
			t.Errorf("%s %+v: %v", tc.name, tc.layout, err)
		}
	}
}
