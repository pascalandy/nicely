package client

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

func loadTestManifest(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../manifest.toml")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	bundle, err := i18n.Load(i18n.Locales())
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func installFakeLAME(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "lame"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func makeWAV(samples int) []byte {
	pcm := make([]byte, samples*2)
	b := make([]byte, 44+len(pcm))
	copy(b[0:4], "RIFF")
	binary.LittleEndian.PutUint32(b[4:8], uint32(36+len(pcm)))
	copy(b[8:12], "WAVE")
	copy(b[12:16], "fmt ")
	binary.LittleEndian.PutUint32(b[16:20], 16)
	binary.LittleEndian.PutUint16(b[20:22], 1)
	binary.LittleEndian.PutUint16(b[22:24], 1)
	binary.LittleEndian.PutUint32(b[24:28], 22050)
	binary.LittleEndian.PutUint32(b[28:32], 44100)
	binary.LittleEndian.PutUint16(b[32:34], 2)
	binary.LittleEndian.PutUint16(b[34:36], 16)
	copy(b[36:40], "data")
	binary.LittleEndian.PutUint32(b[40:44], uint32(len(pcm)))
	return b
}

// makeMP3 builds n valid MPEG-2 Layer III 22050 Hz mono 32 kbps frames (104 bytes each, 576 samples/frame).
func makeMP3(frames int) []byte {
	const frameSize = 104 // 72 * 32000 / 22050 = 104
	out := make([]byte, 0, frames*frameSize)
	for range frames {
		frame := make([]byte, frameSize)
		frame[0] = 0xff
		frame[1] = 0xf3 // MPEG-2 (ver=2), Layer III (layer=1), no CRC
		frame[2] = 0x40 // 32 kbps (idx=4), 22050 Hz (idx=0), no pad
		frame[3] = 0xc0 // mono (mode=3)
		out = append(out, frame...)
	}
	return out
}

func TestTruncatedInputsRejectedAsInvalidMedia(t *testing.T) {
	installFakeLAME(t, `if [ "$1" = "--version" ]; then echo "LAME 64bits version 4.0"; exit 0; fi; exit 0`)
	dir := t.TempDir()
	fullWAV := makeWAV(2000)
	for _, cut := range []int{44, 100, 500} {
		p := filepath.Join(dir, fmt.Sprintf("cut-%d.wav", cut))
		if err := os.WriteFile(p, fullWAV[:cut], 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := (Client{Manifest: loadTestManifest(t)}).Convert(t.Context(), provider.Call{Path: "lame encode", JSON: true, Printer: testPrinter(t)}, Request{
			Input: p, Output: filepath.Join(dir, fmt.Sprintf("out-%d.mp3", cut)),
		})
		var invalid *InvalidMediaError
		if !errors.As(err, &invalid) {
			t.Fatalf("cut=%d WAV expected InvalidMediaError, got %v", cut, err)
		}
	}
	fullMP3 := makeMP3(10)
	cutMP3 := filepath.Join(dir, "cut.mp3")
	if err := os.WriteFile(cutMP3, fullMP3[:500], 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := (Client{Manifest: loadTestManifest(t)}).Convert(t.Context(), provider.Call{Path: "lame decode", JSON: true, Printer: testPrinter(t)}, Request{
		Input: cutMP3, Output: filepath.Join(dir, "out.wav"), Decode: true,
	})
	var invalid *InvalidMediaError
	if !errors.As(err, &invalid) {
		t.Fatalf("truncated MP3 expected InvalidMediaError, got %v", err)
	}
}

func TestTruncatedExitZeroOutputRejectedAndKeepsOccupied(t *testing.T) {
	dir := t.TempDir()
	inWAV := filepath.Join(dir, "in.wav")
	inMP3 := filepath.Join(dir, "in.mp3")
	occupied := filepath.Join(dir, "occupied.out")
	if err := os.WriteFile(inWAV, makeWAV(5000), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inMP3, makeMP3(10), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(occupied, []byte("keep-me"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := Client{Manifest: loadTestManifest(t)}

	t.Run("encode 100-byte exit-0 MP3 rejected", func(t *testing.T) {
		shortMP3 := filepath.Join(dir, "short.mp3")
		if err := os.WriteFile(shortMP3, makeMP3(2)[:100], 0o600); err != nil {
			t.Fatal(err)
		}
		installFakeLAME(t, `if [ "$1" = "--version" ]; then echo "LAME 64bits version 4.0"; exit 0; fi
eval out=\${$#}
cp "`+shortMP3+`" "$out"; exit 0`)
		_, err := c.Convert(t.Context(), provider.Call{Path: "lame encode", JSON: true, Printer: testPrinter(t)}, Request{
			Input: inWAV, Output: occupied, Force: true,
		})
		if err == nil {
			t.Fatal("expected error for truncated exit-0 MP3")
		}
	})

	t.Run("decode 100-byte exit-0 WAV rejected", func(t *testing.T) {
		shortWAV := filepath.Join(dir, "short.wav")
		if err := os.WriteFile(shortWAV, makeWAV(28), 0o600); err != nil {
			t.Fatal(err)
		}
		installFakeLAME(t, `if [ "$1" = "--version" ]; then echo "LAME 64bits version 4.0"; exit 0; fi
eval out=\${$#}
cp "`+shortWAV+`" "$out"; exit 0`)
		_, err := c.Convert(t.Context(), provider.Call{Path: "lame decode", JSON: true, Printer: testPrinter(t)}, Request{
			Input: inMP3, Output: occupied, Decode: true, Force: true,
		})
		if err == nil {
			t.Fatal("expected error for truncated exit-0 WAV")
		}
	})

	got, err := os.ReadFile(occupied)
	if err != nil || string(got) != "keep-me" {
		t.Fatalf("occupied destination altered: %q (%v)", string(got), err)
	}
}

func TestInheritedLAMEOPTNeutralized(t *testing.T) {
	t.Setenv("LAMEOPT", "--scale 0")
	dir := t.TempDir()
	inWAV := filepath.Join(dir, "in.wav")
	goodMP3 := filepath.Join(dir, "good.mp3")
	if err := os.WriteFile(inWAV, makeWAV(1000), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goodMP3, makeMP3(3), 0o600); err != nil {
		t.Fatal(err)
	}
	installFakeLAME(t, `if [ "$1" = "--version" ]; then echo "LAME 64bits version 4.0"; exit 0; fi
if [ "${LAMEOPT+x}" = "x" ]; then echo "LAMEOPT leaked" >&2; exit 1; fi
eval out=\${$#}
cp "`+goodMP3+`" "$out"; exit 0`)
	res, err := (Client{Manifest: loadTestManifest(t)}).Convert(t.Context(), provider.Call{Path: "lame encode", JSON: true, Printer: testPrinter(t)}, Request{
		Input: inWAV, Output: filepath.Join(dir, "out.mp3"),
	})
	if err != nil || res.Bytes != int64(len(makeMP3(3))) {
		t.Fatalf("expected clean LAMEOPT neutralization, got res=%+v err=%v", res, err)
	}
}

func TestParseGenreListInvariants(t *testing.T) {
	var valid strings.Builder
	for i := range 80 {
		fmt.Fprintf(&valid, "%3d Genre%d\n", i, i)
	}
	got, err := ParseGenreList([]byte(valid.String()))
	if err != nil || len(got) != 80 {
		t.Fatalf("valid genre list failed: len=%d err=%v", len(got), err)
	}
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{"out of range 999", valid.String() + "999 Impossible\n"},
		{"duplicate id", valid.String() + " 0 Duplicate\n"},
		{"non-contiguous gap", strings.Replace(valid.String(), " 5 Genre5\n", " 99 Genre99\n", 1)},
		{"too short", " 0 Blues\n 1 Classic Rock\n"},
		{"banner", "LAME 4.0 banner\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseGenreList([]byte(tc.raw)); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestParseMP3XingNonLAMEGapless(t *testing.T) {
	// MPEG-1 Layer III 44100 Hz mono 128 kbps -> frameSize = 417 bytes, sideInfo = 17 bytes.
	const frameSize = 417
	const audioFrames = 40
	const delay = 576
	const pad = 1404
	totalSize := (audioFrames + 1) * frameSize
	data := make([]byte, totalSize)
	for i := range audioFrames + 1 {
		off := i * frameSize
		data[off] = 0xff
		data[off+1] = 0xfb // MPEG-1 (ver=3), Layer III (layer=1), no CRC
		data[off+2] = 0x90 // 128 kbps (idx=9), 44100 Hz (idx=0), no pad
		data[off+3] = 0xc0 // mono (mode=3)
	}
	xp := 4 + 17
	copy(data[xp:xp+4], "Info")
	binary.BigEndian.PutUint32(data[xp+4:xp+8], 0x0f) // frames + bytes + TOC + vbr scale
	binary.BigEndian.PutUint32(data[xp+8:xp+12], audioFrames)
	binary.BigEndian.PutUint32(data[xp+12:xp+16], uint32(totalSize))
	ext := xp + 8 + 4 + 4 + 100 + 4
	copy(data[ext:ext+9], "Lavc63.24")
	data[ext+21] = byte(delay >> 4)
	data[ext+22] = byte(((delay & 0xf) << 4) | (pad >> 8))
	data[ext+23] = byte(pad & 0xff)

	dir := t.TempDir()
	mp3Path := filepath.Join(dir, "ffmpeg.mp3")
	if err := os.WriteFile(mp3Path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := ParseMP3File(mp3Path)
	if err != nil {
		t.Fatalf("ParseMP3File failed: %v", err)
	}
	if !info.HasGapless || info.ExactDecodedSamples != 44100 {
		t.Fatalf("expected HasGapless=true ExactDecodedSamples=44100, got %+v", info)
	}
	// VerifyDecodedWAV accepts 44100-sample WAV and rejects truncated 40000-sample WAV.
	okWAV := makeWAV(44100)
	binary.LittleEndian.PutUint32(okWAV[24:28], 44100)
	binary.LittleEndian.PutUint32(okWAV[28:32], 88200)
	okPath := filepath.Join(dir, "ok.wav")
	if err := os.WriteFile(okPath, okWAV, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyDecodedWAV(okPath, info); err != nil {
		t.Fatalf("VerifyDecodedWAV rejected valid Lavc decode: %v", err)
	}
	shortWAV := makeWAV(40000)
	binary.LittleEndian.PutUint32(shortWAV[24:28], 44100)
	binary.LittleEndian.PutUint32(shortWAV[28:32], 88200)
	shortPath := filepath.Join(dir, "short.wav")
	if err := os.WriteFile(shortPath, shortWAV, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyDecodedWAV(shortPath, info); err == nil {
		t.Fatal("VerifyDecodedWAV accepted truncated Lavc decode")
	}
}
