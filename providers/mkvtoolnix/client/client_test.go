package client

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func element(id, content string) string {
	return id + string(binary.BigEndian.AppendUint64(nil, 1<<56|uint64(len(content)))) + content
}

func sample() string {
	laced := "\x82\x00\x00\x04\x02abc"
	return element("\x1a\x45\xdf\xa3", element("\x42\x82", "matroska")) +
		element("\x18\x53\x80\x67", element("\xec", "v")+element("\x1f\x43\xb6\x75", element("\xa3", "\x81\x00\x00\x00ab")+element("\xa0", element("\xa1", laced))))
}

func TestReadMatroska(t *testing.T) {
	whole := sample()
	m, err := readMatroska(strings.NewReader(whole))
	if err != nil || m.docType != "matroska" || m.clusters != 1 || m.frames[1] != 1 || m.frames[2] != 3 || m.content[1] != 2 || m.content[2] != 3 {
		t.Fatalf("%+v %v", m, err)
	}
	for n := range len(whole) {
		if _, err := readMatroska(strings.NewReader(whole[:n])); err == nil {
			t.Errorf("%d of %d bytes pass", n, len(whole))
		}
	}
	for name, data := range map[string]string{"more": whole + "xx", "text": "not a film", "zero": strings.Repeat("\x00", 64)} {
		if _, err := readMatroska(strings.NewReader(data)); err == nil {
			t.Errorf("%s passes", name)
		}
	}
	// A live recording leaves the sizes of its segment and its clusters open.
	open := element("\x1a\x45\xdf\xa3", element("\x42\x82", "webm")) + "\x18\x53\x80\x67\x01\xff\xff\xff\xff\xff\xff\xff" +
		"\x1f\x43\xb6\x75\xff" + element("\xa3", "\x81\x00\x00\x00ab") + "\x1f\x43\xb6\x75\xff" + element("\xa3", "\x81\x00\x00\x00ab")
	if m, err := readMatroska(strings.NewReader(open)); err != nil || m.frames[1] != 2 || m.docType != "webm" {
		t.Errorf("open sizes: %+v %v", m, err)
	}
}

func scanned(t *testing.T, kind, data string) Media {
	t.Helper()
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	var m Media
	m.Container.Type = kind
	if err := m.scan(path); err != nil {
		t.Fatal(err)
	}
	return m
}

// wave makes a file with a sound of six bytes, and two sizes that the caller gives.
func wave(list, sound string) string {
	return "RIFF" + list + "\x00\x00\x00WAVEdata" + sound + "\x00\x00\x00abcdef"
}

func TestDeclared(t *testing.T) {
	// 44,100 Hz, 1 channel, 16 bits, and 264,600 samples.
	head := "fLaC\x00\x00\x00\x22\x10\x00\x10\x00\x00\x00\x00\x00\x00\x00\x0a\xc4\x40\xf0\x00\x04\x09\x98"
	if m := scanned(t, "FLAC", head); m.declared.Seconds() != 6 || m.Truncated {
		t.Errorf("%v", m.declared)
	}
}

// TestDamagedFilm gives one element a size that does not fit the element around it.
func TestDamagedFilm(t *testing.T) {
	whole := sample()
	for name, id := range map[string]string{"segment": "\x18\x53\x80\x67", "cluster": "\x1f\x43\xb6\x75", "group": "\xa0\x01", "block": "\xa3\x01", "last block": "\xa1\x01"} {
		at := strings.Index(whole, id) + len(strings.TrimSuffix(id, "\x01")) + 7
		for _, change := range []byte{1, 0xff} {
			data := []byte(whole)
			data[at] += change
			if !scanned(t, "Matroska", string(data)).Truncated {
				t.Errorf("%s with %d", name, int8(change))
			}
		}
	}
}

func TestNamed(t *testing.T) {
	for _, tc := range []struct {
		name, language, tag string
		want                bool
	}{
		{"fr", "fre", "", true},
		{"fra", "fre", "", true},
		{"FR", "fre", "fr-CA", true},
		{"fr-CA", "fre", "fr-CA", true},
		{"fr-FR", "fre", "fr-CA", false},
		{"de", "ger", "", true},
		{"en", "fre", "", false},
		{"", "und", "", false},
		{"x", "", "", false},
	} {
		if got := (Track{ID: 1, Properties: map[string]any{"language": tc.language, "language_ietf": tc.tag}}).named(tc.name); got != tc.want {
			t.Errorf("%+v", tc)
		}
	}
}

