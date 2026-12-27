package zbar

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDiagnosticGuard(t *testing.T) {
	providertest.Diagnostic(t, Provider, "zbar scan", providertest.ToolError{Message: "ERROR: Not enough image data (x)", Want: contract.Verdict{Lead: "ZBAR_INVALID_IMAGE", Exit: 2}}, func(t *testing.T, message string) providertest.FileCase {
		dir := t.TempDir()
		fake(t, "echo '"+message+"' >&2; exit 1", "")
		c := provider.Call{Path: "zbar scan", Args: []string{write(t, dir+"/code.png", png)}, Printer: testPrinter(t)}
		return providertest.FileCase{Call: c, Protected: []string{dir}}
	})
}
