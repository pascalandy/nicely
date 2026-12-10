package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMapExitPatterns(t *testing.T) {
	cases := []struct {
		name     string
		mode     exitMode
		exit     int
		stderr   string
		wantCode string
	}{
		{"unknown option exit-lies", modeRead, 0, "unknown option (--bogus)\n", "USAGE_INVALID"},
		{"missing input exit-lies", modeEncode, 0, "Missing input device. Run HandBrakeCLI --help for syntax.\n", "USAGE_INVALID"},
		{"missing output exit-lies", modeEncode, 0, "Missing output file name. Run HandBrakeCLI --help for syntax.\n", "USAGE_INVALID"},
		{"incompatible options exit-lies", modeEncode, 0, "Incompatible options: --display-width and --pixel-aspect\n", CodeIncompatibleOptions},
		{"incompatible muxer exit-lies", modeEncode, 0, "ERROR: Incompatible video encoder (H.264 (x264)) for muxer (WebM (avformat))\nFailed to initialize job\n", CodeIncompatibleOptions},
		{"invalid encoder exit-lies", modeEncode, 0, "ERROR: Invalid video encoder (bad)\nFailed to initialize job\n", "USAGE_INVALID"},
		{"invalid format exit-lies", modeEncode, 0, "ERROR: Invalid container (bad)\nFailed to initialize job\n", "USAGE_INVALID"},
		{"invalid audio encoder exit-lies", modeEncode, 0, "ERROR: Invalid audio encoder (bad)\nFailed to initialize job\n", "USAGE_INVALID"},
		{"invalid preset", modeEncode, 2, "Invalid preset Missing\n", CodeInvalidPreset},
		{"preset import failed exit-lies", modeRead, 0, "Preset import failed, file (/bad.json)\n", CodePresetImportFailed},
		{"gui preset import failed exit-lies", modeRead, 0, "[12:00:00] Failed to load GUI presets file\n", CodePresetImportFailed},
		{"invalid queue", modeQueue, 2, "Error: Invalid queue file /bad.json\n", CodeInvalidQueue},
		{"missing srt", modeEncode, 3, "ERROR: Could not open the SRT subtitle file '/x.srt'\nEncode failed (error 3).\n", CodeFileNotFound},
		{"bad chapters", modeEncode, 3, "ERROR: Invalid chapter start/end indexes\nEncode failed (error 3).\n", "USAGE_INVALID"},
		{"hwaccel unavailable", modeEncode, 3, "ERROR: hwaccel: failed to create hwdevice\nERROR: Failure to initialise thread 'FFMPEG encoder'\nEncode failed (error 3).\n", CodeHardwareUnavailable},
		{"unwritable output", modeEncode, 3, "ERROR: avio_open2 failed, errno -2\nEncode failed (error 3).\n", CodeEncodeFailed},
		{"thread init fail", modeEncode, 3, "ERROR: Failure to initialise thread 'x264'\nEncode failed (error 3).\n", CodeEncodeFailed},
		{"no title", modeScan, 2, "No title found.\n", CodeNoTitle},
		{"encode exit 0 without done", modeEncode, 0, "HandBrake has exited.\n", CodeEncodeFailed},
		{"unmapped non-zero exit", modeRead, 9, "unexpected crash\n", "RUNTIME"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := mapExit(tc.mode, rawResult{exit: tc.exit, stderr: []byte(tc.stderr)})
			if err == nil {
				t.Fatalf("expected error %s, got nil", tc.wantCode)
			}
			var coded interface{ Code() string }
			if !errors.As(err, &coded) || coded.Code() != tc.wantCode {
				t.Fatalf("got %T (%v), want code %s", err, err, tc.wantCode)
			}
		})
	}
}

func TestParsersRejectMalformedShapes(t *testing.T) {
	if _, err := parseScanJSON([]byte("not json")); err == nil || codeOf(err) != "RUNTIME" {
		t.Fatalf("parseScanJSON drift = %v, want RUNTIME", err)
	}
	if _, err := parsePresetList([]byte("[12:00:00] hb_init\nHandBrake has exited.\n")); err == nil || codeOf(err) != "RUNTIME" {
		t.Fatalf("parsePresetList drift = %v, want RUNTIME", err)
	}
	if _, err := parseEncoderList([]byte("garbage\n"), "--encoder-preset"); err == nil || codeOf(err) != "RUNTIME" {
		t.Fatalf("parseEncoderList drift = %v, want RUNTIME", err)
	}
	if _, err := parseEncoderList([]byte("Available --encoder-preset values for '(null)' encoder:\n    auto\n"), "--encoder-preset"); err == nil || codeOf(err) != "USAGE_INVALID" {
		t.Fatalf("parseEncoderList null = %v, want USAGE_INVALID", err)
	}
	if _, err := parsePresetDocument([]byte(`{"PresetList":[]}`)); err == nil || codeOf(err) != "RUNTIME" {
		t.Fatalf("parsePresetDocument empty = %v, want RUNTIME", err)
	}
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

func TestValidateDistinctPathsAndQueue(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "clip.mkv")
	if err := os.WriteFile(in, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDistinctPaths(in, in, "output"); codeOf(err) != "USAGE_INVALID" {
		t.Fatalf("same path = %v, want USAGE_INVALID", err)
	}
	badQueue := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badQueue, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectQueue(badQueue); codeOf(err) != CodeInvalidQueue {
		t.Fatalf("bad queue = %v, want %s", err, CodeInvalidQueue)
	}
	goodQueue := filepath.Join(dir, "good.json")
	payload := `[{"Job":{"Source":{"Path":"` + in + `"},"Destination":{"File":"` + filepath.Join(dir, "out.mkv") + `"}}}]`
	if err := os.WriteFile(goodQueue, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	jobs, err := InspectQueue(goodQueue)
	if err != nil || len(jobs) != 1 || jobs[0].Input != in {
		t.Fatalf("InspectQueue = %#v, %v", jobs, err)
	}
}

func TestLiveClientRead(t *testing.T) {
	if os.Getenv("NCLY_TEST_TARGET") == "" {
		t.Skip("set NCLY_TEST_TARGET to run live HandBrakeCLI client read")
	}
	c := NewDirect()
	presets, err := c.ListPresets(context.Background(), PresetListReq{})
	if err != nil {
		t.Fatal(err)
	}
	if len(presets.Presets) < 10 {
		t.Fatalf("expected built-in presets, got %d", len(presets.Presets))
	}
	enc, err := c.ListEncoderPresets(context.Background(), "x264", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(enc.Values) < 5 {
		t.Fatalf("expected x264 presets, got %v", enc.Values)
	}
}

func codeOf(err error) string {
	var coded interface{ Code() string }
	if errors.As(err, &coded) {
		return coded.Code()
	}
	return ""
}
