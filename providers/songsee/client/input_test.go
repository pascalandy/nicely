package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// mp3 builds frames of 128 kbit/s at 44.1 kHz. The first one can list the frames that follow.
func mp3(listed, sound int) []byte {
	frame := append([]byte{0xFF, 0xFB, 0x90, 0x00}, make([]byte, 413)...)
	var raw []byte
	if listed > 0 {
		head := bytes.Clone(frame)
		copy(head[36:], "Xing\x00\x00\x00\x01")
		binary.BigEndian.PutUint32(head[44:], uint32(listed))
		raw = head
	}
	return append(raw, bytes.Repeat(frame, sound)...)
}

// checked is mp3 with a CRC in each frame, which moves the list by two bytes.
func checked(listed, sound int) []byte {
	raw := mp3(listed, sound)
	for at := 0; at < len(raw); at += 417 {
		raw[at+1] = 0xFA
	}
	copy(raw[38:50], bytes.Clone(raw[36:48]))
	return raw
}

func TestWalkMP3(t *testing.T) {
	tag := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x0a"), make([]byte, 10)...)
	id3v1 := append([]byte("TAG"), make([]byte, 125)...)
	ape := append([]byte("APETAGEX\xd0\x07\x00\x00\x20\x00\x00\x00"), make([]byte, 16)...)
	for name, tc := range map[string]struct {
		raw     []byte
		samples int
		cause   string
	}{
		"plain":            {mp3(0, 3), 3 * 1152, ""},
		"listed":           {mp3(3, 3), 4 * 1152, ""},
		"tag":              {append(bytes.Clone(tag), mp3(3, 3)...), 4 * 1152, ""},
		"padding":          {append(append(bytes.Clone(tag), make([]byte, 50)...), mp3(0, 3)...), 3 * 1152, ""},
		"zeros at the end": {append(mp3(3, 3), make([]byte, 50)...), 4 * 1152, ""},
		"APE tag":          {append(mp3(0, 3), ape...), 3 * 1152, ""},
		"both end tags":    {append(append(mp3(0, 3), ape...), id3v1...), 3 * 1152, ""},
		"ID3 footer":       {append(append([]byte("ID3\x04\x00\x10\x00\x00\x00\x00"), "3DI\x04\x00\x10\x00\x00\x00\x00"...), mp3(3, 3)...), 4 * 1152, ""},
		"ID3 size":         {append([]byte("ID3\x04\x00\x00\x00\x00\x00\x80"), mp3(3, 3)...), 0, "damaged"},
		"junk after ID3":   {append(append(bytes.Clone(tag), bytes.Repeat([]byte{0xAA}, 417)...), mp3(0, 3)...), 0, "damaged"},
		"damaged end":      {append(mp3(0, 2), append([]byte{0, 0xFB, 0x90, 0}, bytes.Repeat([]byte{1}, 413)...)...), 0, "damaged"},
		"cut before tag":   {append(mp3(0, 3)[:1000], id3v1...), 0, "truncated"},
		"extra frame":      {mp3(3, 4), 0, "damaged"},
		"CRC":              {checked(3, 3), 4 * 1152, ""},
		"CRC, cut":         {checked(3, 2), 0, "truncated"},
		"end tag":          {append(mp3(0, 3), id3v1...), 3 * 1152, ""},
		"missing frame":    {mp3(3, 2), 0, "truncated"},
		"tag alone":        {tag, 0, "truncated"},
		"hole":             {append(append(mp3(0, 2), make([]byte, 100)...), mp3(0, 2)...), 0, "damaged"},
		"another rate":     {append(mp3(0, 2), bytes.Repeat(append([]byte{0xFF, 0xFB, 0x94, 0x00}, make([]byte, 380)...), 2)...), 0, "damaged"},
		"MPEG-2 mono":      {bytes.Repeat(append([]byte{0xFF, 0xF3, 0x80, 0xC0}, make([]byte, 204)...), 2), 2 * 576, ""},
		"no frame at all":  {[]byte("\xFF\xFB\x00\x00xxxxxxxx"), 0, ""},
	} {
		if samples, cause := walkMP3(tc.raw); samples != tc.samples || cause != tc.cause {
			t.Errorf("%s: %d %q", name, samples, cause)
		}
	}
	whole := mp3(3, 3)
	for n := 417; n < len(whole); n++ {
		if _, cause := walkMP3(whole[:n]); cause != "truncated" {
			t.Fatalf("a cut at byte %d gives %q", n, cause)
		}
	}
}

func TestInspect(t *testing.T) {
	riff := func(chunks string) string {
		return "RIFF" + string(binary.LittleEndian.AppendUint32(nil, uint32(4+len(chunks)))) + "WAVE" + chunks
	}
	const format, chunk = "fmt \x02\x00\x00\x00ab", "data\x01\x00\x00\x00x\x00"
	for name, tc := range map[string]struct {
		raw     string
		samples int
		cause   string
	}{
		"empty":           {"", 0, "empty"},
		"short RIFF":      {"RIFF\x00\x00", 0, "truncated"},
		"one data chunk":  {riff(format + chunk), -1, ""},
		"no pad byte":     {riff(format + chunk[:9]), -1, ""},
		"two data chunks": {riff(chunk + "LIST\x00\x00\x00\x00" + chunk), 0, "chunks"},
		"long RIFF size":  {riff(format + chunk)[:30], 0, "truncated"},
		"short RIFF size": {riff(format+chunk) + "more", 0, "damaged"},
		"short data size": {riff(format + "data\x02\x00\x00\x00abcdef"), 0, "truncated"},
		"cut last chunk":  {riff(format + chunk + "LIST\x09\x00\x00\x00ab"), 0, "truncated"},
		"other":           {"fLaC", -1, ""},
		"one byte":        {"\xFF", -1, ""},
		"MP3":             {string(mp3(0, 2)), 2304, ""},
		"cut MP3":         {string(mp3(0, 2)[:800]), 0, "truncated"},
	} {
		path := filepath.Join(t.TempDir(), "x")
		if err := os.WriteFile(path, []byte(tc.raw), 0o600); err != nil {
			t.Fatal(err)
		}
		samples, err := inspect(path)
		var bad *AudioError
		if errors.As(err, &bad) != (tc.cause != "") || bad != nil && bad.Cause != tc.cause || samples != tc.samples {
			t.Errorf("%s: %d %+v", name, samples, bad)
		}
	}
}
