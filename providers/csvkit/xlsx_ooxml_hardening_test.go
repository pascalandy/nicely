package csvkit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/csvkit/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestXLSXOOXMLHardeningInHandlers(t *testing.T) {
	book := liveFixture(t, "book.xlsx")
	eleven := liveFixture(t, "eleven.xlsx")
	dir := t.TempDir()
	goodBook := filepath.Join(dir, "book.xlsx")
	goodEleven := filepath.Join(dir, "eleven.xlsx")
	if err := os.WriteFile(goodBook, book, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goodEleven, eleven, 0o600); err != nil {
		t.Fatal(err)
	}

	c, r := fixture(t, "sheets")
	fake(t, "in2csv", `printf 'Sheet\nTwo\n'`)
	for _, p := range []string{goodBook, goodEleven} {
		c.Args = []string{p}
		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
			t.Fatalf("valid %s failed: %+v", filepath.Base(p), got)
		}
	}

	wsRel := `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"`
	mutations := map[string][]byte{
		"sheet2-targets-styles": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/_rels/workbook.xml.rels" {
				return []byte(strings.Replace(string(plain), `Target="/xl/worksheets/sheet2.xml"`, `Target="/xl/styles.xml"`, 1)), true
			}
			return plain, true
		}),
		"sheet2-targets-styles-type": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/_rels/workbook.xml.rels" {
				old := wsRel + ` Target="/xl/worksheets/sheet2.xml"`
				rep := `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="/xl/styles.xml"`
				return []byte(strings.Replace(string(plain), old, rep, 1)), true
			}
			return plain, true
		}),
		"sheet2-duplicate-sheet1": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/_rels/workbook.xml.rels" {
				return []byte(strings.Replace(string(plain), `Target="/xl/worksheets/sheet2.xml"`, `Target="/xl/worksheets/sheet1.xml"`, 1)), true
			}
			return plain, true
		}),
		"sheet2-non-worksheet-type": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "xl/_rels/workbook.xml.rels" {
				old := wsRel + ` Target="/xl/worksheets/sheet2.xml"`
				rep := `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="/xl/worksheets/sheet2.xml"`
				return []byte(strings.Replace(string(plain), old, rep, 1)), true
			}
			return plain, true
		}),
		"app-trailing-nbsp": rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
			if name == "docProps/app.xml" {
				return append(append([]byte(nil), plain...), 0xc2, 0xa0), true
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

	dest := filepath.Join(dir, "out.txt")
	fake(t, "in2csv", `printf 'Sheet\n'`)
	for label, payload := range mutations {
		p := filepath.Join(dir, label+".xlsx")
		if err := os.WriteFile(p, payload, 0o600); err != nil {
			t.Fatal(err)
		}
		for _, job := range []struct {
			name string
			args []string
		}{
			{"sheets", []string{p}},
			{"sheet", []string{p, "Sheet"}},
			{"workbook", []string{p}},
			{"convert", []string{p}},
		} {
			call, reg := fixture(t, job.name)
			call.Args = job.args
			call.Flags = map[string]string{"output": dest}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: client.CodeWorkbook, Exit: 2}, dir)
			dry := call
			dry.Flags = map[string]string{"output": dest, "dry-run": "true"}
			if got := reg.Decide(handle(t.Context(), dry)); got.Lead != client.CodeWorkbook || got.Exit != 2 {
				t.Fatalf("%s %s dry-run: %+v", job.name, label, got)
			}
		}
	}
}
