package client

import (
	"slices"
	"testing"
)

func TestQuoted(t *testing.T) {
	for text, want := range map[string]string{
		`'/a b'`: "/a b", `'/n'"'"'\\ \303\251\nx'`: "/n'\\ é\nx", `'/--'`: "/--", `'/t\tz"q'`: "/t\tz\"q",
	} {
		if got, rest, ok := quoted(text); !ok || rest != "" || got != want {
			t.Errorf("%s: %q %q %v", text, got, rest, ok)
		}
	}
	for _, text := range []string{"", "/a", "'/a", `'\'`, `'\q12'`, `'\777'`} {
		if got, _, ok := quoted(text); ok {
			t.Errorf("accepted %s as %q", text, got)
		}
	}
}

func TestParseRow(t *testing.T) {
	name, node, ok := parseRow(`lrwxrwxrwx    1 7        8               0 Dec 25 21:08 '/s -> x' -> 'a.txt'`)
	if !ok || name != "/s -> x" || node.Target != "a.txt" || node.Owner != 7 || node.Group != 8 {
		t.Errorf("%q %+v %v", name, node, ok)
	}
	if _, node, ok = parseRow(`-rw-r--r--+   1 0        0        40000 Jan  2  2020 '/z'`); !ok || node.Size != 40000 || node.Mode != "rw-r--r--" {
		t.Errorf("%+v %v", node, ok)
	}
	if _, node, ok = parseRow(`crw-r--r--    1 0        0           1,3 Jan  2  2020 '/null'`); !ok || node.Type != 'c' {
		t.Errorf("%+v %v", node, ok)
	}
	for _, line := range []string{"", "total 5", `-rw-r--r--    1 0 0 5 Jan  2  2020 '/z' more`, `lrwxrwxrwx    1 0 0 0 Jan  2  2020 '/s'`} {
		if _, _, ok := parseRow(line); ok {
			t.Errorf("accepted %q", line)
		}
	}
}

func TestLayoutIgnoresAddresses(t *testing.T) {
	area := func(size, guid string) *Image {
		return &Image{SystemArea: []string{
			"System area summary: MBR cyl-align-off", "ISO image size/512 : " + size, "GPT disk GUID : " + guid,
			"MBR partition      :   2   0x00  0xef  " + size + "  8", "GPT start and size :   1  " + size + "  9",
		}}
	}
	if a, b := area("244", "aa").layout(), area("300", "bb").layout(); !slices.Equal(a, b) || len(a) != 3 {
		t.Errorf("%q %q", a, b)
	}
	if slices.Equal(area("1", "a").layout(), (&Image{}).layout()) {
		t.Error("a lost partition table looks the same")
	}
}

func TestLinksStayInside(t *testing.T) {
	for target, want := range map[string]bool{"a": true, "../a": true, "../../a": false, "/a": false, "x/../..": false, "": false} {
		if staysInside("d/l", target) != want {
			t.Errorf("%q", target)
		}
	}
}

func TestLabels(t *testing.T) {
	if !sameLabel("my disk-1", "MY_DISK_1") || sameLabel("one", "TWO") {
		t.Error("labels compare in another way")
	}
}
