package ffmpeg

import (
	"os"
	"testing"
)

func TestLiveAllOwnErrorCodes(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.sampleMP4(t, "sample.mp4")

	r.fail(t, "FFMPEG_FILE_NOT_FOUND", 2, "inspect", r.path("missing.mp4"))

	corrupt := liveWriteFile(t, r.path("corrupt.mp4"), []byte("not a valid media container"))
	r.fail(t, "FFMPEG_INVALID_MEDIA", 2, "inspect", corrupt)

	r.fail(t, "FFMPEG_CODEC_NOT_FOUND", 2, "convert", mp4, r.path("badcodec.mp4"), "--video-codec=nonexistent_codec")

	r.fail(t, "FFMPEG_FORMAT_NOT_FOUND", 2, "convert", mp4, r.path("badfmt.bin"), "--format=nonexistent_fmt")
	r.fail(t, "FFMPEG_FORMAT_NOT_FOUND", 2, "inspect", mp4, "--input-format=nonexistent_in")

	r.fail(t, "FFMPEG_FILTER_INVALID", 2, "video", "scale", mp4, r.path("badfilter.mp4"), "--filter=nonexistent_filter")

	r.fail(t, "FFMPEG_STREAM_NOT_FOUND", 2, "remux", mp4, r.path("badmap.mp4"), "--map=0:99")
	r.fail(t, "FFMPEG_STREAM_NOT_FOUND", 2, "remux", mp4, r.path("badmap-err.mp4"), "--map=0:99", "--log-level=error")
	r.fail(t, "FFMPEG_CODEC_NOT_FOUND", 2, "convert", mp4, r.path("badcodec-err.mp4"), "--video-codec=nonexistent_codec", "--log-level=error")
	r.fail(t, "FFMPEG_STREAM_NOT_FOUND", 2, "attachment", "extract", mp4, r.path("noatt.bin"), "--stream=t:99", "--log-level=error")

	r.fail(t, "FFMPEG_MUX_INCOMPATIBLE", 2, "convert", mp4, r.path("bad.webm"), "--video-codec=libx264", "--audio-codec=copy")

	r.fail(t, "FFMPEG_HWACCEL_UNAVAILABLE", 78, "verify", mp4, "--hwaccel=cuda")

	raw := liveReadFile(t, mp4)
	damaged := append([]byte(nil), raw...)
	for i := 4000; i < 4400 && i < len(damaged); i++ {
		damaged[i] = 0
	}
	damagedPath := liveWriteFile(t, r.path("damaged.mp4"), damaged)
	r.fail(t, "FFMPEG_ERROR_RATE_EXCEEDED", 1, "verify", damagedPath, "--max-error-rate=0.0")

	r.fail(t, "FFMPEG_DEVICE_UNSUPPORTED", 2, "list", "sources", "lavfi")
}

func TestLiveCoreErrorsAndSafety(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.sampleMP4(t, "sample.mp4")

	r.fail(t, "USAGE_INVALID", 2, "trim", mp4, r.path("badtime.mp4"), "--start=notatime")
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("badtime-pref.mp4"), "--start=notatime", "--log-level-prefix")
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("quiet-lvl.mp4"), "--log-level=quiet")
	r.fail(t, "USAGE_INVALID", 2, "video", "scale", mp4, r.path("conflict.mp4"), "--rate=12", "--fps-max=24")
	r.fail(t, "USAGE_INVALID", 2, "video", "scale", mp4, r.path("badsize.mp4"), "--size=notasize")
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("badtb.mp4"), "--enc-time-base=-1")
	r.fail(t, "USAGE_INVALID", 2, "inspect", mp4, "--log-level=warning")
	r.fail(t, "USAGE_INVALID", 2, "verify", mp4, "--benchmark", "--log-level=error")

	existing := liveWriteFile(t, r.path("existing.mp4"), []byte("keep-me"))
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "convert", mp4, existing)
	liveEqual(t, string(liveReadFile(t, existing)), "keep-me")

	pl := r.path("two-pass-log")
	pl0 := liveWriteFile(t, pl+"-0.log", []byte("keep-log"))
	plMB := liveWriteFile(t, pl+"-0.log.mbtree", []byte("keep-mb"))
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "video", "two-pass", mp4, r.path("tp-blocked.mp4"), "--video-bitrate=180k", liveFlag("pass-log-file", pl))
	liveEqual(t, string(liveReadFile(t, pl0)), "keep-log")
	liveEqual(t, string(liveReadFile(t, plMB)), "keep-mb")
	tpDry := liveDecode[struct {
		ConfirmationRequired bool `json:"confirmation_required"`
	}](t, r.ffmpeg(t, "video", "two-pass", mp4, r.path("tp-dry.mp4"), "--video-bitrate=180k", liveFlag("pass-log-file", pl), "--dry-run"))
	if !tpDry.ConfirmationRequired {
		t.Fatal("expected confirmation_required=true for existing two-pass logs")
	}

	plx := r.path("x265-pass-log")
	plxCu := liveWriteFile(t, plx+"-0.log.cutree", []byte("keepcu"))
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "video", "two-pass", mp4, r.path("tp265-blocked.mp4"),
		"--video-codec=libx265", "--video-bitrate=180k", liveFlag("pass-log-file", plx))
	liveEqual(t, string(liveReadFile(t, plxCu)), "keepcu")

	r.fail(t, "CONFIRMATION_REQUIRED", 2, "audio", "strip", mp4, r.path("strip-blocked.mp4"))
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "subtitle", "strip", mp4, r.path("sub-blocked.mp4"))

	dryOut := r.path("dry-only.mp4")
	dry := liveDecode[struct {
		DryRun        bool             `json:"dry_run"`
		PendingChecks []map[string]any `json:"pending_checks"`
		Output        string           `json:"output"`
	}](t, r.ffmpeg(t, "convert", mp4, dryOut, "--dry-run"))
	if !dry.DryRun || dry.Output != dryOut || len(dry.PendingChecks) == 0 {
		t.Fatalf("unexpected dry-run response: %+v", dry)
	}
	if _, err := os.Stat(dryOut); !os.IsNotExist(err) {
		t.Fatalf("dry-run created output file: %v", err)
	}

	r.ffmpeg(t, "convert", mp4, existing, "--force", "--video-codec=copy", "--audio-codec=copy")
	if len(r.inspect(t, existing).Streams) != 2 {
		t.Fatal("forced overwrite did not replace existing file with valid media")
	}
}

func TestLivePrerequisitesCleanPath(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.sampleMP4(t, "sample.mp4")

	r.failWithPath(t, true, "PREREQ_MISSING", 78, "inspect", mp4)

	dryOut := r.path("missing-prereq.mp4")
	p := r.failWithPath(t, true, "PREREQ_MISSING", 78, "convert", mp4, dryOut, "--dry-run")
	if p.Hint == "" {
		t.Fatal("missing ffmpeg install hint")
	}
	if _, err := os.Stat(dryOut); !os.IsNotExist(err) {
		t.Fatalf("dry-run under empty PATH created file: %v", err)
	}

	out, stderr, exit := r.invoke(t, true, "doctor", "ffmpeg")
	if exit != 78 || len(stderr) != 0 {
		t.Fatalf("doctor exited %d, want 78 with empty stderr: %s %s", exit, out, stderr)
	}
	got := liveDecode[liveEnvelope](t, out)
	if got.OK || len(got.Errors) != 0 || len(got.Checks) != 1 || got.Checks[0].Code != "PREREQ_MISSING" || got.Checks[0].Hint == "" {
		t.Fatalf("expected one PREREQ_MISSING doctor check with hint: %s", out)
	}
}
