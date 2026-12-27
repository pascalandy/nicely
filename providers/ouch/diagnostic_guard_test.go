package ouch

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDiagnosticGuard(t *testing.T) {
	providertest.Diagnostic(t, Provider, "ouch decompress", providertest.ToolError{Message: "archive header checksum mismatch", Want: contract.Verdict{Lead: "OUCH_INVALID_ARCHIVE", Exit: 2}}, func(t *testing.T, message string) providertest.FileCase {
		dir := inFolder(t, map[string]string{"a.zip": "text"})
		useFake(t, "fail:"+message)
		return providertest.FileCase{Call: newCall(t, "decompress out a.zip", map[string]string{}), Protected: []string{dir}}
	})
}