func TestScan(t *testing.T) {
	whole := sample()
	for n := range len(whole) {
		if !scanned(t, "Matroska", whole[:n]).Truncated {
			t.Errorf("%d of %d bytes pass", n, len(whole))
		}
	}
	page := "OggS" + strings.Repeat("\x00", 22) + "\x02\x01\x02"
	boxes := "\x00\x00\x00\x0cftypisom\x00\x00\x00\x01mdat\x00\x00\x00\x00\x00\x00\x00\x12ab\x00\x00\x00\x08moov"
	for name, tc := range map[string]struct {
		kind, data string
		cut        bool
	}{
		"film":            {"Matroska", whole, false},
		"wave":            {"WAV", wave("\x12", "\x05"), false},
		"wave and a tag":  {"WAV", wave("\x12", "\x05") + "TAG", false},
		"cut wave":        {"WAV", wave("\x13", "\x05"), true},
		"long sound":      {"WAV", wave("\x12", "\x07"), true},
		"short sound":     {"WAV", wave("\x12", "\x01"), true},
		"short wave":      {"WAV", wave("\x10", "\x05"), true},
		"two lists":       {"AVI", wave("\x12", "\x06") + wave("\x12", "\x06"), false},
		"cut second list": {"AVI", wave("\x12", "\x06") + wave("\x13", "\x06"), true},
		"piped wave":      {"WAV", "RIFF\xff\xff\xff\xffWAVEab", false},
		"piped sound":     {"WAV", "RIFF\x0c\x00\x00\x00WAVEdata\xff\xff\xff\xff", false},
		"wide box":        {"QuickTime/MP4", boxes[:12] + "\x00\x00\x00\x01mdat\x00\x00\x00\x00\x00\x00\x00\x0c", true},
		"zeros":           {"QuickTime/MP4", boxes + strings.Repeat("\x00", 12), true},
		"inner boxes":     {"QuickTime/MP4", boxes[:12] + "\x00\x00\x00\x18moov\x00\x00\x00\x10trak\x00\x00\x00\x08tkhd", false},
		"long inner box":  {"QuickTime/MP4", boxes[:12] + "\x00\x00\x00\x18moov\x00\x00\x00\x11trak\x00\x00\x00\x08tkhd", true},
		"page":            {"Ogg/OGM", page + "abc", false},
		"cut page":        {"Ogg/OGM", page + "ab", true},
		"cut page head":   {"Ogg/OGM", page[:27], true},
		"boxes":           {"QuickTime/MP4", boxes, false},
		"cut boxes":       {"QuickTime/MP4", boxes[:len(boxes)-1], true},
		"cut in box":      {"QuickTime/MP4", boxes[:20], true},
		"open box":        {"QuickTime/MP4", boxes[:12] + "\x00\x00\x00\x00mdatabc", false},
		"song":            {"MP3", "\xff\xfb", false},
	} {
		if m := scanned(t, tc.kind, tc.data); m.Truncated != tc.cut || m.empty {
			t.Errorf("%s: %v %v", name, m.Truncated, m.empty)
		}
	}
}

func TestSettings(t *testing.T) {
	for _, tc := range []struct {
		flag, value, property string
		data                  any
		want                  bool
	}{
		{"language", "fre", "language_ietf", "fr", true},
		{"language", "fr", "language_ietf", "und", false},
		{"language", "und", "language_ietf", "und", true},
		{"sync", "-100", "minimum_timestamp", json.Number("0"), true},
		{"sync", "100", "minimum_timestamp", json.Number("100000000"), true},
		{"compression", "zlib", "content_encoding_algorithms", "0", true},
		{"compression", "none", "content_encoding_algorithms", "0", false},
		{"cues", "none", "num_index_entries", json.Number("2"), false},
		{"default-duration", "24000/1001p", "default_duration", json.Number("0"), false},
		{"display-dimensions", "32x16", "display_dimensions", "16x16", false},
		{"aspect-ratio", "16/9", "display_dimensions", "28x16", true},
		{"aspect-ratio", "1.5", "display_dimensions", "28x16", false},
		{"cropping", "1,2,3,4", "cropping", "1,2,3,5", false},
		{"stereo-mode", "anaglyph_cyan_red", "stereo_mode", json.Number("10"), true},
		{"stereo-mode", "mono", "stereo_mode", json.Number("1"), false},
		{"audio-emphasis", "fm_75", "audio_emphasis", json.Number("5"), true},
		{"audio-emphasis", "fm_75", "audio_emphasis", json.Number("4"), false},
	} {
		s := trackSettings[tc.flag]
		if !s.pattern.MatchString(tc.value) || s.seen(Track{Properties: map[string]any{tc.property: tc.data}}, tc.value) != tc.want {
			t.Errorf("%s %s with %v", tc.flag, tc.value, tc.data)
		}
	}
}

func TestCheckXML(t *testing.T) {
	for name, tc := range map[string]struct {
		data string
		ok   bool
	}{
		"text":         {"CHAPTER01=00:00:00.000\nCHAPTER01NAME=@home\n", true},
		"string":       {"<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><Tags><String>@home \xe9</String></Tags>", true},
		"bytes":        {"<Tags><Binary>QEA=</Binary></Tags>", true},
		"with mark":    {"\xef\xbb\xbf <Tags><Binary>@a</Binary></Tags>", false},
		"in CDATA":     {"<Tags><Binary><![CDATA[@a]]></Binary></Tags>", false},
		"as reference": {"<Tags><Binary>&#64;a</Binary></Tags>", false},
		"private":      {"<Chapters><ChapterProcessPrivate>\n@a</ChapterProcessPrivate></Chapters>", false},
		"after a byte": {"x<Tags><binary >@a</binary></Tags>", false},
		"name with <":  {"CHAPTER01=00:00:00.000\nCHAPTER01NAME=<Intro>\n", true},
		"entity":       {"<!DOCTYPE T [<!ENTITY x \"@a\">]><Tags><Binary>&x;</Binary></Tags>", false},
	} {
		if err := checkXML([]byte(tc.data), "f", "tags"); (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}
