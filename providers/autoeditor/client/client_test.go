package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func installStub(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	path := filepath.Join(bin, "auto-editor")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return bin
}

func assertCode(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %s, got nil", want)
	}
	var coded interface{ Code() string }
	if !errors.As(err, &coded) {
		t.Fatalf("error %v lacks Code()", err)
	}
	if coded.Code() != want {
		t.Fatalf("error code = %q, want %q (err=%v)", coded.Code(), want, err)
	}
}

func TestMapExitPatternsAndFallback(t *testing.T) {
	cases := []struct {
		name   string
		exit   int
		stderr string
		want   string
	}{
		{"missing input", 1, "   \rError! Input file doesn't exist: a.mp4\n", CodeFileNotFound},
		{"missing font", 1, "Error! --font: can't read the font /nope.ttf\n", CodeFileNotFound},
		{"invalid media", 1, "Error! Invalid media data: bad.mp4\n", CodeInvalidMedia},
		{"whisper invalid media", 1, "Error! Invalid media file\n", CodeInvalidMedia},
		{"empty timeline", 1, "Error! Timeline is empty, nothing to do.\n", CodeEmptyTimeline},
		{"bad whisper model", 1, "Error! Could not load whisper model: tiny\n", CodeWhisperModelFailed},
		{"bad license", 1, "Error! License key is in a bad format.\n", string(contract.AuthRejected)},
		{"expired license", 1, "Error! License is expired.\n", string(contract.AuthRejected)},
		{"download missing", 1, "Error! Download file wasn't created: \n", CodeDownloadFailed},
		{"yt-dlp missing", 1, "Error! Program `yt-dlp` must be installed and on PATH.\n", CodeDownloadFailed},
		{"same input output", 1, "Error! The output would overwrite an input: a.mp4\n", string(contract.UsageInvalid)},
		{"unknown export", 1, "Error! Unknown export format: bogus\n", string(contract.UsageInvalid)},
		{"export key value", 1, "Error! --export: expected 'key=value', got 'B'\n", string(contract.UsageInvalid)},
		{"unknown format", 1, "Error! Unknown format: bogus\n", string(contract.UsageInvalid)},
		{"unknown ext", 1, "Error! Extension: .out has no known formats\n", string(contract.UsageInvalid)},
		{"unknown edit", 1, "Error! Unknown function: bogus\n", string(contract.UsageInvalid)},
		{"bad crf", 1, "Error! constant rate factor is too high: 99\n", string(contract.UsageInvalid)},
		{"bad progress", 1, "Error! bogus is not a choice for --progress\n", string(contract.UsageInvalid)},
		{"bad anorm", 1, "Error! Unknown audio norm: bogus\n", string(contract.UsageInvalid)},
		{"bad codec", 1, "Error! Encoder not found: bogus\n", string(contract.UsageInvalid)},
		{"bad sample rate range", 1, "Error! Samplerate must be in range [100, 768000]: '44.1'\n", string(contract.UsageInvalid)},
		{"bad sample rate codec", 1, "Error! samplerate '500' not allowed for aac.\n", string(contract.UsageInvalid)},
		{"bad sample rate unit", 1, "Error! Unknown unit: 'k'\n", string(contract.UsageInvalid)},
		{"bad marker color", 1, "Error! --marker color must be one of: blue, red; got 'bogus'\n", string(contract.UsageInvalid)},
		{"got option", 1, "Error! --margin needs argument, got option: --foo\n", string(contract.UsageInvalid)},
		{"zero denom", 1, "Error! Rational cannot have a zero denominator: 1/0\n", string(contract.UsageInvalid)},
		{"unknown fallback", 75, "unexpected fatal crash\n", string(contract.Runtime)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := mapExit(rawResult{exit: tc.exit, stderr: []byte(tc.stderr)})
			assertCode(t, err, tc.want)
		})
	}
}

func TestMapExitWarningsOnSuccess(t *testing.T) {
	stderr := "   \rWarning! Rendering video without a license is limited to 3200x1800.\nFinished.\n"
	warnings, err := mapExit(rawResult{exit: 0, stderr: []byte(stderr)})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(warnings) != 1 || warnings[0] != "Rendering video without a license is limited to 3200x1800." {
		t.Fatalf("warnings = %q", warnings)
	}
}

func TestParsersRejectMalformedDrift(t *testing.T) {
	_, err := parseFormatList("encoders", "mp4", "drifted output")
	assertCode(t, err, string(contract.Runtime))
	_, err = parseLevels("not-at-start\n0.5\n")
	assertCode(t, err, string(contract.Runtime))
	_, err = parsePreview("length:\n - broken\n")
	assertCode(t, err, string(contract.Runtime))
	_, err = parseCacheList("unexpected cache text")
	assertCode(t, err, string(contract.Runtime))
	_, err = parseWhisperJSON("{bad json")
	assertCode(t, err, string(contract.Runtime))
	_, err = parseWhisperJSON(`{"foo":1}`)
	assertCode(t, err, string(contract.Runtime))
}

