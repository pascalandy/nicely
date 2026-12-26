package scanimage

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/scanimage/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusals(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "old.png"), "old")
	writeFile(t, filepath.Join(dir, "pages-002.png"), "old")
	usage := func(code contract.Code) contract.Verdict {
		return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
	}
	bad, option := usage(contract.UsageInvalid), usage(client.CodeOptionInvalid)
	for name, tc := range map[string]struct {
		verb, output string
		flags        flags
		sets         []string
		want         contract.Verdict
	}{
		"no device":            {"scan", "x.png", flags{"device": ""}, nil, bad},
		"scan server":          {"scan", "x.png", flags{"device": "net:host-a:test"}, nil, bad},
		"network scanner":      {"scan", "x.png", flags{"device": "epson2:net:192.0.2.1"}, nil, bad},
		"network protocol":     {"scan", "x.png", flags{"device": "pixma:MX_bjnp://host-a"}, nil, bad},
		"recording device":     {"scan", "x.png", flags{"device": "fakeusbout:x:test"}, nil, bad},
		"no format":            {"scan", "x.pdf", nil, nil, bad},
		"no folder":            {"scan", "none/x.png", nil, nil, bad},
		"folder output":        {"scan", "", flags{"format": "png"}, nil, bad},
		"timeout":              {"scan", "x.png", flags{"timeout": "0"}, nil, bad},
		"malformed setting":    {"scan", "x.png", nil, []string{"=3"}, bad},
		"dash setting":         {"scan", "x.png", nil, []string{"-o=x"}, bad},
		"edge without value":   {"scan", "x.png", nil, []string{"x"}, bad},
		"own option":           {"scan", "x.png", nil, []string{"output-file=y"}, bad},
		"option without value": {"scan", "x.png", nil, []string{"mode", "resolution=75"}, option},
		"button with a value":  {"scan", "x.png", nil, []string{"button=3"}, option},
		"short option name":    {"scan", "x.png", nil, []string{"res=75"}, option},
		"occupied":             {"scan", "old.png", nil, nil, usage(contract.ConfirmationRequired)},
		"no count":             {"batch", "x.png", nil, nil, bad},
		"two counts":           {"batch", "x.png", flags{"count": "1", "until-empty": "true"}, nil, bad},
		"large count":          {"batch", "x.png", flags{"count": "1001"}, nil, bad},
		"start":                {"batch", "x.png", flags{"count": "1", "start": "-1"}, nil, bad},
		"increment":            {"batch", "x.png", flags{"count": "1", "increment": "0"}, nil, bad},
		"batch without a name": {"batch", ".png", flags{"count": "1", "format": "png"}, nil, bad},
		"second page occupied": {"batch", "pages.png", flags{"count": "2"}, nil, usage(contract.ConfirmationRequired)},
		"later page occupied":  {"batch", "pages.png", flags{"until-empty": "true"}, nil, usage(contract.ConfirmationRequired)},
	} {
		t.Run(name, func(t *testing.T) {
			providertest.Refuses(t, Provider, newCall(t, tc.verb, tc.flags, tc.sets, dir+"/"+tc.output), tc.want, dir)
		})
	}
	call := newCall(t, "devices", nil, nil)
	for _, backend := range []string{"net", "escl", "../x"} {
		call.Lists["backend"] = []string{backend}
		if v, _ := run(t, call); v != bad {
			t.Errorf("backend %s: %+v", backend, v)
		}
	}
}

// A number that overflows in scanimage becomes another one, so the scan never starts.
func TestOverflow(t *testing.T) {
	tool(t, `echo 'scanimage: rounded value of resolution from -32768 to 1' >&2`)
	dir := t.TempDir()
	call := newCall(t, "scan", nil, []string{"resolution=99999"}, filepath.Join(dir, "x.png"))
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: client.CodeOptionInvalid, Exit: contract.ExitUsage}, dir)
}

func TestScan(t *testing.T) {
	tool(t, "")
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	t.Chdir(t.TempDir())
	if err := errors.Join(os.MkdirAll("real/deep", 0o700), os.Symlink("real/deep", "link")); err != nil {
		t.Fatal(err)
	}
	for output, file := range map[string]string{"-x.png": "-x.png", "link/../y.tiff": "real/y.tiff", "z.JPG": "z.JPG", "w.ppm": "w.ppm"} {
		if v, got := run(t, newCall(t, "scan", flags{"dry-run": "true"}, nil, output)); v.Exit != 0 || got["overwrite"] != false {
			t.Errorf("dry run of %s: %+v", output, v)
		}
		if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the dry run wrote %s", file)
		}
		v, got := run(t, newCall(t, "scan", nil, nil, output))
		if v.Exit != 0 || got["width"] != 39 || got["height"] != 19 || got["bits_per_pixel"] != 24 {
			t.Errorf("%s: %+v %v", output, v, got)
		}
		if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 || info.Size() != got["bytes_written"] {
			t.Errorf("%s: wrong mode or size: %v", output, err)
		}
	}
	bad := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	providertest.Refuses(t, Provider, newCall(t, "scan", nil, nil, "none/../z.png"), bad, "real")
	if v, _ := run(t, newCall(t, "scan", flags{"force": "true"}, nil, "-x.png")); v.Exit != 0 {
		t.Errorf("replacement: %+v", v)
	}
	if got := names(t, "."); got != "-x.png link real w.ppm z.JPG" {
		t.Errorf("leftover files: %s", got)
	}
}

