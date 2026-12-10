package handbrake

import (
	"os"
	"slices"
	"testing"
)

func TestLiveTuningJSON(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	got := r.scan(t, in, "--min-duration", "0")
	if got.HandBrakeVersion == "" || len(got.Titles) != 1 {
		t.Fatalf("expected structured JSON scan output, got %#v", got)
	}
}

func TestLiveTuningVerbose(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[struct {
		Presets []struct {
			Name string `json:"name"`
		} `json:"presets"`
	}](t, r.handbrake(t, "preset", "list", "--handbrake-verbose", "2"))
	if len(got.Presets) < 20 {
		t.Fatalf("expected presets under verbose=2, got %d", len(got.Presets))
	}
}

func TestLiveTuningNoDVDNav(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	got := r.scan(t, in, "--min-duration", "0", "--no-dvdnav")
	liveEqual(t, len(got.Titles), 1)
}

func TestLiveDryRunsUnchanged(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("dry-out.mkv")
	presetOut := r.path("dry-preset.json")
	queue := liveWrite(t, r.path("dry-queue.json"), `[{"Job":{"Source":{"Path":"`+in+`"},"Destination":{"File":"`+out+`"}}}]`)
	before := listNames(t, r.dir)
	for _, args := range [][]string{
		{"encode", in, out, "--dry-run"},
		{"preset", "write", "Dry Preset", presetOut, "--dry-run"},
		{"queue", "run", queue, "--dry-run"},
	} {
		got := liveDecode[struct {
			DryRun        bool `json:"dry_run"`
			PendingChecks []struct {
				ID string `json:"id"`
			} `json:"pending_checks"`
		}](t, r.handbrake(t, args...))
		liveEqual(t, got.DryRun, true)
		if len(got.PendingChecks) == 0 || got.PendingChecks[0].ID != "handbrake.execute" {
			t.Fatalf("unexpected pending_checks for %v: %#v", args, got.PendingChecks)
		}
	}
	after := listNames(t, r.dir)
	if !slices.Equal(before, after) {
		t.Fatalf("dry-run changed directory entries: before=%v after=%v", before, after)
	}
}

func TestLiveOverwriteConfirmation(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := liveWrite(t, r.path("existing.mkv"), "existing")
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "encode", in, out, "--encoder", "x264", "--quality", "28")
	r.encodeOK(t, in, out, "--encoder", "x264", "--quality", "28", "--force")
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, len(scanned.Titles), 1)
}

func TestLiveErrorPaths(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	badMKV := liveWrite(t, r.path("bad.mkv"), "not a video\n")
	badJSON := liveWrite(t, r.path("bad.json"), "{bad json\n")
	out := r.path("err-out.mkv")
	emptyCfg := r.path("empty-xdg")
	if err := os.MkdirAll(emptyCfg, 0o700); err != nil {
		t.Fatal(err)
	}

	r.fail(t, "HANDBRAKE_FILE_NOT_FOUND", 2, "scan", r.path("missing.mkv"))
	r.fail(t, "HANDBRAKE_NO_TITLE", 2, "scan", badMKV, "--min-duration", "0")
	r.fail(t, "HANDBRAKE_INVALID_PRESET", 2, "encode", in, out, "--preset", "No Such Preset")
	r.fail(t, "HANDBRAKE_PRESET_IMPORT_FAILED", 2, "preset", "list", "--preset-import-file", badJSON)
	r.failEnv(t, false, []string{"XDG_CONFIG_HOME=" + emptyCfg}, "HANDBRAKE_PRESET_IMPORT_FAILED", 2, "preset", "list", "--preset-import-gui")
	r.fail(t, "HANDBRAKE_INVALID_QUEUE", 2, "queue", "run", badJSON)
	r.fail(t, "HANDBRAKE_INCOMPATIBLE_OPTIONS", 2, "encode", in, r.path("bad.webm"), "--format", "av_webm", "--encoder", "x264")
	r.fail(t, "HANDBRAKE_INCOMPATIBLE_OPTIONS", 2, "encode", in, r.path("bad-ipod.mp4"), "--format", "av_mp4", "--ipod-atom", "--inline-parameter-sets")
	r.fail(t, "HANDBRAKE_HARDWARE_UNAVAILABLE", 1, "encode", in, out, "--encoder", "qsv_h265_10bit", "--enable-hw-decoding", "qsv")
	r.fail(t, "HANDBRAKE_ENCODE_FAILED", 1, "encode", in, out, "--encoder", "x264", "--encoder-preset", "bogus")
	r.fail(t, "USAGE_INVALID", 2, "encode", in, in)
	r.fail(t, "USAGE_INVALID", 2, "encode", in, out, "--chapters", "99")
	r.fail(t, "USAGE_INVALID", 2, "encode", in, out, "--rate", "NaN")
	r.fail(t, "USAGE_INVALID", 2, "encode", in, out, "--drc", "NaN")
	r.fail(t, "USAGE_INVALID", 2, "encode", in, out, "--encoder-tune", "none")
	r.failEnv(t, true, nil, "PREREQ_MISSING", 78, "preset", "list")
}

func listNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}
