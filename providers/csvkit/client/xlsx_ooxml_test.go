package client

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyXLSXOOXMLAndStrictXML(t *testing.T) {
	book := liveFixtureBytes(t, "book.xlsx")
	dir := t.TempDir()

	// Strict OOXML namespaces and relative target should still be accepted.
	strictBook := rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
		s := string(plain)
		switch name {
		case "_rels/.rels":
			s = strings.ReplaceAll(s, officeDocRelType, strictOfficeDocRelType)
		case "xl/workbook.xml":
			s = strings.ReplaceAll(s, ooxmlSpreadsheetMainNS, strictSpreadsheetNS)
			s = strings.ReplaceAll(s, ooxmlRelAttrNS, strictRelAttrNS)
		case "xl/_rels/workbook.xml.rels":
			s = strings.ReplaceAll(s, `Target="/xl/worksheets/sheet1.xml"`, `Target="worksheets/sheet1.xml"`)
		}
		return []byte(s), true
	})
	strictPath := filepath.Join(dir, "strict-valid.xlsx")
	if err := os.WriteFile(strictPath, strictBook, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyXLSX(strictPath); err != nil {
		t.Fatalf("valid strict OOXML rejected: %v", err)
	}

	invalid := map[string][]byte{
		"omit-sheet2": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			return plain, name != "xl/worksheets/sheet2.xml"
		}),
		"omit-workbook-rels": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			return plain, name != "xl/_rels/workbook.xml.rels"
		}),
		"sheet1-extra-root": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/worksheets/sheet1.xml" {
				return append(append([]byte(nil), plain...), []byte("<extra/>")...), true
			}
			return plain, true
		}),
		"app-extra-root": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "docProps/app.xml" {
				return append(append([]byte(nil), plain...), []byte("<extra/>")...), true
			}
			return plain, true
		}),
		"sheet1-trailing-text": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/worksheets/sheet1.xml" {
				return append(append([]byte(nil), plain...), []byte("junk")...), true
			}
			return plain, true
		}),
		"app-leading-text": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "docProps/app.xml" {
				return append([]byte("junk"), plain...), true
			}
			return plain, true
		}),
		"external-target-mode": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/_rels/workbook.xml.rels" {
				s := strings.Replace(string(plain), `Id="rId1"`, `Id="rId1" TargetMode="External"`, 1)
				return []byte(s), true
			}
			return plain, true
		}),
		"path-traversal-target": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/_rels/workbook.xml.rels" {
				s := strings.Replace(string(plain), `Target="/xl/worksheets/sheet1.xml"`, `Target="../../xl/worksheets/sheet1.xml"`, 1)
				return []byte(s), true
			}
			return plain, true
		}),
		"root-escape-target": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/_rels/workbook.xml.rels" {
				s := strings.Replace(string(plain), `Target="/xl/worksheets/sheet1.xml"`, `Target="/../xl/worksheets/sheet1.xml"`, 1)
				return []byte(s), true
			}
			return plain, true
		}),
		"duplicate-rel-id": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/_rels/workbook.xml.rels" {
				s := strings.Replace(string(plain), `Id="rId2"`, `Id="rId1"`, 1)
				return []byte(s), true
			}
			return plain, true
		}),
		"missing-sheet-rel-id": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/workbook.xml" {
				s := strings.Replace(string(plain), `r:id="rId2"`, `r:id="rId99"`, 1)
				return []byte(s), true
			}
			return plain, true
		}),
		"zero-sheets": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/workbook.xml" {
				s := string(plain)
				start := strings.Index(s, "<sheets>")
				end := strings.Index(s, "</sheets>") + len("</sheets>")
				return []byte(s[:start] + "<sheets/>" + s[end:]), true
			}
			return plain, true
		}),
	}
	for label, payload := range invalid {
		p := filepath.Join(dir, label+".xlsx")
		if err := os.WriteFile(p, payload, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := verifyXLSX(p); err == nil {
			t.Fatalf("%s was accepted", label)
		}
	}

	for name, body := range map[string]string{
		"xml-decl-and-comments": "<?xml version=\"1.0\"?>\n<!-- head --><root/><!-- tail -->\n",
		"bom-and-ws":            "\xef\xbb\xbf  <root>ok</root>\n",
		"doctype-before-root":   "<!DOCTYPE root><root/>",
	} {
		if err := verifyStrictXML([]byte(body)); err != nil {
			t.Fatalf("valid XML %s rejected: %v", name, err)
		}
	}
	for name, body := range map[string]string{
		"two-roots":          "<a/><b/>",
		"trailing-text":      "<a/>junk",
		"leading-text":       "junk<a/>",
		"late-xml-decl":      "<a/><?xml version=\"1.0\"?>",
		"ws-before-xml-decl": " <?xml version=\"1.0\"?><a/>",
		"trailing-directive": "<a/><!DOCTYPE x>",
		"only-comment":       "<!-- nothing -->",
	} {
		if err := verifyStrictXML([]byte(body)); err == nil {
			t.Fatalf("invalid XML %s was accepted", name)
		}
	}
}
