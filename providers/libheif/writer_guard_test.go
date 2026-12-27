package libheif

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "libheif convert", "out.png", func(t *testing.T, output, action string) provider.Call {
		tool(t, action)
		return newCall(t, "convert", nil, writeFile(t, t.TempDir()+"/a.heic", "x"), output)
	})
}
