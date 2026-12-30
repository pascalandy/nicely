package csvkit

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/csvkit/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func liveFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile("live.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Fixtures map[string]string
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	b, err := base64.StdEncoding.DecodeString(doc.Fixtures[name])
	if err != nil {
		t.Fatal(name, err)
	}
	return b
}

func rebuildZIP(t *testing.T, src []byte, transform func(name string, plain []byte) ([]byte, bool)) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(src), int64(len(src)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		plain, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		updated, keep := transform(f.Name, plain)
		if !keep {
			continue
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(updated); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func truncateZIPMember(t *testing.T, src []byte, target string) []byte {
	t.Helper()
	return rebuildZIP(t, src, func(name string, plain []byte) ([]byte, bool) {
		if name == target {
			return plain[:len(plain)/2], true
		}
		return plain, true
	})
}

func TestExportIntegrityCheck(t *testing.T) {
	c, r := fixture(t, "export")
	dir := filepath.Dir(c.Args[0])
	dbPath := filepath.Join(dir, "data.db")
	dbBytes := liveFixture(t, "data.db")
	if err := os.WriteFile(dbPath, dbBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "out.csv")
	c.Args = []string{dbPath, "SELECT city FROM data"}
	c.Flags = map[string]string{"output": dest}

	fake(t, "sql2csv", `case " $* " in
*"PRAGMA integrity_check"*) printf 'integrity_check\nok\n' ;;
*) printf 'city\nRome\n' ;;
esac`)
	if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
		t.Fatalf("healthy export failed: %+v", got)
	}
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}

	// Mutate page 2 cell count (offset 4099 -> 00 03) and return integrity error.
	corrupt := append([]byte(nil), dbBytes...)
	corrupt[4099] = 0x00
	corrupt[4100] = 0x03
	corruptPath := filepath.Join(dir, "corrupt.db")
	if err := os.WriteFile(corruptPath, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	c.Args = []string{corruptPath, "SELECT city FROM data"}
	for name, script := range map[string]string{
		"integrity-error": `printf 'integrity_check\n"Tree 2 page 2 cell 2: Offset 0 out of range"\n'`,
		"multi-row":       `printf 'integrity_check\nok\nextra\n'`,
		"non-zero-exit":   `echo 'database disk image is malformed' >&2; exit 1`,
		"malformed-csv":   `printf 'integrity_check\n"unclosed\n'`,
	} {
		fake(t, "sql2csv", script)
		c.Flags = map[string]string{"output": dest}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodeDatabase, Exit: 2}, dir)
		dry := c
		dry.Flags = map[string]string{"output": dest, "dry-run": "true"}
		if got := r.Decide(handle(t.Context(), dry)); got.Lead != client.CodeDatabase || got.Exit != 2 {
			t.Fatalf("%s dry-run: %+v", name, got)
		}
	}
}

func TestXLSXValidationInHandlers(t *testing.T) {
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

	mutations := map[string][]byte{
		"truncated":         book[:len(book)/2],
		"local-comp-size":   func() []byte { b := append([]byte(nil), book...); b[18] ^= 1; return b }(),
		"local-uncomp-size": func() []byte { b := append([]byte(nil), book...); b[22] ^= 1; return b }(),
		"cd-comp-size":      func() []byte { b := append([]byte(nil), book...); b[4671] ^= 1; return b }(),
		"cd-uncomp-size":    func() []byte { b := append([]byte(nil), book...); b[4675] ^= 1; return b }(),
		"eocd-entries":      func() []byte { b := append([]byte(nil), book...); b[5305] ^= 1; return b }(),
	}
	zr, err := zip.NewReader(bytes.NewReader(book), int64(len(book)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		mutations["xml-"+filepath.Base(f.Name)] = truncateZIPMember(t, book, f.Name)
	}
	mutations["omit-sheet2"] = rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
		return plain, name != "xl/worksheets/sheet2.xml"
	})
	mutations["omit-workbook-rels"] = rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
		return plain, name != "xl/_rels/workbook.xml.rels"
	})
	mutations["sheet1-extra-root"] = rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
		if name == "xl/worksheets/sheet1.xml" {
			return append(append([]byte(nil), plain...), []byte("<extra/>")...), true
		}
		return plain, true
	})
	mutations["app-extra-root"] = rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
		if name == "docProps/app.xml" {
			return append(append([]byte(nil), plain...), []byte("<extra/>")...), true
		}
		return plain, true
	})
	mutations["sheet1-trailing-text"] = rebuildZIP(t, book, func(name string, plain []byte) ([]byte, bool) {
		if name == "xl/worksheets/sheet1.xml" {
			return append(append([]byte(nil), plain...), []byte("junk")...), true
		}
		return plain, true
	})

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

