package ncdu

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "ncdu export", "out.json", func(t *testing.T, output, action string) provider.Call {
		fake(t, action+prints(plain))
		return provider.Call{Path: "ncdu export", Args: []string{t.TempDir(), output}, Printer: testPrinter(t)}
	})
}
