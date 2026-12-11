package autoeditor

import (
	"os"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/providers/autoeditor/client"
)

func TestLiveInspectCommands(t *testing.T) {
	r := newLiveRun(t)
	clip := r.sampleClip(t, "inspect.mp4", "nicely live clip")
	noDesc := r.sampleClip(t, "nodesc.mp4", "")
	subClip := r.clipWithSubtitles(t, "withsubs.mkv")

	media := liveDecode[struct{ Files []client.MediaInfo }](t, r.autoeditor(t, "info", "media", clip))
	liveEqual(t, len(media.Files), 1)
	liveEqual(t, media.Files[0].Type, "media")
	if len(media.Files[0].Video) == 0 || len(media.Files[0].Audio) == 0 {
		t.Fatalf("expected video and audio streams: %#v", media.Files[0])
	}

	enc := liveDecode[client.FormatListResult](t, r.autoeditor(t, "info", "encoders", "mp4"))
	liveEqual(t, enc.Kind, "encoders")
	if !slices.Contains(enc.Video, "libx264") && !slices.Contains(enc.Video, "mpeg4") {
		t.Fatalf("unexpected mp4 video encoders: %v", enc.Video)
	}

	dec := liveDecode[client.FormatListResult](t, r.autoeditor(t, "info", "decoders", "mp4"))
	liveEqual(t, dec.Kind, "decoders")
	if len(dec.Video) == 0 || len(dec.Audio) == 0 {
		t.Fatalf("expected mp4 decoders: %#v", dec)
	}

	cod := liveDecode[client.FormatListResult](t, r.autoeditor(t, "info", "codecs", "mp4"))
	liveEqual(t, cod.Kind, "codecs")
	if len(cod.Video) == 0 || len(cod.Audio) == 0 {
		t.Fatalf("expected mp4 codecs: %#v", cod)
	}

	descs := liveDecode[struct{ Files []client.DescEntry }](t, r.autoeditor(t, "desc", clip, noDesc))
	liveEqual(t, len(descs.Files), 2)
	liveEqual(t, descs.Files[0].HasDescription, true)
	liveEqual(t, descs.Files[0].Description, "nicely live clip")
	liveEqual(t, descs.Files[1].HasDescription, false)

	lvlTmp := r.path("levels-tmp")
	if err := os.MkdirAll(lvlTmp, 0o700); err != nil {
		t.Fatal(err)
	}
	lvlEnv := []string{"TMPDIR=" + lvlTmp}

	// levels-default: no flags.
	lvlDef := liveDecode[client.LevelsResult](t, r.autoeditorEnv(t, lvlEnv, "levels", clip))
	liveEqual(t, lvlDef.Method, "audio")
	if len(lvlDef.Values) < 60 {
		t.Fatalf("expected default per-frame level values, got %d", len(lvlDef.Values))
	}

	// levels-motion: --edit motion.
	lvlMotion := liveDecode[client.LevelsResult](t, r.autoeditorEnv(t, lvlEnv, "levels", clip, "--edit", "motion"))
	liveEqual(t, lvlMotion.Method, "motion")
	if len(lvlMotion.Values) < 60 {
		t.Fatalf("expected motion level values, got %d", len(lvlMotion.Values))
	}

	// levels-display: --display d16.
	lvlD16 := liveDecode[client.LevelsResult](t, r.autoeditorEnv(t, lvlEnv, "levels", clip, "--display", "d16"))
	liveEqual(t, lvlD16.Display, "d16")
	if len(lvlD16.Values) < 60 {
		t.Fatalf("expected d16 level values, got %d", len(lvlD16.Values))
	}

	// levels-tuning: --timebase and --no-cache.
	lvlTune := liveDecode[client.LevelsResult](t, r.autoeditor(t, "levels", clip, "--timebase", "10", "--no-cache"))
	liveEqual(t, lvlTune.Timebase, "10")
	if len(lvlTune.Values) < 20 {
		t.Fatalf("expected timebase 10 level values, got %d", len(lvlTune.Values))
	}

	subs := liveDecode[struct{ Files []client.SubdumpFile }](t, r.autoeditor(t, "subdump", subClip))
	liveEqual(t, len(subs.Files), 1)
	if len(subs.Files[0].Tracks) != 1 || len(subs.Files[0].Tracks[0].Cues) != 2 {
		t.Fatalf("unexpected subdump tracks: %#v", subs.Files[0].Tracks)
	}
	liveEqual(t, subs.Files[0].Tracks[0].Cues[0].Text, "Hello nicely")

	prev := liveDecode[client.PreviewResult](t, r.autoeditor(t, "preview", clip, "--edit", "audio:0.04", "--margin", "0.1s"))
	if prev.Length.Output.Seconds <= 0 || prev.Length.Output.Seconds >= prev.Length.Input.Seconds {
		t.Fatalf("expected silence cut in preview: %#v", prev.Length)
	}
	if prev.Clips.Amount < 2 || prev.Cuts.Amount < 1 {
		t.Fatalf("expected at least 2 clips and 1 cut: %#v %#v", prev.Clips, prev.Cuts)
	}
}

