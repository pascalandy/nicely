package client

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyStrictXMLAndWhitespace(t *testing.T) {
	for name, body := range map[string]string{
		"xml-decl-and-comments": "<?xml version=\"1.0\"?>\n<!-- head --><root/><!-- tail -->\n",
		"bom-and-ws":            "\xef\xbb\xbf  \t\r\n<root>ok</root>\r\n\t ",
		"doctype-before-root":   "<!DOCTYPE root><root/>",
	} {
		if _, err := verifyStrictXML([]byte(body)); err != nil {
			t.Fatalf("valid XML %s rejected: %v", name, err)
		}
	}
	for name, body := range map[string]string{
		"duplicate":          `<a x="1" x="2"/>`,
		"duplicate-expanded": `<a xmlns:p="urn:a" xmlns:q="urn:a"><b p:x="1" q:x="2"/></a>`,
		"two-roots":          "<a/><b/>",
		"trailing-text":      "<a/>junk",
		"leading-text":       "junk<a/>",
		"late-xml-decl":      "<a/><?xml version=\"1.0\"?>",
		"ws-before-xml-decl": " <?xml version=\"1.0\"?><a/>",
		"trailing-directive": "<a/><!DOCTYPE x>",
		"only-comment":       "<!-- nothing -->",
		"trailing-nbsp":      "<a/>\xc2\xa0",
		"leading-nbsp":       "\xc2\xa0<a/>",
		"prolog-nbsp":        "<?xml version=\"1.0\"?>\xc2\xa0<a/>",
		"trailing-emspace":   "<a/>\xe2\x80\x83",
		"prolog-bom":         "<?xml version=\"1.0\"?>\xef\xbb\xbf<a/>",
		"trailing-bom":       "<a/>\xef\xbb\xbf",
		"double-bom":         "\xef\xbb\xbf\xef\xbb\xbf<a/>",
		"trailing-vtab":      "<a/>\x0b",
		"trailing-formfeed":  "<a/>\x0c",
		"trailing-charref":   "<a/>&#32;",
		"trailing-cdata":     "<a/><![CDATA[ ]]>",
	} {
		if _, err := verifyStrictXML([]byte(body)); err == nil {
			t.Fatalf("invalid XML %s was accepted", name)
		}
	}

	book := liveFixtureBytes(t, "book.xlsx")
	dir := t.TempDir()
	invalid := map[string][]byte{
		"app-trailing-nbsp": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "docProps/app.xml" {
				return append(append([]byte(nil), plain...), 0xc2, 0xa0), true
			}
			return plain, true
		}),
		"sheet1-leading-nbsp": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/worksheets/sheet1.xml" {
				return append([]byte{0xc2, 0xa0}, plain...), true
			}
			return plain, true
		}),
		"sheet1-prolog-nbsp": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/worksheets/sheet1.xml" {
				return append([]byte("<?xml version=\"1.0\"?>\xc2\xa0"), plain...), true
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
}
