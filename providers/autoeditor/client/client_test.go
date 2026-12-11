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
		{"unknown format", 1, "Error! Unknown format: bogus\n", string(contract.UsageInvalid)},
		{"unknown ext", 1, "Error! Extension: .out has no known formats\n", string(contract.UsageInvalid)},
		{"unknown edit", 1, "Error! Unknown function: bogus\n", string(contract.UsageInvalid)},
		{"bad crf", 1, "Error! constant rate factor is too high: 99\n", string(contract.UsageInvalid)},
		{"bad progress", 1, "Error! bogus is not a choice for --progress\n", string(contract.UsageInvalid)},
		{"bad anorm", 1, "Error! Unknown audio norm: bogus\n", string(contract.UsageInvalid)},
		{"bad codec", 1, "Error! Encoder not found: bogus\n", string(contract.UsageInvalid)},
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
	if _, err := parseFormatList("encoders", "mp4", "drifted output"); err == nil {
		t.Fatal("expected malformed format list error")
	} else {
		assertCode(t, err, string(contract.Runtime))
	}
	if _, err := parseLevels("not-at-start\n0.5\n"); err == nil {
		t.Fatal("expected malformed levels error")
	} else {
		assertCode(t, err, string(contract.Runtime))
	}
	if _, err := parsePreview("length:\n - broken\n"); err == nil {
		t.Fatal("expected malformed preview error")
	} else {
		assertCode(t, err, string(contract.Runtime))
	}
	if _, err := parseCacheList("unexpected cache text"); err == nil {
		t.Fatal("expected malformed cache error")
	} else {
		assertCode(t, err, string(contract.Runtime))
	}
	if _, err := parseWhisperJSON("{bad json"); err == nil {
		t.Fatal("expected malformed whisper JSON error")
	} else {
		assertCode(t, err, string(contract.Runtime))
	}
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

func TestOptionValidators(t *testing.T) {
	negInt := -1
	highCRF := 64
	zeroScale := 0.0
	badThresh := 1.5
	zeroInt := 0

	if _, err := BuildEditArgs(EditOpts{Progress: "bogus"}); err == nil {
		t.Fatal("expected bad progress error")
	}
	if _, err := BuildEditArgs(EditOpts{Resolution: "bad"}); err == nil {
		t.Fatal("expected bad resolution error")
	}
	if _, err := BuildEditArgs(EditOpts{Transition: "dissolve"}); err == nil {
		t.Fatal("expected bad transition error")
	}
	if _, err := BuildRenderArgs(RenderOpts{CRF: &highCRF}); err == nil {
		t.Fatal("expected high crf error")
	}
	if _, err := BuildRenderArgs(RenderOpts{GOP: &negInt}); err == nil {
		t.Fatal("expected negative gop error")
	}
	if _, err := BuildRenderArgs(RenderOpts{Scale: &zeroScale}); err == nil {
		t.Fatal("expected zero scale error")
	}
	if _, err := BuildRenderArgs(RenderOpts{AudioNormalize: "bogus"}); err == nil {
		t.Fatal("expected bad audio-normalize error")
	}
	if _, err := BuildRenderArgs(RenderOpts{Faststart: true, NoFaststart: true}); err == nil {
		t.Fatal("expected mutually exclusive faststart error")
	}
	if _, _, err := BuildExportSpec(ExportOpts{Format: "bogus"}); err == nil {
		t.Fatal("expected unknown export format error")
	}
	if _, _, err := BuildExportSpec(ExportOpts{Format: "premiere", Attrs: []string{"bad"}}); err == nil {
		t.Fatal("expected malformed export attr error")
	}
	if _, err := BuildLevelsArgs(LevelsOpts{Display: "bogus"}); err == nil {
		t.Fatal("expected bad levels display error")
	}
	if _, err := BuildLevelsArgs(LevelsOpts{Timebase: "0"}); err == nil {
		t.Fatal("expected zero timebase error")
	}
	if _, err := BuildWhisperArgs(WhisperOpts{Threads: &zeroInt}); err == nil {
		t.Fatal("expected zero threads error")
	}
	if _, err := BuildWhisperArgs(WhisperOpts{Threshold: &badThresh}); err == nil {
		t.Fatal("expected bad threshold error")
	}
	if err := ValidateURL("file:///etc/passwd"); err == nil {
		t.Fatal("expected non-http url error")
	}
	if err := ValidateDownloadTemplate("../escape.mp4"); err == nil {
		t.Fatal("expected path traversal template error")
	}
}
