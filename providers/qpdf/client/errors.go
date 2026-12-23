package client

import (
	"slices"
	"strings"
)

type exitMode uint8

const (
	modeNormal exitMode = iota
	modeCheck
	modeJSONSchema
	modeIsEncrypted
	modeRequiresPassword
)

const (
	openErrorPrefix   = "qpdf: open "
	renameErrorPrefix = "qpdf: rename "
)

var stderrPatterns = []struct {
	match     func(string) bool
	makeError func(string) error
	checkOnly bool
}{
	// intake.toml: missing-file experiment.
	{func(s string) bool { return strings.HasSuffix(s, ": No such file or directory") }, func(s string) error { return &FileNotFoundError{Reason: s} }, false},
	// intake.toml: wrong-password experiment.
	{func(s string) bool { return strings.HasSuffix(s, ": invalid password") }, func(s string) error { return &InvalidPasswordError{s} }, false},
	// intake.toml: damaged-file experiment.
	{func(s string) bool {
		return strings.HasSuffix(s, ": unable to find trailer dictionary while recovering damaged file")
	}, func(s string) error { return &InvalidPDFError{s} }, false},
	// intake.toml: damaged-no-pages.pdf experiment.
	{func(s string) bool { return strings.HasSuffix(s, " while recovering damaged file") }, func(s string) error { return &InvalidPDFError{s} }, false},
	// intake.toml: missing-root.pdf with --suppress-recovery.
	{func(s string) bool { return strings.HasSuffix(s, ": unable to find /Root dictionary") }, func(s string) error { return &InvalidPDFError{s} }, false},
	// intake.toml: damaged-xref.pdf with --suppress-recovery.
	{func(s string) bool { return strings.HasSuffix(s, ": can't find startxref") }, func(s string) error { return &InvalidPDFError{s} }, false},
	// intake.toml: xref-stream.pdf with --ignore-xref-streams.
	{func(s string) bool { return strings.HasSuffix(s, ": xref not found") }, func(s string) error { return &InvalidPDFError{s} }, false},
	// intake.toml: missing attachment experiment.
	{func(s string) bool {
		return strings.HasPrefix(s, "qpdf: attachment ") && strings.HasSuffix(s, " not found")
	}, func(s string) error { return &AttachmentNotFoundError{s} }, false},
	// intake.toml: weak crypto experiment.
	{func(s string) bool { return s == "qpdf: refusing to write a file with weak crypto" }, func(s string) error { return &WeakCryptoRefusedError{s} }, false},
	// intake.toml: numeric range experiment.
	{func(s string) bool { return strings.HasPrefix(s, "qpdf: parsing numeric range") }, stderrRange, false},
	// intake.toml: --rotate=+90:7 on good.pdf.
	{func(s string) bool {
		return !strings.HasPrefix(s, openErrorPrefix) && strings.HasSuffix(s, " out of range")
	}, stderrRange, false},
	// intake.toml: rotate experiment.
	{func(s string) bool { return strings.HasPrefix(s, "qpdf: invalid parameter") }, stderrUsage, false},
	// intake.toml: --not-a-qpdf-flag on blank.pdf.
	{func(s string) bool { return strings.HasPrefix(s, "qpdf: unrecognized argument") }, stderrUsage, false},
	// intake.toml: 256-bit encryption with an empty owner password.
	{func(s string) bool {
		return strings.HasPrefix(s, "qpdf: A PDF with a non-empty user password") &&
			strings.HasSuffix(s, "you must also give the --allow-insecure option before the -- that follows --encrypt.")
	}, insecureOwnerPassword, false},
	// intake.toml: invalid key length experiment.
	{func(s string) bool {
		return strings.HasPrefix(s, "qpdf: --") && strings.Contains(s, " must be given as ")
	}, stderrUsage, false},
	// intake.toml: identical input and output experiment.
	{func(s string) bool { return strings.HasPrefix(s, "qpdf: input file and output file are the same") }, stderrUsage, false},
	// intake.toml: empty PDF check experiment.
	{func(s string) bool { return s == "qpdf: errors detected" }, func(s string) error { return &CheckFailedError{s} }, true},
	// intake.toml: empty PDF check experiment.
	{func(s string) bool { return strings.HasPrefix(s, "ERROR:") }, func(s string) error { return &CheckFailedError{s} }, true},
	// intake.toml: --copy-encryption with --deterministic-id.
	{func(s string) bool {
		return s == "qpdf: the deterministic-id option is incompatible with encrypted output files"
	}, deterministicEncryption, false},
	// intake.toml: encrypted rewrite with --deterministic-id.
	{func(s string) bool {
		return strings.HasPrefix(s, "qpdf: QPDFWriter: unable to generated a deterministic ID because the file to be written is encrypted")
	}, deterministicEncryption, false},
	// intake.toml: --add-attachment with a duplicate key.
	{func(s string) bool {
		return !strings.HasPrefix(s, openErrorPrefix) &&
			strings.HasSuffix(s, "; use --replace to replace or --key to specify a different key") &&
			strings.Contains(s, " already has attachments with the following keys: ")
	}, func(s string) error {
		return &UsageError{Name: "attachment-id", Reason: s, HintKey: "attachment_exists"}
	}, false},
	// intake.toml: --set-page-labels with a page beyond the end.
	{func(s string) bool { return strings.HasPrefix(s, "qpdf: page label spec: ") }, func(s string) error {
		return &UsageError{Name: "spec", Reason: s, HintKey: "page_label_range"}
	}, false},
	// intake.toml: --copy-attachments-from with a duplicate key.
	{func(s string) bool {
		return !strings.HasPrefix(s, openErrorPrefix) && !strings.HasPrefix(s, renameErrorPrefix) &&
			strings.HasSuffix(s, ". Use --prefix with --copy-attachments-from or manually copy individual attachments.") &&
			strings.Contains(s, " already has attachments with keys that conflict with attachments from other files: ")
	}, func(s string) error {
		return &UsageError{Name: "prefix", Reason: s, HintKey: "attachment_copy_conflict"}
	}, false},
	// intake.toml: --set-page-labels with nonincreasing starts.
	{func(s string) bool { return s == "qpdf: page label specifications must be in order by first page" }, func(s string) error {
		return &UsageError{Name: "spec", Reason: s, HintKey: "page_label_order"}
	}, false},
	// intake.toml: --add-attachment with --mimetype=foo.
	{func(s string) bool { return s == "qpdf: mime type should be specified as type/subtype" }, func(s string) error {
		return &UsageError{Name: "mimetype", Reason: s, HintKey: "mimetype"}
	}, false},
}

