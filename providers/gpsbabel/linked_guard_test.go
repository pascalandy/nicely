package gpsbabel

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestLinkedGuard(t *testing.T) {
	providertest.LinkedOutput(t, Provider, "gpsbabel convert", "out.gpx", func(t *testing.T, dir string) provider.Call {
		folder(t)
		fake(t, "1.10.0", "")
		c := call(t, "convert w.gpx out.gpx", nil)
		c.Args[1] = dir + "/out.gpx"
		return c
	})
}
