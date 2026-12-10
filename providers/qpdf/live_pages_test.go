package qpdf

import (
	"bytes"
	"path/filepath"
	"slices"
	"testing"
)

func TestLivePageSelect(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("selected.pdf")
	r.write(t, "page select", pdf, out, r.sourceSpec(t, ".", "3,1", ""))
	liveWidthsEqual(t, r, out, 140, 100) // job: page-select
}

func TestLivePageSelectEmptyPassword(t *testing.T) {
	r := newLiveRun(t)
	pdf, password := r.lockedPDF(t, r.pdf(t))
	out := r.path("selected.pdf")
	r.assertOutput(t, out, "page", "select", out, "--empty", r.sourceSpec(t, pdf, "2", password))
	liveWidthsEqual(t, r, out, 120) // job: page-select-empty-password
}

func TestLivePageSelectOptions(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("collated.pdf")
	r.write(t, "page select", pdf, out, "--use-flag-syntax", "--collate=1",
		r.sourceSpec(t, ".", "1,2", ""), r.sourceSpec(t, pdf, "3,1", ""))
	liveWidthsEqual(t, r, out, 100, 140, 120, 100) // job: page-select-options
}

func TestLivePageSplit(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	got := liveDecode[struct{ Files []string }](t, r.qpdf(t, "page", "split", pdf, r.path("split.PDF"), "--pages-per-file=2"))
	want := []string{r.path("split-1-2.PDF"), r.path("split-3-3.PDF")}
	if !slices.Equal(got.Files, want) {
		t.Fatalf("split files = %v, want %v", got.Files, want)
	}
	liveWidthsEqual(t, r, got.Files[0], 100, 120) // job: page-split
	liveWidthsEqual(t, r, got.Files[1], 140)
}

func TestLivePageRotate(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("rotated.pdf")
	r.write(t, "page rotate", pdf, out, "--spec=+90:1", "--flatten-rotation")
	first := livePageDicts(t, r.document(t, out))[0]
	rotation, hasRotation := first["/Rotate"]
	box := liveList(t, first["/MediaBox"])
	if hasRotation || len(box) != 4 || box[2] != float64(200) || box[3] != float64(100) { // job: page-rotate
		t.Fatalf("rotation %v was not flattened into the page: %v", rotation, box)
	}
}

func TestLivePageOverlay(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("overlaid.pdf")
	r.write(t, "page overlay", pdf, out, liveFlag("stamp", pdf), "--from=1", "--to=2-3", "--repeat=1")
	liveAssertStamped(t, r, out) // job: page-overlay
}

func TestLivePageUnderlay(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("underlaid.pdf")
	r.write(t, "page underlay", pdf, out, liveFlag("stamp", pdf), "--from=1", "--to=2-3", "--repeat=1")
	liveAssertStamped(t, r, out) // job: page-underlay
}

func TestLivePageSetLabels(t *testing.T) {
	r := newLiveRun(t)
	out := r.labeledPDF(t, r.pdf(t))
	doc := r.document(t, out, "--section=pagelabels")
	labels := liveList(t, doc["pagelabels"])
	liveEqual(t, len(labels), 2)
	second := liveFields(t, labels[1])
	liveEqual(t, second["index"], any(float64(1)))
	label := liveFields(t, second["label"])
	liveEqual(t, label["/P"], any("u:Sec-")) // job: page-set-labels
}

func TestLivePageRemoveLabels(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.labeledPDF(t, r.pdf(t)), r.path("unlabeled.pdf")
	r.write(t, "page remove-labels", pdf, out, "--force")
	liveEqual(t, len(liveList(t, r.document(t, out, "--section=pagelabels")["pagelabels"])), 0) // job: page-remove-labels
}

func (r liveRun) labeledPDF(t *testing.T, pdf string) string {
	t.Helper()
	out := r.path("labeled.pdf")
	r.write(t, "page set-labels", pdf, out, "--spec=1:D", "--spec=2:r/1/Sec-")
	return out
}

func liveWidthsEqual(t *testing.T, r liveRun, pdf string, want ...int) {
	t.Helper()
	got := livePageWidths(t, r.document(t, pdf))
	if !slices.Equal(got, want) {
		t.Fatalf("%s page widths = %v, want %v", filepath.Base(pdf), got, want)
	}
}

func liveAssertStamped(t *testing.T, r liveRun, pdf string) {
	t.Helper()
	pages := r.inspectPages(t, pdf)
	liveEqual(t, len(pages), 3)
	liveEqual(t, len(pages[0].Contents), 2)
	for _, page := range pages[1:] {
		liveEqual(t, len(page.Contents), 1)
		content := r.inspectObject(t, pdf, liveObjectFlag(page.Contents[0]), "--stream-data=filtered")
		if !bytes.Contains(content, []byte(" Do")) {
			t.Fatalf("page %d does not draw the stamp: %q", page.Number, content)
		}
	}
}
