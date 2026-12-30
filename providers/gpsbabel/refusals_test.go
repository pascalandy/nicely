package gpsbabel

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/gpsbabel/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestRefusals checks each refusal in both modes.
func TestRefusals(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	const usage, confirm, force = contract.UsageInvalid, contract.ConfirmationRequired, "force"
	noFilter := `[ -n "$step" ] && { echo 'swap: no' >&2; exit 1; }`
	for _, tc := range []struct {
		command string
		flags   flags
		body    string
		want    contract.Code
	}{
		{"convert none.gpx new.gpx", nil, "", client.CodeFileNotFound},
		{"convert none/../w.gpx new.gpx", nil, "", client.CodeFileNotFound},
		{"filter w.gpx new.gpx", flags{"step": "polygon,file=none"}, "", client.CodeFileNotFound},
		{"convert w.gpx new.gpx", flags{"to-style": "none"}, "", client.CodeFileNotFound},
		{"tag-photo none.jpg w.gpx new.jpg", nil, "", client.CodeFileNotFound},
		{"convert locked new.gpx", flags{"from": "gpx"}, "", client.CodePermissionDenied},
		{"convert w.gpx closed/new.gpx", nil, "", client.CodePermissionDenied + "?run"},
		{"convert dir new.gpx", flags{"from": "gpx"}, "", usage},
		{"convert pipe new.gpx", flags{"from": "gpx"}, "", usage},
		{"convert w.gpx dir", flags{"to": "gpx", force: "true"}, "", usage},
		{"convert w.gpx none/new.gpx", nil, "", usage},
		{"convert w.gpx w.gpx", flags{force: "true"}, "", usage},
		{"convert w.gpx alias.gpx", flags{force: "true"}, "", usage},
		{"filter w.gpx square.txt", flags{"to": "gpx", force: "true", "step": "polygon,file=square.txt"}, "", usage},
		{"convert w.gpx new", nil, "", usage},
		{"convert w.gpx new.gpx", flags{"from": "garmin"}, "", usage},
		{"convert w.gpx new.gpx", flags{"from": "html"}, "", usage},
		{"convert w.gpx new.jpg", nil, "", usage},
		{"convert w.gpx new.gpx", flags{"to": "gpx", "to-style": "a.style"}, "", usage},
		{"convert w.gpx new.gpx", flags{"output-option": "nope=1"}, "", usage},
		{"convert w.gpx new.gpx", flags{"output-option": "snlen=x"}, "", usage},
		{"convert w.gpx new.gpx", flags{"output-option": "snlen=0"}, "", usage},
		{"convert w.gpx new.gpx", flags{"output-option": "snlen=65"}, "", usage},
		{"convert w.gpx new.gpx", flags{"output-option": "snlen=5;snlen=6"}, "", usage},
		{"convert w.gpx new.html", flags{"output-option": "logs=maybe"}, "", usage},
		{"convert w.gpx new.x", flags{"to": "nmea", "output-option": "pause=5"}, "", usage},
		{"merge new.gpx w.gpx", nil, "", usage},
		{"filter w.gpx new.gpx", nil, "", usage},
		{"filter w.gpx new.gpx", flags{"step": "nope"}, "", usage},
		{"filter w.gpx new.gpx", flags{"step": "swap,x"}, "", usage},
		{"filter w.gpx new.gpx", flags{"step": "radius,lat=1,lon=2"}, "", usage},
		{"show w.gpx", flags{"limit": "-1"}, "", usage},
		{"show w.gpx", flags{"limit": "10001"}, "", usage},
		{"convert w.gpx new.x", flags{"to": "random"}, "", usage},
		{"last-position big.nmea new.kml", nil, "exit 9", usage},
		{"tag-photo p.jpg w.gpx new.jpg", flags{"frame": "86401"}, tag, usage},
		{"formats nope", nil, "", usage},
		{"filters nope", nil, "", usage},
		{"tag-photo p.jpg w.gpx new.jpg", flags{"offset": "5"}, tag, usage},
		{"tag-photo p.jpg w.gpx new.jpg", flags{"frame": "-1"}, tag, usage},
		{"tag-photo p.jpg w.gpx new.jpg", flags{"name": "a,b"}, tag, usage},
		{"convert w.gpx kept.gpx", nil, "", confirm},
		{"merge kept.gpx w.gpx t.gpx", nil, "", confirm},
		{"filter w.gpx kept.gpx", flags{"step": "swap"}, "", confirm},
		{"tag-photo p.jpg w.gpx kept.gpx", nil, tag, confirm},
		{"last-position log.nmea kept.gpx", nil, last, confirm},
		{"convert bad.gpx new.gpx", nil, "", client.CodeInvalidInput},
		{"show bad.gpx", nil, "", client.CodeInvalidInput},
		{"convert zero.gpx new.gpx", nil, "", client.CodeInvalidInput},
		{"tag-photo cut.jpg w.gpx new.jpg", nil, tag, client.CodeInvalidInput},
		{"tag-photo short.jpg w.gpx new.jpg", nil, tag, client.CodeInvalidInput},
		{"tag-photo sizes.jpg w.gpx new.jpg", nil, tag, client.CodeInvalidInput},
		{"tag-photo no-table.jpg w.gpx new.jpg", nil, tag, client.CodeInvalidInput},
		{"tag-photo no-frame.jpg w.gpx new.jpg", nil, tag, client.CodeInvalidInput},
		{"convert cut.shp new.gpx", nil, "", client.CodeInvalidInput},
		{"convert long.shp new.gpx", nil, "", client.CodeInvalidInput},
		{"convert few.shp new.gpx", nil, "", client.CodeInvalidInput},
		{"convert half.shp new.gpx", nil, "", client.CodeInvalidInput},
		{"convert FEW2.SHP new.gpx", nil, "", client.CodeInvalidInput},
		{"convert mixed.shp new.gpx", nil, "", client.CodeInvalidInput},
		{"convert w.gpx new.gpx", nil, "kill -SEGV $$", client.CodeInvalidInput},
		{"tag-photo w.gpx w.gpx new.jpg", nil, tag, client.CodeInvalidInput},
		{"convert empty.gpx new.gpx", nil, "", client.CodeNoData},
		{"filter w.gpx new.gpx", flags{"step": "polygon,file=open.txt"}, "", client.CodeInvalidVertices},
		{"filter w.gpx new.gpx", flags{"step": "swap"}, noFilter, client.CodeFilterRefused},
		{"filter w.gpx new.gpx", flags{"step": "swap"}, `[ -n "$step" ] && in=empty.gpx`, client.CodeEmptyResult},
		{"convert w.gpx new.csv", flags{"to": "csv"}, `[ "$kind" = csv ] && { echo 'csv: no' >&2; exit 1; }`, client.CodeOutputRefused},
		{"convert w.gpx new.csv", flags{"to": "csv"}, `[ "$kind" = csv ] && exit 0`, client.CodeOutputRefused},
		{"convert t.gpx new.html", nil, "", client.CodeOutputRefused},
		{"convert t.gpx new.csv", flags{"to": "csv"}, `[ "$kind" = csv ] && in=w.gpx`, client.CodePointsLost},
		{"tag-photo p.jpg w.gpx new.jpg", nil, `case "$kind" in exif*) echo 'exif: No matching point' >&2; exit 0;; esac`, client.CodeNoMatch},
	} {
		t.Run(tc.command, func(t *testing.T) {
			dir := folder(t)
			write(t, "locked", gpx(points))
			for _, err := range []error{os.Chmod("locked", 0), os.Mkdir("dir", 0o700), os.Mkdir("closed", 0o500), os.Link("w.gpx", "alias.gpx"), syscall.Mkfifo("pipe", 0o600)} {
				if err != nil {
					t.Fatal(err)
				}
			}
			before := snapshot(t, dir)
			fake(t, "1.10.0", tc.body)
			if tc.want == client.CodePermissionDenied+"?run" {
				// Only the publication meets the rights of the folder.
				if v := registry(t).Decide(run(t, call(t, tc.command, tc.flags))); v.Lead != client.CodePermissionDenied || v.Exit != contract.ExitUsage {
					t.Fatalf("got %+v", v)
				}
				return
			}
			if slices.Contains([]string{"show", "formats", "filters"}, strings.Fields(tc.command)[0]) {
				// A command that only reads has no dry run.
				if v := registry(t).Decide(run(t, call(t, tc.command, tc.flags))); v.Lead != tc.want || v.Exit != contract.ExitUsage {
					t.Fatalf("got %+v", v)
				}
				return
			}
			providertest.Refuses(t, Provider, call(t, tc.command, tc.flags), contract.Verdict{Lead: tc.want, Exit: contract.ExitUsage}, filepath.Join(dir, "w.gpx"))
			if !maps.Equal(before, snapshot(t, dir)) {
				t.Error("a file changed")
			}
		})
	}
}

