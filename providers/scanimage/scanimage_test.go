package scanimage

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/scanimage/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// fake answers with the files that the real scanimage wrote in client/testdata and sources.
// EXTRA can act before each run but the probe and the plain list of options.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo 'scanimage (sane-backends) 1.4.0; backend version 1.4.0'; exit 0; fi
set_count=0 count=0 start=1 step=1
for a in "$@"; do case "$a" in
-f) mode=list;; -A) mode=options;; -n) mode=check;;
--output-file=*) mode=scan; out="${a#*=}";; --batch=*) mode=batch; out="${a#*=}";;
--batch-count=*) count="${a#*=}";; --batch-start=*) start="${a#*=}";; --batch-increment=*) step="${a#*=}";;
--format=*) format="${a#*=}";; --device-name=*|-v) ;; *) set_count=1;; esac; done
if [ "$mode" = options ] && [ "$set_count" = 0 ]; then exec /bin/cat "$OPTIONS"; fi
EXTRA
case "$mode" in
list) printf 'test:0\037Noname\037frontend-tester\037virtual device\036default device is ` + "`" + `%s'"'"'\n' "$SANE_DEFAULT_DEVICE";;
options) exec /bin/cat "$OPTIONS";;
scan) /bin/cat "$DATA/color.$format" > "$out"; /bin/cat "$DATA/scan.txt" >&2;;
batch) n=$start; i=0
  while [ $i -lt $count ]; do
    if [ $i = 2 ]; then echo 'scanimage: sane_start: Document feeder out of documents' >&2; exit 7; fi
    /bin/cat "$DATA/color.$format" > "$(printf "$out" "$n")"; /bin/cat "$DATA/scan.txt" >&2
    n=$((n+step)); i=$((i+1))
  done;;
