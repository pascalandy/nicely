package client

import (
	"bufio"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestW64(t *testing.T) {
	chunk := func(name string, size uint64, body string) string {
		head := make([]byte, 24)
		copy(head, name)
		binary.LittleEndian.PutUint64(head[16:], size)
		return string(head) + body
	}
	file := func(size uint64, body string) string { return chunk("riff", size, strings.Repeat("w", 16)) + body }
	format := chunk("fmt ", 28, "abcd\x00\x00\x00\x00")
	for name, tc := range map[string]struct {
		data string
		want state
	}{
		"whole":        {file(104, format+chunk("data", 32, "12345678")), whole},
		"odd sound":    {file(104, format+chunk("data", 29, "12345678")), whole},
		"long sound":   {file(104, format+chunk("data", 40, "12345678")), damaged},
		"long format":  {file(104, chunk("fmt ", 99, "abcdefgh")+chunk("data", 32, "12345678")), damaged},
		"tiny chunk":   {file(104, chunk("fmt ", 3, "abcdefgh")+chunk("data", 32, "12345678")), damaged},
		"cut":          {file(104, format+chunk("data", 32, "1234567")), damaged},
		"no sound":     {file(72, format), damaged},
		"sound behind": {file(104, format+chunk("data", 32, "12345678"+strings.Repeat("x", 40))), unknown},
		"short head":   {"riff", damaged},
	} {
		if got := checkW64(bufio.NewReader(strings.NewReader(tc.data)), int64(len(tc.data))); got != tc.want {
			t.Errorf("%s: got %d", name, got)
		}
	}
}

func TestAIFFSamples(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a")
	for data, want := range map[string]int64{
		"FORM\x00\x00\x00\x00AIFFANNO\x00\x00\x00\x01x\x00COMM\x00\x00\x00\x12\x00\x01\x00\x00\x01\x02\x00\x10": 258,
		"FORM\x00\x00\x00\x00AIFCCOMM\x00\x00\x00\x12\x00\x01\x00\x00\x01\x02\x00\x10":                          0, "FORM": 0,
	} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, ok := aiffSamples(path); got != want || ok != (want > 0) {
			t.Errorf("%q: %d %v", data, got, ok)
		}
	}
}

func TestTooLong(t *testing.T) {
	for text, want := range map[string]string{
		"repeat 8639": "", "repeat 8641": "repeat", "repeat 1e9": "repeat", "pad 86000": "", "pad 0 24:00:00": "pad", "pad 9e9s@1": "pad", "delay 1 90000": "delay",
		"synth 90000 sine 440": "", "speed 0.00001": "speed", "speed -99999c": "speed", "tempo 0.5": "", "stretch 99999": "stretch",
		"speed 0": "speed", "bass 90000": "", "repeat": "", "trim 0 1": "",
	} {
		chain, err := parseEffects([]string{text})
		if err != nil {
			t.Fatal(err)
		}
		if got := tooLong(chain, 8000, 10); got != want {
			t.Errorf("%s: %q", text, got)
		}
	}
	if got := tooLong([]effect{{words: []string{"repeat", "99"}}, {words: []string{"repeat", "99"}}}, 8000, 10); got != "repeat" {
		t.Errorf("twice: %q", got)
	}
}

func TestSameComments(t *testing.T) {
	for _, tc := range []struct {
		want, got string
		same      bool
	}{{"plain text", "Comment=plain text", true}, {"A=1\nB=2", "A=1 B=2", true}, {"A=1", "", false}, {"plain", "other", false}} {
		if sameComments(tc.want, tc.got) != tc.same {
			t.Errorf("%+v", tc)
		}
	}
}

func TestUsableFormats(t *testing.T) {
	for block, want := range map[string]bool{
		"Format: s1\nDescription: Raw audio\nAlso handles: s8 sb\nReads: yes": true, "Format: f4\nAlso handles: f32\nReads: yes": true,
		"Format: ffmpeg\nAlso handles: m4a\nReads: yes": false,
	} {
		if e, ok := parseFormat(block); !ok || e.Usable != want {
			t.Errorf("%q: %+v", block, e)
		}
	}
}
