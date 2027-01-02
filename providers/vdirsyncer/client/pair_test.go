package client

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func minimalSQLite(pageSize uint16, pages uint32, totalLen int) []byte {
	buf := make([]byte, totalLen)
	copy(buf, "SQLite format 3\x00")
	if len(buf) >= 18 {
		binary.BigEndian.PutUint16(buf[16:18], pageSize)
	}
	if len(buf) >= 24 {
		buf[18] = 1
		buf[19] = 1
		buf[21] = 64
		buf[22] = 32
		buf[23] = 32
	}
	if len(buf) >= 32 {
		binary.BigEndian.PutUint32(buf[28:32], pages)
	}
	if len(buf) >= 60 {
		binary.BigEndian.PutUint32(buf[56:60], 1)
	}
	return buf
}

func zeroFilledSQLite(pageSize uint16, totalLen int) []byte {
	buf := make([]byte, totalLen)
	copy(buf, "SQLite format 3\x00")
	if len(buf) >= 18 {
		binary.BigEndian.PutUint16(buf[16:18], pageSize)
	}
	return buf
}

func newPairRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, side := range []string{"left", "right", "status"} {
		if err := os.Mkdir(filepath.Join(root, side), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestNoReplace(t *testing.T) {
	root := t.TempDir()
	output, err := destination(filepath.Join(root, "input"), filepath.Join(root, "new"))
	if err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(root, "stage")
	for _, path := range []string{stage, output} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := publishDir(stage, output); !errors.Is(err, os.ErrExist) {
		t.Fatalf("competing empty folder replaced: %v", err)
	}
	if _, err := os.Stat(stage); err != nil {
		t.Fatal(err)
	}
}

func TestPairLayout(t *testing.T) {
	root := newPairRoot(t)
	write := func(name string, body []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Empty pair defaults to .ics.
	empty, err := Inspect(root)
	if err != nil || empty.Extension != ".ics" || empty.Left != 0 || empty.Right != 0 {
		t.Fatalf("empty pair: got %+v, %v", empty, err)
	}
	write("left/person.vcf", []byte("BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Local\r\n  Folded\r\nEND:VCARD\r\n"))
	write("left/displayname", []byte("Contacts\n"))
	write("left/color", []byte("#ff0000\n"))
	write("left/description", []byte("Local contacts\n"))
	write("status/demo.metadata", []byte(`{"displayname":"Contacts"}`))
	write("status/demo.collections", []byte(`{"collections":[[null,[{"collection":null},{"collection":null}]]],"cache_key":"abc"}`))
	write("status/demo.items", minimalSQLite(4096, 1, 4096))

	p, err := Inspect(root)
	if err != nil || p.Extension != ".vcf" || p.Left != 1 || p.Right != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	if got, err := Inspect(alias); err != nil || got != p {
		t.Fatalf("alias returned %+v, %v, want %+v", got, err, p)
	}
	if err = os.Symlink("../left/person.vcf", filepath.Join(root, "right/person.vcf")); err != nil {
		t.Fatal(err)
	}
	if _, err = Inspect(root); !errors.Is(err, ErrInput) {
		t.Fatal("accepted a link inside pair")
	}
}

func TestDestinationValidation(t *testing.T) {
	base := t.TempDir()
	input := filepath.Join(base, "input")
	for _, side := range []string{"left", "right"} {
		if err := os.MkdirAll(filepath.Join(input, side), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	canonInput, err := physical(input)
	if err != nil {
		t.Fatal(err)
	}
	occupied := filepath.Join(base, "occupied")
	if err := os.WriteFile(occupied, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	dangling := filepath.Join(base, "dangling")
	if err := os.Symlink(filepath.Join(base, "nowhere"), dangling); err != nil {
		t.Fatal(err)
	}
	linkToInput := filepath.Join(base, "link-in")
	if err := os.Symlink(input, linkToInput); err != nil {
		t.Fatal(err)
	}
	linkToLeft := filepath.Join(base, "link-left")
	if err := os.Symlink(filepath.Join(input, "left"), linkToLeft); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{
		"",
		"-",
		".",
		"..",
		filepath.Join(base, "out") + "/",
		filepath.Join(input, "out"),
		filepath.Join(input, "left", "out"),
		filepath.Join(linkToInput, "out"),
		linkToLeft + "/../out",
		base + "/missing/../out",
		input,
		occupied,
		dangling,
		filepath.Join(base, "\xff"),
	} {
		if got, err := destination(canonInput, bad); !errors.Is(err, ErrOutput) {
			t.Errorf("destination(%q) = (%q, %v), want ErrOutput", bad, got, err)
		}
	}

	// Leading dash output is valid.
	dashOut := filepath.Join(base, "-out")
	got, err := destination(canonInput, dashOut)
	if err != nil || filepath.Base(got) != "-out" {
		t.Fatalf("destination(%q) = (%q, %v), want valid -out", dashOut, got, err)
	}
}

func TestInvalidPairFiles(t *testing.T) {
	for _, tc := range []struct {
		name string
		path string
		body []byte
	}{
		{"mixed-ext", "right/event.ics", []byte("BEGIN:VCALENDAR\nVERSION:2.0\nEND:VCALENDAR\n")},
		{"non-utf8-vcf", "right/bad.vcf", []byte("BEGIN:VCARD\nFN:\xff\nEND:VCARD\n")},
		{"truncated-vcf", "right/trunc.vcf", []byte("BEGIN:VCARD\nFN:Local\n")},
		{"nested-vcf", "right/nested.vcf", []byte("BEGIN:VCARD\nBEGIN:VCARD\nFN:A\nEND:VCARD\nEND:VCARD\n")},
		{"empty-vcf-body", "right/empty.vcf", []byte("BEGIN:VCARD\nEND:VCARD\n")},
		{"two-vcards", "right/two.vcf", []byte("BEGIN:VCARD\nFN:A\nEND:VCARD\nBEGIN:VCARD\nFN:B\nEND:VCARD\n")},
		{"no-colon-prop", "right/nocolon.vcf", []byte("BEGIN:VCARD\nINVALIDLINE\nEND:VCARD\n")},
		{"orphan-fold", "right/fold.vcf", []byte("BEGIN:VCARD\n folded\nFN:A\nEND:VCARD\n")},
		{"nul-byte", "right/nul.vcf", []byte("BEGIN:VCARD\nFN:A\x00B\nEND:VCARD\n")},
		{"hidden-item", "right/.hidden.vcf", []byte("BEGIN:VCARD\nFN:A\nEND:VCARD\n")},
		{"non-utf8-meta", "left/displayname", []byte{0xff, 0xfe}},
		{"root-extra", "config", nil},
		{"left-extra", "left/extra", nil},
		{"right-extra", "right/extra", nil},
		{"status-extra", "status/extra", nil},
		{"corrupt-collections", "status/demo.collections", []byte("{bad")},
		{"collections-invalid-utf8", "status/demo.collections", []byte("{\"collections\":[[null,[{\"collection\":null},{\"collection\":null}]]],\"cache_key\":\"\xff\"}")},
		{"collections-trailing-tokens", "status/demo.collections", []byte(`{"collections":[[null,[{"collection":null},{"collection":null}]]],"cache_key":"abc"} {}`)},
		{"collections-null-key", "status/demo.collections", []byte(`{"collections":[[null,[{"collection":null},{"collection":null}]]],"cache_key":null}`)},
		{"collections-extra-key", "status/demo.collections", []byte(`{"collections":[[null,[{"collection":null},{"collection":null}]]],"cache_key":"abc","extra":1}`)},
		{"corrupt-metadata-json", "status/demo.metadata", []byte("{bad")},
		{"corrupt-metadata-null", "status/demo.metadata", []byte("null")},
		{"corrupt-metadata-key", "status/demo.metadata", []byte(`{"other":"x"}`)},
		{"metadata-null-value", "status/demo.metadata", []byte(`{"displayname":null}`)},
		{"metadata-invalid-utf8", "status/demo.metadata", []byte("{\"displayname\":\"\xff\"}")},
		{"metadata-number-value", "status/demo.metadata", []byte(`{"displayname":123}`)},
		{"metadata-bool-value", "status/demo.metadata", []byte(`{"displayname":true}`)},
		{"metadata-array-value", "status/demo.metadata", []byte(`{"displayname":["x"]}`)},
		{"metadata-object-value", "status/demo.metadata", []byte(`{"displayname":{}}`)},
		{"metadata-escaped-nul", "status/demo.metadata", []byte(`{"displayname":"a\u0000b"}`)},
		{"metadata-trailing-tokens", "status/demo.metadata", []byte(`{"displayname":"x"} {}`)},
		{"corrupt-items-sqlite", "status/demo.items", []byte("not sqlite")},
		{"truncated-items-sqlite", "status/demo.items", minimalSQLite(4096, 2, 512)},
		{"zero-filled-items-sqlite", "status/demo.items", zeroFilledSQLite(4096, 4096)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := newPairRoot(t)
			card := []byte("BEGIN:VCARD\nFN:Local\nEND:VCARD\n")
			if err := os.WriteFile(filepath.Join(root, "left/person.vcf"), card, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, tc.path), tc.body, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Inspect(root); !errors.Is(err, ErrInput) {
				t.Fatalf("Inspect returned %v, want ErrInput", err)
			}
		})
	}
}

func TestInvalidICSNesting(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"unclosed-vevent", "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:x\r\nEND:VCALENDAR\r\n"},
		{"mismatched-end", "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:x\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"},
		{"truncated-mid-vevent", "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:x\r\n"},
		{"two-vcalendars", "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nEND:VCALENDAR\r\nBEGIN:VCALENDAR\r\nVERSION:2.0\r\nEND:VCALENDAR\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := newPairRoot(t)
			if err := os.WriteFile(filepath.Join(root, "left/a.ics"), []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Inspect(root); !errors.Is(err, ErrInput) {
				t.Fatalf("Inspect(%s) returned %v, want ErrInput", tc.name, err)
			}
		})
	}
}

func TestLinkedPairDirectories(t *testing.T) {
	for _, name := range []string{"left", "right", "status"} {
		t.Run(name, func(t *testing.T) {
			root := newPairRoot(t)
			dir := filepath.Join(root, name)
			if err := os.Remove(dir); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(t.TempDir(), dir); err != nil {
				t.Fatal(err)
			}
			if _, err := Inspect(root); !errors.Is(err, ErrInput) {
				t.Fatalf("Inspect returned %v, want ErrInput", err)
			}
		})
	}
}

func TestSQLiteUsablePageSize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.items")
	for reserved, valid := range map[byte]bool{32: true, 33: false} {
		header := minimalSQLite(512, 1, 512)
		header[20] = reserved
		if err := os.WriteFile(path, header, 0o600); err != nil {
			t.Fatal(err)
		}
		if got := validSQLiteFile(path); got != valid {
			t.Errorf("reserved=%d: valid=%t, want %t", reserved, got, valid)
		}
	}
}
