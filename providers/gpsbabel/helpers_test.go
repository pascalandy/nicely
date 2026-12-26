package gpsbabel

import (
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

const (
	head   = `<?xml version="1.0"?><gpx version="1.1">`
	points = `<wpt lat="45" lon="-73"><ele>5</ele><name>a</name></wpt><wpt lat="46" lon="-73"><name>b</name></wpt>`
	track  = `<trk><trkseg><trkpt lat="45" lon="-73"/><trkpt lat="46" lon="-73"/><trkpt lat="47" lon="-73"/></trkseg></trk>`
)

func gpx(body string) string { return head + body + "</gpx>\n" }

// The fake copies its last -f file to each -F file, and saves its calls in the file seen.
// A test sets a body that runs for a call that writes the real output, whose path is in $out.
const fakeHead = `#!/bin/sh
case "$1" in
-V) echo; echo 'GPSBabel Version VERSION'; exit 0;;
-^3) /bin/cat 'BIN/formats'; exit 0;;
-%1) /bin/cat 'BIN/filters'; exit 0;;
esac
printf '%s|' "$@" >> 'BIN/seen'; echo "env $QT_FORCE_STDERR_LOGGING $TZ" >> 'BIN/seen'
step= in= out= kind=
while [ $# -gt 0 ]; do case "$1" in -f) in=$2; shift;; -F) out=$2; shift;; -o) kind=$2; shift;; -x) step=$2; shift;; esac; shift; done
if /usr/bin/grep -q FAIL "$in" 2>/dev/null; then echo "gpx: Read error" >&2; exit 1; fi
`

const formats = "file\trwrwrw\tgpx\tgpx\tGPX XML\tgpx\n\thttps://example.com\noption\tgpx\tsnlen\tLength\tinteger\t32\t1\t64\t\turl\n" +
	"file\trw----\tcsv\t\tComma separated values\txcsv\n\nfile\t-w----\thtml\thtml\tHTML Output\thtml\noption\thtml\tlogs\tLogs\tboolean\t\t\t\turl\n" +
	"file\trwrwrw\tshape\tshp\tShapefile\tshape\nfile\trwrw--\tnmea\t\tNMEA\tnmea\noption\tnmea\tpause\tWait\tinteger\t\t\t\turl\n" +
	"file\trw----\texif\tjpg\tPhoto\texif\nserial\trwrwrw\tgarmin\t\tReceiver\tgarmin\noption\tgarmin\terase_t\tErase\tboolean\t\t\t\turl\ninternal\trw----\txcsv\t\tStyle\txcsv\n"

const filterList = "swap\tSwap\turl\nradius\tRadius\turl\noption\tradius\tlat\tLatitude\tfloat\t\t\t\turl\noption\tradius\tlon\tLongitude\tfloat\t\t\t\turl\noption\tradius\tdistance\tDistance\tstring\t\t\t\turl\n" +
	"polygon\tPolygon\turl\noption\tpolygon\tfile\tFile\tfile\t\t\t\turl\noption\tpolygon\texclude\tExclude\tboolean\t\t\t\turl\n"

func fake(t *testing.T, version, body string) string {
	t.Helper()
	bin := t.TempDir()
	script := strings.NewReplacer("BIN", bin, "VERSION", version).Replace(fakeHead) + body +
		"\ncase \"$out\" in '') ;; *) /bin/cat \"$in\" > \"$out\";; esac\n"
	write(t, filepath.Join(bin, "formats"), formats)
	write(t, filepath.Join(bin, "filters"), filterList)
	if err := os.WriteFile(filepath.Join(bin, "gpsbabel"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return filepath.Join(bin, "seen")
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// photo has an end mark inside its first segment, as a thumbnail has.
const (
	photoHead = "\xff\xd8\xff\xe1\x00\x06ab\xff\xd9\xff\xdb\x00\x04qt\xff\xc0\x00\x04sf"
	photo     = photoHead + "\xff\xda\x00\x02pic\xff\x00\xff\xd0ture\xff\xd9"
)

// shp makes a shapefile of some records of 20 bytes, whose header declares some bytes more.
func shp(records, more int) string {
	data := make([]byte, 100)
	binary.BigEndian.PutUint32(data, 9994)
	binary.BigEndian.PutUint32(data[24:], uint32((100+28*records+more)/2))
	for i := range records {
		data = binary.BigEndian.AppendUint32(data, uint32(i+1))
		data = append(binary.BigEndian.AppendUint32(data, 10), make([]byte, 20)...)
	}
	return string(data)
}

// dbf makes a table that declares some records of 5 bytes, and holds some.
func dbf(declared, held int) string {
	data := make([]byte, 33+5*held)
	binary.LittleEndian.PutUint32(data[4:], uint32(declared))
	binary.LittleEndian.PutUint16(data[8:], 33)
	binary.LittleEndian.PutUint16(data[10:], 5)
	return string(data)
}

// folder makes the inputs of the tests, and works in their folder.
func folder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("TMPDIR", t.TempDir())
	for name, content := range map[string]string{
		"w.gpx": gpx(points), "t.gpx": gpx(track), "empty.gpx": gpx(""), "bad.gpx": "FAIL", "zero.gpx": gpx(`<wpt lat="0" lon="0"/>`), "kept.gpx": "kept",
		"square.txt": "1 1\n1 2\n2 2\n1 1\n", "open.txt": "1 1\n1 2\n2 2\n", "p.jpg": photo, "cut.jpg": photo[:len(photo)-2], "short.jpg": photo[:9], "sizes.jpg": strings.Replace(photo, "\x00\x06ab", "\x00\x12ab", 1),
		"no-table.jpg": strings.Replace(photo, "\xff\xdb", "\xff\xe2", 1), "no-frame.jpg": strings.Replace(photo, "\xff\xc0", "\xff\xc4", 1),
		"good.shp": shp(2, 0), "good.dbf": dbf(2, 2), "cut.shp": shp(2, 0)[:120], "long.shp": shp(2, 4), "few.shp": shp(2, 0), "few.dbf": dbf(1, 2), "FEW2.SHP": shp(2, 0), "FEW2.DBF": dbf(1, 2), "mixed.shp": shp(2, 0), "mixed.DBF": dbf(1, 2), "half.shp": shp(2, 0), "half.dbf": dbf(2, 1),
		"big.nmea": strings.Repeat("x", 1_000_001), "log.nmea": gpx(track), "a.style": "style",
	} {
		write(t, name, content)
	}
	return dir
}

type flags = map[string]string

// call builds one call. A list flag holds its values with a semicolon between them.
func call(t *testing.T, command string, given flags) provider.Call {
	t.Helper()
	words := strings.Fields(command)
	c := provider.Call{Path: "gpsbabel " + words[0], Args: words[1:], Flags: flags{}, Lists: map[string][]string{}, JSON: true, Printer: testPrinter(t)}
	for name, value := range given {
		switch name {
		case "step", "input-option", "output-option":
			c.Lists[name] = strings.Split(value, ";")
		default:
			c.Flags[name] = value
		}
	}
	return c
}

func run(t *testing.T, c provider.Call) contract.Outcome {
	t.Helper()
	return Provider.Handlers[c.Path](t.Context(), c)
}

// snapshot reads each file below a folder, so a file that stays behind shows too.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	if err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() && entry.Name() != "locked" {
			files[path] = read(t, path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return files
}
