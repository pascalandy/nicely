package songsee

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/songsee/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusals(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.wav"), "sound")
	writeFile(t, filepath.Join(dir, "old.png"), "old")
	writeFile(t, filepath.Join(dir, "sound.png"), "sound")
	writeFile(t, filepath.Join(dir, "empty.wav"), "")
	writeFile(t, filepath.Join(dir, "cut.mp3"), "\xFF\xFB\x90\x00sound")
	if err := os.Symlink(input, filepath.Join(dir, "alias.png")); err != nil {
		t.Fatal(err)
	}
	type flags = map[string]string
	for name, tc := range map[string]struct {
		input, output string
		flags         flags
		views         []string
		code          contract.Code
	}{
		"missing input":    {"none.wav", "x.png", nil, nil, contract.UsageInvalid},
		"folder input":     {".", "x.png", nil, nil, contract.UsageInvalid},
		"extension":        {"a.wav", "x.gif", nil, nil, contract.UsageInvalid},
		"no extension":     {"a.wav", "x", nil, nil, contract.UsageInvalid},
		"no folder":        {"a.wav", "none/x.png", nil, nil, contract.UsageInvalid},
		"input as output":  {"sound.png", "sound.png", flags{"force": "true"}, nil, contract.UsageInvalid},
		"link to input":    {"a.wav", "alias.png", flags{"force": "true"}, nil, contract.UsageInvalid},
		"repeated view":    {"a.wav", "x.png", nil, []string{"mel", "mel"}, contract.UsageInvalid},
		"unknown view":     {"a.wav", "x.png", nil, []string{"wave"}, contract.UsageInvalid},
		"unknown style":    {"a.wav", "x.png", flags{"style": "red"}, nil, contract.UsageInvalid},
		"small width":      {"a.wav", "x.png", flags{"width": "63"}, nil, contract.UsageInvalid},
		"large height":     {"a.wav", "x.png", flags{"height": "16385"}, nil, contract.UsageInvalid},
		"many pixels":      {"a.wav", "x.png", flags{"width": "10000", "height": "10000"}, nil, contract.UsageInvalid},
		"odd window":       {"a.wav", "x.png", flags{"window": "1000"}, nil, contract.UsageInvalid},
		"zero hop":         {"a.wav", "x.png", flags{"hop": "0"}, nil, contract.UsageInvalid},
		"negative start":   {"a.wav", "x.png", flags{"start": "-1"}, nil, contract.UsageInvalid},
		"NaN start":        {"a.wav", "x.png", flags{"start": "NaN"}, nil, contract.UsageInvalid},
		"start at the end": {"a.wav", "x.png", flags{"start": "2"}, nil, contract.UsageInvalid},
		"zero duration":    {"a.wav", "x.png", flags{"duration": "0"}, nil, contract.UsageInvalid},
		"short duration":   {"a.wav", "x.png", flags{"duration": "0.00001"}, nil, contract.UsageInvalid},
		"reversed band":    {"a.wav", "x.png", flags{"min-freq": "200", "max-freq": "100"}, nil, contract.UsageInvalid},
		"zero band":        {"a.wav", "x.png", flags{"max-freq": "0"}, nil, contract.UsageInvalid},
		"high band":        {"a.wav", "x.png", flags{"max-freq": "11026"}, nil, contract.UsageInvalid},
		"narrow band":      {"a.wav", "x.png", flags{"min-freq": "5000", "max-freq": "5001"}, nil, contract.UsageInvalid},
		"unused band":      {"a.wav", "x.png", flags{"min-freq": "200"}, []string{"chroma"}, contract.UsageInvalid},
		"occupied":         {"a.wav", "old.png", nil, nil, contract.ConfirmationRequired},
		"empty file":       {"empty.wav", "x.png", nil, nil, client.CodeInputInvalid},
		"cut MP3":          {"cut.mp3", "x.png", nil, nil, client.CodeInputInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			call := newCall(t, tc.flags, dir+"/"+tc.input, dir+"/"+tc.output)
			call.Lists = map[string][]string{"view": tc.views}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}

func TestToolRefusals(t *testing.T) {
	bad := contract.Verdict{Lead: client.CodeInputInvalid, Exit: contract.ExitUsage}
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for name, tc := range map[string]struct {
		script string
		want   contract.Verdict
	}{
		"damaged":       {`echo "songsee: wav: incomplete sample frame" >&2; exit 1`, bad},
		"not a number":  {`echo "songsee: non-finite loudness sample" >&2; exit 1`, bad},
		"other format":  {`echo "songsee: unsupported audio format; ffmpeg fallback failed" >&2; exit 1`, contract.Verdict{Lead: client.CodeFormatUnsupported, Exit: contract.ExitUsage}},
		"unknown error": {`echo "songsee: cannot allocate memory" >&2; exit 1`, failed},
		"silent error":  {`exit 2`, failed},
		"no report":     {`report() { :; }`, failed},
		"no image":      {`report; exit 0`, failed},
		"cut image":     {`[ $kind = probe ] || { report; exec /usr/bin/head -c 100 "$DATA/png"; }`, failed},
		"other image":   {`[ $kind = probe ] || kind=jpg`, failed},
		"other part":    {`[ $kind = probe ] || slice='slice: 0.00s + 0.10s => 2205 samples'`, failed},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			dir := t.TempDir()
			input, output := writeFile(t, filepath.Join(dir, "a.wav"), "sound"), writeFile(t, filepath.Join(dir, "x.png"), "old")
			providertest.Refuses(t, Provider, newCall(t, map[string]string{"force": "true"}, input, output), tc.want, dir)
		})
	}
}

func TestMP3SampleCount(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	frame := "\xFF\xFB\x90\x00" + string(make([]byte, 413))
	input := writeFile(t, filepath.Join(dir, "a.mp3"), frame+frame)
	want := contract.Verdict{Lead: client.CodeInputInvalid, Exit: contract.ExitUsage}
	providertest.Refuses(t, Provider, newCall(t, nil, input, filepath.Join(dir, "x.png")), want, dir)
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.wav"), "sound")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	providertest.Refuses(t, Provider, newCall(t, nil, input, filepath.Join(dir, "x.png")), want, dir)
}
