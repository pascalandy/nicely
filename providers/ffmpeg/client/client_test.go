package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestParsersRejectDriftedShapes(t *testing.T) {
	t.Run("formats", func(t *testing.T) {
		if _, err := parseFormats("not a formats header\n", false); !isRuntime(err) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})
	t.Run("codecs", func(t *testing.T) {
		if _, err := parseCodecs("Codecs:\n-------\nshort\n"); !isRuntime(err) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})
	t.Run("encoders", func(t *testing.T) {
		if _, err := parseEncodersDecoders("wrong header\n", true); !isRuntime(err) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})
	t.Run("filters", func(t *testing.T) {
		if _, err := parseFilters("Filters:\n------\n X\n"); !isRuntime(err) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})
	t.Run("pixel_formats", func(t *testing.T) {
		if _, err := parsePixelFormats("Pixel formats:\n-----\nIO yuv420p bad\n"); !isRuntime(err) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})
	t.Run("sample_formats", func(t *testing.T) {
		if _, err := parseSampleFormats("name depth\nu8 notanint\n"); !isRuntime(err) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})
	t.Run("channel_layouts", func(t *testing.T) {
		if _, err := parseChannelLayouts("Individual channels:\n"); !isRuntime(err) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})
	t.Run("protocols", func(t *testing.T) {
		if _, err := parseProtocols("Supported file protocols:\nInput:\n"); !isRuntime(err) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})
	t.Run("dispositions", func(t *testing.T) {
		if _, err := parseDispositions("two words\n"); !isRuntime(err) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})
	t.Run("colors", func(t *testing.T) {
		if _, err := parseColors("name #RRGGBB\nRed nothex\n"); !isRuntime(err) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})
	t.Run("device_endpoints", func(t *testing.T) {
		if _, err := parseDeviceEndpoints("Unexpected header\n", "Auto-detected sources for "); !isRuntime(err) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})
	t.Run("inspect", func(t *testing.T) {
		if _, err := parseInspectStderr("in.mp4", "nothing here"); !isRuntime(err) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})
	t.Run("ffmetadata", func(t *testing.T) {
		if _, _, err := parseFFMetadata("not ffmetadata"); !isRuntime(err) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})
}

func TestMapExitMapsEveryCodeAndFallsBackToRuntime(t *testing.T) {
	cases := []struct {
		name     string
		mode     exitMode
		raw      rawResult
		wantCode string
	}{
		{"missing_file", modeNormal, rawResult{exit: 254, stderr: []byte("Error opening input files: No such file or directory\n")}, CodeFileNotFound},
		{"corrupt_media", modeNormal, rawResult{exit: 183, stderr: []byte("Error opening input files: Invalid data found when processing input\n")}, CodeInvalidMedia},
		{"unknown_encoder", modeNormal, rawResult{exit: 8, stderr: []byte("[vost#0:0 @ 0x1] Unknown encoder 'nope'\n")}, CodeCodecNotFound},
		{"unknown_format", modeNormal, rawResult{exit: 234, stderr: []byte("[AVFormatContext @ 0x1] Requested output format 'nope' is not known.\n")}, CodeFormatNotFound},
		{"unknown_input_format", modeNormal, rawResult{exit: 234, stderr: []byte("[in#0 @ 0x1] Unknown input format: 'nope'\n")}, CodeFormatNotFound},
		{"unknown_filter", modeNormal, rawResult{exit: 8, stderr: []byte("[AVFilterGraph @ 0x1] No such filter: 'nope'\n")}, CodeFilterInvalid},
		{"bad_filter_option", modeNormal, rawResult{exit: 8, stderr: []byte("[fc#-1 @ 0x1] Error applying option 'bad' to filter 'scale': Option not found\n")}, CodeFilterInvalid},
		{"missing_stream", modeNormal, rawResult{exit: 234, stderr: []byte("Stream map '' matches no streams.\n")}, CodeStreamNotFound},
		{"mux_incompatible", modeNormal, rawResult{exit: 234, stderr: []byte("[out#0/webm @ 0x1] Could not write header (incorrect codec parameters ?): Invalid argument\n")}, CodeMuxIncompatible},
		{"hwaccel_unavailable", modeNormal, rawResult{exit: 255, stderr: []byte("Device creation failed: -1.\n")}, CodeHWAccelUnavailable},
		{"error_rate_69", modeVerify, rawResult{exit: 69, stderr: []byte("Conversion failed!\n")}, CodeErrorRateExceeded},
		{"verify_xerror", modeVerify, rawResult{exit: 183, stderr: []byte("[vist#0:0/h264 @ 0x1] Task finished with error: Invalid data found when processing input\n")}, CodeErrorRateExceeded},
		{"bad_frame_size", modeNormal, rawResult{exit: 234, stderr: []byte("[vost#0:0/libx264 @ 0x1] Invalid frame size: notasize.\n")}, "USAGE_INVALID"},
		{"level_prefix_usage", modeNormal, rawResult{exit: 234, stderr: []byte("[error] Invalid duration for option ss: notatime\n")}, "USAGE_INVALID"},
		{"level_prefix_codec", modeNormal, rawResult{exit: 8, stderr: []byte("[vost#0:0 @ 0x1] [fatal] Unknown encoder 'nope'\n")}, CodeCodecNotFound},
		{"device_exit_lies", modeDeviceEndpoints, rawResult{exit: 0, stdout: []byte("Auto-detected sources for lavfi:\nCannot list sources: Function not implemented\n")}, CodeDeviceUnsupported},
		{"unmapped_runtime", modeNormal, rawResult{exit: 42, stderr: []byte("unexpected internal error\n")}, "RUNTIME"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := mapExit(tc.mode, tc.raw)
			if err == nil {
				t.Fatalf("expected error %s, got nil", tc.wantCode)
			}
			var coded interface{ Code() string }
			if !errors.As(err, &coded) {
				t.Fatalf("error %T lacks Code()", err)
			}
			if coded.Code() != tc.wantCode {
				t.Fatalf("got code %q, want %q (%v)", coded.Code(), tc.wantCode, err)
			}
		})
	}
}

