package gpsbabel

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/gpsbabel/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const (
	tag  = `case "$kind" in exif*) /bin/cat "$out" > "$out.jpg"; exit 0;; esac; case "$in" in *photo.jpg) printf '%s' '` + head + `<wpt lat="45" lon="-73"/></gpx>' > "$out"; exit 0;; esac`
	last = `if [ "$kind" = kml ]; then printf '<kml><coordinates>-73.5,45.5</coordinates></kml>' > "$out"; echo 'nmea: No data received on -.' >&2; exit 1; fi`
	many = `case "$kind" in shape) for e in shp shx dbf; do /bin/cat "$in" > "${out%.shp}.$e"; done; exit 0;; esac`
)

// calls holds one good call of each command, with the fake that serves it.
var calls = []struct {
	command string
	flags   flags
	body    string
	outputs map[string]string
	data    fields
	text    string
}{
	{"convert w.gpx new.gpx", nil, "", map[string]string{"new.gpx": gpx(points)}, fields{"waypoints": 2, "lost_points": 0, "verified": true}, "Wrote 2 waypoint(s), 0 route point(s), and 0 track point(s) of 2 read, as gpx, to \"new.gpx\".\n"},
	{"convert t.gpx new.shp", nil, many, map[string]string{"new.shp": gpx(track), "new.shx": gpx(track), "new.dbf": gpx(track)}, fields{"track_points": 3, "format": "shape"}, ""},
	{"convert w.gpx new.txt", flags{"to-style": "a.style"}, "", map[string]string{"new.txt": gpx(points)}, fields{"verified": false}, ""},
	{"merge new.gpx w.gpx t.gpx", nil, "", map[string]string{"new.gpx": gpx(track)}, fields{"track_points": 3}, ""},
	{"filter w.gpx new.gpx", flags{"step": "polygon,file=square.txt;swap"}, "", map[string]string{"new.gpx": gpx(points)}, fields{"read_waypoints": 2, "waypoints": 2}, ""},
	{"tag-photo p.jpg w.gpx new.jpg", nil, tag, map[string]string{"new.jpg": photo}, fields{"latitude": 45.0, "longitude": -73.0, "points_read": 2}, "Tagged \"p.jpg\" with 45, -73 in the new file \"new.jpg\".\n"},
	{"last-position log.nmea new.kml", nil, last, map[string]string{"new.kml": "<kml><coordinates>-73.5,45.5</coordinates></kml>"}, fields{"latitude": 45.5, "longitude": -73.5}, "Wrote the last position of \"log.nmea\", 45.5, -73.5, to \"new.kml\".\n"},
	{"show w.gpx", flags{"limit": "1"}, "", nil, fields{"waypoints": 2, "listed": 1, "south": 45.0, "north": 46.0}, "\"w.gpx\" holds 2 waypoint(s), 0 route(s) with 0 point(s), and 0 track(s) with 0 point(s).\n45 -73 \"a\" \n"},
	{"formats html", nil, "", nil, fields{"format_count": 1}, "html: HTML Output. Reads: . Writes: waypoints.\n  logs (boolean): Logs\n"},
	{"filters polygon", nil, "", nil, fields{"filter_count": 1}, "polygon: Polygon.\n  file (file): File\n  exclude (boolean): Exclude\n"},
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestCommands(t *testing.T) {
	for _, tc := range calls {
		t.Run(tc.command, func(t *testing.T) {
			dir := folder(t)
			seen := fake(t, "1.10.0", tc.body)
			before := snapshot(t, dir)
			c := call(t, tc.command, tc.flags)
			if tc.outputs != nil {
				c.Flags["dry-run"] = "true"
				plan := run(t, c)
				if len(plan.Errors) != 0 || plan.Data.(fields)["dry_run"] != true || len(plan.Data.(fields)["pending_checks"].([]provider.PendingCheck)) != 1 {
					t.Fatalf("%+v", plan)
				}
				if !maps.Equal(before, snapshot(t, dir)) {
					t.Fatal("the dry run changed a file")
				}
				delete(c.Flags, "dry-run")
			}
			old := syscall.Umask(0o077)
			out := run(t, c)
			syscall.Umask(old)
			if len(out.Errors) != 0 {
				t.Fatalf("%+v", out)
			}
			for key, want := range tc.data {
				if got := out.Data.(fields)[key]; got != want {
					t.Errorf("%s: got %v (%T), want %v", key, got, got, want)
				}
			}
			after := snapshot(t, dir)
			for path, want := range tc.outputs {
				if after[filepath.Join(dir, path)] != want {
					t.Errorf("%s holds %q", path, after[filepath.Join(dir, path)])
				}
				if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0o077 != 0 {
					t.Errorf("%s: %v %v", path, info, err)
				}
			}
			if len(after) != len(before)+len(tc.outputs) {
				t.Errorf("files stay behind: %d, then %d", len(before), len(after))
			}
			if left, err := os.ReadDir(os.Getenv("TMPDIR")); err != nil || len(left) != 0 {
				t.Errorf("the private folder stays: %v %v", left, err)
			}
			if tc.data["format_count"] == nil && tc.data["filter_count"] == nil {
				for line := range strings.Lines(read(t, seen)) {
					if !strings.HasPrefix(line, "-p||") || !strings.HasSuffix(line, "env 1 UTC\n") {
						t.Errorf("got the call %q", line)
					}
				}
			}
			var stdout bytes.Buffer
			for path := range tc.outputs {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			c.JSON, c.Stdout = false, &stdout
			if out := run(t, c); len(out.Errors) != 0 || stdout.Len() == 0 || tc.text != "" && stdout.String() != tc.text {
				t.Errorf("got the text %q", stdout.String())
			}
		})
	}
}

func TestPrerequisite(t *testing.T) {
	check := func(t *testing.T) {
		folder(t)
		for _, tc := range calls {
			for _, dry := range []string{"true", "false"} {
				c := call(t, tc.command, tc.flags)
				c.Flags["dry-run"] = dry
				if v := registry(t).Decide(run(t, c)); v.Lead != contract.PrereqMissing || v.Exit != contract.ExitHuman {
					t.Fatalf("%s: got %+v", tc.command, v)
				}
			}
		}
	}
	t.Run("missing", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		check(t)
	})
	t.Run("older release", func(t *testing.T) {
		fake(t, "1.9.0", "exit 9")
		check(t)
	})
}

// TestArguments proves how the provider asks for the data, the filters, and the output.
func TestArguments(t *testing.T) {
	folder(t)
	write(t, "-in,1.gpx", gpx(points))
	seen := fake(t, "1.10.0", "")
	c := call(t, "filter -in,1.gpx -new.gpx", flags{"data": "waypoints", "step": "polygon,file=square.txt,exclude", "short-names": "true", "output-option": "snlen=5"})
	if out := run(t, c); len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
	for _, want := range []string{"|-w|-i|gpx|-f|./-in,1.gpx|-x|nuketypes,tracks,routes|", "/vertices-0.txt,exclude|", "-p||-s|-w|", "|-o|gpx,snlen=5|-F|"} {
		if !strings.Contains(read(t, seen), want) {
			t.Errorf("no %q in %q", want, read(t, seen))
		}
	}
	if read(t, "-new.gpx") != gpx(points) {
		t.Error("the output has other data")
	}
}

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

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		command, kind string
		signal        syscall.Signal
		want          contract.Verdict
	}{
		{"convert w.gpx kept.gpx", "csv", syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: 130}},
		{"last-position log.nmea kept.gpx", "kml", syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: 143}},
	} {
		dir := folder(t)
		marker := filepath.Join(t.TempDir(), "started")
		fake(t, "1.10.0", `[ "$kind" = `+tc.kind+` ] && { : > '`+marker+`'; /bin/sleep 20; }`)
		c := call(t, tc.command, flags{"force": "true"})
		if tc.kind == "csv" {
			c.Flags["to"] = "csv"
		}
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return Provider.Handlers[c.Path](ctx, c)
		})
		if left, err := os.ReadDir(os.Getenv("TMPDIR")); err != nil || len(left) != 0 {
			t.Errorf("the private folder stays: %v %v", left, err)
		}
	}
}

func TestDeclaredCodes(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, declared := range m.DeclaredCodes {
		if _, ok := texts[declared.Code]; !ok {
			t.Errorf("%s has no text", declared.Code)
		}
	}
	if len(texts) != len(m.DeclaredCodes)+2 {
		t.Errorf("%d texts for %d codes", len(texts), len(m.DeclaredCodes))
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
