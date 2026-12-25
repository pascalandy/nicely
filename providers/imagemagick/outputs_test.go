package imagemagick

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/imagemagick/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestArguments checks the one magick call that draws, among the calls that read and encode.
func TestArguments(t *testing.T) {
	for _, tc := range []struct {
		name  string
		flags flags
		args  []string
		want  string
	}{
		{"convert", flags{"resize": "50%", "flip": "true", "quality": "80"}, []string{"a.pgm", "x.png"}, "PNM:@/f2.in -resize 50% -flip MIFF:@/f1.miff"},
		{"convert", flags{"flip": "false", "crop": "2x1+1+0"}, []string{"a.pgm", "x.png"}, "PNM:@/f2.in -crop 2x1+1+0 +repage MIFF:@/f1.miff"},
		{"convert", flags{"fuzz": "5", "trim": "true"}, []string{"a.pgm", "x.png"}, "PNM:@/f2.in -fuzz 5% -trim +repage MIFF:@/f1.miff"},
		{"convert", flags{"quality": "80", "strip": "true"}, []string{"a.pgm", "x.png"}, "MIFF:@/f1.miff +set filename +repage -strip -quality 80 PNG:@/f3"},
		{"convert", flags{"frame": "1"}, []string{"two.gif", "x.png"}, "MIFF:@/f3.miff[1] MIFF:@/f1.miff"},
		{"combine", flags{"mode": "row"}, []string{"x.png", "a.pgm", "b.pgm"}, "PNM:@/f2.in PNM:@/f3.in +append MIFF:@/f1.miff"},
		{"combine", flags{"mode": "stack"}, []string{"x.png", "a.pgm", "b.pgm"}, "PNM:@/f2.in PNM:@/f3.in -evaluate-sequence Mean MIFF:@/f1.miff"},
		{"combine", flags{"mode": "channels"}, []string{"x.png", "a.pgm", "b.pgm", "a.pgm", "b.pgm"}, "PNM:@/f2.in PNM:@/f3.in PNM:@/f4.in PNM:@/f5.in -channel RGBA -combine MIFF:@/f1.miff"},
		{"combine", flags{"mode": "morph", "steps": "2", "delay": "5", "loop": "0"}, []string{"x.gif", "a.pgm", "b.pgm"}, "-delay 5 -loop 0 PNM:@/f2.in PNM:@/f3.in -morph 2 MIFF:@/f1.miff"},
		{"split", flags{"by": "frames", "output-dir": ".", "format": "png"}, []string{"two.gif"}, "MIFF:@/f2.miff -scene 0 +adjoin MIFF:@/f5-%d.miff"},
		{"create", flags{"size": "4x2", "color": "red", "to": "#00f"}, []string{"x.png"}, "-size 4x2 gradient:red-#00f MIFF:@/f1.miff"},
		{"difference", flags{"highlight-color": "red"}, []string{"a.pgm", "b.pgm", "x.png"}, "compare -precision 15 -highlight-color red PNM:@/f2.in PNM:@/f3.in MIFF:@/f1.miff"},
		{"composite", flags{"offset": "+1-2", "mask": "b.pgm"}, []string{"wide.pgm", "a.pgm", "x.png"}, "composite -geometry +1-2 PNM:@/f2.in PNM:@/f3.in PNM:@/f4.in MIFF:@/f1.miff"},
		{"montage", flags{"tile": "2x1", "arrangement": "Concatenate"}, []string{"x.png", "a.pgm", "b.pgm"}, "montage -tile 2x1 -mode Concatenate MIFF:@/f4.miff MIFF:@/f1.miff"},
		{"mogrify", flags{"output-dir": ".", "format": "png", "negate": "true"}, []string{"a.pgm", "b.pgm"}, "mogrify -format miff -negate PNM:@/f3.in PNM:@/f4.in"},
		{"script", nil, []string{"jobs.txt"}, "-script @/f5"},
		{"script", nil, []string{"jobs.txt"}, "MIFF:@/f2.miff +set filename +repage -quality 70 JPEG:@/f7"},
		{"conjure", nil, []string{"a.msl"}, "conjure MSL:@/f3"},
		{"stream", flags{"map": "rgba", "region": "3x2+1+0"}, []string{"a.pgm", "x.raw"}, "stream -map rgba -storage-type char -extract 3x2+1+0 PNM:@/f2.in @/f1.miff"},
		{"compare", flags{"metric": "AE", "fuzz": "5"}, []string{"a.pgm", "b.pgm"}, "compare -precision 15 -metric AE -fuzz 5% PNM:@/f1.in PNM:@/f2.in null:"},
		{"find", nil, []string{"a.pgm", "b.pgm"}, "compare -precision 15 -metric RMSE -dissimilarity-threshold 1 -subimage-search PNM:@/f1.in PNM:@/f2.in null:"},
		{"benchmark", flags{"iterations": "3", "resize": "50%"}, []string{"a.pgm"}, "-bench 3 PNM:@/f1.in -resize 50% MIFF:@/f2"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			log := tool(t, "")
			inputs(t)
			v, _ := run(t, newCall(t, tc.name, tc.flags, tc.args...))
			text, _ := os.ReadFile(log)
			if v.Exit != 0 || !strings.Contains("\n"+string(text), "\n"+tc.want+"\n") {
				t.Errorf("%+v\n%s", v, text)
			}
		})
	}
}

