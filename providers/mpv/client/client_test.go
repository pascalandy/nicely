package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestMapExitPatternsAndExitLies(t *testing.T) {
	cases := []struct {
		name     string
		mode     exitMode
		exit     int
		stdout   string
		wantCode string
	}{
		{
			name:     "exit 0 unknown video codec (exit-lies)",
			mode:     modeEncode,
			exit:     0,
			stdout:   "[encode] codec 'nosuchcodec' not found.\n[encode] video: encoded 0 bytes\n",
			wantCode: CodeCodecNotFound,
		},
		{
			name:     "exit 2 unknown audio codec",
			mode:     modeEncode,
			exit:     2,
			stdout:   "[encode] codec 'nosuchaudiocodec' not found.\nExiting... (Interrupted by error)\n",
			wantCode: CodeCodecNotFound,
		},
		{
			name:     "exit 1 unknown container format",
			mode:     modeEncode,
			exit:     1,
			stdout:   "[encode] format not found\nEncoding initialization failed.\n",
			wantCode: CodeFormatNotFound,
		},
		{
			name:     "exit 0 unknown vo AVOption (exit-lies)",
			mode:     modeEncode,
			exit:     0,
			stdout:   "[vo/lavc] AVOption 'badopt' not found.\n",
			wantCode: string(contract.UsageInvalid),
		},
		{
			name:     "exit 0 unknown ao AVOption (exit-lies)",
			mode:     modeEncode,
			exit:     0,
			stdout:   "[ao/lavc] AVOption 'badopt' not found.\n",
			wantCode: string(contract.UsageInvalid),
		},
		{
			name:     "exit 0 unknown format AVOption (exit-lies)",
			mode:     modeEncode,
			exit:     0,
			stdout:   "[encode] Could not set AVOption badopt='1'\n",
			wantCode: string(contract.UsageInvalid),
		},
		{
			name:     "exit 0 recorder open failure (exit-lies)",
			mode:     modeStreamRecord,
			exit:     0,
			stdout:   "[recorder] Failed opening output file.\n[lavf] Disabling recording.\n",
			wantCode: CodeOutputFailed,
		},
		{
			name:     "exit 0 unsupported hwdec (exit-lies)",
			mode:     modePlay,
			exit:     0,
			stdout:   "Unsupported hwdec: nosuchhwdec\n",
			wantCode: string(contract.UsageInvalid),
		},
		{
			name:     "exit 2 missing input file",
			mode:     modePlay,
			exit:     2,
			stdout:   "[file] Cannot open file 'missing.mp4': No such file or directory\n",
			wantCode: CodeFileNotFound,
		},
		{
			name:     "exit 2 corrupt media",
			mode:     modePlay,
			exit:     2,
			stdout:   "Failed to recognize file format.\nExiting... (Errors when loading file)\n",
			wantCode: CodeInvalidMedia,
		},
		{
			name:     "exit 2 encode output failed",
			mode:     modeEncode,
			exit:     2,
			stdout:   "[encode] could not open '/nodir/out.mkv'\n",
			wantCode: CodeOutputFailed,
		},
		{
			name:     "exit 2 pcm output failed",
			mode:     modeAudioExtract,
			exit:     2,
			stdout:   "[ao/pcm] Failed to open /nodir/out.wav for writing!\n",
			wantCode: CodeOutputFailed,
		},
		{
			name:     "exit 2 image outdir failed",
			mode:     modeFrameExtract,
			exit:     2,
			stdout:   "[vo/image] Error creating output directory: File exists\n",
			wantCode: CodeOutputFailed,
		},
		{
			name:     "exit 2 stream dump output failed",
			mode:     modeStreamDump,
			exit:     2,
			stdout:   "Error opening dump file: No such file or directory\n",
			wantCode: CodeOutputFailed,
		},
		{
			name:     "exit 2 frame extract no video track",
			mode:     modeFrameExtract,
			exit:     2,
			stdout:   "No video or audio streams selected.\nExiting... (Errors when loading file)\n",
			wantCode: CodeNoVideo,
		},
		{
			name:     "exit 2 audio extract no audio track",
			mode:     modeAudioExtract,
			exit:     2,
			stdout:   "No video or audio streams selected.\nExiting... (Errors when loading file)\n",
			wantCode: CodeNoAudio,
		},
		{
			name:     "exit 3 partial playback",
			mode:     modePlay,
			exit:     3,
			stdout:   "Exiting... (Some errors happened)\n",
			wantCode: CodePartialPlayback,
		},
		{
			name:     "exit 1 unknown profile",
			mode:     modePlay,
			exit:     1,
			stdout:   "Unknown profile 'nosuchprofile'.\n",
			wantCode: string(contract.UsageInvalid),
		},
		{
			name:     "exit 1 option error",
			mode:     modePlay,
			exit:     1,
			stdout:   "Option vf: 'nosuchfilter' isn't supported.\n",
			wantCode: string(contract.UsageInvalid),
		},
		{
			name:     "exit 4 unmapped falls through to RUNTIME",
			mode:     modePlay,
			exit:     4,
			stdout:   "Exiting... (Quit)\n",
			wantCode: string(contract.Runtime),
		},
		{
			name:     "exit 99 unmapped falls through to RUNTIME",
			mode:     modePlay,
			exit:     99,
			stdout:   "unexpected failure\n",
			wantCode: string(contract.Runtime),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := mapExit(tc.mode, rawResult{exit: tc.exit, stdout: []byte(tc.stdout)})
			if err == nil {
				t.Fatalf("expected error %s, got nil", tc.wantCode)
			}
			var coded interface{ Code() string }
			if !errors.As(err, &coded) {
				t.Fatalf("error %T does not expose Code()", err)
			}
			if coded.Code() != tc.wantCode {
				t.Fatalf("code = %s, want %s (err: %v)", coded.Code(), tc.wantCode, err)
			}
		})
	}
}

