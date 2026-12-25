package client

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

func data(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name + ".pdf.real")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestReadDocument(t *testing.T) {
	plain := Document{Pages: 1, Language: true, version: "1.7"}
	tagged := plain
	tagged.Tagged = true
	for name, change := range map[string]func(*Document){
		"blank":   func(*Document) {},
		"two":     func(d *Document) { d.Pages = 2 },
		"form":    func(d *Document) { d.Fields = 2 },
		"attach":  func(d *Document) { d.Attachments = 3 },
		"tags":    func(d *Document) { *d = tagged; d.Attachments = 1 },
		"dropped": func(d *Document) { d.dropped, d.version, d.declares = 1, "1.4", "pdfa 1 B" },
		"a-1b":    func(d *Document) { d.version, d.declares = "1.4", "pdfa 1 B" },
		"a-3a":    func(d *Document) { *d = tagged; d.declares = "pdfa 3 A" },
		"a-4e":    func(d *Document) { d.version, d.declares = "2.0", "pdfa 4 E" },
		"ua-1":    func(d *Document) { *d = tagged; d.declares = "pdfua 1" },
		"ua-2":    func(d *Document) { *d = tagged; d.version, d.declares = "2.0", "pdfua 2 PDF/UA-2" },
		"x-1a":    func(d *Document) { d.version, d.declares = "1.4", "pdfx PDF/X-1a:2003" },
		"x-4":     func(d *Document) { d.version, d.declares = "1.6", "pdfx PDF/X-4" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			raw, want := data(t, name), plain
			change(&want)
			got, err := readDocument(raw)
			if err != nil || len(got.sums) != got.Attachments {
				t.Fatalf("%+v %v", got, err)
			}
			got.sums = nil
			if !same(got, want) {
				t.Fatalf("got  %+v\nwant %+v", got, want)
			}
			for n := range raw {
				if _, err := readDocument(raw[:n]); err == nil {
					t.Fatalf("a cut at byte %d of %d passes", n, len(raw))
				}
			}
			if _, err := readDocument(append(bytes.Clone(raw), '\n')); err == nil {
				t.Error("trailing data passes")
			}
		})
	}
}

func same(a, b Document) bool {
	return a.Pages == b.Pages && a.Attachments == b.Attachments && a.Fields == b.Fields && a.Tagged == b.Tagged &&
		a.Language == b.Language && a.version == b.version && a.declares == b.declares && a.dropped == b.dropped
}

func TestAttachmentSums(t *testing.T) {
	d, err := readDocument(data(t, "attach"))
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"note\n", "h1{color:navy}\n"} {
		want, _ := sum(strings.NewReader(text))
		if !slices.Contains(d.sums, want) {
			t.Errorf("%q is missing", text)
		}
		if err := d.compare(Request{}, plan{sums: []string{want}, variant: variants[""]}); err != nil {
			t.Error(err)
		}
	}
	if err := d.compare(Request{}, plan{sums: []string{"0"}, variant: variants[""]}); err == nil {
		t.Error("another attachment passes")
	}
	if err := d.compare(Request{Tags: true}, plan{variant: variants[""]}); err == nil {
		t.Error("a file without tags passes")
	}
	if err := d.compare(Request{}, plan{variant: variants["pdf/a-3b"]}); err == nil {
		t.Error("another variant passes")
	}
}

func TestMissingButton(t *testing.T) {
	if _, err := readDocument(data(t, "button")); !errors.Is(err, errButton) {
		t.Error(err)
	}
}

// Damage that keeps the length of the file must fail too.
func TestDamage(t *testing.T) {
	for _, tc := range []struct{ file, old, new string }{
		{"a-1b", "/Kids [", "/Kidz ["},
		{"a-1b", "/Count 1", "/Count 2"},
		{"a-1b", "/Size ", "/Sise "},
		{"a-1b", "/Resources 5 0 R", "/Resources 0 0 R"},
		{"a-1b", "/Contents 6", "/Contents 0"},
		{"a-1b", "/Root 2", "/Root 3"},
		{"a-1b", " 00000 n ", " 00000 f "},
		{"a-1b", "\nendobj\n", "\nendobk\n"},
		{"a-1b", "\nendstream", "\nendstreak"},
		{"a-1b", "/Length ", "/Lengty "},
		{"blank", "/ObjStm", "/ObjStn"},
		{"blank", "/XRef", "/XReg"},
		{"blank", "/N ", "/M "},
		{"blank", "stream\nx", "stream\ny"},
		{"blank", " 0 obj", " 1 obj"},
	} {
		raw := data(t, tc.file)
		bad := bytes.Replace(raw, []byte(tc.old), []byte(tc.new), 1)
		if bytes.Equal(raw, bad) {
			t.Fatalf("%s holds no %q", tc.file, tc.old)
		}
		if _, err := readDocument(bad); err == nil {
			t.Errorf("%s with %q passes", tc.file, tc.new)
		}
	}
	raw := data(t, "blank")
	for at := bytes.Index(raw, []byte("stream\n")) + 9; at < bytes.LastIndex(raw, []byte("\nendstream")); at += 7 {
		bad := bytes.Clone(raw)
		bad[at] ^= 0x55
		if _, err := readDocument(bad); err == nil {
			t.Errorf("a changed byte %d passes", at)
		}
	}
}

func TestBare(t *testing.T) {
	for source, want := range map[string]string{
		`<</Lang ()>>`:                   `<</Lang ()>>`,
		`<</Lang (en)/T (a)>>`:           `<</Lang (x)/T (x)>>`,
		`<</T (\(/Parent \\)/F 1>>`:      `<</T (x)/F 1>>`,
		"<</T (\nstream\n)/F (a(b)c)>>x": "<</T (x)/F (x)>>x",
	} {
		if got, data, err := bare([]byte(source)); got != want || data != nil || err != nil {
			t.Errorf("%q: %q %v", source, got, err)
		}
	}
	if _, data, err := bare([]byte("<<>>\nstream\nabc")); string(data) != "abc" || err != nil {
		t.Errorf("%q %v", data, err)
	}
	if _, _, err := bare([]byte(`<</T (a\)>>`)); err == nil {
		t.Error("an open string passes")
	}
}
