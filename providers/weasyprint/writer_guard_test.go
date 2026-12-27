package weasyprint

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "weasyprint render", "out.pdf", func(t *testing.T, output, action string) provider.Call {
		tool(t, action)
		return newCall(t, nil, nil, writeFile(t, t.TempDir()+"/a.html", "<p>"), output)
	})
}