// A tool that exits 0 with a cut, wrong, or missing image publishes nothing.
func TestBadImages(t *testing.T) {
	for name, script := range map[string]string{
		"cut":     `/usr/bin/head -c 90 "$DATA/color.$format" > "$out"; /bin/cat "$DATA/scan.txt" >&2`,
		"other":   `/bin/cat "$DATA/color.pnm" > "$out"; /bin/cat "$DATA/scan.txt" >&2`,
		"size":    `/bin/cat "$DATA/color.$format" > "$out"; echo 'scanimage: scanning image of size 40x19 pixels at 24 bits/pixel' >&2`,
		"silent":  `/bin/cat "$DATA/color.$format" > "$out"`,
		"missing": `/bin/cat "$DATA/scan.txt" >&2`,
	} {
		tool(t, `if [ "$mode" = scan ]; then `+script+`; exit 0; fi`)
		dir := t.TempDir()
		output := writeFile(t, filepath.Join(dir, "x.png"), "old")
		v, _ := run(t, newCall(t, "scan", flags{"force": "true"}, nil, output))
		raw, _ := os.ReadFile(output)
		if v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime || string(raw) != "old" || names(t, dir) != "x.png" {
			t.Errorf("%s: %+v, %s", name, v, names(t, dir))
		}
	}
}

func TestCompetingWriter(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "x.png")
	tool(t, `if [ "$mode" = scan ]; then echo other > '`+output+`.new'; /bin/mv -f '`+output+`.new' '`+output+`'; fi`)
	if v, _ := run(t, newCall(t, "scan", nil, nil, output)); v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
		t.Errorf("new output: %+v", v)
	}
	if v, _ := run(t, newCall(t, "scan", flags{"force": "true"}, nil, output)); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Errorf("replaced output: %+v", v)
	}
	if raw, _ := os.ReadFile(output); string(raw) != "other\n" {
		t.Errorf("the other writer lost its file: %q", raw)
	}
}

// The fake feeder holds two pages.
func TestBatch(t *testing.T) {
	tool(t, "")
	incomplete := contract.Verdict{Lead: client.CodeBatchIncomplete, Exit: contract.ExitRuntime}
	for name, tc := range map[string]struct {
		flags flags
		want  contract.Verdict
		files string
	}{
		"count":       {flags{"count": "2", "start": "5", "increment": "3"}, contract.Verdict{}, "50%-005.png 50%-008.png"},
		"until empty": {flags{"until-empty": "true"}, contract.Verdict{}, "50%-001.png 50%-002.png"},
		"too few":     {flags{"count": "3"}, incomplete, "50%-001.png 50%-002.png"},
		"dry run":     {flags{"count": "2", "dry-run": "true"}, contract.Verdict{}, ""},
		"open plan":   {flags{"until-empty": "true", "dry-run": "true"}, contract.Verdict{}, ""},
	} {
		dir := filepath.Join(t.TempDir(), "a%d")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		v, data := run(t, newCall(t, "batch", tc.flags, nil, filepath.Join(dir, "50%.png")))
		if v != tc.want || names(t, dir) != tc.files {
			t.Errorf("%s: %+v, %s", name, v, names(t, dir))
		}
		if tc.want.Exit == 0 && tc.files != "" && (data["pages"] != 2 || data["feeder_empty"] != (name == "until empty")) {
			t.Errorf("%s: %v", name, data)
		}
	}
}

// Pages that are complete stay saved when the scanner stops answering.
func TestBatchTimeout(t *testing.T) {
	tool(t, `if [ "$mode" = batch ]; then /bin/cat "$DATA/color.$format" > "$(printf "$out" 1)"; exec /bin/sleep 60; fi`)
	dir := t.TempDir()
	v, _ := run(t, newCall(t, "batch", flags{"count": "2", "timeout": "2"}, nil, filepath.Join(dir, "p.png")))
	if v.Lead != client.CodeBatchIncomplete || names(t, dir) != "p-001.png" {
		t.Errorf("%+v, %s", v, names(t, dir))
	}
	want, _ := os.ReadFile("client/testdata/color.png")
	if got, _ := os.ReadFile(filepath.Join(dir, "p-001.png")); !bytes.Equal(got, want) || strings.Contains(names(t, dir), ".ncly") {
		t.Error("the saved page differs")
	}
}
