package sevenzip

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "sevenzip create", "out.7z", func(t *testing.T, output, action string) provider.Call {
		tool(t, action)
		return provider.Call{Path: "sevenzip create", Args: []string{output, put(t, t.TempDir()+"/a.txt", "hello")}, Printer: printer(t)}
	})
}
