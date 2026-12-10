package qpdf

import (
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/providers/qpdf/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func (r *request) warning(lines []string) contract.Problem {
	p := r.call.Printer
	hint := "qpdf.warning.hint"
	if r.call.Path == "qpdf check" {
		hint = "qpdf.warning.check_hint"
	}
	message := p.T("qpdf.warning.reported")
	if detail := warningDetail(lines); detail != "" {
		message = p.T("qpdf.warning.detail", fields{"Detail": detail})
	}
	return contract.Problem{Code: client.WarnQPDFWarnings, Message: message, Hint: p.T(hint)}
}

func warningDetail(lines []string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, strings.Join(lines, "\n"))
}
