package mediainfo

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "mediainfo report", "out.txt", func(t *testing.T, output, action string) provider.Call {
		tool(t, action)
		return newCall(t, "report", nil, writeFile(t, t.TempDir()+"/a.avi", "x"), output)
	})
}