// TestFailedRuns proves that a run that lies or fails never changes a file of the user.
func TestFailedRuns(t *testing.T) {
	for name, tc := range map[string]struct{ command, body string }{
		"other exit":       {"convert w.gpx kept.gpx", "exit 3"},
		"silent exit":      {"convert w.gpx kept.gpx", "exit 1"},
		"cut copy":         {"convert w.gpx kept.gpx", `printf '<gpx><wpt lat="1"' > "$out"; exit 0`},
		"cut output":       {"convert w.gpx new.csv", `[ "$kind" = csv ] && { echo FAIL > "$out"; exit 0; }`},
		"cut html":         {"convert w.gpx new.html", `[ "$kind" = html ] && { echo '<html>' > "$out"; exit 0; }`},
		"other picture":    {"tag-photo p.jpg w.gpx kept.gpx", `case "$kind" in exif*) printf '\377\330\377\332\0\002other\377\331' > "$out.jpg"; exit 0;; esac`},
		"no position":      {"tag-photo p.jpg w.gpx kept.gpx", `case "$kind" in exif*) /bin/cat "$out" > "$out.jpg"; exit 0;; esac; case "$in" in *photo.jpg) in=empty.gpx;; esac`},
		"no last position": {"last-position log.nmea kept.gpx", `[ "$kind" = kml ] && exit 1`},
		"cut kml":          {"last-position log.nmea kept.gpx", `[ "$kind" = kml ] && { echo '<kml><coordinates>1,2</coordinates>' > "$out"; exit 1; }`},
	} {
		t.Run(name, func(t *testing.T) {
			dir := folder(t)
			before := snapshot(t, dir)
			fake(t, "1.10.0", tc.body)
			c := call(t, tc.command, flags{"force": "true"})
			if c.Args[1] == "new.csv" {
				c.Flags["to"] = "csv"
			}
			if v := registry(t).Decide(run(t, c)); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
				t.Fatalf("got %+v", v)
			}
			if !maps.Equal(before, snapshot(t, dir)) {
				t.Error("a file changed")
			}
		})
	}
}

// TestReplace proves consent, and that a loss needs its own consent.
func TestReplace(t *testing.T) {
	folder(t)
	fake(t, "1.10.0", `[ "$kind" = csv ] && in=w.gpx`)
	c := call(t, "convert t.gpx kept.gpx", flags{"to": "csv", "force": "true", "allow-loss": "true"})
	if out := run(t, c); len(out.Errors) != 0 || out.Data.(fields)["lost_points"] != 1 || read(t, "kept.gpx") != gpx(points) {
		t.Fatalf("%+v", out)
	}
}
