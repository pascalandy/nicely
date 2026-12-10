package qpdf

import (
	"bytes"
	"testing"
)

func TestLiveFileNotFound(t *testing.T) {
	r := newLiveRun(t)
	r.fail(t, "QPDF_FILE_NOT_FOUND", 2, "inspect", "page-count", r.path("missing.pdf"))
}

func TestLiveInvalidPassword(t *testing.T) {
	r := newLiveRun(t)
	pdf, _ := r.lockedPDF(t, r.pdf(t))
	wrong := liveWriteFile(t, r.path("wrong-password"), []byte("incorrect\n"))
	r.fail(t, "QPDF_INVALID_PASSWORD", 2, "check", pdf, liveFlag("password-file", wrong))
}

func TestLiveInvalidPDF(t *testing.T) {
	r := newLiveRun(t)
	pdf := liveWriteFile(t, r.path("invalid.pdf"), []byte("this file has no PDF header"))
	r.fail(t, "QPDF_INVALID_PDF", 2, "inspect", "page-count", pdf)
	tricky := liveWriteFile(t, r.path("invalid password.pdf"), []byte("this file has no PDF header"))
	r.fail(t, "QPDF_INVALID_PDF", 2, "check", tricky)
	missingName := liveWriteFile(t, r.path("No such file or directory.pdf"), []byte("this file has no PDF header"))
	r.fail(t, "QPDF_INVALID_PDF", 2, "check", missingName)
}

func TestLiveAttachmentNotFound(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.attachedPDF(t, r.pdf(t), liveAttachmentID)
	r.fail(t, "QPDF_ATTACHMENT_NOT_FOUND", 2, "attachment", "export", pdf, r.path("absent.bin"), "--attachment-id=absent")
}

func TestLiveInvalidJSON(t *testing.T) {
	r := newLiveRun(t)
	bad := liveWriteFile(t, r.path("invalid.json"), []byte(`{"qpdf":[{"jsonversion":"not a number"},{}]}`))
	r.fail(t, "QPDF_INVALID_JSON", 2, "json", "create", bad, r.path("invalid.pdf"))
	malformed := liveWriteFile(t, r.path("malformed.json"), []byte(`{"a": garbage}`))
	r.fail(t, "QPDF_INVALID_JSON", 2, "json", "create", malformed, r.path("malformed.pdf"))
	trickyJSON := liveWriteFile(t, r.path("while recovering damaged file.json"), []byte(`{"a": garbage}`))
	r.fail(t, "QPDF_INVALID_JSON", 2, "json", "create", trickyJSON, r.path("tricky-json.pdf"))
	damaged := r.damagedXrefPDF(t, r.pdf(t))
	r.fail(t, "QPDF_INVALID_JSON", 2, "json", "update", damaged, r.path("updated.pdf"), liveFlag("json-file", malformed))
}

func TestLiveWeakCryptoRefused(t *testing.T) {
	r := newLiveRun(t)
	r.fail(t, "QPDF_WEAK_CRYPTO_REFUSED", 2, "encrypt", r.pdf(t), r.path("weak.pdf"), "--bits=40")
}

func TestLiveCheckFailed(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.path("empty.pdf")
	r.assertOutput(t, pdf, "rewrite", pdf, "--empty")
	r.fail(t, "QPDF_CHECK_FAILED", 1, "check", pdf)
}

func TestLiveWarning(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.damagedLinearPDF(t)
	type linearization struct {
		liveEnvelope
		Linearized bool
		Valid      *bool
	}
	got := liveDecode[linearization](t, r.qpdf(t, "inspect", "linearization", pdf))
	if !got.Linearized || got.Valid == nil || *got.Valid || len(got.Warnings) != 1 || got.Warnings[0].Code != "QPDF_WARNINGS" {
		t.Fatalf("expected one QPDF_WARNINGS on a damaged linearized PDF: %+v", got)
	}
	quiet := liveDecode[linearization](t, r.qpdf(t, "inspect", "linearization", pdf, "--warning-exit-0"))
	if !quiet.Linearized || quiet.Valid == nil || *quiet.Valid || len(quiet.Warnings) != 0 {
		t.Fatalf("expected invalid linearization with suppressed warnings: %+v", quiet)
	}
}

func TestLiveUsageInvalid(t *testing.T) {
	r := newLiveRun(t)
	r.fail(t, "USAGE_INVALID", 2, "page", "rotate", r.pdf(t), r.path("rotated.pdf"), "--spec=45:1")
}

func TestLivePrerequisiteMissing(t *testing.T) {
	r := newLiveRun(t)
	r.failWithPath(t, true, "PREREQ_MISSING", 78, "inspect", "page-count", r.pdf(t))
}

func TestLiveDoctorPrerequisiteMissing(t *testing.T) {
	r := newLiveRun(t)
	out, stderr, exit := r.invoke(t, true, "doctor", "qpdf")
	if exit != 78 || len(stderr) != 0 {
		t.Fatalf("doctor exited %d, want 78 with empty stderr: %s %s", exit, out, stderr)
	}
	got := liveDecode[liveEnvelope](t, out)
	if got.OK || len(got.Errors) != 0 || len(got.Checks) != 1 || got.Checks[0].Code != "PREREQ_MISSING" {
		t.Fatalf("expected one PREREQ_MISSING doctor check: %s", out)
	}
}

func TestLiveRecoveryWarningsBeforeTerminalErrors(t *testing.T) {
	r := newLiveRun(t)
	damaged := r.damagedXrefPDF(t, r.pdf(t))
	out := r.path("unused.pdf")
	r.fail(t, "USAGE_INVALID", 2, "page", "select", damaged, out, "--source", ".", "--range", "1-99")
	r.fail(t, "QPDF_ATTACHMENT_NOT_FOUND", 2, "attachment", "export", damaged, out, "--attachment-id=nope")
	r.fail(t, "QPDF_INVALID_PDF", 2, "check", damaged, "--suppress-recovery")
}

func TestLiveMissingRoot(t *testing.T) {
	r := newLiveRun(t)
	data := liveReadFile(t, r.pdf(t))
	damaged := bytes.Replace(data, []byte("\n1 0 obj\n"), []byte("\n0 0 obj\n"), 1)
	if bytes.Equal(damaged, data) {
		t.Fatal("fixture lacks object 1")
	}
	pdf := liveWriteFile(t, r.path("missing-root.pdf"), damaged)
	r.fail(t, "QPDF_INVALID_PDF", 2, "check", pdf, "--suppress-recovery")
}
