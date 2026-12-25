package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func feed(p *pamReader, data string, step int) (decoded, error) {
	for len(data) > 0 {
		n := min(step, len(data))
		_, _ = p.Write([]byte(data[:n]))
		data = data[n:]
	}
	return p.finish()
}

func pam(w, h, depth, maxval string, pixels string) string {
	return "P7\nWIDTH " + w + "\nHEIGHT " + h + "\nDEPTH " + depth + "\nMAXVAL " + maxval + "\nTUPLTYPE X\nENDHDR\n" + pixels
}

func TestPAMFramesInAnyChunkSize(t *testing.T) {
	frame := pam("2", "2", "3", "255", "ENDHDR\n12345")
	for _, step := range []int{1, 7, 64, 1 << 16} {
		got, err := feed(&pamReader{}, frame+frame, step)
		if want := (decoded{2, 2, 3, 8, 2}); err != nil || got != want {
			t.Fatalf("step %d: got %+v, %v", step, got, err)
		}
	}
	deep, err := feed(&pamReader{}, pam("1", "1", "2", "65535", "abcd"), 3)
	if err != nil || deep.bitDepth != 16 || deep.channels != 2 {
		t.Fatalf("got %+v, %v", deep, err)
	}
}

func TestPAMRefusesDrift(t *testing.T) {
	good := pam("2", "1", "1", "255", "ab")
	for name, data := range map[string]string{
		"empty": "", "no header": strings.Repeat("x", 5000), "truncated": good[:len(good)-1], "trailing": good + "z",
		"bad size": pam("0", "1", "1", "255", ""), "bad maxval": pam("1", "1", "1", "200", "a"),
		"other magic": "P6" + good[2:], "other frame": good + pam("1", "1", "1", "255", "a"),
	} {
		if got, err := feed(&pamReader{}, data, 5); err == nil {
			t.Errorf("%s: accepted as %+v", name, got)
		}
	}
}

func TestPAMComparesEveryChannel(t *testing.T) {
	want := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	want.SetNRGBA(0, 0, color.NRGBA{1, 2, 3, 0})
	want.SetNRGBA(1, 0, color.NRGBA{4, 5, 6, 255})
	if _, err := feed(&pamReader{want: want}, pam("2", "1", "4", "255", "\x01\x02\x03\x00\x04\x05\x06\xff"), 3); err != nil {
		t.Fatal(err)
	}
	for _, pixels := range []string{"\x01\x02\x04\x00\x04\x05\x06\xff", "\x01\x02\x03\x00\x04\x05\x06\xfe"} {
		if _, err := feed(&pamReader{want: want}, pam("2", "1", "4", "255", pixels), 3); err == nil {
			t.Fatalf("accepted %x", pixels)
		}
	}
	if _, err := feed(&pamReader{want: want}, pam("1", "1", "4", "255", "\x01\x02\x03\x00"), 3); err == nil {
		t.Fatal("accepted other dimensions")
	}
	gray := image.NewGray16(image.Rect(0, 0, 1, 1))
	gray.SetGray16(0, 0, color.Gray16{Y: 0x1234})
	if _, err := feed(&pamReader{want: gray}, pam("1", "1", "1", "65535", "\x12\x34"), 1); err != nil {
		t.Fatal(err)
	}
}

func TestInspectFollowsTheFormatToItsEnd(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 40, 30))
	for i := range img.Pix {
		img.Pix[i] = byte(i * 7)
	}
	var p, j bytes.Buffer
	if err := errors.Join(png.Encode(&p, img), jpeg.Encode(&j, img, nil)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "in")
	read := func(data []byte) (media, error) {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return inspect(path)
	}
	for _, tc := range []struct {
		data []byte
		want media
	}{{p.Bytes(), media{formatPNG, 40, 30, true}}, {j.Bytes(), media{formatJPEG, 40, 30, false}}, {[]byte("P6"), media{}}} {
		if got, err := read(tc.data); err != nil || got != tc.want {
			t.Fatalf("got %+v, %v", got, err)
		}
		if tc.want.format == formatOther {
			continue
		}
		for _, cut := range []int{len(tc.data) - 1, len(tc.data) / 2, 25, 9} {
			var invalid *InvalidMediaError
			if _, err := read(tc.data[:cut]); !errors.As(err, &invalid) {
				t.Fatalf("cut at %d: got %v", cut, err)
			}
		}
	}
}

