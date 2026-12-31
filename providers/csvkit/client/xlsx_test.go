package client

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func liveFixtureBytes(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "live.json"))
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

func rebuildZIPWithTruncatedMember(t *testing.T, src []byte, target string) []byte {
	t.Helper()
	found := false
	out := rebuildZIP(t, src, func(name string, plain []byte) ([]byte, bool) {
		if name == target {
			found = true
			return plain[:len(plain)/2], true
		}
		return plain, true
	})
	if !found {
		t.Fatalf("member %q not found", target)
	}
	return out
}

func TestVerifyXLSXValidFixtures(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"book.xlsx", "eleven.xlsx"} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, liveFixtureBytes(t, name), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := verifyXLSX(p); err != nil {
			t.Fatalf("%s rejected: %v", name, err)
		}
	}
}

func TestVerifyXLSXMutations(t *testing.T) {
	book := liveFixtureBytes(t, "book.xlsx")
	dir := t.TempDir()

	// Exact header/EOCD byte mutations probed in review.
	byteOffsets := map[string]int{
		"local-comp-size":   18,
		"local-uncomp-size": 22,
		"cd-comp-size":      4671,
		"cd-uncomp-size":    4675,
		"eocd-entry-count":  5305,
	}
	for label, off := range byteOffsets {
		mut := append([]byte(nil), book...)
		mut[off] ^= 1
		p := filepath.Join(dir, label+".xlsx")
		if err := os.WriteFile(p, mut, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := verifyXLSX(p); err == nil {
			t.Fatalf("%s (offset %d) was accepted", label, off)
		}
	}

	// Physical truncation and trailing garbage.
	for name, data := range map[string][]byte{
		"truncated-half.xlsx":   book[:len(book)/2],
		"truncated-short.xlsx":  book[:10],
		"trailing-garbage.xlsx": append(append([]byte(nil), book...), []byte("JUNK")...),
	} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := verifyXLSX(p); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}

	// Rebuilt valid-CRC ZIPs with every single XML/rels member truncated.
	zr, err := zip.NewReader(bytes.NewReader(book), int64(len(book)))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 10 {
		t.Fatalf("expected 10 members in book.xlsx, got %d", len(zr.File))
	}
	for _, f := range zr.File {
		rebuilt := rebuildZIPWithTruncatedMember(t, book, f.Name)
		p := filepath.Join(dir, "trunc-"+filepath.Base(f.Name)+".xlsx")
		if err := os.WriteFile(p, rebuilt, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := verifyXLSX(p); err == nil {
			t.Fatalf("truncated member %s was accepted", f.Name)
		}
	}
}

func TestIsXLSXInputClassification(t *testing.T) {
	dir := t.TempDir()
	book := liveFixtureBytes(t, "book.xlsx")
	xls := filepath.Join(dir, "legacy.xls")
	if err := os.WriteFile(xls, book, 0o600); err != nil {
		t.Fatal(err)
	}
	if isXLSXInput(xls) {
		t.Fatal(".xls misclassified as .xlsx")
	}
	noExt := filepath.Join(dir, "zipmagic.bin")
	if err := os.WriteFile(noExt, book, 0o600); err != nil {
		t.Fatal(err)
	}
	if !isXLSXInput(noExt) {
		t.Fatal("ZIP-signature file not recognized as xlsx")
	}
	csvPath := filepath.Join(dir, "plain.csv")
	if err := os.WriteFile(csvPath, []byte("a,b\n1,2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if isXLSXInput(csvPath) {
		t.Fatal("plain CSV misclassified as xlsx")
	}
}

func TestVerifyGeoJSONCases(t *testing.T) {
	dir := t.TempDir()
	valid := filepath.Join(dir, "points.geojson")
	if err := os.WriteFile(valid, liveFixtureBytes(t, "points.geojson"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyGeoJSON(valid); err != nil {
		t.Fatalf("valid points.geojson rejected: %v", err)
	}
	for name, body := range map[string]string{
		"null-geom":   `{"type":"FeatureCollection","features":[{"type":"Feature","geometry":null,"properties":{"a":1}}]}`,
		"closed-ring": `{"type":"FeatureCollection","features":[{"geometry":{"type":"Polygon","coordinates":[[[0,0],[1,0],[1,1],[0.0,0]]]}}]}`,
		"point-3d":    `{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[1,2,3]},"properties":{"a":2}}]}`,
		"linestring":  `{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"LineString","coordinates":[[1,2],[3,4]]},"properties":{"a":2}}]}`,
		"no-props":    `{"type":"FeatureCollection","features":[{"type":"Feature","geometry":null}]}`,
	} {
		p := filepath.Join(dir, name+".geojson")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := verifyGeoJSON(p); err != nil {
			t.Fatalf("%s rejected: %v", name, err)
		}
	}
	for name, body := range map[string]string{
		"open-ring":       `{"type":"FeatureCollection","features":[{"geometry":{"type":"Polygon","coordinates":[[[0,0],[1,0],[1,1],[0,1]]]}}]}`,
		"open-multi":      `{"type":"FeatureCollection","features":[{"geometry":{"type":"MultiPolygon","coordinates":[[[[0,0],[1,0],[1,1],[0,1]]]]}}]}`,
		"point-one-coord": `{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[1]},"properties":{"a":2}}]}`,
		"point-strings":   `{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":["a","b"]},"properties":{"a":2}}]}`,
		"missing-feats":   `{"type":"FeatureCollection"}`,
		"null-props":      `{"type":"FeatureCollection","features":[{"type":"Feature","geometry":null,"properties":null}]}`,
		"missing-geom":    `{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"a":1}}]}`,
		"truncated":       `{"type":"FeatureCollection","features":[`,
		"trailing":        `{"type":"FeatureCollection","features":[]} {}`,
	} {
		p := filepath.Join(dir, name+".geojson")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := verifyGeoJSON(p); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
}

func TestLocalZIP64Sizes(t *testing.T) {
	// A streaming writer can reserve ZIP64 sizes even for a small member.
	data := make([]byte, 30+1+20+3)
	le := binary.LittleEndian
	le.PutUint32(data, zipLocalSig)
	le.PutUint32(data[18:], 0xffffffff)
	le.PutUint32(data[22:], 0xffffffff)
	le.PutUint16(data[26:], 1)
	le.PutUint16(data[28:], 20)
	data[30] = 'x'
	le.PutUint16(data[31:], 1)
	le.PutUint16(data[33:], 16)
	le.PutUint64(data[35:], 7)
	le.PutUint64(data[43:], 3)
	check := func() error {
		_, err := verifyLocalHeader(data, uint64(len(data)), 0, 0, 0, 0, 3, 7, []byte("x"))
		return err
	}
	if err := check(); err != nil {
		t.Fatal(err)
	}
	for _, pos := range []int{31, 33, 35, 43, 50} {
		data[pos] ^= 1
		if check() == nil {
			t.Fatalf("accepted malformed ZIP64 at %d", pos)
		}
		data[pos] ^= 1
	}
}

func TestStreamedZIP64Descriptor(t *testing.T) {
	for _, signed := range []bool{false, true} {
		data := make([]byte, 54)
		le := binary.LittleEndian
		le.PutUint32(data, zipLocalSig)
		le.PutUint16(data[6:], zipFlagDataD)
		le.PutUint32(data[18:], 0xffffffff)
		le.PutUint32(data[22:], 0xffffffff)
		le.PutUint16(data[26:], 1)
		le.PutUint16(data[28:], 20)
		data[30] = 'x'
		le.PutUint16(data[31:], 1)
		le.PutUint16(data[33:], 16)
		if signed {
			data = le.AppendUint32(data, zipDataSig)
		}
		start := len(data)
		data = le.AppendUint32(data, 77)
		data = le.AppendUint64(data, 3)
		data = le.AppendUint64(data, 7)
		check := func() bool {
			span, err := verifyLocalHeader(data, uint64(len(data)), 0, zipFlagDataD, 0, 77, 3, 7, []byte("x"))
			return err == nil && span.end == uint64(len(data))
		}
		if !check() {
			t.Fatalf("rejected descriptor signed=%v", signed)
		}
		for _, pos := range []int{35, 43, start, start + 4, start + 12, start + 19} {
			data[pos] ^= 1
			if check() {
				t.Fatalf("accepted inconsistent data at %d", pos)
			}
			data[pos] ^= 1
		}
		data = data[:len(data)-1]
		if check() {
			t.Fatal("accepted truncated descriptor")
		}
	}
}
