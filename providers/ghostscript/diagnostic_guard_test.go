package ghostscript

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDiagnosticGuard(t *testing.T) {
	providertest.Diagnostic(t, Provider, "ghostscript render-page", providertest.ToolError{Message: "   **** Error: Couldn't initialise file.\nRequested FirstPage is greater than the number of pages in the file: 0", Want: contract.Verdict{Lead: "GHOSTSCRIPT_INPUT_INVALID", Exit: 2}}, func(t *testing.T, message string) providertest.FileCase {
		dir := t.TempDir()
		installFakeGS(t, "echo \""+message+"\"; exit 1")
		c := provider.Call{Path: "ghostscript render-page", Args: []string{pdfInput(t, dir), dir + "/out.png"}, Flags: map[string]string{"page": "5"}, Printer: testPrinter(t)}
		return providertest.FileCase{Call: c, Protected: []string{dir}}
	})
}
