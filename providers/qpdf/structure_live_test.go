package qpdf

import (
	"bytes"
	"testing"
)

func TestLiveStructureControls(t *testing.T) {
	l := newLive(t)
	input := l.file("orphan.pdf", buildPDF([]string{
		"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << >> /Contents 4 0 R >>", pdfStream("q Q\n", ""), "(ncly-orphan-sentinel)",
	}))
	kept := l.from(input, "kept.pdf", "--qdf", "--preserve-unreferenced", "--no-original-object-ids")
	if !bytes.Contains(l.body(kept), []byte("ncly-orphan-sentinel")) || bytes.Contains(l.body(kept), []byte("Original object ID:")) {
		t.Fatal("QDF preservation or original-ID suppression failed")
	}
	dropped := l.from(input, "dropped.pdf", "--qdf")
	if bytes.Contains(l.body(dropped), []byte("ncly-orphan-sentinel")) || !bytes.Contains(l.body(dropped), []byte("Original object ID:")) {
		t.Fatal("QDF control does not distinguish requested changes")
	}
	old := l.file("old.pdf", bytes.Replace(smallPDF(pdfStream("q Q\n", ""), ""), []byte("%PDF-1.7"), []byte("%PDF-1.3"), 1))
	minimum := l.from(old, "minimum.pdf", "--min-version", "1.6")
	if !bytes.HasPrefix(l.body(minimum), []byte("%PDF-1.6")) {
		t.Fatal("minimum version was not raised")
	}
	forced := l.write("forced.pdf", "--force-version", "1.4")
	if !bytes.HasPrefix(l.body(forced), []byte("%PDF-1.4")) {
		t.Fatal("forced version was not lowered")
	}
	form := l.file("form.pdf", buildPDF([]string{
		"<< /Type /Catalog /Pages 2 0 R /AcroForm << /Fields [5 0 R] /NeedAppearances true /DA (/Helv 12 Tf 0 g) /DR << /Font << /Helv 6 0 R >> >> >> >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << >> /Contents 4 0 R /Annots [5 0 R] >>",
		pdfStream("q Q\n", ""),
		"<< /FT /Tx /T (fixture) /V (Hello) /Type /Annot /Subtype /Widget /Rect [10 10 90 30] /P 3 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}))
	appearances := l.from(form, "appearances.pdf", "--generate-appearances")
	if !bytes.Contains(l.body(appearances), []byte("/AP")) || bytes.Contains(l.body(form), []byte("/AP")) {
		t.Fatal("form appearance was not generated")
	}
	resources := l.file("resources.pdf", buildPDF([]string{
		"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << /XObject << /Unused 5 0 R >> >> /Contents 4 0 R >>", pdfStream("q Q\n", ""), pdfStream("q Q\n", "/Type /XObject /Subtype /Form /BBox [0 0 10 10] /Resources << >>"),
	}))
	resourcePages := l.jsonFile("resource-pages.json", []map[string]string{{"file": resources, "range": "1"}})
	clean := l.from(resources, "resources-clean.pdf", "--pages-file", resourcePages, "--remove-unreferenced-resources", "yes")
	preserved := l.from(resources, "resources-kept.pdf", "--pages-file", resourcePages, "--remove-unreferenced-resources", "no")
	if bytes.Contains(l.body(clean), []byte("/Unused")) || !bytes.Contains(l.body(preserved), []byte("/Unused")) {
		t.Fatal("resource pruning did not follow the requested policy")
	}
	objects := l.write("objects.pdf", "--object-streams", "generate")
	if !bytes.Contains(l.body(objects), []byte("/ObjStm")) {
		t.Fatal("object streams were not generated")
	}
	static := l.write("static.pdf", "--static-id")
	trailer := l.call(0, "qpdf", "pdf", "object", "--input", static, "--object", "trailer")
	if bytes.Count(trailer, []byte("31415926535897932384626433832795")) != 2 {
		t.Fatal("static document IDs were not written")
	}
}
