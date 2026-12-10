package mpv

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/mpv/client"
)

func TestLiveErrorsAllOwnCodes(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	videoOnly := r.makeVideoOnlyMP4(t, "video-only.mp4")
	audioOnly := r.makeAudioOnlyWAV(t, "audio-only.wav")
	badMedia := r.path("bad.txt")
	if err := os.WriteFile(badMedia, []byte("not a media file\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// MPV_FILE_NOT_FOUND (exit 2).
	r.fail(t, client.CodeFileNotFound, 2, "inspect", r.path("missing.mp4"))

	// MPV_INVALID_MEDIA (exit 2).
	r.fail(t, client.CodeInvalidMedia, 2, "inspect", badMedia)

	// MPV_CODEC_NOT_FOUND (exit 2) -- also proves exit-lies on unknown --ovc where mpv exits 0.
	r.fail(t, client.CodeCodecNotFound, 2, "encode", sample, r.path("bad-ovc.mkv"), "--video-codec", "nosuchcodec")
	r.fail(t, client.CodeCodecNotFound, 2, "encode", sample, r.path("bad-oac.mkv"), "--audio-codec", "nosuchaudiocodec")

	// MPV_FORMAT_NOT_FOUND (exit 2).
	r.fail(t, client.CodeFormatNotFound, 2, "encode", sample, r.path("bad-fmt.bin"), "--format", "nosuchfmt")

	// MPV_NO_VIDEO (exit 2) -- proves exit-lies where mpv --vo=image exits 0 with 0 frames.
	r.fail(t, client.CodeNoVideo, 2, "frame", "extract", audioOnly, r.path("frames-none"))

	// MPV_NO_AUDIO (exit 2).
	r.fail(t, client.CodeNoAudio, 2, "audio", "extract", videoOnly, r.path("audio-none.wav"))

	// MPV_OUTPUT_FAILED (exit 1) -- unwritable destination directory.
	roDir := r.path("readonly")
	if err := os.Mkdir(roDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(roDir, 0o700) })
	r.fail(t, client.CodeOutputFailed, 1, "stream", "dump", sample, filepath.Join(roDir, "out.mp4"))

	// MPV_PARTIAL_PLAYBACK (exit 1) -- playlist with one valid and one missing file exits 3.
	partialPL := r.path("partial.m3u")
	if err := os.WriteFile(partialPL, []byte(sample+"\n"+r.path("gone.mp4")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.fail(t, client.CodePartialPlayback, 1, "play", "--headless", "--playlist", partialPL, "--frames", "1")

	// MPV_IPC_FAILED (exit 1) -- nonexistent socket and unknown property.
	r.fail(t, client.CodeIPCFailed, 1, "inspect", "--socket", r.path("missing.sock"))
	r.fail(t, client.CodeIPCFailed, 1, "inspect", sample, "--property", "no-such-mpv-property")

	// USAGE_INVALID (exit 2) -- exit-lies AVOption check and invalid filter.
	r.fail(t, "USAGE_INVALID", 2, "encode", sample, r.path("bad-opt.mkv"), "--video-opt", "badopt=1")
	r.fail(t, "USAGE_INVALID", 2, "play", sample, "--headless", "--vf", "nosuchfilter")
}

func TestLiveDryRunsAndConfirmations(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")

	for _, tc := range []struct {
		args []string
		out  string
	}{
		{[]string{"encode", sample, r.path("dry.mkv"), "--dry-run"}, r.path("dry.mkv")},
		{[]string{"frame", "extract", sample, r.path("dry-frames"), "--dry-run"}, r.path("dry-frames")},
		{[]string{"audio", "extract", sample, r.path("dry.wav"), "--dry-run"}, r.path("dry.wav")},
		{[]string{"stream", "dump", sample, r.path("dry-dump.mp4"), "--dry-run"}, r.path("dry-dump.mp4")},
		{[]string{"stream", "record", sample, r.path("dry-rec.mkv"), "--dry-run"}, r.path("dry-rec.mkv")},
		{[]string{"stats", sample, r.path("dry-stats.txt"), "--dry-run"}, r.path("dry-stats.txt")},
	} {
		out := r.mpv(t, tc.args...)
		plan := liveDecode[struct {
			DryRun        bool           `json:"dry_run"`
			PendingChecks []pendingCheck `json:"pending_checks"`
		}](t, out)
		liveEqual(t, plan.DryRun, true)
		if len(plan.PendingChecks) == 0 {
			t.Fatalf("dry run %v omitted pending_checks", tc.args)
		}
		if _, err := os.Lstat(tc.out); !os.IsNotExist(err) {
			t.Fatalf("dry run created %s", tc.out)
		}
	}

	existing := r.path("exists.mkv")
	if err := os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "encode", sample, existing)
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "encode", sample, r.path("strip.mkv"), "--remove-metadata", "comment")
}

func TestLiveCleanPathPrereqMissing(t *testing.T) {
	r := newLiveRun(t)

	out, errOut, exit := r.invoke(t, true, "doctor", "mpv")
	liveEqual(t, exit, 78)
	if len(out) == 0 {
		t.Fatalf("expected doctor checks on stdout, stderr=%s", errOut)
	}
	doc := liveDecode[liveEnvelope](t, out)
	if doc.OK || len(doc.Checks) == 0 || doc.Checks[0].Code != "PREREQ_MISSING" || doc.Checks[0].Hint == "" {
		t.Fatalf("unexpected doctor output on clean PATH: %s", out)
	}

	r.failWithPath(t, true, "PREREQ_MISSING", 78, "list", "video-outputs")
}
