package mediainfo

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/mediainfo/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

var failed = contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}

func refusal(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

func TestRefusals(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.avi"), "x")
	writeFile(t, filepath.Join(dir, "old"), "old")
	writeFile(t, filepath.Join(dir, "list"), "#EXTM3U\nMMSH://host/a\n")
	writeFile(t, filepath.Join(dir, "wide"), "m\x00m\x00s\x00:\x00/\x00/\x00h\x00")
	if err := os.Symlink(input, filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	usage := contract.UsageInvalid
	for name, tc := range map[string]struct {
		verb, input, output string
		flags               flags
		code                contract.Code
	}{
		"missing input":   {"report", "none", "x", nil, usage},
		"folder input":    {"report", ".", "x", nil, usage},
		"address":         {"report", "http://a", "x", nil, usage},
		"no folder":       {"report", "a.avi", "none/x", nil, usage},
		"parent of none":  {"report", "a.avi", "none/../x", nil, usage},
		"input as output": {"report", "a.avi", "a.avi", flags{"force": "true"}, usage},
		"link to input":   {"report", "a.avi", "alias", flags{"force": "true"}, usage},
		"fast":            {"report", "a.avi", "x", flags{"parse-speed": "1.1"}, usage},
		"no number":       {"report", "a.avi", "x", flags{"parse-speed": "NaN"}, usage},
		"unknown format":  {"report", "a.avi", "x", flags{"format": "svg"}, usage},
		"slow":            {"report", "a.avi", "x", flags{"parse-speed": "-0.1"}, usage},
		"program 65536":   {"program", "a.avi", "x", flags{"program": "65536"}, usage},
		"program quote":   {"program", "a.avi", "x\"y", flags{"program": "1"}, usage},
		"cover 0, old":    {"cover", "a.avi", "old", flags{"index": "0"}, usage},
		"program 0, old":  {"program", "a.avi", "old", flags{"program": "0"}, usage},
		"format, old":     {"graph", "a.avi", "old", flags{"format": "png"}, usage},
		"cover 0":         {"cover", "a.avi", "x", flags{"index": "0"}, usage},
		"cover 3":         {"cover", "a.avi", "x", flags{"index": "3"}, usage},
		"program 0":       {"program", "a.avi", "x", flags{"program": "0"}, usage},
		"program path":    {"program", "a.avi", "x;y", flags{"program": "1"}, usage},
		"occupied":        {"trace", "a.avi", "old", nil, contract.ConfirmationRequired},
		"no stream":       {"program", "a.avi", "x", flags{"program": "1"}, client.CodeNoContent},
		"no image":        {"report", "a.avi", "x", flags{"format": "niso"}, client.CodeNoContent},
		"mms":             {"report", "list", "x", nil, client.CodeRemoteReference},
		"mms in UTF-16":   {"cover", "wide", "x", nil, client.CodeRemoteReference},
	} {
		t.Run(name, func(t *testing.T) {
			providertest.Refuses(t, Provider, newCall(t, tc.verb, tc.flags, dir+"/"+tc.input, dir+"/"+tc.output), refusal(tc.code), dir)
		})
	}
}

func TestToolRefusals(t *testing.T) {
	empty := `case "$all" in *JSON*) ;; *) `
	cutFile := `case "$all" in *JSON*) echo '{"media":{"track":[{"@type":"General","Format":"AVI","FileSize":"1","extra":{"IsTruncated":"Yes"}}]}}'; exit 0;; esac`
	for name, tc := range map[string]struct {
		verb, script string
		want         contract.Verdict
	}{
		"no media":       {"report", `echo '{"media":{"track":[{"@type":"General","FileSize":"1"}]}}'; exit 0`, refusal(client.CodeNotRecognized)},
		"gone":           {"report", `echo 'E: File not found: a' >&2; echo '{"media":null}'; exit 1`, refusal(contract.UsageInvalid)},
		"locked":         {"trace", `echo 'E: File can not be opened: a' >&2; exit 1`, refusal(contract.UsageInvalid)},
		"no graph":       {"graph", empty + `printf 'graph {\n message [shape=plaintext, x]\n}\n'; exit 0;; esac`, refusal(client.CodeNoContent)},
		"other graph":    {"graph", empty + `printf 'graph {\n}\n'; exit 0;; esac`, failed},
		"empty report":   {"report", empty + `exit 0;; esac`, failed},
		"blank report":   {"report", empty + `echo; exit 0;; esac`, failed},
		"no trace":       {"trace", empty + `echo; exit 0;; esac`, refusal(client.CodeNoContent)},
		"no cover":       {"cover", empty + `echo; exit 0;; esac`, refusal(client.CodeNoContent)},
		"unknown exit":   {"report", `echo odd >&2; exit 3`, failed},
		"unknown error":  {"report", `echo odd >&2; exit 1`, failed},
		"no answer":      {"report", `echo '{"media":null}'; exit 0`, failed},
		"cut answer":     {"report", `printf '{"media":{"track":['; exit 0`, failed},
		"unknown stream": {"report", `echo '{"media":{"track":[{"@type":"General"},{"@type":"New"}]}}'; exit 0`, failed},
		"cut report":     {"report", empty + `printf 'General\nFormat : A'; exit 0;; esac`, failed},
		"cut trace":      {"trace", empty + `printf '000 Wave\n'; exit 0;; esac`, failed},
		"no cover image": {"cover", empty + `echo eHh4; exit 0;; esac`, failed},
		"cover cut file": {"cover", cutFile, refusal(client.CodeNoContent)},
		"cut cover":      {"cover", empty + `echo iVBOR; exit 0;; esac`, failed},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			dir := t.TempDir()
			input := writeFile(t, filepath.Join(dir, "a.avi"), "x")
			old := writeFile(t, filepath.Join(dir, "x"), "old")
			providertest.Refuses(t, Provider, newCall(t, tc.verb, flags{"force": "true"}, input, old), tc.want, dir)
			if v, _ := run(t, newCall(t, tc.verb, flags{"force": "true", "dry-run": "true"}, input, old)); v != tc.want {
				t.Errorf("dry run: %+v", v)
			}
		})
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.avi"), "x")
	template := writeFile(t, filepath.Join(dir, "t"), "Video;x")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	writeFile(t, filepath.Join(dir, "old"), "old")
	for _, verb := range []string{"report", "graph", "trace", "cover", "program"} {
		for _, output := range []string{"x", "old"} {
			providertest.Refuses(t, Provider, newCall(t, verb, flags{"program": "1"}, input, filepath.Join(dir, output)), want, dir)
		}
	}
	for verb, args := range map[string][]string{"inspect": {input}, "query": {input}, "template": {input, template}, "parameters": nil, "formats": nil} {
		if v, _ := run(t, newCall(t, verb, flags{"section": "Video", "field": "Format"}, args...)); v != want {
			t.Errorf("%s: %+v", verb, v)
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
		dir, marker := t.TempDir(), filepath.Join(t.TempDir(), "started")
		output := writeFile(t, filepath.Join(dir, "x"), "old")
		tool(t, `case "$all" in *JSON*) ;; *) : > '`+marker+`'; exec /bin/sleep 60;; esac`)
		call := newCall(t, "report", flags{"force": "true"}, writeFile(t, filepath.Join(dir, "a.avi"), "x"), output)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return write(ctx, call)
		})
	}
}
