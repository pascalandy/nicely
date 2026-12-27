package atool

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDiagnosticGuard(t *testing.T) {
	providertest.Diagnostic(t, Provider, "atool extract-to", providertest.ToolError{Message: "xz: a.tar.xz: Unexpected end of input", Want: contract.Verdict{Lead: "ATOOL_INVALID_ARCHIVE", Exit: 2}}, func(t *testing.T, message string) providertest.FileCase {
		dir := inFolder(t, map[string]string{"a.zip": "text"})
		useFake(t, "fail:"+message)
		return providertest.FileCase{Call: newCall(t, "extract-to out a.zip", flags{}), Protected: []string{dir}}
	})
}
