package qsv

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDiagnosticGuard(t *testing.T) {
	providertest.Diagnostic(t, Provider, "qsv sort", providertest.ToolError{Message: "Selector name x does not exist as a named header in", Want: contract.Verdict{Lead: "QSV_INVALID_REQUEST", Exit: 2}}, func(t *testing.T, message string) providertest.FileCase {
		dir := t.TempDir()
		fakeQSV(t, says("1", message))
		c := provider.Call{Path: "qsv sort", Args: []string{put(t, dir, "in.csv", "a\n1\n"), dir + "/out.csv"}, Printer: testPrinter(t)}
		return providertest.FileCase{Call: c, Protected: []string{dir}}
	})
}
