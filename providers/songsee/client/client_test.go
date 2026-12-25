package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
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

func TestWalkMP3(t *testing.T) {
	tag := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x0a"), make([]byte, 10)...)
	for name, tc := range map[string]struct {
		raw     []byte
		samples int
		cause   string
	}{
		"plain":           {mp3(0, 3), 3 * 1152, ""},
		"listed":          {mp3(3, 3), 4 * 1152, ""},
		"tag":             {append(bytes.Clone(tag), mp3(3, 3)...), 4 * 1152, ""},
		"padding":         {append(make([]byte, 50), mp3(0, 3)...), 3 * 1152, ""},
		"end tag":         {append(mp3(0, 3), append([]byte("TAG"), make([]byte, 125)...)...), 3 * 1152, ""},
		"missing frame":   {mp3(3, 2), 0, "truncated"},
		"tag alone":       {tag, 0, "truncated"},
		"hole":            {append(append(mp3(0, 2), make([]byte, 100)...), mp3(0, 2)...), 0, "damaged"},
		"another rate":    {append(mp3(0, 2), bytes.Repeat(append([]byte{0xFF, 0xFB, 0x94, 0x00}, make([]byte, 380)...), 2)...), 0, "damaged"},
		"MPEG-2 mono":     {bytes.Repeat(append([]byte{0xFF, 0xF3, 0x80, 0xC0}, make([]byte, 204)...), 2), 2 * 576, ""},
		"no frame at all": {[]byte("\xFF\xFB\x00\x00xxxxxxxx"), 0, ""},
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
	chunk := "data\x01\x00\x00\x00x\x00"
	for name, tc := range map[string]struct {
		raw     string
		samples int
		cause   string
	}{
		"empty":           {"", 0, "empty"},
		"short RIFF":      {"RIFF\x00\x00", 0, "truncated"},
		"one data chunk":  {"RIFF\x00\x00\x00\x00WAVEfmt \x02\x00\x00\x00ab" + chunk, -1, ""},
		"two data chunks": {"RIFF\x00\x00\x00\x00WAVE" + chunk + "LIST\x00\x00\x00\x00" + chunk, 0, "chunks"},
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

func TestParseReport(t *testing.T) {
	const read = "input: a\noutput: - (png)\ndecoded: 44100 samples @ 22050 Hz\n"
	for text, want := range map[string]audio{
		read: {44100, 22050, 44100},
		read + "slice: 0.50s + 0.25s => 5512 samples\n":  {44100, 22050, 5512},
		read + "slice: 0.50s + 0.25s => 0 samples\n":     {},
		read + "slice: 0.50s + 0.25s => 44101 samples\n": {},
		read + "more\n":                                {},
		"decoded: 0 samples @ 22050 Hz\n":              {},
		"decoded: many samples\n":                      {},
		"slice: 0.50s + 0.25s => 5512 samples\n":       {},
		"decoded: 9 samples @ 9 Hz\noutput: - (png)\n": {},
		"": {},
	} {
		if got, err := parseReport(text); (err != nil) != (want == audio{}) || err == nil && got != want {
			t.Errorf("%q: %+v %v", text, got, err)
		}
	}
}

func TestStderr(t *testing.T) {
	for message, want := range map[string]string{
		"unsupported audio format; ffmpeg fallback failed: fork/exec /dev/null: permission denied": "format",
		"wav: unsupported format 2":     "format",
		"wav: unsupported bit depth 12": "format",
		"mp3: free bitrate format is not supported. Header word is 0xfffb0000 at position 0": "format",
		"mp3: MPEG version 2.5 is not supported":                                             "format",
		"mp3: only layer3 (want 1; got 2) is supported":                                      "format",
		`wav: truncated "data" chunk (declared 88200, remaining 19956)`:                      "truncated",
		"wav: incomplete sample frame":                                                       "damaged",
		"EOF":                                                                                "damaged",
		"unexpected EOF":                                                                     "damaged",
		"no samples decoded":                                                                 "empty",
		"non-finite loudness sample":                                                         "samples",
		"runtime: out of memory":                                                             "",
	} {
		err := mapStderr("a", []byte("input: a\nsongsee: "+message+"\n"))
		var format *FormatError
		var bad *AudioError
		got := ""
		if errors.As(err, &format) {
			got = "format"
		} else if errors.As(err, &bad) {
			got = bad.Cause
		}
		if got != want {
			t.Errorf("%q: %q", message, got)
		}
	}
}

func TestCheckImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 70))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	encoded := func(format string) []byte {
		var b bytes.Buffer
		err := png.Encode(&b, img)
		if format == "jpg" {
			b.Reset()
			err = jpeg.Encode(&b, img, nil)
		}
		if err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	for _, format := range []string{"png", "jpg"} {
		if mean, blank, err := checkImage(encoded(format), format, 64, 70); mean != 255 || !blank || err != nil {
			t.Errorf("%s: %v %v %v", format, mean, blank, err)
		}
	}
	for i := range img.Pix[:len(img.Pix)/2] {
		if i%4 != 3 {
			img.Pix[i] = 0
		}
	}
	for _, format := range []string{"png", "jpg"} {
		raw := encoded(format)
		if mean, blank, err := checkImage(raw, format, 64, 70); mean < 127 || mean > 128 || blank || err != nil {
			t.Errorf("%s: %v %v %v", format, mean, blank, err)
		}
		if _, _, err := checkImage(raw, format, 70, 64); err == nil {
			t.Errorf("%s: another size passes", format)
		}
		if _, _, err := checkImage(append(bytes.Clone(raw), "junk"...), format, 64, 70); err == nil {
			t.Errorf("%s: trailing data passes", format)
		}
		for n := range raw {
			if _, _, err := checkImage(bytes.Clone(raw[:n]), format, 64, 70); err == nil {
				t.Fatalf("%s: a cut at byte %d of %d passes", format, n, len(raw))
			}
		}
	}
}

func TestArguments(t *testing.T) {
	for want, o := range map[string]Options{
		"--viz=spectrogram --style=classic --format=png --width=1920 --height=1080 --window=2048 --hop=512": {},
		"--viz=mfcc,mel --style=claw --format=png --width=64 --height=65 --window=128 --hop=1 --start=0.5 --duration=0.25 --min-freq=20 --max-freq=200.5": {
			Views: []string{"mfcc", "mel"}, Style: "claw", Width: "64", Height: "65", Window: "128", Hop: "1", Start: "0.5", Duration: "0.25", MinFreq: "20", MaxFreq: "200.5",
		},
	} {
		s, err := o.prepare("x.PNG")
		if got := strings.Join(s.args, " "); err != nil || got != want {
			t.Errorf("%v\ngot  %s\nwant %s", err, got, want)
		}
	}
	for count, want := range map[int][2]int{1: {1, 1}, 2: {2, 1}, 3: {2, 2}, 5: {3, 2}, 7: {3, 3}, 9: {3, 3}} {
		if s, err := (Options{Views: views[:count]}).prepare("x.jpeg"); err != nil || [2]int{s.Columns, s.Rows} != want || s.format != "jpg" {
			t.Errorf("%d views: %+v %v", count, s, err)
		}
	}
}

func TestFit(t *testing.T) {
	a := audio{samples: 44100, rate: 22050}
	for name, tc := range map[string]struct {
		options Options
		audio   audio
		drawn   int
		hint    string
	}{
		"whole":        {Options{}, a, 44100, ""},
		"part":         {Options{Start: "0.5", Duration: "0.25"}, a, 5512, ""},
		"past the end": {Options{Start: "1.5", Duration: "9"}, a, 11025, ""},
		"start":        {Options{Start: "2"}, a, 0, "start"},
		"short":        {Options{Duration: "0.00001"}, a, 0, "duration"},
		"high start":   {Options{MinFreq: "11025"}, a, 0, "nyquist"},
		"high end":     {Options{MaxFreq: "11026"}, a, 0, "nyquist"},
		"half rate":    {Options{MaxFreq: "11025"}, a, 44100, ""},
		"narrow":       {Options{MinFreq: "5000", MaxFreq: "5001"}, a, 0, "narrow"},
		"from zero":    {Options{MaxFreq: "10"}, a, 0, "narrow"},
		"hour":         {Options{}, audio{samples: 158_760_000, rate: 44100}, 0, "memory"},
		"coarse hour":  {Options{Hop: "2048"}, audio{samples: 158_760_000, rate: 44100}, 158_760_000, ""},
	} {
		s, err := tc.options.prepare("x.png")
		if err != nil {
			t.Fatal(name, err)
		}
		drawn, err := s.fit(tc.audio)
		var refused *UsageError
		if errors.As(err, &refused) != (tc.hint != "") || refused != nil && refused.Hint != tc.hint || drawn != tc.drawn {
			t.Errorf("%s: %d %+v", name, drawn, refused)
		}
	}
}
