package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestMapExitPatterns(t *testing.T) {
	cases := []struct {
		name     string
		mode     exitMode
		exit     int
		stderr   string
		wantCode string
		wantExit int
	}{
		{"unknown option exit-lies", modeRead, 0, "unknown option (--bogus)\n", "USAGE_INVALID", 2},
		{"missing input exit-lies", modeEncode, 0, "Missing input device. Run HandBrakeCLI --help for syntax.\n", "USAGE_INVALID", 2},
		{"missing output exit-lies", modeEncode, 0, "Missing output file name. Run HandBrakeCLI --help for syntax.\n", "USAGE_INVALID", 2},
		{"incompatible options exit-lies", modeEncode, 0, "Incompatible options: --display-width and --pixel-aspect\n", CodeIncompatibleOptions, 2},
		{"incompatible muxer exit-lies", modeEncode, 0, "ERROR: Incompatible video encoder (H.264 (x264)) for muxer (WebM (avformat))\nFailed to initialize job\n", CodeIncompatibleOptions, 2},
		{"invalid encoder exit-lies", modeEncode, 0, "ERROR: Invalid video encoder (bad)\nFailed to initialize job\n", "USAGE_INVALID", 2},
		{"invalid format exit-lies", modeEncode, 0, "ERROR: Invalid container (bad)\nFailed to initialize job\n", "USAGE_INVALID", 2},
		{"invalid audio encoder exit-lies", modeEncode, 0, "ERROR: Invalid audio encoder (bad)\nFailed to initialize job\n", "USAGE_INVALID", 2},
		{"invalid preset", modeEncode, 2, "Invalid preset Missing\n", CodeInvalidPreset, 2},
		{"preset import failed exit-lies", modeRead, 0, "Preset import failed, file (/bad.json)\n", CodePresetImportFailed, 2},
		{"gui preset import failed exit-lies", modeRead, 0, "[12:00:00] Failed to load GUI presets file\n", CodePresetImportFailed, 2},
		{"invalid queue", modeQueue, 2, "Error: Invalid queue file /bad.json\n", CodeInvalidQueue, 2},
		{"missing srt", modeEncode, 3, "ERROR: Could not open the SRT subtitle file '/x.srt'\nEncode failed (error 3).\n", CodeFileNotFound, 2},
		{"bad chapters", modeEncode, 3, "ERROR: Invalid chapter start/end indexes\nEncode failed (error 3).\n", "USAGE_INVALID", 2},
		{"hwaccel unavailable", modeEncode, 3, "ERROR: hwaccel: failed to create hwdevice\nERROR: Failure to initialise thread 'FFMPEG encoder'\nEncode failed (error 3).\n", CodeHardwareUnavailable, 1},
		{"unwritable output", modeEncode, 3, "ERROR: avio_open2 failed, errno -2\nEncode failed (error 3).\n", CodeEncodeFailed, 1},
		{"thread init fail", modeEncode, 3, "ERROR: Failure to initialise thread 'x264'\nEncode failed (error 3).\n", CodeEncodeFailed, 1},
		{"no title", modeScan, 2, "No title found.\n", CodeNoTitle, 2},
		{"encode exit 0 without done", modeEncode, 0, "HandBrake has exited.\n", CodeEncodeFailed, 1},
		{"unmapped non-zero exit", modeRead, 9, "unexpected crash\n", "RUNTIME", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := mapExit(tc.mode, rawResult{exit: tc.exit, stderr: []byte(tc.stderr)})
			assertClientError(t, err, tc.wantCode, tc.wantExit)
		})
	}
}

func TestParsersRejectMalformedShapes(t *testing.T) {
	_, err := parseScanJSON([]byte("not json"))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parseScanJSON([]byte("Version: {}\nJSON Title Set: {\"TitleList\":[{}]}\n"))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parseScanJSON([]byte("Version: {\"Version\":{\"Major\":1,\"Minor\":11,\"Point\":2}}\nJSON Title Set: {\"TitleList\":[{}]}\n"))
	assertClientError(t, err, "RUNTIME", 1)

	_, err = parsePresetList([]byte("[12:00:00] hb_init\nHandBrake has exited.\n"))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parsePresetList([]byte("changed output\n"))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parsePresetList([]byte("changed output\nHandBrake has exited.\n"))
	assertClientError(t, err, "RUNTIME", 1)

	_, err = parseEncoderList([]byte("garbage\n"), "--encoder-preset")
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parseEncoderList([]byte("Available --encoder-preset values for '(null)' encoder:\n    auto\n"), "--encoder-preset")
	assertClientError(t, err, "USAGE_INVALID", 2)

	_, err = parsePresetDocument([]byte(`{"PresetList":[]}`))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parsePresetDocument([]byte(`{"PresetList":[{}]}`))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parsePresetDocument([]byte(`{"VersionMajor":72,"VersionMinor":0,"VersionMicro":0,"PresetList":[{}]}`))
	assertClientError(t, err, "RUNTIME", 1)
}

