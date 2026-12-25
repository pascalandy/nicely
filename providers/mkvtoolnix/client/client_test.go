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

func TestScan(t *testing.T) {
	whole := sample()
	for n := range len(whole) {
		if !scanned(t, "Matroska", whole[:n]).Truncated {
			t.Errorf("%d of %d bytes pass", n, len(whole))
		}
	}
	boxes := "\x00\x00\x00\x0cftypisom\x00\x00\x00\x01mdat\x00\x00\x00\x00\x00\x00\x00\x12ab\x00\x00\x00\x08moov"
	for name, tc := range map[string]struct {
		kind, data string
		cut        bool
	}{
		"film":       {"Matroska", whole, false},
		"wave":       {"WAV", "RIFF\x06\x00\x00\x00WAVEab", false},
		"cut wave":   {"WAV", "RIFF\x07\x00\x00\x00WAVEab", true},
		"piped wave": {"WAV", "RIFF\xff\xff\xff\xffWAVEab", false},
		"boxes":      {"QuickTime/MP4", boxes, false},
		"cut boxes":  {"QuickTime/MP4", boxes[:len(boxes)-1], true},
		"cut in box": {"QuickTime/MP4", boxes[:20], true},
		"open box":   {"QuickTime/MP4", boxes[:12] + "\x00\x00\x00\x00mdatabc", false},
		"song":       {"MP3", "\xff\xfb", false},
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
		"entity":       {"<!DOCTYPE T [<!ENTITY x \"@a\">]><Tags><Binary>&x;</Binary></Tags>", false},
	} {
		if err := checkXML([]byte(tc.data), "f", "tags"); (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}
