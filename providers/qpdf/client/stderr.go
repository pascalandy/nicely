package client

import (
	"regexp"

	"github.com/pascalandy/nicely/sdk/contract"
)

// lineKind is what one stderr line of qpdf tells the client.
type lineKind int

const (
	// lineOther is a line that no row matches, such as the help after a
	// usage error.
	lineOther lineKind = iota
	lineWarning
	lineFinding
	lineDetected
	lineIgnored
	lineUsage
	lineError
	lineMemory
)

// stderrLine is one row of the table of stderr lines. The first group of
// the pattern is the text that the answer keeps.
type stderrLine struct {
	pattern *regexp.Regexp
	kind    lineKind
	// code and id give the outcome of an error line. An error line with
	// no code gives USAGE_INVALID after a usage block, or RUNTIME.
	code contract.Code
	id   string
	// source is the intake fact, the experiment of intake.toml, or the
	// live test that shows the line.
	source string
}

// stderrLines is the one table where the provider reads the free text of
// qpdf. classify takes the first row that matches, so the general rows of
// warnings and errors come last.
var stderrLines = []stderrLine{
	{regexp.MustCompile(`^qpdf: (errors detected)$`), lineDetected, "", "", "experiment qpdf --check badflate.pdf, and the live test check-findings"},
	{regexp.MustCompile(`^(qpdf: operation succeeded with warnings.*)$`), lineIgnored, "", "", "experiment qpdf --check damaged.pdf"},
	{regexp.MustCompile(`^(qpdf: some configurable limits were exceeded.*)$`), lineIgnored, "", "", "experiment qpdf --global --parser-max-nesting=5 -- deep.pdf gn.pdf"},
	{regexp.MustCompile(`^(For help:)$`), lineUsage, "", "", "experiments of --rotate=45 and of a password after --bits"},
	{regexp.MustCompile(`^qpdf-max-memory-usage ([0-9]+)$`), lineMemory, "", "", "experiment qpdf --report-memory-usage plain.pdf mem.pdf"},
	{regexp.MustCompile(`^WARNING: (.*)$`), lineWarning, "", "", "experiment qpdf --check damaged.pdf"},
	{regexp.MustCompile(`^ERROR: (.*)$`), lineFinding, "", "", "experiment qpdf --check badflate.pdf, and the live test check-findings"},
	{regexp.MustCompile(`^qpdf: (.*: invalid password)$`), lineError, PasswordInvalid, "qpdf.error.password_invalid", "experiment qpdf --check --password=bad enc.pdf"},
	{regexp.MustCompile(`^qpdf: (open .*: .*)$`), lineError, OpenFailed, "qpdf.error.open_failed", "experiment qpdf --check missing.pdf"},
	{regexp.MustCompile(`^qpdf: (.*while recovering damaged file)$`), lineError, PDFUnreadable, "qpdf.error.pdf_unreadable", "experiment qpdf --check notpdf.pdf"},
	{regexp.MustCompile(`^qpdf: (.*unable to find /Root dictionary)$`), lineError, PDFUnreadable, "qpdf.error.pdf_unreadable", "experiment qpdf --suppress-recovery damaged.pdf, and the live tests suppress-recovery and ignore-xref-streams"},
	{regexp.MustCompile(`^qpdf: (.*(?:numeric range|invalid parameter to rotate).*)$`), lineError, RangeInvalid, "qpdf.error.range_invalid", "experiments of --range=9 and --rotate=45"},
	{regexp.MustCompile(`^qpdf: (attachment .* not found)$`), lineError, AttachmentMissing, "qpdf.error.attachment_missing", "experiment --show-attachment=nope"},
	{regexp.MustCompile(`^qpdf: (.*already has attachments with the following keys.*)$`), lineError, AttachmentExists, "qpdf.error.attachment_exists", "experiment of --add-attachment without --replace"},
	{regexp.MustCompile(`^qpdf: (.*already has attachments with keys that conflict.*)$`), lineError, AttachmentExists, "qpdf.error.attachment_conflict", "experiment qpdf att.pdf --copy-attachments-from att.pdf, and the live test of a key conflict"},
	{regexp.MustCompile(`^qpdf: (refusing to write a file with .*)$`), lineError, WeakCrypto, "qpdf.error.weak_crypto", "experiment qpdf plain.pdf --encrypt --bits=128"},
	{regexp.MustCompile(`^qpdf: (.*is insecure as it can be opened without a password.*)$`), lineError, InsecurePasswords, "qpdf.error.insecure_passwords", "experiment of --user-password=a --bits=256"},
	{regexp.MustCompile(`^qpdf: (.*page label specification.*)$`), lineError, LabelsInvalid, "qpdf.error.labels_invalid", "experiment of --set-page-labels 2:D"},
	{regexp.MustCompile(`^qpdf: (.* is not a valid PDF timestamp)$`), lineError, DateInvalid, "qpdf.error.date_invalid", "experiment of --creationdate=yesterday"},
	{regexp.MustCompile(`^qpdf: (.*: JSON: .*)$`), lineError, JSONInvalid, "qpdf.error.json_invalid", "experiment qpdf --json-input bad.json"},
	{regexp.MustCompile(`^qpdf: (.*)$`), lineError, "", "", "the topic exit-status of qpdf: exit 2 for errors"},
}

// classify returns the row of a stderr line, and the text that it keeps.
func classify(line string) (stderrLine, string) {
	for _, row := range stderrLines {
		if m := row.pattern.FindStringSubmatch(line); m != nil {
			return row, m[1]
		}
	}
	return stderrLine{kind: lineOther}, line
}
