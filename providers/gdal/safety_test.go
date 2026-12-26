package gdal

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/gdal/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestLateSet lets another program write into a second file of a set, and into a folder that a sync updates.
func TestLateSet(t *testing.T) {
	for _, tc := range []struct{ verb, args, file, was string }{
		{"dataset copy", "map.tif set.tif", "set.dbf", "old\n"}, {"dataset copy", "map.tif set.tif", "set.dbf", ""}, {"vsi sync", "frames there", "there/a.txt", "old\n"},
	} {
		tool(t, `case "$2" in copy) echo other > set.dbf; echo new > "${out%.tif}.dbf"; echo new > "$out"; exit 0;; sync) echo other > there/a.txt; echo new > "$out/a.txt"; exit 0;; esac`)
		inputs(t)
		if err := os.Mkdir("there", 0o700); err != nil {
			t.Fatal(err)
		}
		if tc.was != "" {
			write1(t, tc.file, tc.was)
		}
		f := flags{"force": "true"}
		if tc.verb == "vsi sync" {
			f["recursive"] = "true"
		}
		if v, _ := run(t, newCall(t, tc.verb, tc.args, f)); v != conflict || content(t, tc.file) != "other\n" {
			t.Errorf("%s with %q: %+v %q", tc.verb, tc.was, v, content(t, tc.file))
		}
	}
}

// TestLinkedFolder writes through a link and "..", which names another folder than the cleaned path.
func TestLinkedFolder(t *testing.T) {
	tool(t, "")
	dir := inputs(t)
	if err := os.MkdirAll("far/inner", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("far/inner", "link"); err != nil {
		t.Fatal(err)
	}
	write1(t, "far/in.tif", "ok\n")
	for _, tc := range []struct{ verb, output, file string }{{"raster tile", "tiles", "/a.png"}, {"raster slope", "s.tif", ""}} {
		call := newCall(t, tc.verb, "link/../in.tif link/../"+tc.output, flags{"dry-run": "true"})
		if v, _ := run(t, call); v.Exit != 0 || content(t, "far/"+tc.output+tc.file) != "none" {
			t.Errorf("%s dry run: %+v", tc.verb, v)
		}
		delete(call.Flags, "dry-run")
		v, data := run(t, call)
		if v.Exit != 0 || content(t, "far/"+tc.output+tc.file) != "new\n" {
			t.Fatalf("%s: %+v", tc.verb, v)
		}
		if got := data["outputs"].([]fields)[0]["path"]; got != "link/../"+tc.output+tc.file {
			t.Errorf("%s: path %v", tc.verb, got)
		}
		if _, err := os.Lstat(filepath.Join(dir, tc.output)); err == nil {
			t.Errorf("%s wrote beside the link", tc.verb)
		}
	}
}

func TestPermissions(t *testing.T) {
	tool(t, "")
	dir := inputs(t)
	defer syscall.Umask(syscall.Umask(0o077))
	for _, tc := range []struct{ verb, output, file string }{{"raster slope", "x.tif", "x.tif"}, {"raster tile", "tiles", "tiles/a.png"}} {
		if v, _ := run(t, newCall(t, tc.verb, "map.tif "+tc.output, nil)); v.Exit != 0 {
			t.Fatalf("%+v", v)
		}
		if info, err := os.Stat(tc.file); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", tc.file, info, err)
		}
	}
	if os.Geteuid() == 0 {
		return
	}
	if err := os.Mkdir("closed", 0o500); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, newCall(t, "raster slope", "map.tif closed/x.tif", nil), usage(contract.UsageInvalid), dir)
	providertest.Refuses(t, Provider, newCall(t, "raster tile", "map.tif closed/tiles", nil), usage(contract.UsageInvalid), dir)
}

// TestLoss checks that an answer says what the output or the call left out.
func TestLoss(t *testing.T) {
	tool(t, "")
	inputs(t)
	write1(t, "map.tif.aux.xml", "<PAMDataset><SRS>EPSG:4326</SRS></PAMDataset>")
	write1(t, "old.tif.aux.xml", "<PAMDataset><Metadata/></PAMDataset>")
	for _, tc := range []struct{ verb, args, want string }{
		{"raster info", "map.tif", "map.tif.aux.xml"},
		{"raster slope", "map.tif x.tif", "map.tif.aux.xml"},
		{"raster info", "old.tif", ""},
		{"raster slope", "old.tif x.png", "PNG and JPEG"},
		{"vector convert", "map.gpkg x.csv", "no CRS"},
		{"vector convert", "map.gpkg x.gpkg", ""},
	} {
		v, data := run(t, newCall(t, tc.verb, tc.args, nil))
		list, _ := data["messages"].([]string)
		if v.Exit != 0 || (tc.want == "") != (len(list) == 0) || tc.want != "" && !strings.Contains(list[0], tc.want) {
			t.Errorf("%s %s: %+v %q", tc.verb, tc.args, v, list)
		}
	}
	for _, flag := range []string{"limit", "fid"} {
		_, data := run(t, newCall(t, "vector info", "map.gpkg", flags{flag: "2"}))
		if list, _ := data["feature_list"].([]any); len(list) != 1 {
			t.Errorf("%s: %v", flag, data)
		}
	}
}

