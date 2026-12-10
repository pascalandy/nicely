package qpdf

import (
	"path/filepath"
	"testing"
)

// TestLiveModify proves each job that changes images, annotations, forms,
// metadata, or the structure tree.
func TestLiveModify(t *testing.T) {
	dir, f := liveDir(t)
	out := func(name string) string { return filepath.Join(dir, name) }
	optimize := func(name string, args ...string) []string {
		return append([]string{"images", "optimize", f["image.pdf"], "-o", out(name)}, args...)
	}
	// filter returns the first filter of the image /Im1 of name.
	filter := func(t *testing.T, name string) any {
		images, _ := at(exported(t, dir, out(name), "pages"), "pages", 0, "images").([]any)
		for _, img := range images {
			if at(img, "name") == "/Im1" {
				return at(img, "filter", 0)
			}
		}
		return nil
	}
	images := func(t *testing.T, name string) int {
		list, _ := at(ok(t, dir, "pages", "list", out(name), "--images").data, "pages", 0, "images").([]any)
		return len(list)
	}
	count := func(t *testing.T, got, want int) {
		t.Helper()
		if got != want {
			t.Fatalf("got %d images, want %d", got, want)
		}
	}
	ok(t, dir, "appearances", "generate", f["form.pdf"], "-o", out("drawn.pdf"))
	runWrites(t, dir, []writeCase{
		{id: "optimize-images", args: optimize("jpeg.pdf"), flags: []string{"--optimize-images"}, check: func(t *testing.T, r result) {
			equal(t, result{data: map[string]any{"f": filter(t, "jpeg.pdf")}}, "/DCTDecode", "f")
		}},
		{id: "oi-min-width", args: optimize("wide.pdf", "--min-width", "500"), flags: []string{"--optimize-images", "--oi-min-width"}, check: func(t *testing.T, r result) {
			equal(t, result{data: map[string]any{"f": filter(t, "wide.pdf")}}, "/FlateDecode", "f")
		}},
		{id: "oi-min-height", args: optimize("tall.pdf", "--min-height", "500"), flags: []string{"--optimize-images", "--oi-min-height"}, check: func(t *testing.T, r result) {
			equal(t, result{data: map[string]any{"f": filter(t, "tall.pdf")}}, "/FlateDecode", "f")
		}},
		{id: "oi-min-area", args: optimize("area.pdf", "--min-area", "50000"), flags: []string{"--optimize-images", "--oi-min-area"}, check: func(t *testing.T, r result) {
			equal(t, result{data: map[string]any{"f": filter(t, "area.pdf")}}, "/FlateDecode", "f")
		}},
		{id: "jpeg-quality", args: optimize("q10.pdf", "--jpeg-quality", "10"), flags: []string{"--optimize-images", "--jpeg-quality"}, check: func(t *testing.T, r result) {
			high := ok(t, dir, optimize("q95.pdf", "--jpeg-quality", "95")...)
			if r.data["bytes"].(float64) >= high.data["bytes"].(float64) {
				t.Fatalf("quality 10 gave %v bytes, and 95 gave %v, want fewer at 10", r.data["bytes"], high.data["bytes"])
			}
		}},
		{id: "keep-inline-images", args: optimize("inline.pdf", "--keep-inline"), flags: []string{"--optimize-images", "--keep-inline-images"}, check: func(t *testing.T, r result) {
			count(t, images(t, "inline.pdf"), 1)
			count(t, images(t, "jpeg.pdf"), 2)
		}},
		{id: "externalize-inline-images", args: []string{"images", "externalize", f["image.pdf"], "-o", out("external.pdf")}, flags: []string{"--externalize-inline-images"}, check: func(t *testing.T, r result) {
			count(t, images(t, "external.pdf"), 2)
		}},
		{id: "ii-min-bytes", args: []string{"images", "externalize", f["image.pdf"], "--min-bytes", "100000", "-o", out("small.pdf")}, flags: []string{"--externalize-inline-images", "--ii-min-bytes"}, check: func(t *testing.T, r result) {
			count(t, images(t, "small.pdf"), 1)
		}},
		{id: "generate-appearances", args: []string{"appearances", "generate", f["form.pdf"], "-o", out("appear.pdf")}, flags: []string{"--generate-appearances"}, check: func(t *testing.T, r result) {
			equal(t, result{data: exported(t, dir, out("appear.pdf"), "acroform")}, false, "acroform", "needappearances")
			equal(t, result{data: exported(t, dir, f["form.pdf"], "acroform")}, true, "acroform", "needappearances")
		}},
		{id: "flatten-annotations", args: []string{"annotations", "flatten", out("drawn.pdf"), "-o", out("flat.pdf")}, flags: []string{"--flatten-annotations"}, check: func(t *testing.T, r result) {
			has(t, object(t, dir, out("drawn.pdf"), page(t, dir, out("drawn.pdf"), 1)), "/Annots", true)
			has(t, object(t, dir, out("flat.pdf"), page(t, dir, out("flat.pdf"), 1)), "/Annots", false)
		}},
		{id: "remove-acroform", args: []string{"form", "remove", f["form.pdf"], "-o", out("noform.pdf")}, flags: []string{"--remove-acroform"}, check: func(t *testing.T, r result) {
			equal(t, result{data: exported(t, dir, out("noform.pdf"), "acroform")}, false, "acroform", "hasacroform")
		}},
		{id: "remove-info", args: []string{"metadata", "remove", f["plain.pdf"], "--info", "-o", out("noinfo.pdf")}, flags: []string{"--remove-info"}, check: func(t *testing.T, r result) {
			has(t, object(t, dir, f["plain.pdf"], "trailer"), "/Info", true)
			has(t, object(t, dir, out("noinfo.pdf"), "trailer"), "/Info", false)
			// qpdf 12.4.2 drops the XMP metadata too, as the intake records.
			has(t, object(t, dir, out("noinfo.pdf"), "1"), "/Metadata", false)
		}},
		{id: "remove-metadata", args: []string{"metadata", "remove", f["plain.pdf"], "--xmp", "-o", out("noxmp.pdf")}, flags: []string{"--remove-metadata"}, check: func(t *testing.T, r result) {
			has(t, object(t, dir, out("noxmp.pdf"), "1"), "/Metadata", false)
			has(t, object(t, dir, out("noxmp.pdf"), "trailer"), "/Info", true)
		}},
		{id: "remove-structure", args: []string{"structure", "remove", f["plain.pdf"], "-o", out("untagged.pdf")}, flags: []string{"--remove-structure"}, check: func(t *testing.T, r result) {
			has(t, object(t, dir, out("untagged.pdf"), "1"), "/StructTreeRoot", false)
		}},
	})
}
