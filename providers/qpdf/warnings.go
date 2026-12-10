package qpdf

import (
	"strings"
	"unicode"
	"unicode/utf8"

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
	const maxWarnings = 20
	more := len(lines) - maxWarnings
	lines = lines[:min(len(lines), maxWarnings)]
	if detail := warningDetail(lines); detail != "" {
		message = p.T("qpdf.warning.detail", fields{"Detail": detail})
	}
	if more > 0 {
		message += "\n" + p.N("qpdf.warning.more", more)
	}
	return contract.Problem{Code: client.WarnQPDFWarnings, Message: message, Hint: p.T(hint)}
}

func warningDetail(lines []string) string {
	const maxLineBytes = 4096
	var detail strings.Builder
	for i, line := range lines {
		if i > 0 {
			detail.WriteByte('\n')
		}
		line = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) && r != '\t' {
				return -1
			}
			return r
		}, line)
		if len(line) > maxLineBytes {
			end := maxLineBytes - len("…")
			for !utf8.RuneStart(line[end]) {
				end--
			}
			line = line[:end] + "…"
		}
		detail.WriteString(line)
	}
	return detail.String()
}
