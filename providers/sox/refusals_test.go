package sox

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/sox/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestUsage(t *testing.T) {
	tool(t, "")
	dir := inputs(t)
	in := []string{"tone.wav", "x.wav"}
	bare := []string{"tone.raw", "x.wav"}
	for name, tc := range map[string]struct {
		verb  string
		flags flags
		lists lists
		args  []string
	}{
		"address":            {"convert", nil, nil, []string{"http://host/a.wav", "x.wav"}},
		"pipe":               {"convert", nil, nil, []string{"|echo.wav", "x.wav"}},
		"folder":             {"convert", nil, nil, []string{".", "x.wav"}},
		"input type":         {"convert", nil, nil, []string{"points.txt", "x.wav"}},
		"output type":        {"convert", nil, nil, []string{"tone.wav", "x.m4a"}},
		"same path":          {"convert", flags{"force": "true"}, nil, []string{"tone.wav", "./tone.wav"}},
		"missing folder":     {"convert", nil, nil, []string{"tone.wav", "no/x.wav"}},
		"bare rate":          {"convert", nil, nil, bare},
		"bare encoding":      {"convert", flags{"input-rate": "8000"}, nil, bare},
		"bare bits order":    {"convert", flags{"input-rate": "8000", "input-bits": "16", "input-encoding": "signed-integer", "input-reverse-bits": "true"}, nil, bare},
		"header":             {"convert", flags{"input-rate": "8000"}, nil, in},
		"bare output":        {"convert", nil, nil, []string{"tone.wav", "x.raw"}},
		"bare channels":      {"convert", flags{"rate": "8000"}, nil, []string{"tone.wav", "x.s16"}},
		"bare output layout": {"convert", flags{"rate": "8000", "channels": "1"}, nil, []string{"tone.wav", "x.raw"}},
		"rate":               {"convert", flags{"rate": "nan"}, nil, in},
		"channels":           {"convert", flags{"channels": "0"}, nil, in},
		"bits":               {"convert", flags{"bits": "65"}, nil, in},
		"bits order":         {"convert", flags{"reverse-bits": "true"}, nil, in},
		"bytes order":        {"convert", flags{"endian": "big"}, nil, []string{"tone.wav", "x.flac"}},
		"other bits":         {"convert", flags{"bits": "24"}, nil, in},
		"other rate":         {"convert", flags{"rate": "44100"}, nil, in},
		"mono type":          {"convert", flags{"channels": "2"}, nil, []string{"tone.wav", "x.gsm"}},
		"volume":             {"convert", flags{"volume": "inf"}, nil, in},
		"norm":               {"convert", flags{"norm": "3"}, nil, in},
		"compression":        {"convert", flags{"compression": "nan"}, nil, in},
		"mp3 comment":        {"convert", nil, lists{"comment": {"Title=日本"}}, []string{"tone.wav", "x.mp3"}},
		"one input":          {"combine", nil, nil, []string{"x.wav", "tone.wav"}},
		"volumes":            {"combine", nil, lists{"volume": {"1"}}, []string{"x.wav", "tone.wav", "tone.wav"}},
		"effect file":        {"effect", nil, lists{"effect": {"fir none"}}, in},
		"effect bare":        {"effect", nil, lists{"effect": {"bass 3"}}, []string{"tone.raw", "x.wav"}},
		"split":              {"split", nil, nil, in},
		"split both":         {"split", flags{"every": "1", "silence": "1"}, nil, in},
		"split threshold":    {"split", flags{"every": "1", "threshold": "1"}, nil, in},
		"length":             {"generate", flags{"length": "0"}, nil, []string{"x.wav"}},
		"wave":               {"generate", flags{"length": "1"}, lists{"tone": {"bell 440"}}, []string{"x.wav"}},
		"wave value":         {"generate", flags{"length": "1"}, lists{"tone": {"sine 440 : newfile"}}, []string{"x.wav"}},
		"wave channels":      {"generate", flags{"length": "1", "channels": "2"}, lists{"tone": {"sine 440"}}, []string{"x.wav"}},
		"device":             {"record", flags{"seconds": "1", "device": "|x"}, nil, []string{"x.wav"}},
		"play device":        {"play", flags{"device": "http://x"}, nil, []string{"tone.wav"}},
		"seconds":            {"record", flags{"seconds": "0"}, nil, []string{"x.wav"}},
		"amount":             {"noise reduce", flags{"profile": "points.txt", "amount": "2"}, nil, in},
		"width":              {"spectrogram", flags{"width": "50"}, nil, []string{"tone.wav", "x.png"}},
		"start":              {"spectrogram", flags{"start": "5"}, nil, []string{"tone.wav", "x.png"}},
		"blocks":             {"spectrum", flags{"blocks": "0"}, nil, []string{"tone.wav", "x.tsv"}},
		"program":            {"plot", flags{"effect": "bass 3", "program": "r"}, nil, []string{"x.plt"}},
		"window":             {"stats", flags{"window": "0"}, nil, []string{"tone.wav"}},
		"list name":          {"list", nil, nil, []string{"effects", "bell"}},
	} {
		t.Run(name, func(t *testing.T) {
			refuses(t, newCall(t, tc.verb, tc.flags, tc.lists, tc.args...), usage(contract.UsageInvalid), dir)
		})
	}
}

