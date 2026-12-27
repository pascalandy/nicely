package gifsicle

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "gifsicle optimize", "out.gif", func(t *testing.T, output, action string) provider.Call {
		data := animation(t, 5, 1, 1)
		tool(t, action+save, data)
		return call(t, "optimize", nil, put(t, t.TempDir()+"/in.gif", data), output)
	})
}