func TestMatchesFramePattern(t *testing.T) {
	if !MatchesFramePattern("frame-%03d.png", "frame-001.png") {
		t.Fatal("expected match for frame-001.png")
	}
	if MatchesFramePattern("frame-%03d.png", "frame-abc.png") {
		t.Fatal("unexpected match for non-numeric frame")
	}
	if !IsPattern(filepath.Join("dir", "img-%d.jpg")) {
		t.Fatal("expected IsPattern to detect frame placeholder")
	}
	if IsPattern(filepath.Join("dir", "single.png")) {
		t.Fatal("unexpected IsPattern on static filename")
	}
}

func TestReportLogLevelMappingAndInspectLevel(t *testing.T) {
	dir := t.TempDir()
	b, err := buildCommonArgs(CommonOpts{
		LogLevel:   "info",
		ReportFile: filepath.Join(dir, "rep.log"),
	})
	if err != nil {
		t.Fatalf("buildCommonArgs failed: %v", err)
	}
	want := "file=" + escapeFFReport(filepath.Join(dir, "rep.log")) + ":level=32"
	if b.env["FFREPORT"] != want {
		t.Fatalf("got FFREPORT %q, want %q", b.env["FFREPORT"], want)
	}
	if err := ValidateInspectLogLevel("warning"); err == nil {
		t.Fatal("expected ValidateInspectLogLevel to reject warning")
	}
	if err := ValidateInspectLogLevel("verbose"); err != nil {
		t.Fatalf("expected ValidateInspectLogLevel to accept verbose: %v", err)
	}
	if err := ValidateCommonOpts(CommonOpts{Benchmark: true, LogLevel: "error"}); err == nil {
		t.Fatal("expected ValidateCommonOpts to reject benchmark with error log level")
	}
}

func TestProgressAndBenchmarkRejectMissingOrMalformed(t *testing.T) {
	if _, err := parseProgress(""); !isRuntime(err) {
		t.Fatalf("expected RuntimeError on empty progress, got %v", err)
	}
	if _, err := parseProgress("frame=bad\nprogress=end\n"); !isRuntime(err) {
		t.Fatalf("expected RuntimeError on bad progress frame, got %v", err)
	}
	if _, err := parseBenchmark(""); !isRuntime(err) {
		t.Fatalf("expected RuntimeError on empty benchmark, got %v", err)
	}
	if _, err := parseBenchmark("bench: utime=bad stime=0s rtime=0s\n"); !isRuntime(err) {
		t.Fatalf("expected RuntimeError on bad benchmark float, got %v", err)
	}
	if _, err := parseBenchmark("bench: maxrss=notintKiB\nbench: utime=0.1s stime=0.1s rtime=0.1s\n"); !isRuntime(err) {
		t.Fatalf("expected RuntimeError on bad maxrss, got %v", err)
	}
	p, err := parseProgress("frame=5\nout_time_us=1000\nprogress=end\n")
	if err != nil || p.Frame != 5 || p.Status != "end" {
		t.Fatalf("unexpected progress parse: %+v %v", p, err)
	}
	b, err := parseBenchmark("bench: utime=0.1s stime=0.2s rtime=0.3s\nbench: maxrss=1024KiB\n")
	if err != nil || b.MaxRSSKiB != 1024 || b.RealSeconds != 0.3 {
		t.Fatalf("unexpected benchmark parse: %+v %v", b, err)
	}
	bPref, err := parseBenchmark("[info] bench: utime=0.1s stime=0.2s rtime=0.3s\n[info] bench: maxrss=2048KiB\n")
	if err != nil || bPref.MaxRSSKiB != 2048 || bPref.UserSeconds != 0.1 {
		t.Fatalf("unexpected prefixed benchmark parse: %+v %v", bPref, err)
	}
}

func TestPassLogFilesDetectsCodecVariants(t *testing.T) {
	dir := t.TempDir()
	prefix := filepath.Join(dir, "pl")
	custom := prefix + "-1.log.custom"
	if err := os.WriteFile(custom, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := PassLogFiles(prefix)
	foundCutree, foundCustom := false, false
	for _, p := range got {
		if p == prefix+"-0.log.cutree" {
			foundCutree = true
		}
		if p == custom {
			foundCustom = true
		}
	}
	if !foundCutree || !foundCustom {
		t.Fatalf("PassLogFiles missed expected entries: %v", got)
	}
}

func TestReadThroughClient(t *testing.T) {
	if os.Getenv("NCLY_TEST_TARGET") == "" {
		t.Skip("set NCLY_TEST_TARGET to run live client read")
	}
	c := NewDirect()
	formats, err := c.ListFormats(t.Context())
	if err != nil {
		t.Fatalf("ListFormats failed: %v", err)
	}
	if len(formats) < 10 {
		t.Fatalf("expected many formats, got %d", len(formats))
	}
}

func isRuntime(err error) bool {
	var rt *RuntimeError
	return errors.As(err, &rt)
}
