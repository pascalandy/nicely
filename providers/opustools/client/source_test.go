package client

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func le(values ...any) string {
	var b []byte
	for _, v := range values {
		if s, ok := v.(string); ok {
			b = append(b, s...)
			continue
		}
		b, _ = binary.Append(b, binary.LittleEndian, v)
	}
	return string(b)
}

func be(values ...any) string {
	var b []byte
	for _, v := range values {
		if s, ok := v.(string); ok {
			b = append(b, s...)
			continue
		}
		b, _ = binary.Append(b, binary.BigEndian, v)
	}
	return string(b)
}

func wavFile(kind, bits uint16, size uint32, data string) string {
	return "RIFF\x00\x00\x00\x00WAVE" + le("fmt ", uint32(16), kind, uint16(1), uint32(8000), uint32(0), uint16(0), bits, "data", size) + data
}

func aiffFile(frames uint32, bits uint16, kind, data string) string {
	common := be(uint16(1), frames, bits, "\x40\x0b\xfa\x00\x00\x00\x00\x00\x00\x00") + kind
	form := "AIFF"
	if kind != "" {
		form, common = "AIFC", common+"\x00\x00"
	}
	return "FORM\x00\x00\x00\x00" + form + be("COMM", uint32(len(common)), common, "SSND", uint32(len(data)+8), uint64(0), data)
}

// sized writes the size of the whole form, moved by a difference.
func sized(file string, order binary.AppendByteOrder, more int) string {
	return file[:4] + string(order.AppendUint32(nil, uint32(len(file)-8+more))) + file[8:]
}

// factsLast puts the COMM chunk, of 26 bytes with its header, after the sound.
func factsLast(file string) string { return file[:12] + file[38:] + file[12:38] }

func flacInfo(frames uint64) string {
	return be("\x00\x00\x00\x22", "\x10\x00\x10\x00\x00\x00\x00\x00\x00\x00", uint64(48000)<<44|1<<41|15<<36|frames, "0123456789abcdef")
}

func TestSources(t *testing.T) {
	const sound = "0123456789" + "0123456789"
	const later = "LIST\x02\x00\x00\x00ab"
	float := le(float32(0.5), float32(-1), float32(0), float32(1), float32(0.1))
	path := filepath.Join(t.TempDir(), "input")
	for name, tc := range map[string]struct {
		data   string
		end    bool
		want   error
		frames int64
	}{
		"wav":                {wavFile(1, 16, 20, sound), false, nil, 10},
		"wav of 8 bits":      {wavFile(1, 8, 20, sound), false, nil, 20},
		"wav and a chunk":    {wavFile(1, 16, 20, sound+later), false, nil, 10},
		"wav without length": {wavFile(1, 16, 0, sound), false, nil, 10},
		"wav of a pipe":      {wavFile(1, 16, 1<<32-1, sound), false, nil, 10},
		"cut wav":            {wavFile(1, 16, 22, sound), false, errCut, 0},
		"cut wav to its end": {wavFile(1, 16, 22, sound), true, nil, 10},
		"sound after wav":    {wavFile(1, 16, 10, sound), false, errDamaged, 0},
		"cut later chunk":    {wavFile(1, 16, 20, sound+later[:9]), false, errDamaged, 0},
		"short wav, chunk":   {wavFile(1, 16, 8, sound[:8]+later), false, errDamaged, 0},
		"half a sample":      {wavFile(1, 16, 19, sound[:19]), false, errDamaged, 0},
		"empty wav":          {wavFile(1, 16, 0, ""), false, errEmpty, 0},
		"wav of 32 bits":     {wavFile(1, 32, 20, sound), false, errUnsupported, 0},
		"ADPCM":              {wavFile(2, 16, 20, sound), false, errUnsupported, 0},
		"no data":            {wavFile(1, 16, 20, sound)[:36], false, errCut, 0},
		"float":              {wavFile(3, 32, 20, float), false, nil, 5},
		"not a number":       {wavFile(3, 32, 20, float[:16]+le(float32(math.NaN()))), false, errNotFinite, 0},
		"infinity":           {wavFile(3, 32, 20, float[:16]+le(float32(math.Inf(-1)))), false, errNotFinite, 0},
		"aiff":               {aiffFile(10, 16, "", sound), false, nil, 10},
		"little-endian aiff": {aiffFile(10, 16, "sowt", sound), false, nil, 10},
		"compressed aiff":    {aiffFile(10, 16, "ulaw", sound), false, errUnsupported, 0},
		"aiff of 24 bits":    {aiffFile(6, 24, "", sound), false, errUnsupported, 0},
		"aiff, facts last":   {factsLast(aiffFile(10, 16, "", sound)), false, nil, 10},
		"cut facts at end":   {factsLast(aiffFile(10, 16, "", sound))[:70], false, errDamaged, 0},
		"cut aiff":           {aiffFile(11, 16, "", sound), false, errCut, 0},
		"long sound chunk":   {strings.Replace(aiffFile(10, 16, "", sound), "SSND\x00\x00\x00\x1c", "SSND\x00\x00\x10\x1c", 1), false, errCut, 0},
		"shorter aiff":       {aiffFile(10, 16, "", sound)[:60], false, errCut, 0},
		"sized wav":          {sized(wavFile(1, 16, 20, sound), binary.LittleEndian, 0), false, nil, 10},
		"size of all":        {sized(wavFile(1, 16, 20, sound), binary.LittleEndian, 8), false, nil, 10},
		"size too large":     {sized(wavFile(1, 16, 20, sound), binary.LittleEndian, 9), false, errCut, 0},
		"size too small":     {sized(wavFile(1, 16, 20, sound), binary.LittleEndian, -1), false, errDamaged, 0},
		"wrong size, to end": {sized(wavFile(1, 16, 22, sound), binary.LittleEndian, 99), true, nil, 10},
		"half a frame":       {wavFile(1, 16, 0, sound+"0"), false, errCut, 0},
		"pad of a pipe":      {wavFile(1, 24, 1<<32-1, sound[:9]+"\x00"), false, nil, 3},
		"sized aiff":         {sized(aiffFile(10, 16, "", sound), binary.BigEndian, 0), false, nil, 10},
		"aiff too large":     {sized(aiffFile(10, 16, "", sound), binary.BigEndian, 9), false, errCut, 0},
		"aiff too small":     {sized(aiffFile(10, 16, "", sound), binary.BigEndian, -1), false, errDamaged, 0},
		"aiff and a chunk":   {aiffFile(10, 16, "", sound) + "NAME\x00\x00\x00\x02ab", false, nil, 10},
		"bytes after aiff":   {aiffFile(10, 16, "", sound) + "JUNKDATA1234", false, errDamaged, 0},
		"more sound in aiff": {aiffFile(8, 16, "", sound), false, errDamaged, 0},
		"flac":               {"fLaC" + flacInfo(1234), false, nil, 1234},
		"flac of a pipe":     {"fLaC" + flacInfo(0), false, nil, -1},
		"cut flac":           {"fLaC" + flacInfo(9)[:30], false, errCut, 0},
		"another block":      {"fLaC\x04" + flacInfo(9)[1:], false, errDamaged, 0},
		"text":               {"some words, no sound", false, errUnsupported, 0},
		"short text":         {"words", false, errUnsupported, 0},
		"nothing":            {"", false, errEmpty, 0},
	} {
		if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := inspectSource(path, EncodeOptions{IgnoreLength: tc.end})
		if !errors.Is(err, tc.want) || err == nil && s.Frames != tc.frames {
			t.Errorf("%s: %v, %d frames", name, err, s.Frames)
		}
	}
}

