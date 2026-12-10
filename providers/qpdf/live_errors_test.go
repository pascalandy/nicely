package qpdf

import (
	"bytes"
	"os"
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

func TestLivePermissionDeniedFilenameCollisions(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read mode 000 files")
	}
	r := newLiveRun(t)
	data := liveReadFile(t, r.pdf(t))
	for _, phrase := range []string{
		": JSON: offset 7: invalid keyword garbage",
		"refusing to write a file with weak crypto",
		"parsing numeric range",
		"out of range",
		"invalid parameter",
		"unrecognized argument",
		"must also give the --allow-insecure option",
		"must be given as",
		"input file and output file are the same",
		"qpdf: errors detected",
	} {
		t.Run(phrase, func(t *testing.T) {
			name := phrase + ".pdf"
			path := liveWriteFile(t, r.path(name), data)
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Chmod(path, 0o600); err != nil {
					t.Error(err)
				}
			})
			r.fail(t, "RUNTIME", 1, "check", "./"+name)
		})
	}
}

func TestLivePageRangeErrorDetail(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	args := []string{"page", "select", pdf, r.path("unused.pdf"), "--source", ".", "--range", "5"}
	problem := r.fail(t, "USAGE_INVALID", 2, args...)
	liveAssertFragment(t, problem.Message, "out of range")
	liveAssertFragment(t, problem.Hint, "ncly qpdf inspect page-count")

	password := liveWriteFile(t, r.path("range-password"), []byte("fixture-password\n"))
	redacted := r.fail(t, "USAGE_INVALID", 2, append(args, liveFlag("password-file", password))...)
	liveEqual(t, redacted.Message, "Invalid PDF arguments: qpdf reported an error")
	liveEqual(t, redacted.Hint, problem.Hint)
}

func TestLiveDuplicateAttachmentKey(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.attachedPDF(t, r.pdf(t), liveAttachmentID)
	file := liveWriteFile(t, r.path("replacement.bin"), []byte("replacement"))
	out := r.path("replaced.pdf")
	args := []string{"attachment", "add", pdf, out, liveFlag("file", file), liveFlag("attachment-id", liveAttachmentID)}
	problem := r.fail(t, "USAGE_INVALID", 2, args...)
	liveAssertFragment(t, problem.Hint, "--replace-existing with --force")
	liveAssertFragment(t, problem.Hint, "--attachment-id")
	r.assertOutput(t, out, append(args, "--replace-existing", "--force")...)
	extracted := r.path("extracted.bin")
	r.qpdf(t, "attachment", "export", out, extracted, liveFlag("attachment-id", liveAttachmentID))
	liveEqual(t, string(liveReadFile(t, extracted)), "replacement")
}

func TestLivePageLabelOutOfRange(t *testing.T) {
	r := newLiveRun(t)
	problem := r.fail(t, "USAGE_INVALID", 2, "page", "set-labels", r.pdf(t), r.path("unused.pdf"), "--spec=1:D", "--spec=5:D")
	liveAssertFragment(t, problem.Hint, "ncly qpdf inspect page-count")
	liveAssertFragment(t, problem.Hint, "--spec")
}

func liveAssertFragment(t *testing.T, text, fragment string) {
	t.Helper()
	if !bytes.Contains([]byte(text), []byte(fragment)) {
		t.Fatalf("expected %q in %q", fragment, text)
	}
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

func TestLiveCheckWithJSONOffsetInFilename(t *testing.T) {
	r := newLiveRun(t)
	name := "x: JSON: offset 7: y.pdf"
	liveWriteFile(t, r.path(name), r.badEncryptionFilter(t, r.pdf(t)))
	r.fail(t, "RUNTIME", 1, "check", "./"+name)
}

func TestLiveJSONCommandsWithPDFError(t *testing.T) {
	r := newLiveRun(t)
	clean, pdf := r.fixture(t, nil)
	name := "./x: JSON: offset 7: y.pdf"
	liveWriteFile(t, r.path(name), r.badEncryptionFilter(t, pdf))
	liveWriteFile(t, r.path("x"), liveReadFile(t, clean))
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"export", []string{"export", name}},
		{"schema", []string{"export", name, "--test-json-schema"}},
		{"write", []string{"write", name, "unused.json"}},
		{"update", []string{"update", name, "unused.pdf", liveFlag("json-file", clean)}},
		{"update-shared-path-prefix", []string{"update", name, "unused.pdf", "--json-file=./x"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r.fail(t, "RUNTIME", 1, append([]string{"json"}, tc.args...)...)
		})
	}
}

func TestLiveCheckWithUsagePrefixFilenames(t *testing.T) {
	r := newLiveRun(t)
	corrupted := r.badEncryptionFilter(t, r.pdf(t))
	for _, name := range []string{
		"parsing numeric range.pdf", "page label spec: a.pdf", "invalid parameter.pdf",
		"unrecognized argument.pdf", "input file and output file are the same.pdf",
	} {
		t.Run(name, func(t *testing.T) {
			liveWriteFile(t, r.path(name), corrupted)
			r.fail(t, "RUNTIME", 1, "check", name)
		})
	}
}

func (r liveRun) badEncryptionFilter(t *testing.T, pdf string) []byte {
	t.Helper()
	locked, _ := r.lockedPDF(t, pdf)
	data := liveReadFile(t, locked)
	corrupted := bytes.Replace(data, []byte("/Filter /Standard"), []byte("/Filter /Standarx"), 1)
	if bytes.Equal(data, corrupted) {
		t.Fatal("fixture lacks the Standard encryption filter")
	}
	return corrupted
}

func TestLiveDryRunPrerequisiteMissing(t *testing.T) {
	r := newLiveRun(t)
	input := liveWriteFile(t, r.path("clean.pdf"), liveReadFile(t, r.pdf(t)))
	output := r.path("out.pdf")
	problem := r.failWithPath(t, true, "PREREQ_MISSING", 78, "rewrite", input, output, "--dry-run")
	if problem.Hint == "" {
		t.Fatal("missing qpdf install hint")
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("dry-run output should be absent: %v", err)
	}
}
