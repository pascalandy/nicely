package client

import (
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Failure is a typed qpdf or preparation failure with one stable code.
type Failure struct {
	Code   contract.Code
	Detail string
}

func (f *Failure) Error() string { return f.Detail }

func problem(call provider.Call, code contract.Code, detail string) contract.Outcome {
	data := map[string]any{"Detail": detail}
	hint := "qpdf.failure_hint"
	switch code {
	case contract.ConfirmationRequired:
		hint = "qpdf.confirm_hint"
	case "QPDF_PASSWORD_REJECTED":
		hint = "qpdf.password_hint"
	case "QPDF_ATTACHMENT_MISSING":
		hint = "qpdf.attachment_hint"
	case "QPDF_WARNINGS":
		hint = "qpdf.warning_hint"
	}
	return contract.Outcome{Errors: []contract.Problem{{
		Code:    code,
		Message: call.Printer.T("qpdf.failure", data), Hint: call.Printer.T(hint),
	}}}
}

// Error patterns are confined to this table. Evidence: TestLiveFailures,
// TestLiveJSONSchemaFailure, and TestProtocol/schema-failed-zero-exit.
var errorPatterns = []struct {
	pattern  *regexp.Regexp
	code     contract.Code
	exitZero bool
}{
	{regexp.MustCompile(`invalid password`), "QPDF_PASSWORD_REJECTED", false},
	{regexp.MustCompile(`attachment .* not found`), "QPDF_ATTACHMENT_MISSING", false},
	{regexp.MustCompile(`(?m)^QPDFJob didn't create JSON that complies with its own rules\.$`), "QPDF_FAILED", true},
}

// mapped follows intake exits. Every unmapped exit becomes RUNTIME, never a pass-through.
func mapped(call provider.Call, end wrap.Ended) *contract.Outcome {
	code := contract.Runtime
	if end.Exit == 2 {
		code = "QPDF_FAILED"
	}
	if end.Exit == 3 {
		code = "QPDF_WARNINGS"
	}
	for _, row := range errorPatterns {
		if (end.Exit == 2 || (end.Exit == 0 && row.exitZero)) && row.pattern.Match(end.Stderr) {
			code = row.code
			break
		}
	}
	if end.Exit == 0 && code == contract.Runtime {
		return nil
	}
	detail := strings.TrimSpace(string(end.Stdout) + "\n" + string(end.Stderr))
	if detail == "" {
		detail = call.Printer.T("qpdf.tool_failed")
	}
	o := problem(call, code, detail)
	return &o
}

// redact removes supplied password values from diagnostics of failed calls.
func redact(raw []byte, args []string) []byte {
	text := string(raw)
	for _, arg := range args {
		for _, prefix := range []string{"--password=", "--user-password=", "--owner-password=", "--encryption-file-password=", "--password-file="} {
			value, ok := strings.CutPrefix(arg, prefix)
			if !ok {
				continue
			}
			if prefix == "--password-file=" {
				value, _ = passwordFile(value)
			}
			if value != "" {
				text = strings.ReplaceAll(text, value, "[redacted]")
			}
		}
	}
	return []byte(text)
}
