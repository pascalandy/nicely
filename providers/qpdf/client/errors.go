package client

import (
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// The own codes of the provider, which the manifest declares in this order.
const (
	PDFUnreadable     contract.Code = "QPDF_PDF_UNREADABLE"
	PasswordInvalid   contract.Code = "QPDF_PASSWORD_INVALID"
	OpenFailed        contract.Code = "QPDF_OPEN_FAILED"
	RangeInvalid      contract.Code = "QPDF_RANGE_INVALID"
	AttachmentMissing contract.Code = "QPDF_ATTACHMENT_NOT_FOUND"
	AttachmentExists  contract.Code = "QPDF_ATTACHMENT_EXISTS"
	WeakCrypto        contract.Code = "QPDF_WEAK_CRYPTO"
	InsecurePasswords contract.Code = "QPDF_INSECURE_PASSWORDS"
	LabelsInvalid     contract.Code = "QPDF_LABELS_INVALID"
	DateInvalid       contract.Code = "QPDF_DATE_INVALID"
	JSONInvalid       contract.Code = "QPDF_JSON_INVALID"
	Warning           contract.Code = "QPDF_WARNING"
	WarningsHidden    contract.Code = "QPDF_WARNINGS_HIDDEN"
)

// decode maps the end of a job. Exit 0 succeeds. Exit 3 succeeds with
// warnings, as the topic exit-status of qpdf says. Exit 2 gives the code of
// its first error line, or RUNTIME. A status job keeps exits 0, 2, and 3 as
// data, unless an exit 2 comes with an error line: this absorbs the gap
// exit-lies. A check job keeps an exit 2 that only reports its findings.
// Every other exit gives RUNTIME.
func decode(call provider.Call, job Job, e wrap.Ended) (Reply, *contract.Outcome) {
	reply := Reply{Exit: e.Exit, Stdout: e.Stdout, MemoryBytes: -1}
	var first *stderrLine
	var detail string
	detected, usageError := false, false
	for _, line := range strings.Split(strings.TrimSpace(string(e.Stderr)), "\n") {
		row, text := classify(line)
		switch row.kind {
		case lineWarning:
			reply.Warnings = append(reply.Warnings, warning(call.Printer, text))
			reply.WarningLines = append(reply.WarningLines, text)
		case lineFinding:
			reply.Findings = append(reply.Findings, text)
		case lineDetected:
			detected = true
		case lineUsage:
			usageError = true
		case lineMemory:
			reply.MemoryBytes, _ = strconv.ParseInt(text, 10, 64)
		case lineError:
			if first == nil {
				first, detail = &row, text
			}
			reply.Errors = append(reply.Errors, text)
		}
	}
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
	case e.Exit == 2 && job.Status && first == nil && !usageError:
		return reply, nil
	case e.Exit == 2 && job.Check && detected && first == nil:
		// A check that found errors ends with qpdf: errors detected, after
		// its ERROR: lines, as the live test check-findings shows.
		return reply, nil
	case e.Exit == 2 && first != nil:
		return reply, mapError(call, job, *first, detail, usageError)
	}
	failed := e.Failed()
	return reply, &failed
}

// mapError returns the outcome of the first error line of qpdf. A line
// without a code gives USAGE_INVALID after a usage block, or RUNTIME.
func mapError(call provider.Call, job Job, row stderrLine, detail string, usageError bool) *contract.Outcome {
	data := map[string]any{"Detail": detail, "Input": job.Input}
	switch {
	case row.code != "":
		return &contract.Outcome{Errors: []contract.Problem{{Code: row.code, Message: call.Printer.T(row.id, data), Hint: call.Printer.T(row.id+"_hint", data)}}}
	case usageError:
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
