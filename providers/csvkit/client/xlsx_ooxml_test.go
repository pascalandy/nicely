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
		case "xl/workbook.xml", "xl/worksheets/sheet1.xml", "xl/styles.xml":
			s = strings.ReplaceAll(s, ooxmlSpreadsheetMainNS, strictSpreadsheetNS)
			s = strings.ReplaceAll(s, ooxmlRelAttrNS, strictRelAttrNS)
		case "xl/_rels/workbook.xml.rels":
			s = strings.ReplaceAll(s, worksheetRelType, strictWorksheetRelType)
			s = strings.ReplaceAll(s, stylesRelType, strictStylesRelType)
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
		"sheet2-targets-styles-worksheet-type": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/_rels/workbook.xml.rels" {
				s := strings.Replace(string(plain), `Target="/xl/worksheets/sheet2.xml"`, `Target="/xl/styles.xml"`, 1)
				return []byte(s), true
			}
			return plain, true
		}),
		"sheet2-targets-styles-styles-type": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/_rels/workbook.xml.rels" {
				s := strings.Replace(string(plain),
					`Type="`+worksheetRelType+`" Target="/xl/worksheets/sheet2.xml"`,
					`Type="`+stylesRelType+`" Target="/xl/styles.xml"`, 1)
				return []byte(s), true
			}
			return plain, true
		}),
		"sheet2-duplicate-target-sheet1": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/_rels/workbook.xml.rels" {
				s := strings.Replace(string(plain), `Target="/xl/worksheets/sheet2.xml"`, `Target="/xl/worksheets/sheet1.xml"`, 1)
				return []byte(s), true
			}
			return plain, true
		}),
		"sheet2-duplicate-target-relative-alias": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/_rels/workbook.xml.rels" {
				s := strings.Replace(string(plain), `Target="/xl/worksheets/sheet2.xml"`, `Target="worksheets/sheet1.xml"`, 1)
				return []byte(s), true
			}
			return plain, true
		}),
		"sheet2-non-worksheet-type": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/_rels/workbook.xml.rels" {
				s := strings.Replace(string(plain),
					`Type="`+worksheetRelType+`" Target="/xl/worksheets/sheet2.xml"`,
					`Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="/xl/worksheets/sheet2.xml"`, 1)
				return []byte(s), true
			}
			return plain, true
		}),
		"duplicate-sheet-name": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/workbook.xml" {
				s := strings.Replace(string(plain), `name="Two"`, `name="Sheet"`, 1)
				return []byte(s), true
			}
			return plain, true
		}),
		"duplicate-sheet-rel-id": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/workbook.xml" {
				s := strings.Replace(string(plain), `r:id="rId2"`, `r:id="rId1"`, 1)
				return []byte(s), true
			}
			return plain, true
		}),
		"content-types-wrong-root": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "[Content_Types].xml" {
				return []byte(`<Relationships xmlns="` + opcPackageRelsNS + `"/>`), true
			}
			return plain, true
		}),
		"content-types-no-namespace": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "[Content_Types].xml" {
				return []byte(`<Types/>`), true
			}
			return plain, true
		}),
		"rels-no-namespace": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "_rels/.rels" {
				s := strings.Replace(string(plain), ` xmlns="`+opcPackageRelsNS+`"`, "", 1)
				return []byte(s), true
			}
			return plain, true
		}),
		"styles-wrong-root": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/styles.xml" {
				return []byte(`<worksheet xmlns="` + ooxmlSpreadsheetMainNS + `"/>`), true
			}
			return plain, true
		}),
		"shared-strings-wrong-root": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/_rels/workbook.xml.rels" {
				s := strings.Replace(string(plain), `</Relationships>`,
					`<Relationship Type="`+sharedStringsRelType+`" Target="styles.xml" Id="rId99"/></Relationships>`, 1)
				return []byte(s), true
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

func TestChartSheetRelationship(t *testing.T) {
	book := liveFixtureBytes(t, "book.xlsx")
	for _, root := range []string{"chartsheet", "worksheet"} {
		data := rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			switch name {
			case "xl/_rels/workbook.xml.rels":
				return []byte(strings.Replace(string(plain), worksheetRelType, ooxmlRelAttrNS+"/chartsheet", 1)), true
			case "xl/worksheets/sheet1.xml":
				return []byte(`<` + root + ` xmlns="` + ooxmlSpreadsheetMainNS + `"/>`), true
			}
			return plain, true
		})
		p := filepath.Join(t.TempDir(), "chart.xlsx")
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := verifyXLSX(p); (err == nil) != (root == "chartsheet") {
			t.Fatalf("chart relationship with %s: %v", root, err)
		}
	}
}
