package opustools

import (
	"testing"

	"github.com/pascalandy/nicely/providers/opustools/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestToolFailures gives answers that the programs must not give, and keeps the old file each time.
func TestToolFailures(t *testing.T) {
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	bad := func(code contract.Code) contract.Verdict {
		return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
	}
	for name, tc := range map[string]struct {
		verb, script string
		want         contract.Verdict
	}{
		"unknown error":     {"encode", `echo "Error: no memory" >&2; exit 1`, failed},
		"no result":         {"encode", `exit 0`, failed},
		"cut result":        {"encode", `/usr/bin/head -c 300 "$DATA/tone.opus" > "$last"; exit 0`, failed},
		"longer result":     {"encode", `/bin/cat "$DATA/tone.opus" "$DATA/ranges.txt" > "$last"; exit 0`, failed},
		"other result":      {"encode", `result=tone.wav`, failed},
		"bad picture":       {"encode", `echo "Error: invalid picture file: a.png" >&2; exit 1`, bad(client.CodePictureInvalid)},
		"bad icon":          {"encode", `echo "Error: invalid icon file (pictures of type 1 MUST be 32x32 PNGs): a.png" >&2; exit 1`, bad(client.CodePictureInvalid)},
		"damaged FLAC":      {"encode", `echo "ERROR: Could not open FLAC stream." >&2; echo "Error: unsupported input file: a" >&2; exit 1`, bad(client.CodeInputInvalid)},
		"refused input":     {"encode", `echo "Error: unsupported input file: a" >&2; exit 1`, bad(client.CodeFormatUnsupported)},
		"no check values":   {"encode", `ranges=`, failed},
		"few check values":  {"encode", `echo "960, 10, [[" > "$ranges"; ranges=`, failed},
		"unknown exit":      {"decode", `exit 3`, failed},
		"refused Opus":      {"decode", `echo "Failed to open 'x'." >&2; exit 1`, bad(client.CodeInputInvalid)},
		"gap with exit 0":   {"decode", `echo "Warning: Hole in data." >&2`, bad(client.CodeInputInvalid)},
		"error with exit 0": {"decode", `echo "Decoding error." >&2`, bad(client.CodeInputInvalid)},
		"cut sound":         {"decode", `/usr/bin/head -c 1000 "$DATA/$result" > "$last"; exit 0`, failed},
		"raw for WAV":       {"decode", `result=decoded.pcm`, failed},
	} {
		t.Run(name, func(t *testing.T) {
			fakeTools(t, tc.script)
			dir := folder(t)
			input := map[string]string{"encode": "tone.wav", "decode": "tone.opus"}[tc.verb]
			call := newCall(t, tc.verb, flags{"force": "true", "save-range": dir + "/old.opus"}, dir+"/"+input, dir+"/old.wav")
			providertest.Refuses(t, Provider, call, tc.want, dir)
		})
	}
}

func TestMissingPrograms(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := folder(t)
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	providertest.Refuses(t, Provider, newCall(t, "encode", nil, dir+"/tone.wav", dir+"/x.opus"), want, dir)
	providertest.Refuses(t, Provider, newCall(t, "decode", nil, dir+"/tone.opus", dir+"/x.wav"), want, dir)
	infoRefuses(t, dir+"/tone.opus", want)
}

// TestLateChange changes the output while the input is read, before the program starts.
func TestLateChange(t *testing.T) {
	for verb, input := range map[string]string{"encode": "tone.wav", "decode": "tone.opus"} {
		dir := folder(t)
		path := dir + "/old.wav"
		writeFile(t, fakeTools(t, "")+"/first", `echo other > '`+path+`'`)
		call := newCall(t, verb, flags{"force": "true"}, dir+"/"+input, path)
		if v, _ := run(t, call); v.Lead != client.CodeOutputConflict || readFile(t, path) != "other\n" {
			t.Errorf("%s: %+v %q", verb, v, readFile(t, path))
		}
	}
}

// TestMessages gives the texts that a program says with exit 0.
func TestMessages(t *testing.T) {
	for verb, input := range map[string]string{"encode": "tone.wav", "decode": "tone.opus"} {
		dir := folder(t)
		fakeTools(t, `echo "WARNING: one" >&2; echo two >&2`)
		_, got := run(t, newCall(t, verb, nil, dir+"/"+input, dir+"/x.wav"))
		if list, _ := got["messages"].([]string); len(list) != 1 || list[0] != "WARNING: one two" {
			t.Errorf("%s: %v", verb, got["messages"])
		}
	}
}