func TestParsePresetListHandlesCategoriesAndCustom(t *testing.T) {
	raw := "[12:00:00] hb_init\nGeneral/\n    Fast 1080p30\n        H.264 video\n        in MP4.\nCustom Preset\n    My custom description\nHandBrake has exited.\n"
	got, err := parsePresetList([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2: %#v", len(got), got)
	}
	if got[0].Category != "General" || got[0].Name != "Fast 1080p30" || got[0].Description != "H.264 video in MP4." {
		t.Fatalf("entry 0 = %#v", got[0])
	}
	if got[1].Category != "" || got[1].Name != "Custom Preset" || got[1].Description != "My custom description" {
		t.Fatalf("entry 1 = %#v", got[1])
	}
}

func TestValidationAndQueueConflicts(t *testing.T) {
	dir := t.TempDir()
	in1 := filepath.Join(dir, "clip1.mkv")
	in2 := filepath.Join(dir, "clip2.mkv")
	for _, p := range []string{in1, in2} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	assertClientError(t, ValidateDistinctPaths(in1, in1, "output"), "USAGE_INVALID", 2)
	assertClientError(t, ValidateRate("NaN"), "USAGE_INVALID", 2)
	assertClientError(t, ValidateRate("Inf"), "USAGE_INVALID", 2)
	assertClientError(t, ValidateDRC("NaN"), "USAGE_INVALID", 2)
	assertClientError(t, ValidateCommaFloats("gain", "NaN"), "USAGE_INVALID", 2)
	_, err := BuildEncodeArgs(EncodeOpts{EncoderTune: "none"})
	assertClientError(t, err, "USAGE_INVALID", 2)

	badQueue := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badQueue, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = InspectQueue(badQueue)
	assertClientError(t, err, CodeInvalidQueue, 2)

	dupDest := filepath.Join(dir, "shared.mkv")
	assertClientError(t, ValidateQueueJobs([]QueueJobPaths{
		{Input: in1, Output: dupDest},
		{Input: in2, Output: dupDest},
	}), "USAGE_INVALID", 2)
	assertClientError(t, ValidateQueueJobs([]QueueJobPaths{
		{Input: in1, Output: in2},
		{Input: in2, Output: filepath.Join(dir, "out2.mkv")},
	}), "USAGE_INVALID", 2)
}

func TestLiveClientRead(t *testing.T) {
	if os.Getenv("NCLY_TEST_TARGET") == "" {
		t.Skip("set NCLY_TEST_TARGET to run live HandBrakeCLI client read")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()
	c := NewDirect()
	presets, err := c.ListPresets(ctx, PresetListReq{})
	if err != nil {
		t.Fatal(err)
	}
	if len(presets.Presets) < 10 {
		t.Fatalf("expected built-in presets, got %d", len(presets.Presets))
	}
	enc, err := c.ListEncoderPresets(ctx, "x264", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(enc.Values) < 5 {
		t.Fatalf("expected x264 presets, got %v", enc.Values)
	}
	tunes, err := c.ListEncoderTunes(ctx, "x264", nil)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tunes.Values, "none") || !slices.Contains(tunes.Values, "film") {
		t.Fatalf("unexpected x264 tunes: %v", tunes.Values)
	}
}

func assertClientError(t *testing.T, err error, wantCode string, wantExit int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %s (exit %d), got nil", wantCode, wantExit)
	}
	gotCode := codeOf(err)
	gotExit := exitForCode(gotCode)
	if gotCode != wantCode || gotExit != wantExit {
		t.Fatalf("got code %q exit %d (%v), want code %q exit %d", gotCode, gotExit, err, wantCode, wantExit)
	}
}

func codeOf(err error) string {
	var coded interface{ Code() string }
	if errors.As(err, &coded) {
		return coded.Code()
	}
	return ""
}

func exitForCode(code string) int {
	switch code {
	case "USAGE_INVALID", "CONFIRMATION_REQUIRED",
		CodeFileNotFound, CodeNoTitle, CodeInvalidPreset,
		CodePresetImportFailed, CodeInvalidQueue, CodeIncompatibleOptions:
		return 2
	case "RUNTIME", CodeHardwareUnavailable, CodeEncodeFailed:
		return 1
	default:
		return -1
	}
}
