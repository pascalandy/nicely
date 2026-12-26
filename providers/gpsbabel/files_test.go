package gpsbabel

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/gpsbabel/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestPaths proves that a symlink before ".." keeps its meaning.
func TestPaths(t *testing.T) {
	folder(t)
	fake(t, "1.10.0", "")
	if err := os.MkdirAll("far/inner", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("far/inner", "link"); err != nil {
		t.Fatal(err)
	}
	write(t, "far/in.gpx", gpx(track))
	if out := run(t, call(t, "convert link/../in.gpx link/../out.gpx", nil)); len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
	if read(t, "far/out.gpx") != gpx(track) {
		t.Error("the output has another place")
	}
	write(t, "far/out.gpx", "old")
	write(t, "out.gpx", "other")
	if out := run(t, call(t, "convert link/../in.gpx link/../out.gpx", flags{"force": "true"})); len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
	if read(t, "far/out.gpx") != gpx(track) || read(t, "out.gpx") != "other" {
		t.Error("the replaced file has another place")
	}
}

// TestLateWriter proves that --force keeps a file that another program changes during the work.
func TestLateWriter(t *testing.T) {
	folder(t)
	fake(t, "1.10.0", `[ "$kind" = csv ] && echo 'late work' > kept.gpx`)
	out := run(t, call(t, "convert w.gpx kept.gpx", flags{"to": "csv", "force": "true"}))
	if v := registry(t).Decide(out); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Fatalf("got %+v", v)
	}
	if read(t, "kept.gpx") != "late work\n" {
		t.Error("the late work is lost")
	}
}

// TestLostDetails counts the altitudes and times that the output does not hold.
func TestLostDetails(t *testing.T) {
	folder(t)
	write(t, "full.gpx", gpx(`<wpt lat="45" lon="-73"><ele>5</ele><time>2026-01-02T03:04:05Z</time></wpt><wpt lat="46" lon="-73"><ele>0</ele></wpt>`))
	fake(t, "1.10.0", `case "$kind $out" in gpx*back-*) in=plain.gpx;; esac`)
	write(t, "plain.gpx", gpx(`<wpt lat="45" lon="-73"><ele>0</ele></wpt><wpt lat="46" lon="-73"/>`))
	out := run(t, call(t, "convert full.gpx new.gpx", nil))
	if data, ok := out.Data.(fields); !ok || data["lost_altitudes"] != 1 || data["lost_times"] != 1 || data["lost_points"] != 0 {
		t.Fatalf("%+v", out)
	}
}

func TestShapefile(t *testing.T) {
	folder(t)
	fake(t, "1.10.0", `case "$in" in *.shp) in=w.gpx;; esac`)
	if out := run(t, call(t, "convert good.shp new.gpx", nil)); len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
}
