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
		"plain stream":              complete,
		"Flate stream":              write(with(4, flate(t, "BT ET", 0)), 0, 5),
		"no content":                write(with(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 10 10] >>"), 0, 5),
		"stream that quotes endobj": write(with(4, "<< /Length 22 >>\nstream\n(endobj endstream ) Tj\nendstream"), 0, 5),
		"title that quotes endobj":  write(append(healthy[:4:4], "<< /Title (stream endstream endobj) >>"), 0, 6),
		"indirect length":           write(append(with(4, "<< /Length 5 0 R >>\nstream\nBT ET\nendstream"), "5"), 0, 6),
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
		"not a PDF":                {[]byte("not a pdf"), "lacks header"},
		"no xref":                  {[]byte("%PDF-1.4\n%%EOF\n"), "lacks startxref"},
		"startxref of zero":        {[]byte("%PDF-1.4\nstartxref\n0\n%%EOF\n"), "startxref offset"},
		"end cut":                  {complete[:len(complete)-7], "lacks header or EOF"},
		"middle cut":               {slices.Concat(complete[:60], complete[70:]), "XRef stream header"},
		"xref offsets moved":       {write(healthy, 7, 5), "missing header"},
		"wrong size":               {write(healthy, 0, 9), "/Size does not match"},
		"huge subsection":          {bytes.Replace(complete, []byte("xref\n0 5"), []byte("xref\n0 9223372036854775807"), 1), "incomplete PDF xref"},
		"trailer without its end":  {bytes.Replace(complete, []byte("/Root 1 0 R >>"), []byte("/Root 1 0 R"), 1), "trailer dictionary"},
		"trailer without a start":  {bytes.Replace(complete, []byte("<< /Size"), []byte("/Size"), 1), "trailer dictionary"},
		"no page":                  {write(with(2, "<< /Type /Pages /Kids [] /Count 0 >>"), 0, 5), "invalid /Count"},
		"no kids":                  {write(with(2, "<< /Type /Pages /Kids [ ] /Count 1 >>"), 0, 5), "empty /Kids"},
		"wrong page count":         {write(with(2, "<< /Type /Pages /Kids [3 0 R] /Count 2 >>"), 0, 5), "/Count mismatch"},
		"no media box":             {write(with(3, "<< /Type /Page /Parent 2 0 R /Contents 4 0 R >>"), 0, 5), "/MediaBox"},
		"missing content":          {write(with(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 10 10] /Contents 9 0 R >>"), 0, 5), "/Contents missing"},
		"stream shorter":           {write(with(4, "<< /Length 500 >>\nstream\nBT ET\nendstream"), 0, 5), "does not match /Length"},
		"stream longer":            {write(with(4, "<< /Length 2 >>\nstream\nBT ET\nendstream"), 0, 5), "does not match /Length"},
		"stream without an end":    {write(with(4, "<< /Length 5 >>\nstream\nBT ET"), 0, 5), "missing endstream"},
		"damaged stream keyword":   {write(with(4, "<< /Length 5 >>\nstrexm\nBT ET\nendstream"), 0, 5), "holds a damaged stream"},
		"damaged stream options":   {write(with(4, "<< /Length 5 >x\nstream\nBT ET\nendstream"), 0, 5), "holds a damaged stream"},
		"two damaged keywords":     {write(with(4, "<< /Length 5 >x\nstream\nBT ET"), 0, 5), "holds a damaged stream"},
		"overlapping objects":      {overlapping(), "missing endobj"},
		"two objects at one place": {bytes.Replace(complete, []byte("xref\n0 5\n0000000000 65535 f \n0000000009"), []byte("xref\n0 5\n0000000000 65535 f \n0000000058"), 1), "overlap"},
		"unknown indirect length":  {write(with(4, "<< /Length 99 0 R >>\nstream\nBT ET\nendstream"), 0, 5), "/Length 99 not found"},
		"Flate stream not flate":   {write(with(4, "<< /Length 5 /Filter /FlateDecode >>\nstream\nabcde\nendstream"), 0, 5), "flate stream invalid"},
		"Flate stream cut":         {write(with(4, flate(t, "BT ET BT ET BT ET", 6)), 0, 5), "flate stream truncated"},
		"page image cut": {write(with(4, strings.Replace(flate(t, "BT ET BT ET", 6), " >>",
			" /DecodeParms << /Predictor 15 >> >>", 1)), 0, 5), "flate stream truncated"},
	})
}

// overlapping returns a PDF whose object 3 starts inside object 4, so one stream would count for both.
func overlapping() []byte {
	data := write(with(4, "3 0 obj\n<< /Length 5 >>\nstream\nBT ET\nendstream"), 0, 5)
	third := bytes.Index(data, []byte("3 0 obj"))
	nested := bytes.LastIndex(data, []byte("3 0 obj"))
	return bytes.Replace(data, fmt.Appendf(nil, "%010d", third), fmt.Appendf(nil, "%010d", nested), 1)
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

func TestQtPageTree(t *testing.T) {
	var doc, table bytes.Buffer
	doc.WriteString("%PDF-1.4\n")
	table.WriteString("xref\n0 5\n0000000000 65535 f \n")
	for i, body := range []string{"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Count 1/Kids 4 0 R>>", "<</Type/Page/MediaBox[0 0 100 100]/Parent 2 0 R>>", "[ 3 0 R]"} {
		fmt.Fprintf(&table, "%010d 00000 n \n", doc.Len())
		fmt.Fprintf(&doc, "%d 0 obj%s\nendobj\n", i+1, body)
	}
	fmt.Fprintf(&table, "trailer\n<</Root 1 0 R/Size 5>>\nstartxref\n%d\n%%%%EOF\n", doc.Len())
	doc.Write(table.Bytes())
	if err := Verify(doc.Bytes()); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(doc.String(), "/Size", "/Encrypt 7 0 R/Size", 1),
		strings.Replace(doc.String(), "[ 3 0 R]", "[ 3 0 X]", 1),
		strings.Replace(doc.String(), "startxref", "startxrefX", 1),
		strings.Replace(doc.String(), "[ 3 0 R]", "[ 8 0 R]", 1),
		strings.Replace(doc.String(), "/Kids 4", "/Kids 9", 1),
		strings.Replace(doc.String(), "0000000009", "0000000008", 1),
	} {
		if Verify([]byte(bad)) == nil {
			t.Fatal("damaged Qt page tree accepted")
		}
	}
}
