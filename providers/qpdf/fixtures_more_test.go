package qpdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"
)

// junkPDF returns a PDF without a cross-reference table, so qpdf repairs
// it. Its page holds an array of 100 numbers and an array with six
// syntax errors.
func junkPDF() []byte {
	numbers := make([]string, 100)
	for i := range numbers {
		numbers[i] = fmt.Sprint(i)
	}
	objects := []pdfObject{
		{1, "<< /Type /Catalog /Pages 2 0 R >>"},
		{2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>"},
		{3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << >> /Numbers 4 0 R /Junk 5 0 R >>"},
		{4, "[" + strings.Join(numbers, " ") + "]"},
		{5, "[ 1 ) 2 ) 3 ) 4 ) 5 ) 6 ) ]"},
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	for _, o := range objects {
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", o.num, o.body)
	}
	b.WriteString("trailer\n<< /Size 6 /Root 1 0 R >>\n%%EOF\n")
	return b.Bytes()
}

// filterObjects returns a one-page document whose content stream has 26
// flate filters, one more than the default limit of --max-filters.
func filterObjects() []pdfObject {
	data := []byte("BT /F1 12 Tf 72 720 Td (Filters) Tj ET")
	for range 26 {
		var b bytes.Buffer
		w := zlib.NewWriter(&b)
		_, _ = w.Write(data)
		_ = w.Close()
		data = b.Bytes()
	}
	filters := strings.TrimSpace(strings.Repeat("/FlateDecode ", 26))
	objects := textPages(1, "", "")
	objects[3] = pdfObject{11, stream("/Filter ["+filters+"]", string(data))}
	return objects
}

// unusedObjects returns a one-page document whose resources hold a font
// that its content never uses.
func unusedObjects() []pdfObject {
	return []pdfObject{
		{1, "<< /Type /Catalog /Pages 2 0 R >>"},
		{2, "<< /Type /Pages /Kids [10 0 R] /Count 1 >>"},
		{3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"},
		{4, "<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>"},
		{10, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R /Unused 4 0 R >> >> /Contents 11 0 R >>"},
		{11, stream("", "BT /F1 12 Tf 72 720 Td (One) Tj ET")},
	}
}

// crObjects returns a one-page document whose content stream ends its
// lines with a carriage return alone.
func crObjects() []pdfObject {
	objects := textPages(1, "", "")
	objects[3] = pdfObject{11, stream("", "BT\r/F1 24 Tf\r72 720 Td\r(Carriage) Tj\rET")}
	return objects
}

// signedObjects returns a one-page document with the restrictions of a
// signed file: /Perms with /DocMDP, and /SigFlags 3.
func signedObjects() []pdfObject {
	return []pdfObject{
		{1, "<< /Type /Catalog /Pages 2 0 R /Perms << /DocMDP 6 0 R >> /AcroForm << /Fields [7 0 R] /SigFlags 3 >> >>"},
		{2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>"},
		{3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << >> /Contents 4 0 R /Annots [7 0 R] >>"},
		{4, stream("", "BT /F1 12 Tf 72 720 Td (Signed) Tj ET")},
		{6, "<< /Type /Sig /Filter /Adobe.PPKLite /Contents <00> /Reference [<< /Type /SigRef /TransformMethod /DocMDP /TransformParams << /P 1 /V /1.2 >> >>] >>"},
		{7, "<< /Type /Annot /Subtype /Widget /FT /Sig /T (sig) /V 6 0 R /Rect [0 0 0 0] /P 3 0 R >>"},
	}
}

// wordsObjects returns a one-page document whose content holds 40 KB of
// text, so each flate level gives another size.
func wordsObjects() []pdfObject {
	var b strings.Builder
	for i := range 4000 {
		fmt.Fprintf(&b, "(w%d %d) Tj\n", i*7919%10007, i%97)
	}
	objects := textPages(1, "", "")
	objects[3] = pdfObject{11, stream("", "BT /F1 8 Tf 72 720 Td\n"+b.String()+"ET")}
	return objects
}

// badflateObjects returns a one-page document whose content stream claims
// flate compression for data that is not flate, so qpdf check finds an
// error in it.
func badflateObjects() []pdfObject {
	objects := textPages(1, "", "")
	objects[3] = pdfObject{11, stream("/Filter /FlateDecode", "not really flate data at all")}
	return objects
}