// TestOptionalParts covers the commands that need another package.
func TestOptionalParts(t *testing.T) {
	missing := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	const module = `[ "$3" = validate ] && echo "ERROR 1: Traceback" >&2 && echo "ModuleNotFoundError: No module named 'osgeo_utils'" >&2 && exit 1`
	const help = `case "$*" in *list-layers*--help) echo 'Usage: gdal driver pdf list-layers [OPTIONS] <INPUT>'; exit 0;; *create-metadata*--help) echo 'Usage: gdal driver parquet create-metadata-file [OPTIONS] <INPUT>'; exit 0;; esac; `
	// gdal knows neither the group nor the command without the plugin, and still ends with 0.
	const absent = `case "$*" in *--help) echo "ERROR 1: driver: Unknown command" >&2; echo "Usage: gdal driver <SUBCOMMAND> [OPTIONS]"; exit 0;; esac`
	for name, tc := range map[string]struct {
		verb, args, extra string
		want              contract.Verdict
		key               string
		value             any
	}{
		"cog module":   {"driver cog validate", "map.tif", module, missing, "", nil},
		"gpkg module":  {"driver gpkg validate", "map.gpkg", module, missing, "", nil},
		"pdf plugin":   {"driver pdf list-layers", "map.tif", absent, missing, "", nil},
		"parquet":      {"driver parquet create-metadata-file", "_metadata map.tif", absent, missing, "", nil},
		"cog valid":    {"driver cog validate", "map.tif", `[ "$3" = validate ] && echo "x is a valid cloud optimized GeoTIFF" && exit 0`, contract.Verdict{}, "valid", true},
		"cog problem":  {"driver cog validate", "map.tif", `[ "$3" = validate ] && printf 'The following warnings were found:\n - w\n\nx is NOT a valid cloud optimized GeoTIFF.\nThe following errors were found:\n - a\n - b\n' && exit 1`, contract.Verdict{}, "problem_count", 2},
		"cog cut":      {"driver cog validate", "bad.tif", `[ "$3" = validate ] && echo "x is a valid cloud optimized GeoTIFF" && exit 0`, usage(client.CodeDatasetInvalid), "", nil},
		"cog unknown":  {"driver cog validate", "map.tif", `[ "$3" = validate ] && exit 0`, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}, "", nil},
		"gpkg valid":   {"driver gpkg validate", "map.gpkg", `[ "$3" = validate ] && echo "Validation succeeded" && exit 0`, contract.Verdict{}, "valid", true},
		"gpkg problem": {"driver gpkg validate", "map.gpkg", `[ "$3" = validate ] && printf 'Req 2: Wrong\nReq 7: Failed\n\nValidation failed' && exit 1`, contract.Verdict{}, "problem_count", 2},
		"pdf layers":   {"driver pdf list-layers", "map.tif", help + `[ "$3" = list-layers ] && echo '["a","b"]' && exit 0`, contract.Verdict{}, "layer_count", 2},
		"pdf unknown":  {"driver pdf list-layers", "map.tif", help + `[ "$3" = list-layers ] && echo a && exit 0`, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}, "", nil},
		"index":        {"driver parquet create-metadata-file", "_metadata map.tif", help, contract.Verdict{}, "indexed_files", 1},
		"index loss":   {"driver parquet create-metadata-file", "_metadata map.tif map.gpkg", help, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}, "", nil},
	} {
		tool(t, tc.extra)
		inputs(t)
		if v, data := run(t, newCall(t, tc.verb, tc.args, nil)); v != tc.want || tc.key != "" && data[tc.key] != tc.value {
			t.Errorf("%s: %+v %v", name, v, data)
		}
		entries, err := os.ReadDir(".")
		if made := slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == "_metadata" }); err != nil || made != (name == "index") {
			t.Errorf("%s: _metadata %v %v", name, made, err)
		}
	}
}

// TestDamage covers damage that the first answer of gdal does not show.
func TestDamage(t *testing.T) {
	// The first call refuses, and the private copy of the input shows the cause.
	tool(t, `case "$2 $out" in "convert "*probe.zarr) echo "ERROR 1: chunk" >&2; exit 0;; "convert "*) echo "ERROR 1: odd" >&2; exit 0;; esac`)
	dir := inputs(t)
	providertest.Refuses(t, Provider, newCall(t, "mdim convert", "map.tif x.zarr", nil), usage(client.CodeDatasetInvalid), dir)
	tool(t, `[ "$3" = validate ] && echo "a.zip is a valid .zip file, but does not contain any SOZip-enabled files" && exit 0`)
	var whole bytes.Buffer
	z := zip.NewWriter(&whole)
	w, err := z.CreateHeader(&zip.FileHeader{Name: "a.txt", Method: zip.Store})
	if err == nil {
		_, err = w.Write([]byte("content"))
	}
	if err = errors.Join(err, z.Close()); err != nil {
		t.Fatal(err)
	}
	for data, want := range map[string]contract.Verdict{whole.String(): {}, strings.Replace(whole.String(), "content", "contend", 1): usage(client.CodeDatasetInvalid)} {
		write1(t, "a.zip", data)
		if v, _ := run(t, newCall(t, "vsi sozip validate", "a.zip", nil)); v != want {
			t.Errorf("%+v, want %+v", v, want)
		}
	}
}

// TestTextArray publishes a dataset with an array of texts, which has no statistics.
func TestTextArray(t *testing.T) {
	tool(t, `[ "$2" = info ] && echo "ERROR 6: Statistics can only be computed on non-complex numeric data type" >&2 && echo '{"type":"group","arrays":{}}' && exit 0`)
	inputs(t)
	if v, data := run(t, newCall(t, "mdim convert", "map.tif x.zarr", nil)); v.Exit != 0 || content(t, "x.zarr/a.png") != "new\n" {
		t.Errorf("%+v %v", v, data)
	}
}
