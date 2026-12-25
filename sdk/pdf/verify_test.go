package pdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// healthy holds the objects of a complete PDF: a catalog, a page tree with one page, and its content.
var healthy = []string{
	"<< /Type /Catalog /Pages 2 0 R >>",
	"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
	"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 10 10] /Contents 4 0 R >>",
	"<< /Length 5 >>\nstream\nBT ET\nendstream",
}

// with returns the healthy objects with one of them replaced.
func with(number int, object string) []string {
	objects := slices.Clone(healthy)
	objects[number-1] = object
	return objects
}

// write builds a PDF from its objects. shift moves each offset of the xref table, and size is the
// /Size of the trailer, so that a case can break either one.
func write(objects []string, shift, size int) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.5\n")
	var offsets []int
	for i, object := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset+shift)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", size, xref)
	return b.Bytes()
}

// flate returns a Flate stream object of text, cut by a number of bytes at its end.
func flate(t *testing.T, text string, cut int) string {
	t.Helper()
	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	if _, err := w.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	data := b.Bytes()[:b.Len()-cut]
	return fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream", len(data), data)
}

// TestVerify accepts complete files and refuses one defect at a time. Each defect is one that a
// provider once published, or one that a cut or a wrong offset leaves in a file.
func TestVerify(t *testing.T) {
	complete := write(healthy, 0, 5)
	for name, data := range map[string][]byte{
		"plain stream":    complete,
		"Flate stream":    write(with(4, flate(t, "BT ET", 0)), 0, 5),
		"no content":      write(with(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 10 10] >>"), 0, 5),
		"indirect length": write(append(with(4, "<< /Length 5 0 R >>\nstream\nBT ET\nendstream"), "5"), 0, 6),
	} {
		if err := Verify(data); err != nil {
			t.Errorf("%s: a complete PDF is refused: %v", name, err)
		}
	}
	predicted := strings.Replace(flate(t, "BT ET", 0), " >>", " /DecodeParms << /Predictor 15 >> >>", 1)
	if err := Verify(write(with(4, predicted), 0, 5)); err != nil {
		t.Errorf("a complete PDF with a predictor is refused: %v", err)
	}
	refuse(t, map[string]defect{
		"not a PDF":               {[]byte("not a pdf"), "lacks header"},
		"no xref":                 {[]byte("%PDF-1.4\n%%EOF\n"), "lacks startxref"},
		"startxref of zero":       {[]byte("%PDF-1.4\nstartxref\n0\n%%EOF\n"), "startxref offset"},
		"end cut":                 {complete[:len(complete)-7], "lacks header or EOF"},
		"middle cut":              {slices.Concat(complete[:60], complete[70:]), "XRef stream header"},
		"xref offsets moved":      {write(healthy, 7, 5), "missing header"},
		"wrong size":              {write(healthy, 0, 9), "/Size does not match"},
		"huge subsection":         {bytes.Replace(complete, []byte("xref\n0 5"), []byte("xref\n0 9223372036854775807"), 1), "incomplete PDF xref"},
		"trailer without its end": {bytes.Replace(complete, []byte("/Root 1 0 R >>"), []byte("/Root 1 0 R"), 1), "trailer dictionary"},
		"trailer without a start": {bytes.Replace(complete, []byte("<< /Size"), []byte("/Size"), 1), "trailer dictionary"},
		"no page":                 {write(with(2, "<< /Type /Pages /Kids [] /Count 0 >>"), 0, 5), "invalid /Count"},
		"no kids":                 {write(with(2, "<< /Type /Pages /Kids [ ] /Count 1 >>"), 0, 5), "empty /Kids"},
		"wrong page count":        {write(with(2, "<< /Type /Pages /Kids [3 0 R] /Count 2 >>"), 0, 5), "/Count mismatch"},
		"no media box":            {write(with(3, "<< /Type /Page /Parent 2 0 R /Contents 4 0 R >>"), 0, 5), "/MediaBox"},
		"missing content":         {write(with(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 10 10] /Contents 9 0 R >>"), 0, 5), "/Contents missing"},
		"stream shorter":          {write(with(4, "<< /Length 500 >>\nstream\nBT ET\nendstream"), 0, 5), "does not match /Length"},
		"stream longer":           {write(with(4, "<< /Length 2 >>\nstream\nBT ET\nendstream"), 0, 5), "does not match /Length"},
		"stream without an end":   {write(with(4, "<< /Length 5 >>\nstream\nBT ET"), 0, 5), "missing endstream"},
		"damaged stream keyword":  {write(with(4, "<< /Length 5 >>\nstrexm\nBT ET\nendstream"), 0, 5), "endstream without a stream"},
		"damaged stream options":  {write(with(4, "<< /Length 5 >x\nstream\nBT ET\nendstream"), 0, 5), "endstream without a stream"},
		"unknown indirect length": {write(with(4, "<< /Length 99 0 R >>\nstream\nBT ET\nendstream"), 0, 5), "/Length 99 not found"},
		"Flate stream not flate":  {write(with(4, "<< /Length 5 /Filter /FlateDecode >>\nstream\nabcde\nendstream"), 0, 5), "flate stream invalid"},
		"Flate stream cut":        {write(with(4, flate(t, "BT ET BT ET BT ET", 6)), 0, 5), "flate stream truncated"},
		"page image cut": {write(with(4, strings.Replace(flate(t, "BT ET BT ET", 6), " >>",
			" /DecodeParms << /Predictor 15 >> >>", 1)), 0, 5), "flate stream truncated"},
	})
}

// defect is a broken PDF, with a part of the only reason that may refuse it.
type defect struct {
	data []byte
	want string
}

func refuse(t *testing.T, defects map[string]defect) {
	t.Helper()
	for name, d := range defects {
		if err := Verify(d.data); err == nil || !strings.Contains(err.Error(), d.want) {
			t.Errorf("%s: Verify = %v, want a refusal with %q", name, err, d.want)
		}
	}
}

// compressed builds a PDF 1.5 file as Ghostscript writes one, with a stream as its xref. The length
// of its content, object 5, lies in the object stream 6. cut removes bytes at the end of that stream.
func compressed(t *testing.T, cut int) []byte {
	t.Helper()
	packed := strings.Replace(flate(t, "5 0 5", cut), "<< ", "<< /Type /ObjStm /N 1 /First 4 ", 1)
	objects := slices.Concat(healthy[:3], []string{"<< /Length 5 0 R >>\nstream\nBT ET\nendstream", packed})
	var b, rows bytes.Buffer
	row := func(kind, value, index int) {
		rows.Write([]byte{byte(kind), byte(value >> 8), byte(value), byte(index)})
	}
	row(0, 0, 0)
	b.WriteString("%PDF-1.5\n")
	for i, number := range []int{1, 2, 3, 4, 6} {
		if number == 6 {
			row(2, 6, 0)
		}
		row(1, b.Len(), 0)
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", number, objects[i])
	}
	xref := b.Len()
	row(1, xref, 0)
	fmt.Fprintf(&b, "7 0 obj\n<< /Type /XRef /Size 8 /W [1 2 1] /Root 1 0 R /Length %d >>\nstream\n%s\nendstream\nendobj\nstartxref\n%d\n%%%%EOF\n", rows.Len(), rows.Bytes(), xref)
	return b.Bytes()
}

func TestVerifyReadsCompressedObjects(t *testing.T) {
	complete := compressed(t, 0)
	if err := Verify(complete); err != nil {
		t.Fatalf("a complete PDF is refused: %v", err)
	}
	replace := func(old, replacement string) []byte {
		return bytes.Replace(complete, []byte(old), []byte(replacement), 1)
	}
	refuse(t, map[string]defect{
		"object stream cut": {compressed(t, 6), "ObjStm flate invalid"},
		"no root":           {replace("/Root 1 0 R", "/Root 9 0 R"), "/Root missing"},
		"short xref":        {replace("/Size 8", "/Size 9"), "length mismatch"},
		"wrong row width":   {replace("/W [1 2 1]", "/W [1 1 1]"), "length mismatch"},
		"huge size":         {replace("/Size 8", "/Size 4611686018427387904"), "length mismatch"},
		"huge index":        {replace("/Size 8", "/Size 8 /Index [0 9223372036854775807 8 9]"), "/Index range"},
		"short index":       {replace("/Size 8", "/Size 8 /Index [0 7]"), "does not cover"},
	})
}

func TestExtractObjStmOverflowAndIndirectLength(t *testing.T) {
	overflowN := []byte("<< /Type /ObjStm /N 9999999999999999999 /First 4 /Length 6 >>\nstream\n1 0 42\nendstream")
	if _, err := extractObjStmObjects(overflowN, len(overflowN), nil, overflowN); err == nil {
		t.Fatal("overflow /N accepted")
	}
	overflowOff := []byte("<< /Type /ObjStm /N 1 /First 24 /Length 26 >>\nstream\n1 9223372036854775807 42\nendstream")
	if _, err := extractObjStmObjects(overflowOff, len(overflowOff), nil, overflowOff); err == nil {
		t.Fatal("overflow offset accepted")
	}
	// Indirect /Length 2 0 R must resolve from objs instead of matching direct "2".
	pdf := "%PDF-1.5\n"
	o1 := len(pdf)
	stmPayload := "3 0 42"
	pdf += fmt.Sprintf("1 0 obj\n<< /Type /ObjStm /N 1 /First 4 /Length 2 0 R >>\nstream\n%s\nendstream\nendobj\n", stmPayload)
	o2 := len(pdf)
	pdf += fmt.Sprintf("2 0 obj\n%d\nendobj\n", len(stmPayload))
	objs := map[objKey]int{{num: 1, gen: 0}: o1, {num: 2, gen: 0}: o2}
	body, err := readObjectBody([]byte(pdf), len(pdf), objKey{num: 1, gen: 0}, o1)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := extractObjStmObjects([]byte(pdf), len(pdf), objs, body)
	if err != nil || len(entries) != 1 || entries[0].num != 3 || string(entries[0].body) != "42" {
		t.Fatalf("indirect /Length ObjStm = %+v, err=%v", entries, err)
	}
}
