package client

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSplit(t *testing.T) {
	for step, want := range map[string][]string{
		"select 'kind":                nil,
		"":                            nil,
		"buffer 0.1":                  {"buffer", "0.1"},
		"filter --where='kind = 1'":   {"filter", "--where=kind = 1"},
		`filter --where="kind = 'a'"`: {"filter", "--where=kind = 'a'"},
		`sql 'say "x"' ''`:            {"sql", `say "x"`, ""},
		`sql "SELECT 'a' FROM b" x`:   {"sql", "SELECT 'a' FROM b", "x"},
		"  slope   --unit=percent  ":  {"slope", "--unit=percent"},
	} {
		if got := split(step); !slices.Equal(got, want) {
			t.Errorf("%q: %q", step, got)
		}
	}
}

func TestReport(t *testing.T) {
	rep := read([]byte("Usage: gdal\nERROR 1: libx.so.1: cannot open shared object file: No such file or directory\nWarning 1: odd\nERROR 4: broken\n"))
	if !slices.Equal(rep.errors, []string{"broken"}) || !slices.Equal(rep.warnings, []string{"odd"}) {
		t.Errorf("%+v", rep)
	}
	s := session{dir: "/tmp/private"}
	for text, want := range map[string]string{
		"Failed to find field v, skipping.\nUsage: gdal\nTry 'gdal --help' for help.\n": "Failed to find field v, skipping.",
		"note\nERROR 1: /tmp/private/out/a.tif broken\n":                                "out/a.tif broken",
		"": "gdal ended with the exit 1 and gave no reason",
	} {
		if got := s.failed(1, []byte(text)).Error(); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
}

func archive(t *testing.T, names ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, name := range names {
		w, err := z.Create(name)
		if err == nil {
			_, err = w.Write([]byte("text of " + name))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCutFirst(t *testing.T) {
	want, err := contents(archive(t, "a.txt", "b/c.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, names := range [][]string{{"source.zip", "a.txt", "b/c.txt"}, {"a.txt", "b/c.txt"}} {
		path := archive(t, names...)
		if err := cutFirst(path, 2); err != nil {
			t.Fatal(err)
		}
		if got, err := contents(path); err != nil || !slices.Equal(got, want) {
			t.Errorf("%v: %v %v", names, got, err)
		}
	}
	for _, names := range [][]string{{"a.txt"}, {"1", "2", "3", "4"}} {
		if cutFirst(archive(t, names...), 2) == nil {
			t.Errorf("%v: no error", names)
		}
	}
}

func TestShapes(t *testing.T) {
	var c shapes
	if err := c.add([]byte(`{"properties":{"n":2,"s":"x"},"geometry":{"type":"MultiPoint","coordinates":[[1,2,3],[4,0,1]]}}`), nil); err != nil {
		t.Fatal(err)
	}
	if err := c.add([]byte(`{"properties":null,"geometry":null}`), nil); err != nil {
		t.Fatal(err)
	}
	if c.features != 2 || c.vertices != 2 || c.empty != 1 || c.multi != 1 || c.solid != 2 || c.numbers != 2 || c.box != [4]float64{1, 0, 4, 2} {
		t.Errorf("%+v", c)
	}
}
