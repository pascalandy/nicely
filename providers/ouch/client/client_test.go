package client

import (
	"archive/zip"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSplitName(t *testing.T) {
	for name, want := range map[string]string{
		"a.tar.gz": "a|tar.gz", "a.tgz": "a|tar.gz", "a.txt.gz": "a.txt|gz", "a.zip.tar.gz": "a.zip|tar.gz", "a.lz4.zst": "a|lz4.zst",
		"a.cbr": "a|rar", ".gz": "|gz", "gz": "gz|", "a": "a|", "a.ZIP": "a.ZIP|", "a.tgz.xz": "a|tar.gz.xz", "a.bz": "a|bz2",
	} {
		if stem, f := splitName(name); stem+"|"+f.String() != want {
			t.Errorf("%s: %s|%s, want %s", name, stem, f, want)
		}
	}
}

func TestShownNames(t *testing.T) {
	for name, want := range map[string]string{
		"./a": "a", "/a/": "a", "a//b": "a/b", "a\tb": "a\ufffdb", "a\xff\xfe": "a\ufffd", "a\ufffd\ufffdb": "a\ufffdb", "é -> b": "é -> b", "a\u200bb": "a\ufffdb", "a\u2060\ufffdb": "a\ufffdb", "e\u0301b": "e\ufffdb",
	} {
		if got := shown(name); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

func TestListingDrift(t *testing.T) {
	for name, full := range map[string][]string{
		"no header": {"a"}, "short": {"Archive: \"x\""}, "other name": {"Archive: \"x\"", "b"}, "more text": {"Archive: \"x\"", "a (new)"},
	} {
		if err := (&Listing{}).merge("x", []string{"a"}, full); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// TestMarks covers the ends that ouch does not check. Each whole file loses its end, block by block.
func TestMarks(t *testing.T) {
	block := func(kind byte, flags byte, data string) string {
		head := []byte{kind, flags}
		if flags&2 != 0 {
			head = append(head, byte(len(data)))
		}
		return "crc_" + string(append([]byte{byte(len(head))}, head...)) + data
	}
	size := func(n uint32) string { return string(binary.LittleEndian.AppendUint32(nil, n)) }
	frame := "\x04\x22\x4d\x18\x44\x40\xc0" + size(3) + "abc" + size(0) + "sum4"
	member := "LZIP" + strings.Repeat("x", 28) + string(binary.LittleEndian.AppendUint64(nil, 40))
	for _, tc := range []struct {
		kind, whole string
		cuts        []int
	}{
		{"rar", "Rar!\x1a\x07\x01\x00" + block(1, 0, "") + block(2, 2, "data") + block(5, 0, ""), []int{0, 8, 15, 27, 33}},
		{"lz4", frame + frame, []int{0, 7, 13, 14, 18, len(frame) + 7}},
		{"sz", "\xff\x06\x00\x00sNaPpY\x01\x05\x00\x00cksma", []int{0, 4, 10, 15}},
		{"tar", strings.Repeat("x", 512) + strings.Repeat("\x00", 1024), []int{0, 512, 1000, 1024, 1535}},
		{"gz", "x", []int{0}},
		{"lz", member + member, []int{0, 20, 39, 60}},
	} {
		path := filepath.Join(t.TempDir(), "f")
		check := func(content string) bool {
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			whole, err := marks(path, tc.kind)
			if err != nil {
				t.Fatal(err)
			}
			return whole
		}
		if !check(tc.whole) {
			t.Errorf("%s: the whole file is refused", tc.kind)
		}
		for _, cut := range tc.cuts {
			if check(tc.whole[:cut]) {
				t.Errorf("%s: a cut at %d passes", tc.kind, cut)
			}
		}
	}
}

func TestDataAfterAnLzipMember(t *testing.T) {
	member := "LZIP" + strings.Repeat("x", 28) + string(binary.LittleEndian.AppendUint64(nil, 40))
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte(member+"TRAILING"), 0o600); err != nil {
		t.Fatal(err)
	}
	if whole, err := marks(path, "lz"); err != nil || whole {
		t.Errorf("%v %v", whole, err)
	}
}

func TestZipDeclaresItsSize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, data := range map[string]string{"a": "12345", "d/": "", "d/b": "678"} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(data))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if n, err := zipBytes(path); err != nil || n != 8 {
		t.Errorf("%d %v", n, err)
	}
	if _, err := zipBytes(os.Args[0]); err == nil {
		t.Error("a program passed for a zip")
	}
}