func TestFromKeyDiagnosticIsolation(t *testing.T) {
	fk, reg := fixture(t, "from-key")
	dir := filepath.Dir(fk.Args[0])
	nested := filepath.Join(dir, "nested.json")
	if err := os.WriteFile(nested, liveFixture(t, "nested.json"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"Worksheet absent", "syntax error", "BadZipFile:", "JSONDecodeError:", "ColumnIdentifierError:"} {
		fk.Args = []string{nested, key}
		fk.Flags = nil
		fake(t, "in2csv", `printf "KeyError: '%s'\n" "`+key+`" >&2; exit 1`)
		providertest.Refuses(t, Provider, fk, contract.Verdict{Lead: client.CodeInput, Exit: 2}, dir)
		dry := fk
		dry.Flags = map[string]string{"dry-run": "true"}
		if got := reg.Decide(handle(t.Context(), dry)); got.Lead != client.CodeInput || got.Exit != 2 {
			t.Fatalf("from-key %q dry-run: %+v", key, got)
		}
	}
	badJSON := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badJSON, []byte(`{"rows":[`), 0o600); err != nil {
		t.Fatal(err)
	}
	fk.Args = []string{badJSON, "rows"}
	fake(t, "in2csv", `echo 'JSONDecodeError: Expecting value: line 1 column 10 (char 9)' >&2; exit 1`)
	providertest.Refuses(t, Provider, fk, contract.Verdict{Lead: client.CodeJSON, Exit: 2}, dir)
}

func TestGeoJSONHardening(t *testing.T) {
	c, reg := fixture(t, "from-geojson")
	dir := filepath.Dir(c.Args[0])
	dest := filepath.Join(dir, "out.csv")
	valid := filepath.Join(dir, "points.geojson")
	if err := os.WriteFile(valid, liveFixture(t, "points.geojson"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, "in2csv", `printf 'id,city,n,geojson,type,longitude,latitude\n,Rome,3,"{}",Point,12.0,41.0\n'`)
	c.Args = []string{valid}
	c.Flags = nil
	if got := reg.Decide(handle(t.Context(), c)); got.Exit != 0 {
		t.Fatalf("valid geojson failed: %+v", got)
	}

	invalid := map[string]string{
		"incomplete-point": `{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[1]},"properties":{"a":2}}]}`,
		"string-coords":    `{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":["1","2"]},"properties":{"a":2}}]}`,
		"missing-features": `{"type":"FeatureCollection"}`,
		"truncated":        `{"type":"FeatureCollection","features":[{"type":"Feature"`,
	}
	for name, body := range invalid {
		p := filepath.Join(dir, name+".geojson")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		c.Args = []string{p}
		c.Flags = map[string]string{"output": dest}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodeJSON, Exit: 2}, dir)
		dry := c
		dry.Flags = map[string]string{"output": dest, "dry-run": "true"}
		if got := reg.Decide(handle(t.Context(), dry)); got.Lead != client.CodeJSON || got.Exit != 2 {
			t.Fatalf("%s dry-run: %+v", name, got)
		}
	}
}
