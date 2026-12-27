package qpdf

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func diagnosticCall(verb string) func(*testing.T, string) providertest.FileCase {
	return func(t *testing.T, message string) providertest.FileCase {
		bin, dir := t.TempDir(), t.TempDir()
		script := `#!/bin/sh
if [ "$1" = --version ]; then echo 'qpdf version 12.4.2'; exit 0; fi
printf '%s\n' '` + strings.ReplaceAll(message, "'", "'\\''") + `' >&2
exit 2
`
		if err := os.WriteFile(bin+"/qpdf", []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		writeSample(t, dir+"/in.pdf")
		return providertest.FileCase{Call: testCall(t, verb, dir+"/in.pdf"), Protected: []string{dir}}
	}
}

func TestDiagnosticGuard(t *testing.T) {
	providertest.Diagnostic(t, Provider, "qpdf check", providertest.ToolError{
		Message: "ERROR: file does not contain any pages",
		Want:    contract.Verdict{Lead: "QPDF_CHECK_FAILED", Exit: 1},
	}, diagnosticCall("check"))
	providertest.Diagnostic(t, Provider, "qpdf inspect encryption", providertest.ToolError{
		Message: "qpdf: sample.pdf: unable to find trailer dictionary while recovering damaged file",
		Want:    contract.Verdict{Lead: "QPDF_INVALID_PDF", Exit: 2},
	}, diagnosticCall("inspect encryption"))
}