func TestJSONMissingRequiredFieldsReturnRuntime(t *testing.T) {
	dir := t.TempDir()
	sample := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(sample, []byte("v"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := NewDirect()

	installStub(t, `printf '{"%s":{"type":"media"}}\n' "$2"`)
	_, err := c.InfoMedia(t.Context(), []string{sample})
	assertCode(t, err, string(contract.Runtime))

	installStub(t, `printf '{"%s":{"type":"media","recommendedTimebase":"30/1","video":[{"fps":"30"}],"audio":[],"subtitle":[],"container":{"duration":1,"bitrate":100}}}\n' "$2"`)
	_, err = c.InfoMedia(t.Context(), []string{sample})
	assertCode(t, err, string(contract.Runtime))

	installStub(t, `printf '{"%s":{"type":"media","recommendedTimebase":"30/1","video":[],"audio":[{"codec":"aac"}],"subtitle":[],"container":{"duration":1,"bitrate":100}}}\n' "$2"`)
	_, err = c.InfoMedia(t.Context(), []string{sample})
	assertCode(t, err, string(contract.Runtime))

	installStub(t, `printf '{"%s":{"type":"media","recommendedTimebase":"30/1","video":[],"audio":[],"subtitle":[{"duration":1}],"container":{"duration":1,"bitrate":100}}}\n' "$2"`)
	_, err = c.InfoMedia(t.Context(), []string{sample})
	assertCode(t, err, string(contract.Runtime))

	installStub(t, `printf '{"%s":[{"stream":0}]}\n' "$2"`)
	_, err = c.Subdump(t.Context(), []string{sample})
	assertCode(t, err, string(contract.Runtime))

	installStub(t, `printf '{"%s":[{"stream":0,"codec":"subrip","cues":[{"start":0}]}]}\n' "$2"`)
	_, err = c.Subdump(t.Context(), []string{sample})
	assertCode(t, err, string(contract.Runtime))
}

func TestParsersDecodeValidSamples(t *testing.T) {
	fl, err := parseFormatList("encoders", "mp4", "v: libx264,libx265\na: aac\ns: mov_text\nother: \n")
	if err != nil || len(fl.Video) != 2 || len(fl.Audio) != 1 || len(fl.Subtitle) != 1 || len(fl.Other) != 0 {
		t.Fatalf("parseFormatList = %+v, err=%v", fl, err)
	}
	vals, err := parseLevels("\n@start\n0.125\n0.0\n")
	if err != nil || len(vals) != 2 || vals[0] != 0.125 {
		t.Fatalf("parseLevels = %v, err=%v", vals, err)
	}
	prev, err := parsePreview("length:\n - input: 0:00:04.00 (120) 100.0%\n - output: 0:00:02.90 (87) 72.5%\n - diff: -0:00:01.10 (-33) -27.5%\nclips:\n - amount: 2\n - smallest: 0:00:01.20 (36)\n - largest: 0:00:01.70 (51)\n - median: 0:00:01.45 (43.50)\n - average: 0:00:01.45 (43.50)\ncuts:\n - amount: 1\n - smallest: 0:00:01.10 (33)\n - largest: 0:00:01.10 (33)\n")
	if err != nil || prev.Clips.Amount != 2 || prev.Cuts.Amount != 1 || prev.Length.Output.Frames != 87 {
		t.Fatalf("parsePreview = %+v, err=%v", prev, err)
	}
	cache, err := parseCacheList("\x1b[33mentry: \x1b[0m\x1b[90m600c0d998ee28435\x1b[0maudio   \x1b[33msize: \x1b[32m245\x1b[34mB\x1b[0m\n\n\x1b[33mtotal cache size: \x1b[32m245\x1b[34mB\x1b[0m\n")
	if err != nil || len(cache.Entries) != 1 || cache.TotalBytes != 245 || cache.Entries[0].Key != "600c0d998ee28435audio" {
		t.Fatalf("parseCacheList = %+v, err=%v", cache, err)
	}
	empty, err := parseCacheList("Empty cache\n")
	if err != nil || len(empty.Entries) != 0 || empty.TotalBytes != 0 {
		t.Fatalf("parseCacheList empty = %+v, err=%v", empty, err)
	}
	cues, err := parseWhisperJSON("{\"start\":0,\"end\":3991,\"text\":\"[Music]\"}\n")
	if err != nil || len(cues) != 1 || cues[0].Text != "[Music]" {
		t.Fatalf("parseWhisperJSON = %+v, err=%v", cues, err)
	}
}

func TestInfoAndDescExitLiesAbsorbed(t *testing.T) {
	dir := t.TempDir()
	sample := filepath.Join(dir, "bad.mp4")
	if err := os.WriteFile(sample, []byte("bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	installStub(t, `
if [ "$1" = "info" ]; then
  printf '{"%s":{"type":"invalid"}}\n' "$2"
  exit 0
fi
if [ "$1" = "desc" ]; then
  exit 0
fi
exit 1`)
	c := NewDirect()
	_, err := c.InfoMedia(t.Context(), []string{sample})
	assertCode(t, err, CodeInvalidMedia)
	_, err = c.Desc(t.Context(), []string{sample})
	assertCode(t, err, CodeInvalidMedia)
}
