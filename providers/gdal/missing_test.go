package gdal

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/gdal/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestMissingProgram runs every command without gdal.
func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := inputs(t)
	if err := os.Mkdir("old.gdb", 0o700); err != nil {
		t.Fatal(err)
	}
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	args := map[string]string{
		"driver gpkg repack": "map.gpkg x.gpkg", "driver openfilegdb repack": "old.gdb x.gdb", "driver rpftoc create": "frames frames/A.TOC", "mdim convert": "map.tif x.zarr", "mdim mosaic": "x.zarr map.tif",
		"driver gti create": "x.gpkg map.tif", "driver parquet create-metadata-file": "_metadata map.tif", "raster index": "x.gpkg map.tif", "vector index": "x.gpkg map.gpkg", "vector concat": "x.gpkg map.gpkg", "vsi sozip create": "x.zip map.tif",
		"raster calc": "x.tif map.tif", "raster mosaic": "x.tif map.tif", "raster stack": "x.tif map.tif", "raster create": "x.tif", "vector create": "x.gpkg",
		"raster update": "map.tif old.tif x.tif", "vector update": "map.gpkg map.gpkg x.gpkg", "raster compare": "map.tif old.tif", "vsi list": "frames",
	}
	for _, verb := range client.Readers() {
		if args[verb] == "" {
			args[verb] = "map.tif"
		}
		if v, _ := run(t, newCall(t, verb, args[verb], nil)); v != want {
			t.Errorf("%s: %+v", verb, v)
		}
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, verb := range client.Writers() {
		if args[verb] == "" {
			args[verb] = "map.tif x.tif"
			if c, _ := m.Command("gdal " + verb); c.Result.Schema != nil && !rasterOutput(verb) {
				args[verb] = "map.tif x.gpkg"
			}
		}
		providertest.Refuses(t, Provider, newCall(t, verb, args[verb], nil), want, dir)
	}
}

// rasterOutput asks the client, which refuses a raster extension for a vector output before it looks for gdal.
func rasterOutput(verb string) bool {
	_, err := client.Client{Manifest: manifest}.Write(context.Background(), provider.Call{}, client.Request{Verb: verb, Args: []string{"map.tif", "x.tif"}, DryRun: true})
	var invalid *client.InvalidError
	return !errors.As(err, &invalid)
}