func TestOggFLAC(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input")
	first := oggPage(pageFirst, 0, 0, "\x7fFLAC\x01\x00\x00\x01fLaC"+flacInfo(77))
	if err := os.WriteFile(path, []byte(first), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := inspectSource(path, EncodeOptions{}); err != nil || s.Frames != 77 || s.Format != "ogg-flac" || s.Channels != 2 || s.Rate != 48000 {
		t.Errorf("%+v %v", s, err)
	}
}

func TestFit(t *testing.T) {
	for _, tc := range []struct {
		channels         int
		bitrate, downmix string
		fits             bool
	}{{2, "6", "", true}, {2, "512", "", true}, {2, "513", "", false}, {2, "257", "mono", false}, {6, "512", "stereo", true}, {6, "513", "stereo", false}, {9, "", "stereo", false}, {9, "", "mono", true}} {
		err := EncodeOptions{Bitrate: tc.bitrate, Downmix: tc.downmix}.fit(Source{Channels: tc.channels})
		if (err == nil) != tc.fits {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}

func TestNotes(t *testing.T) {
	// The messages of sources/opus-tools-messages.txt.
	got := notes([]byte("Skipping chunk of type \"LIST\", length 26\nWARNING: Unknown WAV surround channel mask: 11\nBlindly mapping speakers.\nNotice: Surround bitrate\n"))
	if len(got) != 2 || got[0] != "WARNING: Unknown WAV surround channel mask: 11 Blindly mapping speakers." || got[1] != "Notice: Surround bitrate" {
		t.Errorf("%q", got)
	}
}

func TestLength(t *testing.T) {
	// The files of sources/opus-tools-experiments.txt, under rates and lengths.
	for _, tc := range []struct {
		rate         int
		frames, want int64
	}{{44100, 1, 2}, {44100, 5, 6}, {44100, 12345, 13437}, {11025, 7777, 33860}, {22050, 100, 218}, {7999, 8001, 48013}, {48000, 649, 649}} {
		if got := (Source{Rate: tc.rate, Frames: tc.frames}).length(); got != tc.want {
			t.Errorf("%d at %d: %d", tc.frames, tc.rate, got)
		}
	}
}
