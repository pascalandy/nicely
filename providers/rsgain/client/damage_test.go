package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// patch returns a copy of b with a number written at a distance after the first mark.
func patch(t *testing.T, b []byte, mark string, distance int, value uint32) []byte {
	t.Helper()
	at := bytes.Index(b, []byte(mark))
	if at < 0 {
		t.Fatalf("no %q", mark)
	}
	b = bytes.Clone(b)
	binary.BigEndian.PutUint32(b[at+distance:], value)
	return b
}

func chunksOf(outer, form string, order binary.AppendByteOrder, chunks ...string) []byte {
	var body []byte
	for i := 0; i < len(chunks); i += 2 {
		body = append(order.AppendUint32(append(body, chunks[i]...), uint32(len(chunks[i+1]))), chunks[i+1]...)
	}
	return append(append(order.AppendUint32([]byte(outer), uint32(4+len(body))), form...), body...)
}

// TestDamagedStructure holds files whose sizes and counts disagree, which rsgain takes with exit 0.
func TestDamagedStructure(t *testing.T) {
	files := fixtures(t)
	ogg := files["song.ogg"]
	// The first two pages of the Vorbis fixture hold its three headers.
	second := bytes.Index(ogg[4:], []byte("OggS")) + 4
	third := bytes.Index(ogg[second+4:], []byte("OggS")) + second + 4
	headers := bytes.Clone(ogg[:third])
	headers[second+5] |= 4
	binary.LittleEndian.PutUint32(headers[second+22:], pageCRC(headers[second:]))
	flac := bytes.Clone(files["tagged.flac"])
	vendor := bytes.Index(flac, []byte("reference libFLAC"))
	binary.LittleEndian.PutUint32(flac[vendor+int(binary.LittleEndian.Uint32(flac[vendor-4:])):], 0)
	m4a, zeros := files["song.m4a"], string(make([]byte, 20))
	// An empty table of sizes and a free atom fill the place of the real table.
	at := bytes.Index(m4a, []byte("stsz")) - 4
	stsz := m4a[at : at+int(binary.BigEndian.Uint32(m4a[at:]))]
	free := binary.BigEndian.AppendUint32(nil, uint32(len(stsz)-20))
	free = append(append(free, "free"...), make([]byte, len(stsz)-28)...)
	for name, tc := range map[string]struct {
		path string
		b    []byte
		want error
	}{
		"ID3 frame size":        {"a.mp3", patch(t, files["tagged.mp3"], "TXXX", 4, 99999), errDamaged},
		"ID3 size":              {"a.mp3", patch(t, files["tagged.mp3"], "ID3", 6, 0x80), errDamaged},
		"ID3 chunk size":        {"a.wav", chunksOf("RIFF", "WAVE", binary.LittleEndian, "fmt ", zeros[:16], "data", zeros, "ID3 ", "ID3\x03\x00\x00\x00\x00\x00\x7f"+zeros), errDamaged},
		"whole WAV":             {"a.wav", chunksOf("RIFF", "WAVE", binary.LittleEndian, "fmt ", zeros[:16], "data", zeros), nil},
		"short WAV format":      {"a.wav", chunksOf("RIFF", "WAVE", binary.LittleEndian, "fmt ", "ab", "data", zeros), errDamaged},
		"whole AIFF":            {"a.aiff", chunksOf("FORM", "AIFF", binary.BigEndian, "COMM", zeros[:18], "SSND", zeros), nil},
		"short AIFF format":     {"a.aiff", chunksOf("FORM", "AIFF", binary.BigEndian, "COMM", zeros[:16], "SSND", zeros), errDamaged},
		"AIFF without sound":    {"a.aiff", chunksOf("FORM", "AIFF", binary.BigEndian, "COMM", zeros[:18], "SSND", zeros[:8]), errDamaged},
		"comment count":         {"a.flac", flac, errDamaged},
		"Vorbis headers alone":  {"a.ogg", headers, errDamaged},
		"two Ogg streams":       {"a.ogg", append(bytes.Clone(ogg), ogg...), errUnsupported},
		"MP4 without chunk":     {"a.m4a", patch(t, m4a, "stco", 8, 0), errDamaged},
		"MP4 without table":     {"a.m4a", bytes.Replace(m4a, []byte("stco"), []byte("free"), 1), errDamaged},
		"MP4 without sizes":     {"a.m4a", bytes.Replace(m4a, []byte("stsz"), []byte("free"), 1), errDamaged},
		"MP4 with no sample":    {"a.m4a", bytes.Replace(m4a, stsz, append([]byte("\x00\x00\x00\x14stsz"+zeros[:12]), free...), 1), errDamaged},
		"MP4 with extra sizes":  {"a.m4a", patch(t, m4a, "stsz", 8, 1), errDamaged},
		"MP4 with missing data": {"a.m4a", patch(t, m4a, "stsz", 16, 1<<24), errDamaged},
		"MP4 without sound":     {"a.mp4", bytes.Replace(m4a, []byte("soun"), []byte("vide"), 1), errDamaged},
		"whole MP4":             {"a.mp4", m4a, nil},
		"MP4 in fragments":      {"a.mp4", append(bytes.Clone(m4a), "\x00\x00\x00\x08moof"...), errUnsupported},
		"other extension":       {"a.flac", files["song.mp3"], errDamaged},
	} {
		if _, err := parse(tc.path, bytes.Clone(tc.b)); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRefusedFiles(t *testing.T) {
	for _, name := range []string{"a.wma", "a.wv", "a.ape", "a.mka", "a.mkv", "a"} {
		if _, err := inspect(name); !errors.Is(err, errUnsupported) {
			t.Errorf("%s: %v", name, err)
		}
	}
	large := filepath.Join(t.TempDir(), "large.wav")
	if err := os.WriteFile(large, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(large, maxFile+1); err != nil {
		t.Fatal(err)
	}
	if _, err := inspect(large); !errors.Is(err, errUnsupported) {
		t.Errorf("large file: %v", err)
	}
}

// TestListedFrames cuts an MP3 file between two frames, which only its Xing header shows.
func TestListedFrames(t *testing.T) {
	for _, tc := range []struct {
		second byte
		at     int
	}{{0xfb, 36}, {0xfa, 38}} {
		frame := append([]byte{0xff, tc.second, 0x90, 0}, make([]byte, 413)...)
		head := bytes.Clone(frame)
		copy(head[tc.at:], "Xing\x00\x00\x00\x01\x00\x00\x00\x03")
		if _, err := parse("a.mp3", append(bytes.Clone(head[:tc.at+8]), make([]byte, 409-tc.at)...)); !errors.Is(err, errDamaged) {
			t.Errorf("header %x alone: %v", tc.second, err)
		}
		for sound, want := range map[int]error{2: errDamaged, 3: nil, 4: errDamaged} {
			if _, err := parse("a.mp3", append(bytes.Clone(head), bytes.Repeat(frame, sound)...)); !errors.Is(err, want) {
				t.Errorf("header %x with %d frames: %v", tc.second, sound, err)
			}
		}
	}
}

// TestFooter reads an ID3v2.4 tag whose last ten bytes repeat its header.
func TestFooter(t *testing.T) {
	const text = "\x00replaygain_track_gain\x001 dB"
	const rest = "\x04\x00\x10\x00\x00\x00"
	body := "TXXX\x00\x00\x00" + string(rune(len(text))) + "\x00\x00" + text
	head := rest + string(rune(len(body)))
	song := string(fixtures(t)["song.mp3"])
	for footer, want := range map[string]error{"3DI" + head: nil, "3DX" + head: errDamaged, "3DI" + rest + "\x01": errDamaged} {
		m, err := parse("a.mp3", []byte("ID3"+head+body+footer+song))
		if !errors.Is(err, want) || err == nil && len(m.tags["REPLAYGAIN_TRACK_GAIN"]) != 1 {
			t.Errorf("%q: %v, %v", footer, m.tags, err)
		}
	}
}

func TestCommentEnd(t *testing.T) {
	const none = "\x00\x00\x00\x00\x00\x00\x00\x00"
	for _, tc := range []struct {
		head, comment, rest string
		want                error
	}{
		{"OpusHead", "OpusTags", "", nil},
		{"OpusHead", "OpusTags", "\x00\x00\x00", nil},
		{"OpusHead", "OpusTags", "\x01data", nil},
		{"OpusHead", "OpusTags", "\x00data", errDamaged},
		{"\x01vorbis", "\x03vorbis", "\x01", nil},
		{"\x01vorbis", "\x03vorbis", "\x01\x00", nil},
		{"\x01vorbis", "\x03vorbis", "", errDamaged},
		{"\x01vorbis", "\x03vorbis", "\x01data", errDamaged},
	} {
		m := media{tags: map[string][]string{}}
		if err := m.packet([]byte(tc.comment+none+tc.rest), 1, tc.head, tc.comment, newDigest()); !errors.Is(err, tc.want) {
			t.Errorf("%s with %q: %v", tc.comment, tc.rest, err)
		}
	}
}

// TestPlainFrameSize reads an ID3v2.4 tag of an old iTunes, whose frame sizes are not synchsafe.
func TestPlainFrameSize(t *testing.T) {
	var body []byte
	for _, text := range []string{"\x00note\x00" + string(bytes.Repeat([]byte("x"), 200)), "\x00replaygain_track_gain\x001 dB"} {
		body = binary.BigEndian.AppendUint32(append(body, "TXXX"...), uint32(len(text)))
		body = append(append(body, 0, 0), text...)
	}
	tag := append([]byte{'I', 'D', '3', 4, 0, 0, 0, 0, byte(len(body) >> 7), byte(len(body) & 127)}, body...)
	tags := map[string][]string{}
	if err := readID3(tag, tags); err != nil || len(tags["REPLAYGAIN_TRACK_GAIN"]) != 1 {
		t.Errorf("%v, %v", tags, err)
	}
}
