package client

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func wav(form uint32, chunks ...string) string {
	return "RIFF" + string(binary.LittleEndian.AppendUint32(nil, form)) + "WAVE" + strings.Join(chunks, "")
}

func chunk(name string, size uint32, body string) string {
	return name + string(binary.LittleEndian.AppendUint32(nil, size)) + body
}

func TestReadLength(t *testing.T) {
	const piped = 1<<32 - 1
	format, sound := chunk("fmt ", 4, "abcd"), chunk("data", 8, "12345678")
	tag := func(size byte, flags string) string {
		return "ID3\x04\x00" + flags + "\x00\x00\x00" + string(size) + strings.Repeat("t", int(size))
	}
	flac := func(samples string) string {
		return "fLaC\x00\x00\x00\x22" + strings.Repeat("\x10", 13) + samples + "more"
	}
	path := filepath.Join(t.TempDir(), "a")
	for name, tc := range map[string]struct {
		data   string
		kind   length
		broken bool
	}{
		"wav":                   {wav(32, format, sound), stated, false},
		"size of all":           {wav(40, format, sound), stated, false},
		"later chunk":           {wav(46, format, chunk("data", 7, "1234567\x00"), chunk("LIST", 6, "abcdef")), stated, false},
		"cut":                   {wav(32, format, sound)[:38], stated, true},
		"form too large":        {wav(41, format, sound), stated, true},
		"form too small":        {wav(23, format, sound), stated, true},
		"data too large":        {wav(0, format, chunk("data", 9, "12345678")), stated, true},
		"data too small":        {wav(32, format, chunk("data", 2, "\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c")), stated, true},
		"piped":                 {wav(piped, format, chunk("data", piped, "123")), unstated, false},
		"piped, sizes 0":        {wav(0, format, chunk("data", 0, "123")), unstated, false},
		"aac":                   {"\xff\xf1\x50\x80........", guessed, false},
		"aac after tags":        {tag(9, "\x00") + tag(5, "\x00") + strings.Repeat("\x00", 5000) + "\xff\xf9\x50\x80........", guessed, false},
		"mp3 without a count":   {tag(3, "\x10") + "0123456789\xff\xfb\x90\x64" + strings.Repeat("\x00", 99), guessed, false},
		"mp3 with a count":      {"\xff\xfb\x90\x64" + strings.Repeat("\x00", 32) + "Xing", stated, false},
		"mp3 with another name": {"\xff\xfb\x90\x64" + strings.Repeat("\x00", 32) + "VBRI", stated, false},
		"mp2":                   {"\xff\xfd\x90\x64" + strings.Repeat("\x00", 32), unstated, false},
		"ogg":                   {"OggS" + strings.Repeat("\x00", 32), unstated, false},
		"mp4":                   {"\x00\x00\x00\x20ftypM4A ....", stated, false},
		"aiff":                  {"FORM....AIFF", stated, false},
		"au":                    {".snd\x00\x00\x00\x18\x00\x00\x00\x09", stated, false},
		"au of a pipe":          {".snd\x00\x00\x00\x18\xff\xff\xff\xff", unstated, false},
		"flac":                  {flac("\xf0\x00\x00\x00\x09"), stated, false},
		"flac of a pipe":        {flac("\xf0\x00\x00\x00\x00"), unstated, false},
		"zero bytes":            {strings.Repeat("\x00", 9000), unstated, false},
		"wma":                   {"\x30\x26\xb2\x75\x8e\x66\xcf\x11....", unstated, false},
		"nothing":               {"", unstated, false},
	} {
		if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
			t.Fatal(err)
		}
		if kind, broken, err := readLength(path); err != nil || kind != tc.kind || broken != tc.broken {
			t.Errorf("%s: %d %v %v", name, kind, broken, err)
		}
	}
}