esac
exit 0
`

func tool(t *testing.T, extra string) {
	t.Helper()
	data, err := filepath.Abs("client/testdata")
	if err != nil {
		t.Fatal(err)
	}
	options, err := filepath.Abs("sources/scanimage-test-options.txt")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := strings.Replace(fake, "set_count=0", "DATA='"+data+"' OPTIONS='"+options+"' set_count=0", 1)
	if err := os.WriteFile(filepath.Join(bin, "scanimage"), []byte(strings.Replace(script, "EXTRA", extra, 1)), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("SANE_CONFIG_DIR", t.TempDir())
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

type flags = map[string]string

func newCall(t *testing.T, verb string, f flags, sets []string, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	all := flags{}
	if verb != "devices" {
		all["device"] = "test"
	}
	for name, value := range f {
		all[name] = value
	}
	return provider.Call{
		Path: "scanimage " + verb, Args: args, Flags: all, Lists: map[string][]string{"set": sets},
		JSON: true, Printer: bundle.Printer("en"),
	}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
}

func writeFile(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, e := range entries {
		list = append(list, e.Name())
	}
	return strings.Join(list, " ")
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for _, verb := range []string{"scan", "batch"} {
		f := flags{}
		if verb == "batch" {
			f["count"] = "1"
		}
		providertest.Refuses(t, Provider, newCall(t, verb, f, nil, filepath.Join(dir, "x.png")), want, dir)
	}
	for _, verb := range []string{"devices", "options", "check"} {
		if v, _ := run(t, newCall(t, verb, nil, nil)); v != want {
			t.Errorf("%s: %+v", verb, v)
		}
	}
}

func TestReads(t *testing.T) {
	tool(t, `if [ "$set_count" = 1 ]; then echo 'scanimage: rounded value of resolution from 75.6 to 76' >&2; fi`)
	if v, data := run(t, newCall(t, "devices", nil, nil)); v.Exit != 0 || data["count"] != 1 || data["devices"].([]fields)[0]["name"] != "test:0" {
		t.Errorf("devices: %+v %v", v, data)
	}
	sets := []string{"resolution=75.6"}
	if v, data := run(t, newCall(t, "options", nil, sets)); v.Exit != 0 || data["count"] != 48 || data["adjusted_count"] != 1 {
		t.Errorf("options: %+v %v %v", v, data["count"], data["adjusted"])
	}
	v, data := run(t, newCall(t, "check", nil, sets))
	if v.Exit != 0 || data["settings_count"] != 1 || data["adjusted"].([]fields)[0]["requested"] != "75.6" {
		t.Errorf("check: %+v %v", v, data)
	}
}

// A failure names its cause, and not a note that scanimage adds with -v.
func TestFailureText(t *testing.T) {
	tool(t, `if [ "$mode" = scan ]; then echo 'libpng error: No IDATs written into file' >&2; /bin/cat "$DATA/scan.txt" >&2; exit 1; fi`)
	call := newCall(t, "scan", nil, nil, filepath.Join(t.TempDir(), "x.png"))
	out := Provider.Handlers[call.Path](t.Context(), call)
	if len(out.Errors) != 1 || !strings.Contains(out.Errors[0].Message, "No IDATs") {
		t.Errorf("%+v", out.Errors)
	}
}

// Each command prints its answer without --json, and no control character of the scanner.
func TestHumanOutput(t *testing.T) {
	tool(t, `if [ "$mode" = list ]; then printf 'a\033[31m\037b\037c\037d\036default device is `+"`"+`none'"'"'\n'; exit 0; fi`)
	dir := t.TempDir()
	for _, tc := range []struct {
		verb, want string
		flags      flags
		args       []string
	}{
		{"devices", "Scanners: 1", nil, nil},
		{"options", "resolution 1..1200dpi (in steps of 1) = 50 (active)", nil, nil},
		{"check", "The scanner accepts these settings.", nil, nil},
		{"scan", "39 x 19 pixels", nil, []string{filepath.Join(dir, "a.png")}},
		{"scan", "Would write", flags{"dry-run": "true"}, []string{filepath.Join(dir, "b.png")}},
		{"batch", "The document feeder is empty.", flags{"until-empty": "true"}, []string{filepath.Join(dir, "c.png")}},
	} {
		var stdout bytes.Buffer
		call := newCall(t, tc.verb, tc.flags, nil, tc.args...)
		call.JSON, call.Stdout = false, &stdout
		v, _ := run(t, call)
		if v.Exit != 0 || !strings.Contains(stdout.String(), tc.want) || strings.Contains(stdout.String(), "\x1b") {
			t.Errorf("%s: %+v %q", tc.verb, v, stdout.String())
		}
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
		for verb, f := range map[string]flags{"scan": {"force": "true"}, "batch": {"force": "true", "count": "2"}} {
			dir, marker := t.TempDir(), filepath.Join(t.TempDir(), "started")
			writeFile(t, filepath.Join(dir, "x.png"), "old")
			tool(t, `if [ -n "$out" ]; then : > '`+marker+`'; exec /bin/sleep 60; fi`)
			call := newCall(t, verb, f, nil, filepath.Join(dir, "x.png"))
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers[call.Path](ctx, call)
			})
		}
	}
}

func verdict(code contract.Code, exit contract.ExitCode) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: exit}
}

func TestToolRefusals(t *testing.T) {
	dir := t.TempDir()
	usage, failed := contract.ExitUsage, contract.ExitRuntime
	for text, want := range map[string]contract.Verdict{
		"open of device test failed: Invalid argument":                   verdict(client.CodeDeviceUnavailable, usage),
		"open of device test failed: Device busy":                        verdict(client.CodeNotReady, contract.ExitHuman),
		"open of device test failed: Access to resource has been denied": verdict(client.CodeAccessDenied, contract.ExitHuman),
		"setting of option --mode failed (Invalid argument)":             verdict(client.CodeOptionInvalid, usage),
		"option --resolution: bad option value (rest of option: )":       verdict(client.CodeOptionInvalid, usage),
		"option '--mode' requires an argument":                           verdict(client.CodeOptionInvalid, usage),
		"failed to set option --mode to automatic (Invalid argument)":    verdict(client.CodeOptionInvalid, usage),
		"attempted to set inactive option three-pass":                    verdict(client.CodeOptionInvalid, usage),
		"sane_read: Document feeder jammed":                              verdict(client.CodeNotReady, contract.ExitHuman),
		"sane_start: Document feeder out of documents":                   verdict(client.CodeNotReady, contract.ExitHuman),
		"sane_read: Scanner cover is open":                               verdict(client.CodeNotReady, contract.ExitHuman),
		"sane_read: Error during device I/O":                             verdict(contract.Runtime, failed),
		"boom":                                                           verdict(contract.Runtime, failed),
	} {
		t.Run(text, func(t *testing.T) {
			tool(t, `echo "scanimage: `+text+`" >&2; exit 1`)
			for verb, f := range map[string]flags{"scan": {}, "batch": {"count": "2"}} {
				providertest.Refuses(t, Provider, newCall(t, verb, f, nil, filepath.Join(dir, "x.png")), want, dir)
			}
			if v, _ := run(t, newCall(t, "check", nil, nil)); v != want {
				t.Errorf("check: %+v", v)
			}
		})
	}
}
