package zbar

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "zbar extract", "out.bin", func(t *testing.T, output, action string) provider.Call {
		fake(t, action+says(oneCode), "printf hello")
		return provider.Call{Path: "zbar extract", Args: []string{write(t, t.TempDir()+"/code.png", png), output}, Printer: testPrinter(t)}
	})
}