func TestPublication(t *testing.T) {
	tool(t, "")
	private := filepath.Join(t.TempDir(), "a.b", "c")
	if err := os.MkdirAll(private, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", private)
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	dir := inputs(t)
	before := names(t, dir)
	for _, tc := range []struct {
		name  string
		flags flags
		args  []string
		files []string
	}{
		{"convert", flags{}, []string{"a.pgm", "x.png"}, []string{"x.png"}},
		{"script", flags{}, []string{"jobs.txt"}, []string{"x.png", "y.jpg"}},
		{"mogrify", flags{"output-dir": ".", "format": "bmp"}, []string{"a.pgm", "b.pgm"}, []string{"a.bmp", "b.bmp"}},
	} {
		tc.flags["dry-run"] = "true"
		if v, data := run(t, newCall(t, tc.name, tc.flags, tc.args...)); v.Exit != 0 || data["files"] != len(tc.files) || data["overwrite"] != false || names(t, dir) != before {
			t.Errorf("dry run of %s: %+v %v", tc.name, v, data)
		}
		delete(tc.flags, "dry-run")
		v, data := run(t, newCall(t, tc.name, tc.flags, tc.args...))
		if v.Exit != 0 || data["bytes_written"] != int64(9*len(tc.files)) || data["signature"] != signature {
			t.Errorf("%s: %+v %v", tc.name, v, data)
		}
		for _, name := range tc.files {
			raw, _ := os.ReadFile(name)
			info, err := os.Stat(name)
			if err != nil || info.Mode().Perm() != 0o600 || string(raw) != "P2 image\n" {
				t.Errorf("%s: %v %q", name, err, raw)
			}
			if err := os.Remove(name); err != nil {
				t.Fatal(err)
			}
		}
	}
	v, data := run(t, newCall(t, "mogrify", flags{"in-place": "true", "force": "true"}, "a.pgm"))
	if raw, _ := os.ReadFile("a.pgm"); v.Exit != 0 || data["files"] != 1 || string(raw) != "P2 image\n" {
		t.Errorf("in place: %+v %v", v, data)
	}
	if v, data = run(t, newCall(t, "combine", flags{"mode": "sequence"}, "x.gif", "a.pgm", "b.pgm")); v.Lead != contract.Runtime {
		t.Errorf("a file with other frames than the result passed: %+v %v", v, data)
	}
	if names(t, private) != "" || names(t, dir) != before {
		t.Errorf("left %q and %q", names(t, private), names(t, dir))
	}
}

// TestPrintColors checks that every command works on the RGB colors of a CMYK image.
func TestPrintColors(t *testing.T) {
	log := tool(t, "")
	inputs(t)
	t.Setenv("KIND", "CMYK")
	v, _ := run(t, newCall(t, "compare", nil, "a.pgm", "b.pgm"))
	text, _ := os.ReadFile(log)
	for _, want := range []string{"PNM:@/f1.in -colorspace sRGB +profile icc MIFF:@/f2.miff", "compare -precision 15 -metric RMSE MIFF:@/f2.miff MIFF:@/f4.miff null:"} {
		if v.Exit != 0 || !strings.Contains("\n"+string(text), "\n"+want+"\n") {
			t.Errorf("%+v\n%s", v, text)
		}
	}
}

// TestLateFailure lets the second image of each script fail, so the first one must not be saved.
func TestLateFailure(t *testing.T) {
	dir := inputs(t)
	writeFile(t, "two.txt", "a.pgm -write x.png -delete 0--1 b.pgm -write y.png\n")
	writeFile(t, "both.msl", `<group><image><read filename="a.pgm"/><write filename="x.png"/></image><image><read filename="b.pgm"/><write filename="y.png"/></image></group>`)
	want := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for verb, script := range map[string]string{"script": "two.txt", "conjure": "both.msl"} {
		tool(t, "")
		if v, data := run(t, newCall(t, verb, flags{"dry-run": "true"}, script)); v.Exit != 0 || data["files"] != 2 {
			t.Errorf("%s: %+v %v", verb, v, data)
		}
		tool(t, `case "$line" in *PNG:*f7) echo 'magick: Out of luck.' >&2; exit 1;; esac`)
		refuses(t, newCall(t, verb, nil, script), want, dir)
	}
}

func TestPaths(t *testing.T) {
	tool(t, "")
	inputs(t)
	for _, dir := range []string{"-in", "png:", "real/deep"} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ input, output, file string }{
		{"-in/a.pgm", "-x.png", "-x.png"}, {"png:/a[1].pgm", "link/../y.png", "real/y.png"}, {"@a.pgm", "a %d.png", "a %d.png"},
	} {
		writeFile(t, tc.input, "P2 a")
		if v, _ := run(t, newCall(t, "convert", flags{"dry-run": "true"}, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("dry run of %s: %+v", tc.input, v)
		}
		if _, err := os.Lstat(tc.file); err == nil {
			t.Errorf("a dry run made %s", tc.file)
		}
		if v, _ := run(t, newCall(t, "convert", nil, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("%s: %+v", tc.input, v)
		}
		if _, err := os.Stat(tc.file); err != nil {
			t.Error(err)
		}
	}
}

func TestCompetingWriter(t *testing.T) {
	dir := inputs(t)
	output := filepath.Join(dir, "x.png")
	tool(t, `echo other > '`+output+`.new'; /bin/mv -f '`+output+`.new' '`+output+`'`)
	if v, _ := run(t, newCall(t, "convert", nil, "a.pgm", output)); v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
		t.Errorf("new output: %+v", v)
	}
	if v, _ := run(t, newCall(t, "convert", flags{"force": "true"}, "a.pgm", output)); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Errorf("replaced output: %+v", v)
	}
	if raw, _ := os.ReadFile(output); string(raw) != "other\n" {
		t.Errorf("the other writer lost its file: %q", raw)
	}
}

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		signal os.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		dir, marker := inputs(t), filepath.Join(t.TempDir(), "started")
		tool(t, `: > '`+marker+`'; exec /bin/sleep 60`)
		call := newCall(t, "convert", flags{"force": "true"}, "a.pgm", "old.png")
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return write(ctx, call)
		})
	}
}
