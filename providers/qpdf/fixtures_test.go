package qpdf

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pdfObject is one indirect object of a fixture: its number and its body.
type pdfObject struct {
	num  int
	body string
}

// stream returns the body of a stream object with its dictionary keys.
func stream(dict, data string) string {
	return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", dict, len(data), data)
}

// buildPDF writes a PDF with a correct cross-reference table. The trailer
// takes extra, such as an /Info reference. With broken, each offset of the
// table is wrong, so qpdf must recover the file.
func buildPDF(objects []pdfObject, root int, extra string, broken bool) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	size := 0
	offsets := map[int]int{}
	for _, o := range objects {
		offsets[o.num] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", o.num, o.body)
		size = max(size, o.num)
	}
	start := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", size+1)
	for n := 1; n <= size; n++ {
		offset, used := offsets[n]
		switch {
		case !used:
			b.WriteString("0000000000 65535 f \n")
		case broken:
			fmt.Fprintf(&b, "%010d 00000 n \n", offset+7)
		default:
			fmt.Fprintf(&b, "%010d 00000 n \n", offset)
		}
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root %d 0 R %s >>\nstartxref\n%d\n%%%%EOF\n", size+1, root, extra, start)
	return b.Bytes()
}

// textPages returns the objects of a document with n pages of text, from
// object 1, the catalog. catalog adds keys to the catalog, and page to each
// page. The objects after the pages start at 10+3n.
func textPages(n int, catalog, page string) []pdfObject {
	kids := make([]string, n)
	objects := []pdfObject{
		{1, "<< /Type /Catalog /Pages 2 0 R " + catalog + " >>"},
		{3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"},
	}
	for i := range n {
		pageNum, content := 10+2*i, 11+2*i
		kids[i] = fmt.Sprintf("%d 0 R", pageNum)
		objects = append(objects,
			pdfObject{pageNum, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R %s >>", content, page)},
			pdfObject{content, stream("", fmt.Sprintf("BT /F1 24 Tf 72 720 Td (Page %d) Tj ET", i+1))},
		)
	}
	objects = append(objects, pdfObject{2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), n)})
	return objects
}

// fixtures writes each fixture PDF of the live tests into dir, and returns
// their paths by name.
func fixtures(t *testing.T, dir string) map[string]string {
	t.Helper()
	info := "/Info 90 0 R"
	infoObj := pdfObject{90, "<< /Title (Fixture) /Author (Nicely) /Producer (fixture) >>"}
	meta := pdfObject{91, stream("/Type /Metadata /Subtype /XML", `<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?><x:xmpmeta xmlns:x="adobe:ns:meta/"></x:xmpmeta><?xpacket end="w"?>`)}
	tree := pdfObject{92, "<< /Type /StructTreeRoot /K [] >>"}
	all := map[string][]byte{
		"plain.pdf":    buildPDF(append(textPages(3, "/Metadata 91 0 R /StructTreeRoot 92 0 R /MarkInfo << /Marked true >>", ""), infoObj, meta, tree), 1, info, false),
		"other.pdf":    buildPDF(textPages(2, "", ""), 1, "", false),
		"damaged.pdf":  buildPDF(textPages(2, "", ""), 1, "", true),
		"rotated.pdf":  buildPDF(textPages(1, "", "/Rotate 90"), 1, "", false),
		"image.pdf":    buildPDF(imageObjects(), 1, "", false),
		"form.pdf":     buildPDF(formObjects(), 1, "", false),
		"deep.pdf":     buildPDF(deepObjects(), 1, "", false),
		"junk.pdf":     junkPDF(),
		"filters.pdf":  buildPDF(filterObjects(), 1, "", false),
		"unused.pdf":   buildPDF(unusedObjects(), 1, "", false),
		"cr.pdf":       buildPDF(crObjects(), 1, "", false),
		"signed.pdf":   buildPDF(signedObjects(), 1, "", false),
		"words.pdf":    buildPDF(wordsObjects(), 1, "", false),
		"badflate.pdf": buildPDF(badflateObjects(), 1, "", false),
		"notpdf.pdf":   []byte("This is not a PDF file.\n"),
		"note.txt":     []byte("An attached note.\n"),
	}
	paths := map[string]string{}
	for name, data := range all {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		paths[name] = path
	}
	return paths
}
