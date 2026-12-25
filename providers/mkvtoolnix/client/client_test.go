package client

import (
	"encoding/binary"
	"encoding/json"
	"slices"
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

func TestAsked(t *testing.T) {
	atom := func(start string) string {
		return element("\xb6", element("\x91", start)+element("\xb6", element("\x91", "\x09")))
	}
	two := element("\x45\xb9", atom("\x00")+atom("\x02")) + element("\x45\xb9", atom("\x00")+atom("\x01\x00")+atom("\x02"))
	starts := chapterStarts([]byte(two))
	if !slices.Equal(starts, []int64{0, 0, 2, 2, 256}) {
		t.Fatal(starts)
	}
	for text, want := range map[string]string{
		"all": "00:00:00.000000002,00:00:00.000000256", "1": "", "1,2": "", "3": "00:00:00.000000002", "03,4": "00:00:00.000000002",
		"4,5": "00:00:00.000000002,00:00:00.000000256", "9": "",
	} {
		if got := chapterPoints(text, starts); got != want {
			t.Errorf("%s: %s", text, got)
		}
	}
	if got := chapterPoints("all", []int64{3_723_500_000_000}); got != "01:02:03.500000000" {
		t.Error(got)
	}
	for call, want := range map[[2]string]int{
		{"at", "1s,2s"}: 3, {"frames", "11"}: 2, {"parts", "0s-1s,+2s-"}: 2, {"frame-parts", "1-2"}: 1, {"duration", "1s"}: 0, {"size", "1k"}: 0,
	} {
		if got := asked(call[0], call[1]); got != want {
			t.Errorf("%v: %d", call, got)
		}
	}
}
