package client

import (
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// The own codes of the provider, which the manifest declares in this order.
const (
	PDFUnreadable      contract.Code = "QPDF_PDF_UNREADABLE"
	PasswordInvalid    contract.Code = "QPDF_PASSWORD_INVALID"
	OpenFailed         contract.Code = "QPDF_OPEN_FAILED"
	RangeInvalid       contract.Code = "QPDF_RANGE_INVALID"
	AttachmentMissing  contract.Code = "QPDF_ATTACHMENT_NOT_FOUND"
	AttachmentExists   contract.Code = "QPDF_ATTACHMENT_EXISTS"
	WeakCrypto         contract.Code = "QPDF_WEAK_CRYPTO"
	InsecurePasswords  contract.Code = "QPDF_INSECURE_PASSWORDS"
	LabelsInvalid      contract.Code = "QPDF_LABELS_INVALID"
	DateInvalid        contract.Code = "QPDF_DATE_INVALID"
	JSONInvalid        contract.Code = "QPDF_JSON_INVALID"
	Warning            contract.Code = "QPDF_WARNING"
	WarningsHidden     contract.Code = "QPDF_WARNINGS_HIDDEN"
	errorPrefix                      = "qpdf: "
	warningPrefix                    = "WARNING: "
	findingPrefix                    = "ERROR: "
	errorsDetected                   = "qpdf: errors detected"
	succeededWithIssue               = "qpdf: operation succeeded with warnings"
	limitsExceeded                   = "qpdf: some configurable limits were exceeded"
)

// stderrPattern maps one error line of qpdf to a code. The table is the one
// place where the provider reads the free text of qpdf.
type stderrPattern struct {
	pattern *regexp.Regexp
	code    contract.Code
	id      string
	// source is the intake fact or the experiment of intake.toml that
	// shows the line.
	source string
}

var patterns = []stderrPattern{
	{regexp.MustCompile(`: invalid password$`), PasswordInvalid, "qpdf.error.password_invalid", "experiment qpdf --check --password=bad enc.pdf"},
	{regexp.MustCompile(`^open .*: `), OpenFailed, "qpdf.error.open_failed", "experiment qpdf --check missing.pdf"},
	{regexp.MustCompile(`while recovering damaged file$|unable to find /Root dictionary$`), PDFUnreadable, "qpdf.error.pdf_unreadable", "experiment qpdf --check notpdf.pdf"},
	{regexp.MustCompile(`numeric range|invalid parameter to rotate`), RangeInvalid, "qpdf.error.range_invalid", "experiments of --range=9 and --rotate=45"},
	{regexp.MustCompile(`^attachment .* not found$`), AttachmentMissing, "qpdf.error.attachment_missing", "experiment --show-attachment=nope"},
	{regexp.MustCompile(`already has attachments with the following keys`), AttachmentExists, "qpdf.error.attachment_exists", "experiment of --add-attachment without --replace"},
	{regexp.MustCompile(`^refusing to write a file with `), WeakCrypto, "qpdf.error.weak_crypto", "experiment qpdf plain.pdf --encrypt --bits=128"},
	{regexp.MustCompile(`is insecure as it can be opened without a password`), InsecurePasswords, "qpdf.error.insecure_passwords", "experiment of --user-password=a --bits=256"},
	{regexp.MustCompile(`page label specification`), LabelsInvalid, "qpdf.error.labels_invalid", "experiment of --set-page-labels 2:D"},
	{regexp.MustCompile(`is not a valid PDF timestamp$`), DateInvalid, "qpdf.error.date_invalid", "experiment of --creationdate=yesterday"},
	{regexp.MustCompile(`: JSON: `), JSONInvalid, "qpdf.error.json_invalid", "experiment qpdf --json-input bad.json"},
}

// usageBlock starts the lines that qpdf adds after a usage error, as the
// experiments of --rotate=45 and of a password after --bits show.
const usageBlock = "For help:"

// decode maps the end of a job. Exit 0 succeeds. Exit 3 succeeds with
// warnings, as the topic exit-status of qpdf says. Exit 2 gives the code of
// its error line, or RUNTIME. A status job keeps exits 0, 2, and 3 as data,
// unless an exit 2 comes with an error line: this absorbs the gap
// exit-lies. A check job keeps an exit 2 that only reports its findings.
// Every other exit gives RUNTIME.
func decode(call provider.Call, job Job, e wrap.Ended) (Reply, *contract.Outcome) {
	lines := strings.Split(strings.TrimSpace(string(e.Stderr)), "\n")
	reply := Reply{Exit: e.Exit, Stdout: e.Stdout, Stderr: e.Stderr}
	detected := false
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, warningPrefix):
			reply.Warnings = append(reply.Warnings, warning(call.Printer, strings.TrimPrefix(line, warningPrefix)))
			reply.WarningLines = append(reply.WarningLines, strings.TrimPrefix(line, warningPrefix))
		case strings.HasPrefix(line, findingPrefix):
			reply.Findings = append(reply.Findings, strings.TrimPrefix(line, findingPrefix))
		case line == errorsDetected:
			detected = true
		case strings.HasPrefix(line, errorPrefix) && !strings.HasPrefix(line, succeededWithIssue) && !strings.HasPrefix(line, limitsExceeded):
			reply.Errors = append(reply.Errors, strings.TrimPrefix(line, errorPrefix))
		}
	}
	usageError := strings.Contains(string(e.Stderr), usageBlock)
	switch {
	case e.Exit == 0 && !usageError:
		return reply, nil
	case e.Exit == 3 && len(reply.Warnings) == 0 && !job.Status:
		// --no-warn keeps the warning lines away, and exit 3 still says
		// that qpdf warned, as the experiment of --no-warn shows.
		reply.Warnings = []contract.Problem{{Code: WarningsHidden, Message: call.Printer.T("qpdf.warning.hidden"), Hint: call.Printer.T("qpdf.warning.hint")}}
		return reply, nil
	case e.Exit == 3:
		return reply, nil
	case e.Exit == 2 && job.Status && len(reply.Errors) == 0 && !usageError:
		return reply, nil
	case e.Exit == 2 && job.Check && detected && len(reply.Errors) == 0:
		// A check that found errors ends with qpdf: errors detected, after
		// its ERROR: lines, as the experiment on badflate.pdf shows.
		return reply, nil
	case e.Exit == 2 && len(reply.Errors) > 0:
		return reply, mapError(call, job, reply.Errors[0], usageError)
	}
	failed := e.Failed()
	return reply, &failed
}

