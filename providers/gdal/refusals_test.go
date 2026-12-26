package gdal

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/gdal/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func usage(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

func TestUsage(t *testing.T) {
	tool(t, "")
	dir := inputs(t)
	write1(t, "busy.gpkg", "ok\n")
	if err := os.Symlink("nowhere", "broken"); err != nil {
		t.Fatal(err)
	}
	write1(t, "busy.gpkg-wal", "later")
	const in = "map.tif x.tif"
	for name, tc := range map[string]struct {
		verb, args string
		flags      flags
		steps      []string
	}{
		"missing input":    {"raster convert", "none.tif x.tif", nil, nil},
		"missing parent":   {"raster convert", "none/../map.tif x.tif", nil, nil},
		"folder input":     {"raster convert", "frames x.tif", nil, nil},
		"virtual input":    {"raster convert", "/vsicurl/http://host/a.tif x.tif", nil, nil},
		"address input":    {"raster convert", "http://host/a.tif x.tif", nil, nil},
		"raster extension": {"raster convert", "map.tif x.vrt", nil, nil},
		"vector extension": {"vector convert", "map.gpkg x.shp", nil, nil},
		"any extension":    {"pipeline", "map.tif x", nil, []string{"slope"}},
		"cube extension":   {"mdim convert", "map.tif x.nc", nil, nil},
		"other extension":  {"raster edit", "map.tif x.png", nil, nil},
		"set extension":    {"dataset copy", "map.tif x.png", nil, nil},
		"same path":        {"raster convert", "map.tif ./map.tif", flags{"force": "true"}, nil},
		"same flag path":   {"raster blend", "map.tif old.tif", flags{"force": "true", "overlay": "old.tif"}, nil},
		"output folder":    {"raster convert", "map.tif none/x.tif", nil, nil},
		"crs":              {"raster reproject", in, flags{"output-crs": "@file"}, nil},
		"crs address":      {"raster reproject", in, flags{"output-crs": "http://host/crs"}, nil},
		"numbers":          {"raster clip", in, flags{"window": "1,2,x,4"}, nil},
		"number count":     {"raster clip", in, flags{"bbox": "1,2,3"}, nil},
		"text file":        {"vector filter", "map.gpkg x.gpkg", flags{"where": "@file"}, nil},
		"text path":        {"vector clip", "map.gpkg x.gpkg", flags{"geometry": "/vsicurl/x"}, nil},
		"sql change":       {"vector sql", "map.gpkg x.gpkg", flags{"sql": "DROP TABLE a"}, nil},
		"sql two":          {"vector sql", "map.gpkg x.gpkg", flags{"sql": "SELECT 1; DROP TABLE a"}, nil},
		"sql server":       {"vector sql", "map.gpkg x.gpkg", flags{"sql": "SELECT ogr_geocode('x')"}, nil},
		"flag file":        {"raster color-map", in, flags{"color-map": "none.txt"}, nil},
		"step command":     {"raster pipeline", in, nil, []string{"external touch"}},
		"step write":       {"raster pipeline", in, nil, []string{"slope", "write x"}},
		"step chain":       {"raster pipeline", in, nil, []string{"slope ! tee x"}},
		"step config":      {"raster pipeline", in, nil, []string{"slope --config A=B"}},
		"step virtual":     {"raster pipeline", in, nil, []string{"blend --overlay=/vsicurl/x"}},
		"step flag":        {"raster pipeline", in, nil, []string{"slope --invalid-flag=1"}},
		"step help":        {"raster pipeline", in, nil, []string{"slope --help"}},
		"step force":       {"raster pipeline", in, nil, []string{"slope --force"}},
		"step twice":       {"raster pipeline", in, nil, []string{"slope --unit=percent --unit=degree"}},
		"step switch":      {"raster pipeline", in, nil, []string{"slope --no-edges=yes"}},
		"step no value":    {"raster pipeline", in, nil, []string{"slope --unit"}},
		"step choice":      {"raster pipeline", in, nil, []string{"slope --unit=miles"}},
		"step number":      {"raster pipeline", in, nil, []string{"hillshade --azimuth=x"}},
		"step bare value":  {"raster pipeline", in, nil, []string{"slope percent"}},
		"step open quote":  {"raster pipeline", in, nil, []string{"select '1"}},
		"step last kind":   {"pipeline", in, nil, []string{"contour --interval=5"}},
		"step last raster": {"pipeline", "map.gpkg x.gpkg", nil, []string{"grid nearest"}},
		"step file":        {"raster pipeline", in, nil, []string{"blend none.tif"}},
		"step output":      {"raster pipeline", "map.tif old.tif", flags{"force": "true"}, []string{"blend --overlay=old.tif"}},
		"step sql":         {"vector pipeline", "map.gpkg x.gpkg", nil, []string{"sql 'SELECT ogr_geocode(1)'"}},
		"step wrong kind":  {"pipeline", "map.tif x.gpkg", nil, []string{"contour --interval=5", "hillshade"}},
		"step no overview": {"raster pipeline", in, nil, []string{"overview add --levels=2"}},
		"step lost points": {"raster pipeline", in, nil, []string{"edit --gcp 0,0,1,2"}},
		"step no method":   {"pipeline", "map.gpkg x.tif", nil, []string{"grid --zfield=n"}},
		"sync on a link":   {"vsi sync", "frames broken", flags{"recursive": "true"}, nil},
		"step limit":       {"vector pipeline", "map.gpkg x.gpkg", nil, []string{"limit --limit=2"}},
		"formula":          {"raster calc", "x.tif" + strings.Repeat(" map.tif", 27), nil, nil},
		"busy edit":        {"driver gpkg repack", "busy.gpkg x.gpkg", nil, nil},
		"busy move":        {"vsi move", "busy.gpkg x.gpkg", nil, nil},
		"busy rename":      {"dataset rename", "busy.gpkg x.gpkg", nil, nil},
		"sync on a file":   {"vsi sync", "frames map.tif", flags{"recursive": "true"}, nil},
		"index name":       {"driver parquet create-metadata-file", "x.parquet map.tif", nil, nil},
		"index far part":   {"driver parquet create-metadata-file", "frames/_metadata map.tif", nil, nil},
		"index twice":      {"driver parquet create-metadata-file", "_metadata map.tif ./map.tif", nil, nil},
		"step empty":       {"raster pipeline", in, nil, []string{""}},
		"index place":      {"driver rpftoc create", "frames A.TOC", nil, nil},
		"folder flag":      {"vsi copy", "frames x", nil, nil},
		"file flag":        {"vsi copy", "map.tif x.tif", flags{"recursive": "true"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			providertest.Refuses(t, Provider, newCall(t, tc.verb, tc.args, tc.flags, tc.steps...), usage(contract.UsageInvalid), dir)
		})
	}
}

func TestOccupied(t *testing.T) {
	tool(t, "")
	dir := inputs(t)
	providertest.Refuses(t, Provider, newCall(t, "raster convert", "map.tif old.tif", nil), usage(contract.ConfirmationRequired), dir)
	providertest.Refuses(t, Provider, newCall(t, "mdim convert", "map.tif old.zarr", nil), usage(client.CodeFolderExists), dir)
	providertest.Refuses(t, Provider, newCall(t, "raster tile", "map.tif old.tif", nil), usage(client.CodeFolderExists), dir)
}

// TestReason fails one call of gdal. The client reads the input again, so only a bad input is GDAL_DATASET_INVALID.
func TestReason(t *testing.T) {
	runtime := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	const slope = `[ "$2" = slope ] && `
	for text, want := range map[string]contract.Verdict{
		"echo 'ERROR 1: Read error at scanline 4' >&2; exit 1": usage(client.CodeDatasetInvalid),
		"exit 3": usage(client.CodeDatasetInvalid),
		slope + "echo 'ERROR 1: crs not found: EPSG:9' >&2 && exit 1":                    usage(client.CodeValueRefused),
		slope + "echo 'ERROR 1: something new' >&2 && exit 1":                            usage(client.CodeValueRefused),
		slope + "echo 'x: No space left on device.\nERROR 1: Write error' >&2 && exit 1": runtime,
		slope + "echo 'ERROR 1: odd' >&2 && echo new > \"$out\" && exit 0":               usage(client.CodeValueRefused),
		slope + "exit 3":                           runtime,
		slope + "exit 0":                           runtime,
		"echo '{\"size\":[4' ; exit 0":             runtime,
		"[ \"$2\" = info ] && exit 0":              runtime,
		"[ \"$2\" = info ] && echo '[]' && exit 0": runtime,
	} {
		t.Run(text, func(t *testing.T) {
			tool(t, text)
			dir := inputs(t)
			providertest.Refuses(t, Provider, newCall(t, "raster slope", "map.tif x.tif", nil), want, dir)
		})
	}
	tool(t, "")
	dir := inputs(t)
	providertest.Refuses(t, Provider, newCall(t, "raster slope", "bad.tif x.tif", nil), usage(client.CodeDatasetInvalid), dir)
	if v, data := run(t, newCall(t, "raster info", "bad.tif", nil)); v != usage(client.CodeDatasetInvalid) || data != nil {
		t.Errorf("%+v %v", v, data)
	}
}
