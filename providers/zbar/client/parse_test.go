package client

import (
	"os"
	"path/filepath"
	"testing"
)

func symbol(data string) string {
	return `<barcodes><source><index num='2'><symbol type='QR-Code' orientation='UP'><polygon points='+4,+9 +10,+2'/>` + data + `</symbol></index></source></barcodes>`
}

func TestParseCodes(t *testing.T) {
	for _, tc := range []struct {
		name, data, payload string
		guessed, text       bool
	}{
		{"text", "<data><![CDATA[a<b&c]]></data>", "a<b&c", false, true},
		{"carriage return", "<data><![CDATA[a\r\nb\rc]]></data>", "a\r\nb\rc", false, true},
		{"control byte", "<data format='base64' length='3'>\neAF5\n</data>", "x\x01y", false, false},
		{"accent", "<data format='base64' length='2'>w6k=</data>", "é", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			codes, err := parseCodes([]byte(symbol(tc.data)))
			if err != nil || len(codes) != 1 {
				t.Fatalf("%+v %v", codes, err)
			}
			code := codes[0]
			_, text := code.Text()
			if string(code.Payload) != tc.payload || code.Guessed != tc.guessed || text != tc.text || code.Page != 3 {
				t.Fatalf("%+v text=%v", code, text)
			}
			if *code.Bounds != (Bounds{X: 4, Y: 2, Width: 6, Height: 7}) {
				t.Fatalf("%+v", *code.Bounds)
			}
		})
	}
}

func TestParseCodesRejectsDrift(t *testing.T) {
	valid := symbol("<data>a</data>")
	for name, document := range map[string]string{
		"empty":         "",
		"cut":           valid[:len(valid)-12],
		"trailing":      valid + "more",
		"no source":     "<barcodes></barcodes>",
		"no data":       symbol(""),
		"wrong length":  symbol("<data format='base64' length='9'>w6k=</data>"),
		"other format":  symbol("<data format='hex'>00</data>"),
		"other element": "<html></html>",
	} {
		if codes, err := parseCodes([]byte(document)); err == nil {
			t.Errorf("%s: accepted %+v", name, codes)
		}
	}
}

func TestImageFormatAndAlias(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("real/q'.webp", []byte("RIFF0000WEBP"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	path := "link/../q'.webp"
	if format, err := imageFormat(path); err != nil || format != "webp" {
		t.Fatalf("%q %v", format, err)
	}
	link, remove, err := alias(path)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(link); err != nil || len(data) != 12 {
		t.Fatalf("%q %v", data, err)
	}
	remove()
	if _, err := os.Lstat(filepath.Dir(link)); err == nil {
		t.Fatal("the alias stays after its removal")
	}
}

func TestCompleteJPEG(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.jpg")
	for content, want := range map[string]bool{"\xff\xd8\xff\xda..\xff\xd9": true, "\xff\xd8\xff\xd9\xff\xda..": false} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := jpegComplete(path); err != nil || got != want {
			t.Fatalf("%q: %v %v", content, got, err)
		}
	}
}