// mapError returns the outcome of the first error line of qpdf. A line that
// no pattern matches gives USAGE_INVALID after a usage block, or RUNTIME.
func mapError(call provider.Call, job Job, line string, usageError bool) *contract.Outcome {
	data := map[string]any{"Detail": line, "Input": job.Input}
	for _, p := range patterns {
		if p.pattern.MatchString(line) {
			return &contract.Outcome{Errors: []contract.Problem{{Code: p.code, Message: call.Printer.T(p.id, data), Hint: call.Printer.T(p.id+"_hint", data)}}}
		}
	}
	if usageError {
		return Usage(call, "qpdf.error.usage", data)
	}
	return &contract.Outcome{Errors: []contract.Problem{{Code: contract.Runtime, Message: call.Printer.T("qpdf.error.runtime", data), Hint: call.Printer.T("qpdf.error.runtime_hint", data)}}}
}

// warning returns the warning of one WARNING: line of qpdf.
func warning(p *i18n.Printer, text string) contract.Problem {
	return contract.Problem{Code: Warning, Message: p.T("qpdf.warning.line", map[string]any{"Detail": text}), Hint: p.T("qpdf.warning.hint")}
}

// Usage returns a USAGE_INVALID outcome with the message and hint of id,
// which the handlers answer too.
func Usage(call provider.Call, id string, data map[string]any) *contract.Outcome {
	return &contract.Outcome{Errors: []contract.Problem{{Code: contract.UsageInvalid, Message: call.Printer.T(id, data), Hint: call.Printer.T(id+"_hint", data)}}}
}

// Local returns the RUNTIME outcome of a local file operation that failed.
// Examples are a temporary file of the client and the publication of an output.
func Local(call provider.Call, err error) *contract.Outcome {
	data := map[string]any{"Detail": err.Error()}
	return &contract.Outcome{Errors: []contract.Problem{{Code: contract.Runtime, Message: call.Printer.T("qpdf.error.local", data), Hint: call.Printer.T("qpdf.error.local_hint", data)}}}
}
