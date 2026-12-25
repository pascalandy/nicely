package qrencode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/qrencode/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusals(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	note, nul, empty := writeFile(t, at("note.txt"), "note"), writeFile(t, at("nul"), "a\x00b"), writeFile(t, at("empty"), "")
	huge := writeFile(t, at("huge"), strings.Repeat("1", 113_441))
	old := writeFile(t, at("old.png"), "old")
	writeFile(t, at("pages-02.png"), "old")
	if err := os.Symlink(note, at("alias.png")); err != nil {
		t.Fatal(err)
	}
	type flags = map[string]string
	for name, tc := range map[string]struct {
		verb, output string
		flags        flags
		code         contract.Code
	}{
		"no data":              {"encode", "x.png", flags{}, contract.UsageInvalid},
		"two sources":          {"encode", "x.png", flags{"text": "a", "input": note}, contract.UsageInvalid},
		"missing input":        {"encode", "x.png", flags{"input": at("missing")}, contract.UsageInvalid},
		"folder input":         {"encode", "x.png", flags{"input": dir}, contract.UsageInvalid},
		"empty input":          {"encode", "x.png", flags{"input": empty}, contract.UsageInvalid},
		"NUL byte":             {"encode", "x.png", flags{"input": nul}, contract.UsageInvalid},
		"both modes":           {"encode", "x.png", flags{"text": "a", "ignore-case": "true", "eight-bit": "true"}, contract.UsageInvalid},
		"no format":            {"encode", "x.jpg", flags{"text": "a"}, contract.UsageInvalid},
		"level":                {"micro", "x.png", flags{"text": "1", "level": "H"}, contract.UsageInvalid},
		"version":              {"encode", "x.png", flags{"text": "a", "symbol-version": "41"}, contract.UsageInvalid},
		"micro version":        {"micro", "x.png", flags{"text": "1", "symbol-version": "5"}, contract.UsageInvalid},
		"strict alone":         {"encode", "x.png", flags{"text": "a", "strict-version": "true"}, contract.UsageInvalid},
		"size":                 {"encode", "x.png", flags{"text": "a", "size": "0"}, contract.UsageInvalid},
		"margin":               {"encode", "x.png", flags{"text": "a", "margin": "-1"}, contract.UsageInvalid},
		"DPI":                  {"encode", "x.png", flags{"text": "a", "dpi": "0"}, contract.UsageInvalid},
		"DPI of EPS":           {"encode", "x.eps", flags{"text": "a", "dpi": "90"}, contract.UsageInvalid},
		"color":                {"encode", "x.png", flags{"text": "a", "foreground": "red"}, contract.UsageInvalid},
		"same colors":          {"encode", "x.png", flags{"text": "a", "foreground": "FFFFFF"}, contract.UsageInvalid},
		"alpha in EPS":         {"encode", "x.eps", flags{"text": "a", "foreground": "00000080"}, contract.UsageInvalid},
		"color in XPM":         {"encode", "x.xpm", flags{"text": "a", "foreground": "112233"}, contract.UsageInvalid},
		"too wide":             {"encode", "x.png", flags{"text": "a", "size": "1000"}, contract.UsageInvalid},
		"no folder":            {"encode", "none/x.png", flags{"text": "a"}, contract.UsageInvalid},
		"folder output":        {"encode", "", flags{"text": "a", "format": "png"}, contract.UsageInvalid},
		"input as output":      {"encode", "note.txt", flags{"input": note, "format": "png", "force": "true"}, contract.UsageInvalid},
		"link to input":        {"encode", "alias.png", flags{"input": note, "force": "true"}, contract.UsageInvalid},
		"split version":        {"split", "x.png", flags{"text": "a"}, contract.UsageInvalid},
		"split name":           {"split", ".png", flags{"text": "a", "format": "png", "symbol-version": "1"}, contract.UsageInvalid},
		"occupied":             {"encode", "old.png", flags{"text": "a"}, contract.ConfirmationRequired},
		"second page occupied": {"split", "pages.png", flags{"text": "a", "symbol-version": "1"}, contract.ConfirmationRequired},
		"huge input":           {"encode", "x.png", flags{"input": huge}, client.CodeDataTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			call := newCall(t, tc.verb, tc.flags, dir+"/"+tc.output)
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
	for name, f := range map[string]flags{"style": {"text": "a", "style": "x"}, "no data": {}, "margin": {"text": "a", "margin": "x"}, "wide margin": {"text": "a", "margin": "101"}} {
		if v, _ := run(t, newCall(t, "show", f)); v.Lead != contract.UsageInvalid || v.Exit != contract.ExitUsage {
			t.Errorf("show %s: %+v", name, v)
		}
	}
	if raw, err := os.ReadFile(old); err != nil || string(raw) != "old" {
		t.Error("the old file changed")
	}
}

func TestToolRefusals(t *testing.T) {
	dir := t.TempDir()
	for name, tc := range map[string]struct {
		script string
		want   contract.Verdict
	}{
		"too large": {"echo 'Failed to encode the input data: Input data too large' >&2; exit 1", contract.Verdict{Lead: client.CodeDataTooLarge, Exit: contract.ExitUsage}},
		"unknown":   {"echo boom >&2; exit 1", contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		"silent":    {"exit 0", contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		"drift":     {"echo '#?'; exit 0", contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			for _, verb := range []string{"encode", "micro", "split"} {
				call := newCall(t, verb, map[string]string{"text": "a", "symbol-version": "1"}, filepath.Join(dir, "x.png"))
				providertest.Refuses(t, Provider, call, tc.want, dir)
			}
			if v, _ := run(t, newCall(t, "show", map[string]string{"text": "a"})); v != tc.want {
				t.Errorf("show: %+v", v)
			}
		})
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for _, verb := range []string{"encode", "micro", "split"} {
		call := newCall(t, verb, map[string]string{"text": "1", "symbol-version": "1"}, filepath.Join(dir, "x.png"))
		providertest.Refuses(t, Provider, call, want, dir)
	}
	if v, _ := run(t, newCall(t, "show", map[string]string{"text": "1"})); v != want {
		t.Errorf("show: %+v", v)
	}
}
