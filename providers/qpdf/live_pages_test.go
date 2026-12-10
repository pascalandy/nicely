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
	r.write(t, "page select", pdf, out, "--source", ".", "--range", "3,1")
	liveWidthsEqual(t, r, out, 140, 100) // job: page-select
}

func TestLivePageSelectEmptyPassword(t *testing.T) {
	r := newLiveRun(t)
	pdf, password := r.lockedPDF(t, r.pdf(t))
	out := r.path("selected.pdf")
	r.assertOutput(t, out, "page", "select", out, "--empty", r.sourceSpec(t, pdf, "2", password))
	liveWidthsEqual(t, r, out, 120) // job: page-select-empty-password
}

func TestLivePageSelectNumericFilename(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	liveWriteFile(t, r.path("a.pdf"), liveReadFile(t, pdf))
	r.write(t, "page select", pdf, r.path("2"), "--source", ".", "--range", "1")
	r.assertOutput(t, "sel.pdf", "page", "select", "sel.pdf", "--empty", "--source", "a.pdf", "--source", "2")
	liveWidthsEqual(t, r, "sel.pdf", 100, 120, 140, 100)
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

func TestLivePageSplitRejectsInputCollision(t *testing.T) {
	r := newLiveRun(t)
	original := liveReadFile(t, r.pdf(t))
	input := liveWriteFile(t, r.path("doc-1.pdf"), original)
	r.fail(t, "USAGE_INVALID", 2, "page", "split", input, "doc.pdf", "--force")
	if !bytes.Equal(liveReadFile(t, input), original) {
		t.Fatal("split changed its input")
	}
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
	pdf, out := r.stampTarget(t), r.path("overlaid.pdf")
	r.write(t, "page overlay", pdf, out, liveFlag("stamp", pdf), "--from=1", "--to=2-3", "--repeat=1")
	liveAssertStamped(t, r, out, "/Fx0 Do", "/Fx1 Do") // job: page-overlay
}

func TestLivePageUnderlay(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.stampTarget(t), r.path("underlaid.pdf")
	r.write(t, "page underlay", pdf, out, liveFlag("stamp", pdf), "--from=1", "--to=2-3", "--repeat=1")
	liveAssertStamped(t, r, out, "/Fx1 Do", "/Fx0 Do") // job: page-underlay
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

func (r liveRun) stampTarget(t *testing.T) string {
	t.Helper()
	_, pdf := r.fixture(t, fields{
		"obj:4 0 R": liveObject(fields{
			"/Type": "/Page", "/Parent": "2 0 R", "/MediaBox": []int{0, 0, 120, 200}, "/Contents": "8 0 R",
		}),
		"obj:5 0 R": liveObject(fields{
			"/Type": "/Page", "/Parent": "2 0 R", "/MediaBox": []int{0, 0, 140, 200}, "/Contents": "8 0 R",
		}),
	})
	return pdf
}

func liveAssertStamped(t *testing.T, r liveRun, pdf, first, second string) {
	t.Helper()
	pages := r.inspectPages(t, pdf)
	liveEqual(t, len(pages), 3)
	liveEqual(t, len(pages[0].Contents), 2)
	for _, page := range pages[1:] {
		liveEqual(t, len(page.Contents), 1)
		content := r.inspectObject(t, pdf, liveObjectFlag(page.Contents[0]), "--stream-data=filtered")
		a := bytes.Index(content, []byte(first))
		b := bytes.Index(content, []byte(second))
		if a < 0 || b <= a {
			t.Fatalf("page %d did not draw %s before %s: %q", page.Number, first, second, content)
		}
	}
}

func TestLivePageSetLabelsRejectsNonincreasingStarts(t *testing.T) {
	r := newLiveRun(t)
	args := []string{"page", "set-labels", r.pdf(t), r.path("unused.pdf"), "--spec=1:D"}
	for _, specs := range [][]string{{"--spec=3:D", "--spec=2:D"}, {"--spec=1:r"}, {"--spec=r1:D", "--spec=r2:D"}} {
		problem := r.fail(t, "USAGE_INVALID", 2, append(args, specs...)...)
		liveAssertFragment(t, problem.Hint, "strictly increasing")
	}
}

func TestLivePageRotateRangeErrorDetail(t *testing.T) {
	r := newLiveRun(t)
	problem := r.fail(t, "USAGE_INVALID", 2, "page", "rotate", r.pdf(t), r.path("unused.pdf"), "--spec=+90:7")
	liveAssertFragment(t, problem.Message, "out of range")
	liveAssertFragment(t, problem.Hint, "ncly qpdf inspect page-count")
}

func TestLivePageSetLabelsWithDefaultStart(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	for _, tc := range []struct {
		spec  string
		style any
		text  any
	}{
		{"1:D//App-", "/D", "u:App-"},
		{"1://App-", nil, "u:App-"},
		{"1:D/", "/D", nil},
	} {
		t.Run(tc.spec, func(t *testing.T) {
			out := r.path("labels.pdf")
			r.write(t, "page set-labels", pdf, out, liveFlag("spec", tc.spec), "--force")
			labels := liveList(t, r.document(t, out, "--section=pagelabels")["pagelabels"])
			liveEqual(t, len(labels), 1)
			entry := liveFields(t, labels[0])
			liveEqual(t, entry["index"], any(float64(0)))
			label := liveFields(t, entry["label"])
			liveEqual(t, label["/S"], tc.style)
			liveEqual(t, label["/P"], tc.text)
			liveEqual(t, label["/St"], any(float64(1)))
		})
	}
	for _, spec := range []string{"1:D/0/App-", "1:D/abc/App-"} {
		r.fail(t, "USAGE_INVALID", 2, "page", "set-labels", pdf, r.path("unused.pdf"), liveFlag("spec", spec))
	}
}

func TestLivePageSplitRelativeOutput(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[struct{ Files []string }](t, r.qpdf(t, "page", "split", r.pdf(t), "out.pdf"))
	want := []string{"out-1.pdf", "out-2.pdf", "out-3.pdf"}
	if !slices.Equal(got.Files, want) {
		t.Fatalf("split files = %v, want %v", got.Files, want)
	}
	for _, file := range want {
		liveEqual(t, r.pageCount(t, file), 1)
	}
}
