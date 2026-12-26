package gdal

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fake answers with one raster and one vector file. An output holds the word RESULT, and the word "bad" makes each read fail.
// It logs its arguments. EXTRA can act before the answer.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo 'GDAL 3.13.4 "Iowa City", released 2026/12/07'; exit 0; fi
[ "$GDAL_PAM_ENABLED$PROJ_NETWORK$GDAL_HTTP_PROXY" = NOOFF127.0.0.1:9 ] || exit 9
case "$GDAL_SKIP" in WMS,*GDALG) ;; *) exit 9;; esac
echo "$*" >> "$LOG"
in=; out=
for a; do case "$a" in --output=*|--destination=*) out=${a#*=};; --input=*|--source=*) in=${a#*=};; esac; done
EXTRA
if [ -f "$in" ]; then read -r word < "$in"; fi
if [ "$word" = bad ]; then echo "ERROR 4: '$in' not recognized as being in a supported file format." >&2; exit 1; fi
case "$1 $2" in
'raster info') echo '{"driverShortName":"GTiff","size":[4,3],"geoTransform":[1,2,0,3,0,-2],"bands":[{"type":"Byte","checksum":7,"computedMin":1,"computedMax":9}]}'; exit 0;;
'vector info') echo '{"driverShortName":"GPKG","layers":[{"name":"a","fields":[{"name":"n"}],"features":[{"properties":{"n":2},"geometry":{"type":"Point","coordinates":[5,6]}}]}]}'; exit 0;;
'dataset identify') printf '[{"name":"x","driver":"GTiff","file_list":["%s"]}]' "$ONLY"; exit 0;;
esac
case "$out" in '') ;; */tiles|*.zarr|*.gdb) /bin/mkdir "$out"; echo "$RESULT" > "$out/a.png";; *) echo "$RESULT" > "$out";; esac
exit 0
`

type flags = map[string]string

// tool puts the fake first, and gives the path of its log.
func tool(t *testing.T, extra string) string {
	t.Helper()
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	if err := os.WriteFile(filepath.Join(bin, "gdal"), []byte(strings.Replace(fake, "EXTRA", extra, 1)), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{"PATH": bin, "LOG": log, "RESULT": "new", "ONLY": "./map.tif", "GDAL_PAM_ENABLED": "YES", "PROJ_NETWORK": "ON"} {
		t.Setenv(name, value)
	}
	return log
}

func inputs(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	for name, data := range map[string]string{"map.tif": "ok\n", "bad.tif": "bad\n", "old.tif": "old\n", "map.gpkg": "ok\n", "points.csv": "ok\n"} {
		write1(t, name, data)
	}
	for _, name := range []string{"frames", "old.zarr"} {
		if err := os.Mkdir(name, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func write1(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func content(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		return "none"
	}
	return string(raw)
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// newCall splits the positional arguments at spaces.
func newCall(t *testing.T, verb, args string, f flags, steps ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if f == nil {
		f = flags{}
	}
	call := provider.Call{Path: "gdal " + verb, Args: strings.Fields(args), Flags: f, JSON: true, Printer: bundle.Printer("en")}
	if steps != nil {
		call.Lists = map[string][]string{"step": steps}
	}
	return call
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestText(t *testing.T) {
	tool(t, "")
	inputs(t)
	for _, tc := range []struct {
		call provider.Call
		want string
	}{
		{newCall(t, "raster hillshade", "map.tif x.tif", flags{"dry-run": "true"}), "Would write \"x.tif\": files 1, 4 B\nGTiff, 4 x 3 pixels, bands 1"},
		{newCall(t, "raster hillshade", "map.tif x.tif", nil), "Wrote \"x.tif\": files 1, 4 B\nGTiff, 4 x 3 pixels, bands 1"},
		{newCall(t, "vector info", "map.gpkg", nil), "\"map.gpkg\":\nGPKG, layers 1, features 1, fields 1"},
	} {
		var stdout bytes.Buffer
		tc.call.JSON, tc.call.Stdout = false, &stdout
		if v, _ := run(t, tc.call); v.Exit != 0 || strings.TrimSpace(stdout.String()) != tc.want {
			t.Errorf("%s: %+v %q", tc.call.Path, v, stdout.String())
		}
	}
}

// TestCall checks the words that reach gdal: a path is never an option, and each flag keeps its name there.
func TestCall(t *testing.T) {
	log := tool(t, "")
	inputs(t)
	write1(t, "-a.tif", "ok\n")
	for _, tc := range []struct {
		verb, args string
		flags      flags
		steps      []string
		want       string
	}{
		{"raster slope", "-a.tif x.tif", flags{"no-edges": "true", "unit": "percent"}, nil, "raster slope --no-edges --unit=percent --input=./-a.tif --output=@/out/x.tif --output-format=GTiff"},
		{"raster calc", "y.tif map.tif old.tif", nil, nil, "raster calc --input=A=./map.tif --input=B=./old.tif --output=@/out/y.tif --output-format=GTiff"},
		{"vector grid", "points.csv z.tif", flags{"method": "nearest"}, nil, "vector grid nearest --input=./points.csv --output=@/out/z.tif --output-format=GTiff"},
		{"raster pipeline", "map.tif p.tif", nil, []string{"slope --unit='percent'", "resize --size=2,2"}, "raster pipeline read --input=./map.tif ! slope --unit=percent ! resize --size=2,2 ! write --output=@/out/p.tif --output-format=GTiff"},
		{"vector filter", "map.gpkg f.gpkg", flags{"where": "false"}, nil, "vector filter --where=false --input=./map.gpkg --output=@/out/f.gpkg --output-format=GPKG"},
		{"vector rename-layer", "map.gpkg r.gpkg", flags{"output-layer": "true"}, nil, "vector rename-layer --output-layer=true --input=./map.gpkg --output=@/out/r.gpkg --output-format=GPKG"},
		{"raster slope", "map.tif s.tif", flags{"no-edges": "false"}, nil, "raster slope --input=./map.tif --output=@/out/s.tif --output-format=GTiff"},
		{"vector convert", "map.gpkg c.csv", nil, nil, "vector convert --input=./map.gpkg --output=@/out/c.csv --output-format=CSV --layer-creation-option=GEOMETRY=AS_WKT --layer-creation-option=GEOMETRY_NAME=WKT"},
		{"raster pipeline", "map.tif q.tif", nil, []string{"overview add --levels 2", "select 1", "blend old.tif --opacity=50"}, "raster pipeline read --input=./map.tif ! overview add --levels=2 ! select --band=1 ! blend --opacity=50 --overlay=./old.tif ! write --output=@/out/q.tif --output-format=GTiff"},
		{"pipeline", "map.gpkg g.tif", nil, []string{"limit 2", "select n", "grid nearest --zfield=n"}, "pipeline read --input=./map.gpkg ! limit 2 ! select --fields=n ! grid nearest --zfield=n ! write --output=@/out/g.tif --output-format=GTiff"},
		{"pipeline", "map.tif h.gpkg", nil, []string{"select 1", "contour --interval=5", "select a", `filter --where="k = 'a'"`}, "pipeline read --input=./map.tif ! select --band=1 ! contour --interval=5 ! select --fields=a ! filter --where=k = 'a' ! write --output=@/out/h.gpkg --output-format=GPKG"},
		{"pipeline", "map.gpkg j.gpkg", nil, []string{"select a"}, "pipeline read --input=./map.gpkg ! select --fields=a ! write --output=@/out/j.gpkg --output-format=GPKG"},
		{"raster pipeline", "map.tif n.tif", nil, []string{"neighbors --kernel equal --method max"}, "raster pipeline read --input=./map.tif ! neighbors --kernel=equal --method=max ! write --output=@/out/n.tif --output-format=GTiff"},
		{"raster edit", "map.tif e.tif", flags{"crs": "EPSG:4326"}, nil, "raster edit --crs=EPSG:4326 --dataset=@/out/e.tif"},
	} {
		if v, _ := run(t, newCall(t, tc.verb, tc.args, tc.flags, tc.steps...)); v.Exit != 0 {
			t.Errorf("%s: %+v", tc.verb, v)
		}
		if !strings.Contains(hide(content(t, log)), tc.want+"\n") {
			t.Errorf("%s: want %q in\n%s", tc.verb, tc.want, hide(content(t, log)))
		}
	}
	if got := content(t, "map.tif"); got != "ok\n" {
		t.Errorf("raster edit changed its input: %q", got)
	}
}

// hide replaces the private folder with @.
func hide(text string) string {
	for {
		start := strings.Index(text, "/ncly-gdal-")
		if start < 0 {
			return text
		}
		from := strings.LastIndex(text[:start], "=") + 1
		end := start + 1 + strings.Index(text[start+1:], "/")
		text = text[:from] + "@" + text[end:]
	}
}