func TestLiveCacheAndErrors(t *testing.T) {
	r := newLiveRun(t)
	clip := r.sampleClip(t, "cache_clip.mp4", "")
	silent := r.silentClip(t, "silent.mp4")
	badFile := r.path("notmedia.bin")
	if err := os.WriteFile(badFile, []byte("not a valid media file"), 0o600); err != nil {
		t.Fatal(err)
	}

	cacheTmp := r.path("cache-tmp")
	if err := os.MkdirAll(cacheTmp, 0o700); err != nil {
		t.Fatal(err)
	}
	cacheEnv := []string{"TMPDIR=" + cacheTmp}

	r.autoeditorEnv(t, cacheEnv, "levels", clip, "--edit", "audio", "--timebase", "10")
	listed := liveDecode[client.CacheListResult](t, r.autoeditorEnv(t, cacheEnv, "cache", "list"))
	if listed.TotalBytes <= 0 || len(listed.Entries) == 0 {
		t.Fatalf("expected cached entries after levels: %#v", listed)
	}

	dry := liveDecode[struct {
		DryRun               bool `json:"dry_run"`
		ConfirmationRequired bool `json:"confirmation_required"`
	}](t, r.autoeditorEnv(t, cacheEnv, "cache", "clear", "--dry-run"))
	liveEqual(t, dry.DryRun, true)
	liveEqual(t, dry.ConfirmationRequired, true)

	r.failEnv(t, false, cacheEnv, "CONFIRMATION_REQUIRED", 2, "cache", "clear")
	cleared := liveDecode[struct{ Cleared bool }](t, r.autoeditorEnv(t, cacheEnv, "cache", "clear", "--force"))
	liveEqual(t, cleared.Cleared, true)

	after := liveDecode[client.CacheListResult](t, r.autoeditorEnv(t, cacheEnv, "cache", "list"))
	liveEqual(t, len(after.Entries), 0)

	r.fail(t, client.CodeFileNotFound, 2, "info", "media", r.path("missing.mp4"))
	r.fail(t, client.CodeInvalidMedia, 2, "info", "media", badFile)
	r.fail(t, client.CodeInvalidMedia, 2, "desc", badFile)
	r.fail(t, client.CodeEmptyTimeline, 1, "preview", silent, "--edit", "audio:0.04")
	r.fail(t, "USAGE_INVALID", 2, "info", "encoders", "notarealformat999")
}

func TestLivePrereqMissing(t *testing.T) {
	r := newLiveRun(t)
	clip := r.sampleClip(t, "prereq.mp4", "")

	out, errOut, exit := r.invokeEnv(t, true, nil, "doctor", "autoeditor")
	if exit != 78 {
		t.Fatalf("doctor exit = %d, want 78; stdout=%s stderr=%s", exit, out, errOut)
	}
	doc := liveDecode[liveEnvelope](t, out)
	if len(doc.Checks) == 0 || doc.Checks[0].Code != "PREREQ_MISSING" || doc.Checks[0].Hint == "" {
		t.Fatalf("unexpected doctor checks: %#v", doc.Checks)
	}

	r.failEnv(t, true, nil, "PREREQ_MISSING", 78, "preview", clip)
}