func TestScanPNGCountsTheFrames(t *testing.T) {
	var p bytes.Buffer
	if err := png.Encode(&p, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	raw := p.Bytes()[len(pngSignature):]
	const header, end = 25, 12
	chunk := func(name string, data ...byte) string {
		return string(binary.BigEndian.AppendUint32(nil, uint32(len(data)))) + name + string(data) + "sums"
	}
	control, more := chunk("fcTL", 0), chunk("fdAT", 0)
	count := func(n byte) string { return chunk("acTL", 0, 0, 0, n, 0, 0, 0, 0) }
	for name, tc := range map[string]struct {
		before, after string
		ok            bool
	}{
		"whole":            {count(2) + control, control + more + more, true},
		"hidden default":   {count(1), control + more, true},
		"lost frame":       {count(3) + control, control + more, false},
		"extra frame":      {count(1) + control, control + more, false},
		"control alone":    {count(2) + control, control, false},
		"short count":      {chunk("acTL", 1), "", false},
		"orientation":      {chunk("eXIf", 0), "", true},
		"significant bits": {chunk("sBIT", 5), "", true},
	} {
		data := string(raw[:header]) + tc.before + string(raw[header:len(raw)-end]) + tc.after + string(raw[len(raw)-end:])
		if m, ok := scanPNG([]byte(data)); ok != tc.ok || m.comparable {
			t.Errorf("%s: got %+v, %v", name, m, ok)
		}
	}
}

func TestTuning(t *testing.T) {
	for _, tc := range []struct {
		tuning   Tuning
		media    media
		want     string
		lossless bool
	}{
		{Tuning{}, media{}, "", false},
		{Tuning{Distance: "0"}, media{}, "--distance=0", true},
		{Tuning{Quality: "100", Effort: "3"}, media{}, "--quality=100 --effort=3", true},
		{Tuning{Distance: "0", AlphaDistance: "1.50"}, media{}, "--distance=0 --alpha_distance=1.5", false},
		{Tuning{}, media{format: formatJPEG}, "--lossless_jpeg=0 --distance=1", false},
		{Tuning{Quality: "50"}, media{format: formatJPEG}, "--quality=50 --lossless_jpeg=0", false},
	} {
		got, err := tc.tuning.args(tc.media)
		if err != nil || strings.Join(got, " ") != tc.want || tc.tuning.lossless() != tc.lossless {
			t.Errorf("%+v: got %v, %v", tc.tuning, got, err)
		}
	}
	for _, bad := range []Tuning{{Distance: "1", Quality: "90"}, {Distance: "25.1"}, {Distance: "-0.1"}, {AlphaDistance: "-0.1"}, {Distance: "NaN"}, {Quality: "101"}, {Quality: "-1"}, {Effort: "0"}, {Effort: "11"}, {AlphaDistance: "30"}, {Effort: "x"}} {
		if got, err := bad.args(media{}); err == nil {
			t.Errorf("%+v: accepted as %v", bad, got)
		}
	}
}

func TestParseMeasure(t *testing.T) {
	saved, err := os.ReadFile("../sources/cjxl-benchmark.txt")
	if err != nil {
		t.Fatal(err)
	}
	calls := strings.Split(string(saved), "$ cjxl")[1:]
	for i, want := range []Measure{
		{Width: 128, Height: 96, Reps: 1, Bytes: 3321, Exact: true},
		{Width: 128, Height: 96, Reps: 2, Bytes: 3321, Exact: true},
		{Width: 128, Height: 96, Reps: 5, Bytes: 3321, Exact: true},
		{Width: 32, Height: 32, Reps: 1, Bytes: 78, Exact: true},
		{Width: 420, Height: 320, Reps: 1, Bytes: 591500},
	} {
		got, err := parseMeasure([]byte(calls[i]), want.Reps)
		if err != nil || got.Speed <= 0 || got.BitsPerPixel <= 0 {
			t.Fatalf("call %d: got %+v, %v", i, got, err)
		}
		got.Speed, got.BitsPerPixel = 0, 0
		if got != want {
			t.Errorf("call %d: got %+v", i, got)
		}
		if _, err := parseMeasure([]byte(calls[i]), want.Reps+1); err == nil {
			t.Errorf("call %d: accepted other repetitions", i)
		}
	}
	for _, drift := range []string{"", "Compressed to 12 bytes (1.000 bpp).\n", "Compressed to 12 MB (1.000 bpp).\n1 x 1, 0.1 MP/s, 2 threads.\n"} {
		if _, err := parseMeasure([]byte(drift), 1); err == nil {
			t.Errorf("accepted %q", drift)
		}
	}
}

func TestStderrRulesMatchTheSavedSources(t *testing.T) {
	for name, want := range map[string]any{
		"cjxl-invalid-input.txt": new(*InvalidMediaError), "cjxl-truncated-png.txt": new(*InvalidMediaError),
		"cjxl-truncated-jpeg-transcode.txt": new(*InvalidMediaError), "cjxl-jpeg-not-reversible.txt": new(*NotReversibleError),
	} {
		saved, err := os.ReadFile("../sources/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if got := mapStderr("in", saved); !errors.As(got, want) {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