func jsonInputError(jsonPath, pdfPath, line string) bool {
	// A longer PDF path can begin with the JSON path and a diagnostic delimiter.
	if len(pdfPath) > len(jsonPath) {
		suffix, pdf := strings.CutPrefix(line, "qpdf: "+pdfPath)
		if pdf && (strings.HasPrefix(suffix, ": ") || strings.HasPrefix(suffix, " (")) {
			return false
		}
	}
	detail, found := strings.CutPrefix(line, "qpdf: "+jsonPath+": ")
	if !found {
		return false
	}
	if detail == "errors found in JSON" {
		return true
	}
	offset, found := strings.CutPrefix(detail, "JSON: offset ")
	if !found {
		return false
	}
	digits := 0
	for digits < len(offset) && offset[digits] >= '0' && offset[digits] <= '9' {
		digits++
	}
	return digits > 0 && strings.HasPrefix(offset[digits:], ": ")
}

func deterministicEncryption(detail string) error {
	return &UsageError{Name: "deterministic-id", Reason: detail, HintKey: "deterministic_encryption"}
}

func insecureOwnerPassword(detail string) error {
	return &UsageError{Name: "owner-password-file", Reason: detail, HintKey: "insecure_owner"}
}

func stderrUsage(detail string) error {
	return &UsageError{Reason: detail, Outside: detail}
}

func stderrRange(detail string) error {
	// Keep the range error visible when the input path fills the message limit.
	if separator := strings.LastIndex(detail, ": "); separator >= 0 {
		detail = detail[separator+2:]
	}
	return &UsageError{Reason: detail, Outside: detail, HintKey: "page_range"}
}

func matchTerminalError(mode exitMode, raw rawResult, stderr string) error {
	if raw.exit == 0 {
		// intake.toml: JSON schema mismatch with exit 0.
		const schemaFailure = "QPDFJob didn't create JSON that complies with its own rules."
		if mode == modeJSONSchema && slices.Contains(textLines(stderr), schemaFailure) {
			return &InvalidJSONError{raw.errorDetail(schemaFailure)}
		}
		return nil
	}
	lines := textLines(stderr)
	if raw.jsonInputArg != "" {
		for _, line := range lines {
			// intake.toml: invalid JSON and malformed JSON syntax experiments.
			if jsonInputError(raw.jsonInputArg, raw.pdfInputArg, line) {
				return &InvalidJSONError{raw.errorDetail(line)}
			}
		}
	}
	for _, pattern := range stderrPatterns {
		if pattern.checkOnly && mode != modeCheck {
			continue
		}
		for _, line := range lines {
			if !terminalErrorLine(mode, line) || !pattern.match(line) {
				continue
			}
			return pattern.makeError(raw.errorDetail(line))
		}
	}
	return nil
}

func terminalErrorLine(mode exitMode, line string) bool {
	if strings.HasPrefix(line, "qpdf:") {
		return !warningLine(line)
	}
	_, check := strings.CutPrefix(line, "ERROR:")
	return mode == modeCheck && check
}

func warningLine(line string) bool {
	// intake.toml records both qpdf warning prefixes.
	return strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(line, "qpdf:")), "WARNING:")
}

func onlyWarnings(stderr string) bool {
	for line := range strings.SplitSeq(stderr, "\n") {
		if line = strings.TrimSpace(line); line != "" && !warningLine(line) {
			return false
		}
	}
	return true
}
