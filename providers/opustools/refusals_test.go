package opustools

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/opustools/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

type flags = map[string]string

// folder holds one input of each kind.
func folder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	wav, opus := readFile(t, "testdata/tone.wav"), readFile(t, "testdata/tone.opus")
	for name, data := range map[string]string{
		"tone.wav": wav, "tone.opus": opus, "old.opus": "old", "old.wav": "old", "cut.wav": wav[:900], "cut.opus": opus[:len(opus)-9],
		"text": "no audio at all", "empty": "", "a.png": "picture", "bad.opus": opus[:300] + "XX" + opus[302:],
	} {
		writeFile(t, filepath.Join(dir, name), data)
	}
	if err := os.Symlink("tone.wav", filepath.Join(dir, "alias.opus")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestEncodeRefusals(t *testing.T) {
	fakeTools(t, "")
	dir := folder(t)
	const usage = contract.UsageInvalid
	for name, tc := range map[string]struct {
		input, output string
		flags         flags
		lists         map[string][]string
		code          contract.Code
	}{
		"missing input":      {"none.wav", "x.opus", nil, nil, usage},
		"folder input":       {".", "x.opus", nil, nil, usage},
		"no folder":          {"tone.wav", "none/x.opus", nil, nil, usage},
		"input as output":    {"tone.wav", "tone.wav", flags{"force": "true"}, nil, usage},
		"link to input":      {"tone.wav", "alias.opus", flags{"force": "true"}, nil, usage},
		"picture as output":  {"tone.wav", "a.png", flags{"force": "true"}, map[string][]string{"picture": {dir + "/a.png"}}, usage},
		"ranges as output":   {"tone.wav", "x.opus", flags{"save-range": dir + "/x.opus"}, nil, usage},
		"ranges as input":    {"tone.wav", "x.opus", flags{"save-range": dir + "/tone.wav", "force": "true"}, nil, usage},
		"occupied ranges":    {"tone.wav", "x.opus", flags{"save-range": dir + "/old.wav"}, nil, contract.ConfirmationRequired},
		"occupied":           {"tone.wav", "old.opus", nil, nil, contract.ConfirmationRequired},
		"bitrate text":       {"tone.wav", "x.opus", flags{"bitrate": "abc"}, nil, usage},
		"bitrate NaN":        {"tone.wav", "x.opus", flags{"bitrate": "NaN"}, nil, usage},
		"low bitrate":        {"tone.wav", "x.opus", flags{"bitrate": "5"}, nil, usage},
		"high bitrate":       {"tone.wav", "x.opus", flags{"bitrate": "257"}, nil, usage},
		"rate mode":          {"tone.wav", "x.opus", flags{"rate-mode": "abr"}, nil, usage},
		"complexity":         {"tone.wav", "x.opus", flags{"complexity": "11"}, nil, usage},
		"frame size":         {"tone.wav", "x.opus", flags{"frame-size": "7"}, nil, usage},
		"loss":               {"tone.wav", "x.opus", flags{"expect-loss": "101"}, nil, usage},
		"delay":              {"tone.wav", "x.opus", flags{"max-delay": "1001"}, nil, usage},
		"padding":            {"tone.wav", "x.opus", flags{"padding": "-1"}, nil, usage},
		"serial":             {"tone.wav", "x.opus", flags{"serial": "2147483648"}, nil, usage},
		"date":               {"tone.wav", "x.opus", flags{"date": "2026-13"}, nil, usage},
		"track number":       {"tone.wav", "x.opus", flags{"track-number": "three"}, nil, usage},
		"comment":            {"tone.wav", "x.opus", nil, map[string][]string{"comment": {"novalue"}}, usage},
		"nameless comment":   {"tone.wav", "x.opus", nil, map[string][]string{"comment": {"=v"}}, usage},
		"picture type":       {"tone.wav", "x.opus", nil, map[string][]string{"picture": {"21||||a.png"}}, usage},
		"short picture":      {"tone.wav", "x.opus", nil, map[string][]string{"picture": {"3|a.png"}}, usage},
		"picture link":       {"tone.wav", "x.opus", nil, map[string][]string{"picture": {"3|-->|||http://x"}}, usage},
		"two icons":          {"tone.wav", "x.opus", nil, map[string][]string{"picture": {"2||||" + dir + "/a.png", "2||||" + dir + "/a.png"}}, usage},
		"missing picture":    {"tone.wav", "x.opus", nil, map[string][]string{"picture": {"none.png"}}, client.CodePictureInvalid},
		"raw option":         {"tone.wav", "x.opus", flags{"raw-rate": "8000"}, nil, usage},
		"raw bits":           {"tone.wav", "x.opus", flags{"raw": "true", "raw-bits": "12"}, nil, usage},
		"raw order":          {"tone.wav", "x.opus", flags{"raw": "true", "raw-bits": "24", "raw-big-endian": "true"}, nil, usage},
		"raw layout":         {"tone.wav", "x.opus", flags{"raw": "true", "raw-channels": "7"}, nil, usage},
		"raw length":         {"tone.wav", "x.opus", flags{"raw": "true", "ignore-length": "true"}, nil, usage},
		"length without WAV": {"tone.opus", "x.opus", flags{"ignore-length": "true"}, nil, usage},
		"Opus input":         {"tone.opus", "x.opus", nil, nil, client.CodeFormatUnsupported},
		"text input":         {"text", "x.opus", nil, nil, client.CodeFormatUnsupported},
		"empty input":        {"empty", "x.opus", nil, nil, client.CodeInputInvalid},
		"cut input":          {"cut.wav", "x.opus", nil, nil, client.CodeInputInvalid},
		"result of other":    {"tone.wav", "x.opus", flags{"raw": "true", "raw-rate": "8000", "raw-channels": "1"}, nil, client.CodeInputInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			call := newCall(t, "encode", tc.flags, dir+"/"+tc.input, dir+"/"+tc.output)
			call.Lists = tc.lists
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}

func TestDecodeRefusals(t *testing.T) {
	fakeTools(t, "")
	dir := folder(t)
	const usage = contract.UsageInvalid
	for name, tc := range map[string]struct {
		input, output string
		flags         flags
		code          contract.Code
	}{
		"missing input":   {"none.opus", "x.wav", nil, usage},
		"URL":             {"http:/x", "x.wav", nil, usage},
		"input as output": {"tone.opus", "tone.opus", flags{"force": "true"}, usage},
		"occupied":        {"tone.opus", "old.wav", nil, contract.ConfirmationRequired},
		"low rate":        {"tone.opus", "x.wav", flags{"rate": "7999"}, usage},
		"gain":            {"tone.opus", "x.wav", flags{"gain": "abc"}, usage},
		"loss":            {"tone.opus", "x.wav", flags{"packet-loss": "101"}, usage},
		"format":          {"tone.opus", "x.wav", flags{"format": "mp3"}, usage},
		"raw with header": {"tone.opus", "x.WAV", flags{"format": "raw"}, usage},
		"WAV input":       {"tone.wav", "x.wav", nil, client.CodeFormatUnsupported},
		"empty input":     {"empty", "x.wav", nil, client.CodeFormatUnsupported},
		"cut input":       {"cut.opus", "x.wav", nil, client.CodeInputInvalid},
		"damaged input":   {"bad.opus", "x.wav", nil, client.CodeInputInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			call := newCall(t, "decode", tc.flags, dir+"/"+tc.input, dir+"/"+tc.output)
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}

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
