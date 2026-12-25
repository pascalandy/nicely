package client

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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

// TestPlaces refuses an element that stands after the end of the one that holds it.
func TestPlaces(t *testing.T) {
	head := element("\x1a\x45\xdf\xa3", element("\x42\x82", "matroska"))
	block := element("\xa3", "\x81\x00\x00\x00ab")
	cluster := element("\x1f\x43\xb6\x75", block)
	segment := head + element("\x18\x53\x80\x67", cluster)
	for data, cut := range map[string]bool{
		segment: false, segment + segment: false, segment + element("\xec", "v"): false,
		head + element("\x18\x53\x80\x67", element("\x1f\x43\xb6\x75", element("\xa1", "\x81\x00\x00\x00ab"))):              true,
		head + element("\x18\x53\x80\x67", element("\x1f\x43\xb6\x75", element("\xa0", block))):                             true,
		head + element("\x18\x53\x80\x67", element("\x1f\x43\xb6\x75", element("\xa0", "\xa1"+block[1:]+"\xa1"+block[1:]))): true,
		head + element("\x18\x53\x80\x67", element("\x1f\x43\xb6\x75", element("\xa0", "\xa1"+block[1:])+block)):            false,
		segment + cluster: true, segment + element("\x4d\xbb", "v"): true, segment + block: true,
		head + element("\x18\x53\x80\x67", cluster+block):   true,
		head + element("\x18\x53\x80\x67", cluster+segment): true,
	} {
		if scanned(t, "Matroska", data).Truncated != cut {
			t.Errorf("%q is cut: %v", data, !cut)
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
	page := func(number, flags byte, body string) string {
		p := []byte("OggS\x00" + string(flags) + strings.Repeat("\x00", 8) + "\x07\x00\x00\x00" + string(number) + strings.Repeat("\x00", 7) + "\x01" + string(rune(len(body))) + body)
		binary.LittleEndian.PutUint32(p[22:], pageSum(p))
		return string(p)
	}
	tags := "FLV\x01\x05\x00\x00\x00\x09\x00\x00\x00\x00" + strings.Repeat("\x09\x00\x00\x01\x00\x00\x00\x00\x00\x00\x00a\x00\x00\x00\x0c", 2)
	pages := page(0, 2, "abc") + page(1, 0, "def") + page(2, 4, "ghi")
	boxes := "\x00\x00\x00\x0cftypisom\x00\x00\x00\x01mdat\x00\x00\x00\x00\x00\x00\x00\x12ab\x00\x00\x00\x08moov"
	for name, tc := range map[string]struct {
		kind, data string
		cut        bool
	}{
		"film":                    {"Matroska", whole, false},
		"wave":                    {"WAV", wave("\x12", "\x05"), false},
		"wave and a tag":          {"WAV", wave("\x12", "\x05") + "TAG", false},
		"cut wave":                {"WAV", wave("\x13", "\x05"), true},
		"long sound":              {"WAV", wave("\x12", "\x07"), true},
		"short sound":             {"WAV", wave("\x12", "\x01"), true},
		"short wave":              {"WAV", wave("\x10", "\x05"), true},
		"two lists":               {"AVI", wave("\x12", "\x06") + wave("\x12", "\x06"), false},
		"cut second list":         {"AVI", wave("\x12", "\x06") + wave("\x13", "\x06"), true},
		"piped wave":              {"WAV", "RIFF\xff\xff\xff\xffWAVEab", false},
		"piped sound":             {"WAV", "RIFF\x0c\x00\x00\x00WAVEdata\xff\xff\xff\xff", false},
		"wide box":                {"QuickTime/MP4", boxes[:12] + "\x00\x00\x00\x01mdat\x00\x00\x00\x00\x00\x00\x00\x0c", true},
		"zeros":                   {"QuickTime/MP4", boxes + strings.Repeat("\x00", 12), true},
		"inner boxes":             {"QuickTime/MP4", boxes[:12] + "\x00\x00\x00\x18moov\x00\x00\x00\x10trak\x00\x00\x00\x08tkhd", false},
		"long inner box":          {"QuickTime/MP4", boxes[:12] + "\x00\x00\x00\x18moov\x00\x00\x00\x11trak\x00\x00\x00\x08tkhd", true},
		"pages":                   {"Ogg/OGM", pages, false},
		"chained pages":           {"Ogg/OGM", pages + pages, false},
		"cut page":                {"Ogg/OGM", pages[:len(pages)-1], true},
		"cut page head":           {"Ogg/OGM", pages[:40], true},
		"no page between":         {"Ogg/OGM", page(0, 2, "abc") + page(2, 4, "ghi"), true},
		"no last page":            {"Ogg/OGM", page(0, 2, "abc") + page(1, 0, "def"), true},
		"no last page in a chain": {"Ogg/OGM", page(0, 2, "abc") + pages, true},
		"changed page":            {"Ogg/OGM", strings.Replace(pages, "def", "deg", 1), true},
		"bad last page":           {"Ogg/OGM", pages[:62] + "X" + pages[63:], true},
		"empty wave":              {"WAV", wave("\x00", "\x06"), true},
		"sound outside":           {"WAV", "RIFF\x0c\x00\x00\x00WAVEfmt \x00\x00\x00\x00data\x09\x00\x00\x00abc", true},
		"film list":               {"AVI", "RIFF\x1c\x00\x00\x00AVI LIST\x10\x00\x00\x00movi00dc\x03\x00\x00\x00abc\x00", false},
		"long frame":              {"AVI", "RIFF\x1c\x00\x00\x00AVI LIST\x10\x00\x00\x00movi00dc\x05\x00\x00\x00abc\x00", true},
		"frame no name":           {"AVI", "RIFF\x1c\x00\x00\x00AVI LIST\x10\x00\x00\x00movi\x00\x00dc\x03\x00\x00\x00abc\x00", true},
		"tags":                    {"Flash Video", tags, false},
		"cut tags":                {"Flash Video", tags[:len(tags)-1], true},
		"cut tag head":            {"Flash Video", tags[:len(tags)-14], true},
		"other tag size":          {"Flash Video", strings.Replace(tags, "\x0c", "\x0d", 1), true},
		"boxes":                   {"QuickTime/MP4", boxes, false},
		"cut boxes":               {"QuickTime/MP4", boxes[:len(boxes)-1], true},
		"cut in box":              {"QuickTime/MP4", boxes[:20], true},
		"open box":                {"QuickTime/MP4", boxes[:12] + "\x00\x00\x00\x00mdatabc", false},
		"song":                    {"MP3", "\xff\xfb", false},
	} {
		if m := scanned(t, tc.kind, tc.data); m.Truncated != tc.cut || m.empty {
			t.Errorf("%s: %v %v", name, m.Truncated, m.empty)
		}
	}
}
