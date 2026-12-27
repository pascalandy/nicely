package pdfcpu

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "pdfcpu optimize", "out.pdf", func(t *testing.T, output, action string) provider.Call {
		tool(t, action)
		return provider.Call{Path: "pdfcpu optimize", Args: []string{put(t, t.TempDir()+"/in.pdf", sample), output}, Printer: printer(t)}
	})
}
