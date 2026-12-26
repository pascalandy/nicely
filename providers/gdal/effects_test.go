package gdal

import (
	"context"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/gdal/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

var conflict = contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}

// TestLateWriter lets another program write into the output while gdal works.
func TestLateWriter(t *testing.T) {
	for _, tc := range []struct{ verb, output, file string }{
		{"raster slope", "old.tif", "old.tif"}, {"raster slope", "new.tif", "new.tif"}, {"raster tile", "tiles", "tiles/b.png"},
	} {
		tool(t, `case "$2" in slope|tile) [ "$2" = tile ] && /bin/mkdir tiles; echo other > `+tc.file+`;; esac`)
		dir := inputs(t)
		f := flags{"force": "true"}
		if tc.verb == "raster tile" {
			f = nil
		}
		if v, _ := run(t, newCall(t, tc.verb, "map.tif "+tc.output, f)); v != conflict || content(t, tc.file) != "other\n" {
			t.Errorf("%s: %+v %q", tc.output, v, content(t, tc.file))
		}
		entries, err := os.ReadDir(dir)
		if err != nil || strings.HasPrefix(entries[0].Name(), ".ncly") {
			t.Errorf("a private folder stays: %v %v", entries, err)
		}
	}
}

func TestReplace(t *testing.T) {
	tool(t, "")
	inputs(t)
	call := newCall(t, "raster convert", "map.tif old.tif", flags{"force": "true", "dry-run": "true"})
	if v, data := run(t, call); v.Exit != 0 || data["overwrite"] != true || content(t, "old.tif") != "old\n" {
		t.Errorf("%+v %v", v, data)
	}
	delete(call.Flags, "dry-run")
	if v, _ := run(t, call); v.Exit != 0 || content(t, "old.tif") != "new\n" {
		t.Errorf("%+v %q", v, content(t, "old.tif"))
	}
}

// TestMove proves that the old name goes only after the new one holds the content, and stays when the file changed.
func TestMove(t *testing.T) {
	copies := `[ -n "$out" ] && { /bin/cat "$in" > "$out"; exit 0; }`
	for extra, want := range map[string]struct {
		verdict  contract.Verdict
		old, new string
	}{
		copies:                             {contract.Verdict{}, "none", "ok\n"},
		"echo later >> map.tif; " + copies: {conflict, "ok\nlater\n", "none"},
		"exit 1":                           {contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}, "ok\n", "none"},
	} {
		tool(t, extra)
		inputs(t)
		dry := newCall(t, "vsi move", "map.tif moved.tif", flags{"dry-run": "true"})
		if want.verdict.Exit == 0 {
			if v, _ := run(t, dry); v.Exit != 0 || content(t, "map.tif") != "ok\n" || content(t, "moved.tif") != "none" {
				t.Errorf("dry run: %+v", v)
			}
		}
		if v, _ := run(t, newCall(t, "vsi move", "map.tif moved.tif", nil)); v != want.verdict || content(t, "map.tif") != want.old || content(t, "moved.tif") != want.new {
			t.Errorf("%q: %+v %q %q", extra, v, content(t, "map.tif"), content(t, "moved.tif"))
		}
	}
}

func TestCancel(t *testing.T) {
	for signal, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		dir := inputs(t)
		marker := t.TempDir() + "/started"
		tool(t, `echo x > '`+marker+`'; exec /bin/sleep 60`)
		call := newCall(t, "raster slope", "map.tif x.tif", nil)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return Provider.Handlers[call.Path](ctx, call)
		})
	}
}
