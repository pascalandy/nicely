package mpv

import (
	"bytes"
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

	// MPV_CODEC_NOT_FOUND (exit 2) -- proves exit-lies on unknown --ovc where mpv exits 0.
	r.fail(t, client.CodeCodecNotFound, 2, "encode", sample, r.path("bad-ovc.mkv"), "--video-codec", "nosuchcodec")
	r.fail(t, client.CodeCodecNotFound, 2, "encode", sample, r.path("bad-oac.mkv"), "--audio-codec", "nosuchaudiocodec")

	// MPV_FORMAT_NOT_FOUND (exit 2) -- covers both unrecognized extension (.bin) and known extension (.mkv) silent-fallback exit-lie.
	r.fail(t, client.CodeFormatNotFound, 2, "encode", sample, r.path("bad-fmt.bin"), "--format", "nosuchfmt")
	badFmtMKV := r.path("bad-fmt.mkv")
	r.fail(t, client.CodeFormatNotFound, 2, "encode", sample, badFmtMKV, "--format", "nosuchfmt")
	if _, err := os.Lstat(badFmtMKV); !os.IsNotExist(err) {
		t.Fatalf("unknown --format with .mkv extension wrote %s", badFmtMKV)
	}

	// MPV_NO_VIDEO (exit 2) -- audio-only exits 2 with missing streams; --frames 0 exits 0 with 0 frames (exit-lies).
	r.fail(t, client.CodeNoVideo, 2, "frame", "extract", audioOnly, r.path("frames-none"))
	r.fail(t, client.CodeNoVideo, 2, "frame", "extract", sample, r.path("frames-zero"), "--frames", "0")

	// MPV_NO_AUDIO (exit 2).
	r.fail(t, client.CodeNoAudio, 2, "audio", "extract", videoOnly, r.path("audio-none.wav"))

	// MPV_OUTPUT_FAILED (exit 1) -- unwritable destination directory.
	roDir := r.path("readonly")
	if err := os.Mkdir(roDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(roDir, 0o700) })
	r.fail(t, client.CodeOutputFailed, 1, "stream", "dump", sample, filepath.Join(roDir, "out.mp4"))

	// MPV_PARTIAL_PLAYBACK + per-item batch results (exit 1) -- valid, missing, and unreadable (chmod 000) items.
	missingItem := r.path("gone.mp4")
	unreadableItem := r.path("unreadable.mp4")
	if err := os.WriteFile(unreadableItem, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(unreadableItem, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(unreadableItem, 0o600) })
	partialPL := r.path("partial.m3u")
	if err := os.WriteFile(partialPL, []byte(sample+"\n"+missingItem+"\n"+unreadableItem+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, errOut, exit := r.invoke(t, false, "mpv", "play", "--headless", "--playlist", partialPL, "--frames", "1")
	if exit != 1 || len(out) != 0 {
		t.Fatalf("partial playlist exited %d (out=%s err=%s), want exit 1", exit, out, errOut)
	}
	lines := bytes.Split(bytes.TrimSpace(errOut), []byte("\n"))
	batch := liveDecode[liveEnvelope](t, lines[len(lines)-1])
	if batch.OK || len(batch.Results) != 3 ||
		!batch.Results[0].OK ||
		batch.Results[1].OK || len(batch.Results[1].Errors) != 1 || batch.Results[1].Errors[0].Code != client.CodeFileNotFound ||
		batch.Results[2].OK || len(batch.Results[2].Errors) != 1 || batch.Results[2].Errors[0].Code != client.CodeInvalidMedia {
		t.Fatalf("unexpected partial batch results: %s", errOut)
	}
	if len(batch.Errors) != 2 || batch.Errors[0].Code != "RUNTIME" || batch.Errors[1].Code != client.CodePartialPlayback {
		t.Fatalf("expected exact batch errors [RUNTIME, %s]: %s", client.CodePartialPlayback, errOut)
	}

	// MPV_IPC_FAILED (exit 1) -- nonexistent socket and unknown property.
	r.fail(t, client.CodeIPCFailed, 1, "inspect", "--socket", r.path("missing.sock"))
	r.fail(t, client.CodeIPCFailed, 1, "inspect", sample, "--property", "no-such-mpv-property")

	// USAGE_INVALID (exit 2) -- exit-lies AVOption check holds even when user passes --msg-level all=no.
	r.fail(t, "USAGE_INVALID", 2, "encode", sample, r.path("bad-opt.mkv"), "--video-opt", "badopt=1", "--msg-level", "all=no")
	r.fail(t, "USAGE_INVALID", 2, "play", sample, "--headless", "--vf", "nosuchfilter")

	// IPC server path refuses to overwrite a regular file.
	r.fail(t, "USAGE_INVALID", 2, "play", sample, "--headless", "--ipc-server", badMedia, "--frames", "1")
}

func TestLiveDryRunsAndConfirmations(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")

	for _, tc := range []struct {
		args []string
		out  string
	}{
		{[]string{"play", sample, "--headless", "--ipc-server", r.path("dry.sock"), "--dry-run"}, r.path("dry.sock")},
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
