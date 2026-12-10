package qpdf

import (
	"bytes"
	"testing"
)

func TestLiveFormFlattenAnnotations(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.formPDF(t, false)
	out := r.path("flattened.pdf")
	before := r.document(t, pdf)
	liveEqual(t, len(liveList(t, livePageDicts(t, before)[0]["/Annots"])), 1)
	r.write(t, "form flatten-annotations", pdf, out, "--mode=all")
	after := r.document(t, out)
	page := livePageDicts(t, after)[0]
	liveEqual(t, page["/Annots"], nil) // job: form-flatten-annotations
	resources := liveFields(t, page["/Resources"])
	if len(liveFields(t, resources["/XObject"])) < 2 {
		t.Fatal("appearance was not incorporated into the page resources")
	}
}

func TestLiveFormGenerateAppearances(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.formPDF(t, true)
	out := r.path("appearances.pdf")
	before := r.widgetAppearance(t, pdf)
	if !bytes.Contains(before, []byte("(Old value)")) {
		t.Fatalf("fixture lacks the stale appearance: %q", before)
	}
	r.write(t, "form generate-appearances", pdf, out)
	after := r.widgetAppearance(t, out)
	if !bytes.Contains(after, []byte("(New value)")) || bytes.Contains(after, []byte("(Old value)")) { // job: form-generate-appearances
		t.Fatalf("appearance was not regenerated: %q", after)
	}
}

func TestLiveFormRemove(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.formPDF(t, false)
	out := r.path("no-form.pdf")
	before := r.document(t, pdf)
	if liveCatalog(t, before)["/AcroForm"] == nil {
		t.Fatal("fixture lacks AcroForm")
	}
	r.write(t, "form remove", pdf, out, "--force")
	after := r.document(t, out)
	liveEqual(t, liveCatalog(t, after)["/AcroForm"], nil) // job: form-remove
	liveEqual(t, len(liveList(t, livePageDicts(t, after)[0]["/Annots"])), 1)
}

func TestLiveMetadataRemove(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.metadataPDF(t)
	out := r.path("no-metadata.pdf")
	before := r.document(t, pdf)
	if !liveHasMetadata(t, before) {
		t.Fatal("fixture lacks one or more of Info, XMP, and structure")
	}
	r.write(t, "metadata remove", pdf, out, "--info", "--xmp", "--structure", "--force")
	after := r.document(t, out)
	catalog := liveCatalog(t, after)
	trailer := liveDict(t, liveObjects(t, after), "trailer")
	if trailer["/Info"] != nil || catalog["/Metadata"] != nil || catalog["/StructTreeRoot"] != nil { // job: metadata-remove
		t.Fatalf("metadata remains in catalog or trailer: %v %v", catalog, trailer)
	}
}

func (r liveRun) formPDF(t *testing.T, needAppearances bool) string {
	t.Helper()
	page := fields{
		"/Type": "/Page", "/Parent": "2 0 R", "/MediaBox": []int{0, 0, 100, 200},
		"/Contents": []string{"6 0 R", "8 0 R"}, "/Resources": fields{"/XObject": fields{"/Im0": "7 0 R"}},
		"/Annots": []string{"10 0 R"},
	}
	fonts := fields{"/Font": fields{"/Helv": "12 0 R"}}
	form := fields{
		"/Fields": []string{"10 0 R"}, "/NeedAppearances": needAppearances,
		"/DA": "u:/Helv 10 Tf 0 g", "/DR": fonts,
	}
	widget := fields{
		"/Type": "/Annot", "/Subtype": "/Widget", "/FT": "/Tx", "/T": "u:Name", "/V": "u:New value",
		"/P": "3 0 R", "/F": 4, "/Rect": []int{5, 5, 85, 25}, "/AP": fields{"/N": "11 0 R"},
	}
	appearance := fields{"/Type": "/XObject", "/Subtype": "/Form", "/BBox": []int{0, 0, 80, 20}, "/Resources": fonts}
	_, pdf := r.fixture(t, fields{
		"obj:1 0 R":  liveObject(fields{"/Type": "/Catalog", "/Pages": "2 0 R", "/AcroForm": "9 0 R"}),
		"obj:3 0 R":  liveObject(page),
		"obj:9 0 R":  liveObject(form),
		"obj:10 0 R": liveObject(widget),
		"obj:11 0 R": liveStream(appearance, []byte("/Tx BMC\nBT /Helv 10 Tf 1 5 Td (Old value) Tj ET\nEMC\n")),
		"obj:12 0 R": liveObject(fields{"/Type": "/Font", "/Subtype": "/Type1", "/BaseFont": "/Helvetica"}),
	})
	return pdf
}

func (r liveRun) widgetAppearance(t *testing.T, pdf string) []byte {
	t.Helper()
	doc := r.document(t, pdf)
	objects := liveObjects(t, doc)
	page := livePageDicts(t, doc)[0]
	widget := livePDFObject(t, objects, liveList(t, page["/Annots"])[0])
	ref, ok := liveFields(t, widget["/AP"])["/N"].(string)
	if !ok {
		t.Fatal("widget has no normal appearance stream")
	}
	return r.inspectObject(t, pdf, liveFlag("object", liveRefArgument(t, ref)), "--stream-data=filtered")
}

func (r liveRun) metadataPDF(t *testing.T) string {
	t.Helper()
	_, pdf := r.fixture(t, fields{
		"obj:1 0 R": liveObject(fields{
			"/Type": "/Catalog", "/Pages": "2 0 R", "/Metadata": "10 0 R", "/StructTreeRoot": "11 0 R",
		}),
		"obj:9 0 R":  liveObject(fields{"/Title": "u:Private title"}),
		"obj:10 0 R": liveStream(fields{"/Type": "/Metadata", "/Subtype": "/XML"}, []byte("<x:xmpmeta xmlns:x=\"adobe:ns:meta/\"/>")),
		"obj:11 0 R": liveObject(fields{"/Type": "/StructTreeRoot", "/K": []int{}}),
		"trailer":    liveObject(fields{"/Root": "1 0 R", "/Info": "9 0 R"}),
	})
	return pdf
}

func liveCatalog(t *testing.T, doc fields) fields {
	t.Helper()
	objects := liveObjects(t, doc)
	trailer := liveDict(t, objects, "trailer")
	return livePDFObject(t, objects, trailer["/Root"])
}

func liveHasMetadata(t *testing.T, doc fields) bool {
	t.Helper()
	catalog := liveCatalog(t, doc)
	trailer := liveDict(t, liveObjects(t, doc), "trailer")
	return trailer["/Info"] != nil && catalog["/Metadata"] != nil && catalog["/StructTreeRoot"] != nil
}