func TestNoMachineOutputParsersRejectDrift(t *testing.T) {
	if _, err := parseListOutput("video-outputs", listSpecs["video-outputs"], []byte("Unexpected header\n  null Null\n")); err == nil {
		t.Fatal("expected RUNTIME on drifted video-outputs header")
	} else if !isRuntime(err) {
		t.Fatalf("expected RuntimeError, got %T", err)
	}
	if _, err := parseListOutput("video-codecs", listSpecs["video-codecs"], []byte("Available output video codecs:\n  bad-entry desc\n")); !isRuntime(err) {
		t.Fatalf("expected RuntimeError on drifted codec row, got %v", err)
	}
	if _, err := parseListOutput("video-filters", listSpecs["video-filters"], []byte("Drifted header\n  format force\n")); !isRuntime(err) {
		t.Fatalf("expected RuntimeError on drifted filters header, got %v", err)
	}
	if _, err := parseListOutput("protocols", listSpecs["protocols"], []byte("Drifted header\n file://\n")); !isRuntime(err) {
		t.Fatalf("expected RuntimeError on drifted protocols header, got %v", err)
	}
	if _, err := parseListOutput("keys", listSpecs["keys"], []byte("two words\n")); !isRuntime(err) {
		t.Fatalf("expected RuntimeError on drifted key line, got %v", err)
	}
	if _, _, _, err := parseEncodeStats([]byte("no encode lines here\n")); !isRuntime(err) {
		t.Fatalf("expected RuntimeError on drifted encode summary, got %v", err)
	}
	if _, _, _, err := parsePCMInfo([]byte("[ao/pcm] PCM: drifted format\n")); !isRuntime(err) {
		t.Fatalf("expected RuntimeError on drifted pcm info, got %v", err)
	}
}

func TestOptionValidationBounds(t *testing.T) {
	badSpeed := 0.0
	if _, err := BuildFilterArgs(FilterOpts{Speed: &badSpeed}); !isUsage(err) {
		t.Fatalf("expected UsageError for speed=0, got %v", err)
	}
	negFrames := -1
	if _, err := BuildRangeArgs(RangeOpts{Frames: &negFrames}); !isUsage(err) {
		t.Fatalf("expected UsageError for negative frames, got %v", err)
	}
	if _, err := BuildRangeArgs(RangeOpts{Start: "notatime"}); !isUsage(err) {
		t.Fatalf("expected UsageError for bad start time, got %v", err)
	}
	if _, err := BuildTrackArgs(TrackOpts{Vid: "9999"}); !isUsage(err) {
		t.Fatalf("expected UsageError for out-of-range vid, got %v", err)
	}
	if _, err := BuildCommonArgs(CommonOpts{HTTPHeaders: []string{"NoColonHeader"}}); !isUsage(err) {
		t.Fatalf("expected UsageError for malformed header, got %v", err)
	}
	if _, err := BuildCommonArgs(CommonOpts{HTTPHeaders: []string{"X-Test: a\r\nEvil: b"}}); !isUsage(err) {
		t.Fatalf("expected UsageError for CRLF header injection, got %v", err)
	}
	earlyDone := make(chan invokeOutcome, 1)
	earlyDone <- invokeOutcome{err: &InvalidMediaError{Reason: "bad"}}
	if _, exited, err := dialIPC(t.Context(), filepath.Join(t.TempDir(), "none.sock"), earlyDone); !exited || err == nil {
		t.Fatalf("expected dialIPC early exit, got exited=%v err=%v", exited, err)
	}
	if _, err := validateKeyValues("video-opt", []string{"missing-equals"}); !isUsage(err) {
		t.Fatalf("expected UsageError for missing '=', got %v", err)
	}
	if _, err := ValidateAudioExtractReq(AudioExtractReq{Input: "http://example.com/a.mp4", Output: t.TempDir() + "/out.wav", Append: true}); !isUsage(err) {
		t.Fatalf("expected UsageError for append without raw, got %v", err)
	}
	if !IsURL("slice://0-512@/tmp/a.mp4") || !IsURL("archive:///tmp/a.zip|a.mp4") || IsURL("./local.mp4") {
		t.Fatal("IsURL misclassified protocol or local path")
	}
	if !MatchesFrameOutput("00000001.png", "png") || MatchesFrameOutput("other.png", "png") {
		t.Fatal("MatchesFrameOutput misclassified frame filename")
	}
}

func TestLiveReadClient(t *testing.T) {
	if os.Getenv("NCLY_TEST_TARGET") == "" {
		t.Skip("set NCLY_TEST_TARGET to run live client read")
	}
	c := NewDirect()
	res, err := c.List(t.Context(), "video-outputs")
	if err != nil {
		t.Fatalf("List(video-outputs) failed: %v", err)
	}
	if res.Count < 2 {
		t.Fatalf("expected at least 2 video outputs, got %d", res.Count)
	}
}

func isRuntime(err error) bool {
	var target *RuntimeError
	return errors.As(err, &target)
}

func isUsage(err error) bool {
	var target *UsageError
	return errors.As(err, &target)
}
