package gdal

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestLinkedGuard(t *testing.T) {
	providertest.LinkedOutput(t, Provider, "gdal raster slope", "out.tif", func(t *testing.T, dir string) provider.Call {
		tool(t, "")
		inputs(t)
		c := newCall(t, "raster slope", "map.tif out.tif", nil)
		c.Args[1] = dir + "/out.tif"
		return c
	})
}
