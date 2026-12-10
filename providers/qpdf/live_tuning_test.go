package qpdf

import (
	"bytes"
	"compress/zlib"
	"slices"
	"testing"
)

func TestLiveTuningPasswordFile(t *testing.T) {
	r := newLiveRun(t)
	pdf, encrypted := r.pdf(t), r.path("unicode.pdf")
	user := liveWriteFile(t, r.path("utf8-password"), []byte("é\n"))
	_, owner := r.passwords(t)
	r.write(t, "encrypt", pdf, encrypted, "--bits=256",
		liveFlag("user-password-file", user), liveFlag("owner-password-file", owner))
	latin := liveWriteFile(t, r.path("latin1-password"), []byte{0xe9, '\n'})
	liveEqual(t, r.pageCount(t, encrypted, liveFlag("password-file", latin), "--password-mode=auto"), 3)
	r.fail(t, "QPDF_INVALID_PASSWORD", 2, "check", encrypted, liveFlag("password-file", latin),
		"--password-mode=auto", "--suppress-password-recovery") // job: tuning-password-file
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
	pdf := r.pdf(t)
	damaged := r.damagedXrefPDF(t, pdf)
	liveAssertOneWarning(t, r.check(t, damaged))
	r.fail(t, "QPDF_INVALID_PDF", 2, "check", damaged, "--suppress-recovery")

	stream := r.path("xref-stream.pdf")
	r.write(t, "rewrite", pdf, stream, "--object-streams=generate")
	liveEqual(t, len(r.check(t, stream).Warnings), 0)
	r.fail(t, "QPDF_INVALID_PDF", 2, "check", stream, "--ignore-xref-streams")
	r.fail(t, "QPDF_INVALID_PDF", 2, "check", stream, "--ignore-xref-streams", "--suppress-recovery") // job: tuning-recovery-controls
}

func TestLiveTuningGlobalLimits(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	limits := []string{
		"--max-stream-filters=10", "--parser-max-container-size-damaged=5000",
		"--parser-max-errors=20", "--parser-max-nesting=100",
	}
	liveEqual(t, len(r.check(t, pdf, append(limits, "--parser-max-container-size=10000")...).Warnings), 0)
	liveAssertOneWarning(t, r.check(t, pdf, append(limits, "--parser-max-container-size=1")...)) // job: tuning-global-limits
}

func liveAssertOneWarning(t *testing.T, got liveCheck) {
	t.Helper()
	liveEqual(t, len(got.Warnings), 1)
	liveEqual(t, got.Warnings[0].Code, "QPDF_WARNINGS")
}

func TestLiveTuningGlobalNoDefaultLimits(t *testing.T) {
	r := newLiveRun(t)
	filters := make([]string, 26)
	data := []byte(liveDrawing)
	for i := range filters {
		filters[i] = "/FlateDecode"
		var compressed bytes.Buffer
		w := zlib.NewWriter(&compressed)
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		data = compressed.Bytes()
	}
	_, pdf := r.fixture(t, fields{"obj:6 0 R": liveStream(fields{"/Filter": filters}, data)})
	r.fail(t, "QPDF_CHECK_FAILED", 1, "check", pdf)
	liveEqual(t, len(r.check(t, pdf, "--no-default-limits").Warnings), 0) // job: tuning-global-no-default-limits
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
	pdf, out := r.damagedXrefPDF(t, r.pdf(t)), r.path("rewritten.pdf")
	type rewriteResponse struct {
		liveEnvelope
		Output   string
		Progress []string
	}
	control := liveDecode[rewriteResponse](t, r.qpdf(t, "rewrite", pdf, r.path("control.pdf")))
	liveEqual(t, len(control.Warnings), 1)
	liveEqual(t, control.Warnings[0].Code, "QPDF_WARNINGS")
	message := []byte(control.Warnings[0].Message)
	if !bytes.Contains(message, []byte("startxref")) && !bytes.Contains(message, []byte("file is damaged")) {
		t.Fatalf("rewrite warning lacks recovery detail: %s", message)
	}
	liveEqual(t, control.Warnings[0].Hint, "Run ncly qpdf check to inspect the reported warnings.")
	check := r.check(t, pdf)
	liveAssertOneWarning(t, check)
	liveEqual(t, check.Warnings[0].Hint, "Inspect the reported warnings and rewrite the PDF with ncly qpdf rewrite.")
	quiet := liveDecode[liveEnvelope](t, r.qpdf(t, "rewrite", pdf, r.path("quiet.pdf"), "--no-warn"))
	liveEqual(t, len(quiet.Warnings), 1)
	liveEqual(t, quiet.Warnings[0].Code, "QPDF_WARNINGS")
	liveEqual(t, quiet.Warnings[0].Message, "qpdf completed with warnings.")
	password, _ := r.passwords(t)
	redacted := liveDecode[liveEnvelope](t, r.qpdf(t, "rewrite", pdf, r.path("redacted.pdf"),
		liveFlag("password-file", password)))
	liveEqual(t, len(redacted.Warnings), 1)
	liveEqual(t, redacted.Warnings[0].Code, "QPDF_WARNINGS")
	liveEqual(t, redacted.Warnings[0].Message, quiet.Warnings[0].Message)
	response := liveDecode[rewriteResponse](t, r.qpdf(t, "rewrite", pdf, out, "--no-warn", "--warning-exit-0", "--progress", "--qpdf-verbose"))
	liveEqual(t, len(control.Progress), 0)
	if len(response.Warnings) != 0 || response.Output != out || r.pageCount(t, out) != 3 {
		t.Fatalf("expected a quiet rewrite of all three pages: %+v", response)
	}
	if !slices.Contains(response.Progress, "qpdf: "+out+": write progress: 0%") ||
		!slices.Contains(response.Progress, "qpdf: "+out+": write progress: 100%") { // job: tuning-diagnostics
		t.Fatalf("expected qpdf progress through 100%%: %q", response.Progress)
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

func (r liveRun) damagedXrefPDF(t *testing.T, pdf string) string {
	t.Helper()
	data := liveReadFile(t, pdf)
	key := []byte("startxref\n")
	offset := bytes.LastIndex(data, key)
	if offset < 0 {
		t.Fatal("fixture lacks startxref")
	}
	return liveWriteFile(t, r.path("damaged-xref.pdf"), data[:offset])
}

func TestLiveTuningStaticID(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	baseline := liveDocumentID(t, r, pdf)
	for _, name := range []string{"static-one.pdf", "static-two.pdf"} {
		out := r.path(name)
		r.write(t, "rewrite", pdf, out, "--static-id")
		got := liveDocumentID(t, r, out)
		liveEqual(t, got[0], baseline[0])
		liveEqual(t, got[1], any("b:31415926535897932384626433832795")) // job: tuning-static-id
	}
}

func liveDocumentID(t *testing.T, r liveRun, pdf string) []any {
	t.Helper()
	trailer := liveDict(t, liveObjects(t, r.document(t, pdf)), "trailer")
	ids := liveList(t, trailer["/ID"])
	liveEqual(t, len(ids), 2)
	return ids
}

func TestLiveTuningReportMemoryUsage(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	liveEqual(t, r.check(t, pdf).MaxMemoryUsage, int64(0))
	got := r.check(t, pdf, "--report-memory-usage")
	if got.MaxMemoryUsage <= 0 || len(got.Warnings) != 0 { // job: tuning-report-memory-usage
		t.Fatalf("expected peak memory usage without warnings: %+v", got)
	}
}
