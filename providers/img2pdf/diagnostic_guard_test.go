package img2pdf

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDiagnosticGuard(t *testing.T) {
	providertest.Diagnostic(t, Provider, "img2pdf convert", providertest.ToolError{Message: "error: Unsupported flipped rotation mode (2): use", Want: contract.Verdict{Lead: "IMG2PDF_IMAGE_INVALID", Exit: 2}}, func(t *testing.T, message string) providertest.FileCase {
		dir := t.TempDir()
		tool(t, "echo '"+message+"' >&2; exit 1")
		return providertest.FileCase{Call: newCall(t, "convert", nil, dir+"/out.pdf", data(t, "wide.png")), Protected: []string{dir}}
	})
}
