package qpdf

import (
	"fmt"
	"strings"
)

// imageObjects returns a one-page document with two images. The first is a
// 200 by 200 RGB gradient without compression. The second is an inline image
// of 32 by 32 pixels in ASCII hex. A gradient makes each JPEG quality give
// another size.
func imageObjects() []pdfObject {
	var b strings.Builder
	for y := range 200 {
		for x := range 200 {
			b.Write([]byte{byte(x), byte(y), byte((x*y + x) % 256)})
		}
	}
	pixels := b.String()
	inline := strings.Repeat("8040c0", 32*32)
	content := "q 200 0 0 200 72 400 cm /Im1 Do Q\nq 32 0 0 32 72 300 cm BI /W 32 /H 32 /CS /RGB /BPC 8 /F /AHx ID " + inline + "> EI Q"
	return []pdfObject{
		{1, "<< /Type /Catalog /Pages 2 0 R >>"},
		{2, "<< /Type /Pages /Kids [10 0 R] /Count 1 >>"},
		{10, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /XObject << /Im1 12 0 R >> >> /Contents 11 0 R >>"},
		{11, stream("", content)},
		{12, stream("/Type /XObject /Subtype /Image /Width 200 /Height 200 /ColorSpace /DeviceRGB /BitsPerComponent 8", pixels)},
	}
}

// formObjects returns a one-page document with a text field whose value has
// no appearance, and a square annotation with an appearance stream.
func formObjects() []pdfObject {
	return []pdfObject{
		{1, "<< /Type /Catalog /Pages 2 0 R /AcroForm << /Fields [20 0 R] /NeedAppearances true /DA (/Helv 12 Tf 0 g) /DR << /Font << /Helv 3 0 R >> >> >> >>"},
		{2, "<< /Type /Pages /Kids [10 0 R] /Count 1 >>"},
		{3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"},
		{10, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /Helv 3 0 R >> >> /Contents 11 0 R /Annots [20 0 R 21 0 R] >>"},
		{11, stream("", "BT /Helv 12 Tf 72 720 Td (Form) Tj ET")},
		{20, "<< /Type /Annot /Subtype /Widget /FT /Tx /T (name) /V (Ada) /Rect [72 600 272 624] /P 10 0 R /F 4 /DA (/Helv 12 Tf 0 g) >>"},
		{21, "<< /Type /Annot /Subtype /Square /Rect [300 600 400 700] /F 4 /C [1 0 0] /AP << /N 22 0 R >> >>"},
		{22, stream("/Type /XObject /Subtype /Form /BBox [0 0 100 100]", "1 0 0 RG 2 w 1 1 98 98 re S")},
	}
}

// deepObjects returns a two-page document whose first page holds an object
// nested 30 times, an array of 100 numbers, and a stream with 3 filters.
// Its second page has two content streams and a font that its content
// never uses. Object 40 is in no reference.
func deepObjects() []pdfObject {
	nested := strings.Repeat("[", 30) + strings.Repeat("]", 30)
	numbers := make([]string, 100)
	for i := range numbers {
		numbers[i] = fmt.Sprint(i)
	}
	data := "BT /F1 12 Tf 72 720 Td (Deep) Tj ET"
	filters := strings.TrimSpace(strings.Repeat("/AHx ", 3))
	encoded := data
	for range 3 {
		encoded = fmt.Sprintf("%X>", encoded)
	}
	return []pdfObject{
		{1, "<< /Type /Catalog /Pages 2 0 R >>"},
		{2, "<< /Type /Pages /Kids [10 0 R 13 0 R] /Count 2 >>"},
		{3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"},
		{4, "<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>"},
		{10, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents 11 0 R /Nested " + nested + " /Numbers 12 0 R >>"},
		{11, stream("/Filter ["+filters+"]", encoded)},
		{12, "[" + strings.Join(numbers, " ") + "]"},
		{13, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents [14 0 R 15 0 R] >>"},
		{14, stream("", "BT /F1 12 Tf 72 720 Td")},
		{15, stream("", "(Two) Tj ET")},
		{40, "(unreferenced)"},
	}
}