func TestEffectRefusals(t *testing.T) {
	tool(t, "")
	dir := inputs(t)
	for _, text := range []string{
		"", "'bass 3", "bell", "stat", "spectrogram -o x", "newfile", "bass 3 : newfile", "gain 3 bass", "bass `id`", "bass $HOME", "repeat -", "synth 0 sine", "synth -n 0 sine", "fir", "fir -", "fir points.txt 1", "firfit", "ladspa", "ladspa -r",
	} {
		t.Run(text, func(t *testing.T) {
			refuses(t, newCall(t, "effect", nil, lists{"effect": {text}}, "tone.wav", "x.wav"), usage(client.CodeEffectInvalid), dir)
		})
	}
	refuses(t, newCall(t, "play", nil, lists{"effect": {"stat"}}, "tone.wav"), usage(client.CodeEffectInvalid), dir)
}

func TestAudioRefusals(t *testing.T) {
	tool(t, "")
	dir := inputs(t)
	for _, name := range []string{"cut.wav", "noise.wav"} {
		for verb, args := range map[string][]string{"convert": {name, "x.wav"}, "combine": {"x.wav", "tone.wav", name}, "inspect": {"tone.wav", name}, "stats": {name}, "play": {name}, "spectrogram": {name, "x.png"}} {
			refuses(t, newCall(t, verb, nil, nil, args...), usage(client.CodeAudioInvalid), dir)
		}
	}
	for _, name := range []string{"stereo.wav", "fast.wav"} {
		refuses(t, newCall(t, "combine", nil, nil, "x.wav", "tone.wav", name), usage(client.CodeInputMismatch), dir)
	}
	refuses(t, newCall(t, "convert", nil, nil, "tone.wav", "old.wav"), usage(contract.ConfirmationRequired), dir)
	t.Setenv("RESULT", "empty")
	refuses(t, newCall(t, "effect", nil, lists{"effect": {"vad"}}, "tone.wav", "x.wav"), usage(client.CodeNoAudio), dir)
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := inputs(t)
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	in := []string{"tone.wav", "x.wav"}
	for verb, tc := range map[string]struct {
		flags flags
		args  []string
	}{
		"convert": {nil, in}, "combine": {nil, []string{"x.wav", "tone.wav", "tone.wav"}}, "effect": {nil, in}, "split": {flags{"every": "1"}, in},
		"generate": {flags{"length": "1"}, in[1:]}, "record": {flags{"seconds": "1"}, in[1:]}, "noise profile": {nil, in}, "noise reduce": {flags{"profile": "points.txt"}, in},
		"spectrogram": {nil, in}, "spectrum": {nil, in}, "plot": {flags{"effect": "bass 3"}, in[1:]}, "inspect": {nil, in[:1]}, "stats": {nil, in[:1]}, "play": {nil, in[:1]}, "list": {nil, []string{"effects"}},
	} {
		refuses(t, newCall(t, verb, tc.flags, nil, tc.args...), want, dir)
	}
	if _, err := os.Stat("x.wav"); err == nil {
		t.Error("a file was written")
	}
}
