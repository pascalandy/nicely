package gifski

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "gifski convert", "out.gif", func(t *testing.T, output, action string) provider.Call {
		tool(t, save, moving(t, 4, 2, 0, 5))
		probe(t, action+says(`"width":4,"height":2`))
		return call(t, "convert", nil, put(t, t.TempDir()+"/in.mp4", []byte("video")), output)
	})
}
