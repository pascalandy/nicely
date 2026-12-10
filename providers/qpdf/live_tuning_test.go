package qpdf

import (
	"bytes"
	"testing"
)

func TestLiveTuningPasswordFile(t *testing.T) {
	r := newLiveRun(t)
	pdf, password := r.lockedPDF(t, r.pdf(t))
	got := r.pageCount(t, pdf, liveFlag("password-file", password), "--password-mode=bytes", "--suppress-password-recovery")
	liveEqual(t, got, 3) // job: tuning-password-file
}

func TestLiveTuningPasswordHex(t *testing.T) {
	r := newLiveRun(t)
	pdf, password := r.lockedPDF(t, r.pdf(t))
	key := r.encryptionKey(t, pdf, password)
	keyFile := liveWriteFile(t, r.path("hex-password"), []byte(key+"\n"))
	got := r.pageCount(t, pdf, liveFlag("password-file", keyFile), "--password-as-hex")
	liveEqual(t, got, 3) // job: tuning-password-hex
}

func TestLiveTuningRecoveryControls(t *testing.T) {
	r := newLiveRun(t)
	got := r.pageCount(t, r.pdf(t), "--ignore-xref-streams", "--suppress-recovery")
	liveEqual(t, got, 3) // job: tuning-recovery-controls
}

func TestLiveTuningGlobalLimits(t *testing.T) {
	r := newLiveRun(t)
	got := r.pageCount(t, r.pdf(t), "--max-stream-filters=10", "--parser-max-container-size=10000",
		"--parser-max-container-size-damaged=5000", "--parser-max-errors=20", "--parser-max-nesting=100")
	liveEqual(t, got, 3) // job: tuning-global-limits
}

func TestLiveTuningGlobalNoDefaultLimits(t *testing.T) {
	r := newLiveRun(t)
	got := r.pageCount(t, r.pdf(t), "--no-default-limits")
	liveEqual(t, got, 3) // job: tuning-global-no-default-limits
}

func TestLiveTuningFileHandles(t *testing.T) {
	r := newLiveRun(t)
	pdf, second := r.pdf(t), r.path("other.pdf")
	r.write(t, "rewrite", pdf, second)
	out := r.path("combined.pdf")
	r.write(t, "page select", pdf, out, "--keep-files-open=y", "--keep-files-open-threshold=1",
		r.sourceSpec(t, pdf, "1", ""), r.sourceSpec(t, second, "3", ""))
	liveWidthsEqual(t, r, out, 100, 140) // job: tuning-file-handles
}

func TestLiveTuningDeterministicID(t *testing.T) {
	r := newLiveRun(t)
	pdf, first, second := r.pdf(t), r.path("first.pdf"), r.path("second.pdf")
	r.write(t, "rewrite", pdf, first, "--deterministic-id")
	r.write(t, "rewrite", pdf, second, "--deterministic-id")
	firstTrailer := liveDict(t, liveObjects(t, r.document(t, first)), "trailer")
	secondTrailer := liveDict(t, liveObjects(t, r.document(t, second)), "trailer")
	a := liveList(t, firstTrailer["/ID"])
	b := liveList(t, secondTrailer["/ID"])
	liveEqual(t, len(a), 2)
	liveEqual(t, len(b), 2)
	liveEqual(t, a[1], b[1]) // job: tuning-deterministic-id
}

func TestLiveTuningDiagnostics(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.damagedXrefPDF(t), r.path("rewritten.pdf")
	control := liveDecode[liveEnvelope](t, r.qpdf(t, "rewrite", pdf, r.path("control.pdf")))
	liveEqual(t, len(control.Warnings), 1)
	liveEqual(t, control.Warnings[0].Code, "QPDF_WARNINGS")
	response := liveDecode[struct {
		liveEnvelope
		Output string
	}](t, r.qpdf(t, "rewrite", pdf, out, "--no-warn", "--warning-exit-0", "--progress", "--qpdf-verbose"))
	if len(response.Warnings) != 0 || response.Output != out || r.pageCount(t, out) != 3 { // job: tuning-diagnostics
		t.Fatalf("expected a quiet rewrite of all three pages: %+v", response)
	}
}

func (r liveRun) damagedLinearPDF(t *testing.T) string {
	t.Helper()
	linear := r.linearPDF(t)
	data := liveReadFile(t, linear)
	damaged := bytes.Replace(data, []byte("/N 3 "), []byte("/N 4 "), 1)
	if bytes.Equal(damaged, data) {
		t.Fatal("fixture lacks a linearization dictionary with three pages")
	}
	return liveWriteFile(t, r.path("damaged-linear.pdf"), damaged)
}

func (r liveRun) damagedXrefPDF(t *testing.T) string {
	t.Helper()
	data := liveReadFile(t, r.pdf(t))
	key := []byte("startxref\n")
	offset := bytes.LastIndex(data, key)
	if offset < 0 {
		t.Fatal("fixture lacks startxref")
	}
	value := data[offset+len(key):]
	size := bytes.IndexByte(value, '\n')
	if size <= 0 {
		t.Fatal("fixture lacks a startxref offset")
	}
	copy(value[:size], bytes.Repeat([]byte("0"), size))
	return liveWriteFile(t, r.path("damaged-xref.pdf"), data)
}
