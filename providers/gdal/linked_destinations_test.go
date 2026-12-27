package gdal

import (
	"os"
	"testing"
)

func TestHardLinkedDestinations(t *testing.T) {
	tool(t, `case "$2" in copy) echo side > "${out%.tif}.dbf"; echo image > "$out"; exit 0;; esac`)
	inputs(t)
	first, second := "set.tif", "set.dbf"
	if err := os.WriteFile(first, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(first, second); err != nil {
		t.Fatal(err)
	}
	v, _ := run(t, newCall(t, "dataset copy", "map.tif set.tif", flags{"force": "true"}))
	if v.Exit != 0 {
		t.Fatal(v)
	}
	for _, name := range []string{first, second} {
		if data, err := os.ReadFile(name); err != nil || len(data) == 0 || string(data) == "old" {
			t.Fatalf("did not replace %s: %v", name, err)
		}
	}
}
