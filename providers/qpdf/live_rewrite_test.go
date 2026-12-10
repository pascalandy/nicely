package qpdf

import (
	"bytes"
	"testing"
)

func TestLiveRewriteCopy(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("copy.pdf")
	r.write(t, "rewrite", pdf, out)
	liveWidthsEqual(t, r, out, 100, 120, 140) // job: rewrite-copy
}

func TestLiveRewriteQDF(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("readable.pdf")
	r.write(t, "rewrite", pdf, out, "--qdf", "--normalize-content=y", "--newline-before-endstream", "--coalesce-contents")
	contents := r.inspectPages(t, out)[0].Contents
	liveEqual(t, len(contents), 1)
	data := liveReadFile(t, out)
	if !bytes.Contains(data, []byte("%QDF-1.0")) || !bytes.Contains(data, []byte("0 0 1 rg")) { // job: rewrite-qdf
		t.Fatal("QDF output does not contain the coalesced readable drawing")
	}
}

func TestLiveRewriteStreamsCompress(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("compressed.pdf")
	r.write(t, "rewrite", pdf, out, "--compress-streams=y", "--recompress-flate",
		"--decode-level=generalized", "--compression-level=9", "--object-streams=generate")
	entries := liveDecode[struct{ Entries []xrefEntry }](t, r.qpdf(t, "inspect", "xref", out)).Entries
	var compressed int
	for _, entry := range entries {
		if entry.Compressed {
			compressed++
		}
	}
	if compressed == 0 || r.pageCount(t, out) != 3 { // job: rewrite-streams-compress
		t.Fatal("expected a valid three-page PDF with objects stored in an object stream")
	}
}

func TestLiveRewriteStreamData(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("uncompressed.pdf")
	r.write(t, "rewrite", pdf, out, "--stream-data=uncompress", "--no-original-object-ids",
		"--preserve-unreferenced", "--remove-unreferenced-resources=yes", "--force")
	ref := r.firstContent(t, out)
	raw := r.inspectObject(t, out, liveObjectFlag(ref), "--stream-data=raw")
	liveEqual(t, string(raw), liveDrawing) // job: rewrite-stream-data
}

func TestLiveRewriteVersions(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("version.pdf")
	r.write(t, "rewrite", pdf, out, "--min-version=1.6", "--force-version=1.5")
	liveEqual(t, r.check(t, out).Version, "1.5") // job: rewrite-versions
}

func TestLiveRewriteReplaceInput(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	liveEqual(t, r.check(t, pdf).Version, "1.7")
	r.assertOutput(t, pdf, "rewrite", pdf, "--replace-input", "--force", "--force-version=1.6")
	liveEqual(t, r.check(t, pdf).Version, "1.6") // job: rewrite-replace-input
}

func TestLiveOptimizeImages(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("optimized.pdf")
	r.write(t, "optimize-images", pdf, out, "--jpeg-quality=80", "--keep-inline-images",
		"--oi-min-area=0", "--oi-min-height=0", "--oi-min-width=0", "--externalize-inline-images", "--ii-min-bytes=0")
	check := r.check(t, out)
	images := r.inspectPages(t, out, "--with-images")[0].Images
	if check.Version != "1.7" || len(images) != 1 || images[0].Width != 2 || images[0].Height != 2 { // job: optimize-images
		t.Fatalf("expected a valid PDF retaining its 2x2 image: %+v", images)
	}
}
