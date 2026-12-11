package autoeditor

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/autoeditor/client"
)

func copyClip(t *testing.T, src, dst string) string {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return dst
}

func TestLiveEditJobs(t *testing.T) {
	r := newLiveRun(t)
	clip := r.sampleClip(t, "edit_src.mp4", "")

	// edit-default: omits --output to produce <stem>_ALTERED.mp4.
	defCopy := copyClip(t, clip, r.path("default_clip.mp4"))
	defRes := liveDecode[client.EditResult](t, r.autoeditor(t, "edit", defCopy))
	liveEqual(t, defRes.Output, r.path("default_clip_ALTERED.mp4"))
	assertValidMedia(t, r, defRes.Output)

	// edit-margin: README example with --margin alone.
	marginCopy := copyClip(t, clip, r.path("margin_clip.mp4"))
	marginRes := liveDecode[client.EditResult](t, r.autoeditor(t, "edit", marginCopy, "--margin", "0.2sec"))
	liveEqual(t, marginRes.Output, r.path("margin_clip_ALTERED.mp4"))
	assertValidMedia(t, r, marginRes.Output)

	// edit-method: README example with --edit alone.
	methodCopy := copyClip(t, clip, r.path("method_clip.mp4"))
	methodRes := liveDecode[client.EditResult](t, r.autoeditor(t, "edit", methodCopy, "--edit", "motion:threshold=2%"))
	liveEqual(t, methodRes.Output, r.path("method_clip_ALTERED.mp4"))
	assertValidMedia(t, r, methodRes.Output)

	// edit-when-actions: README example with active and inactive actions.
	whenCopy := copyClip(t, clip, r.path("when_clip.mp4"))
	whenRes := liveDecode[client.EditResult](t, r.autoeditor(t, "edit", whenCopy, "--when-normal", "nil", "--when-silent", "cut"))
	liveEqual(t, whenRes.Output, r.path("when_clip_ALTERED.mp4"))
	assertValidMedia(t, r, whenRes.Output)

	// edit-tiered: README example with --edit:2 and --when:2.
	tierCopy := copyClip(t, clip, r.path("tier_clip.mp4"))
	tierRes := liveDecode[client.EditResult](t, r.autoeditor(t, "edit", tierCopy, "--edit-level", "2:audio:-12dB", "--when-level", "2:speed:1.5"))
	liveEqual(t, tierRes.Output, r.path("tier_clip_ALTERED.mp4"))
	assertValidMedia(t, r, tierRes.Output)

	// edit-output: all row flags in one call.
	outEdit := r.path("out_edit.mp4")
	editRes := liveDecode[client.EditResult](t, r.autoeditor(t,
		"edit", clip,
		"--output", outEdit,
		"--edit", "audio:0.04",
		"--when-normal", "nil",
		"--when-silent", "cut",
		"--margin", "0.1s",
		"--intro-margin", "0.05s",
		"--outro-margin", "0.05s",
		"--smooth", "0.1s,0.1s",
	))
	liveEqual(t, editRes.Output, outEdit)
	info := assertValidMedia(t, r, outEdit)
	if info.Container.Duration >= 3.8 {
		t.Fatalf("expected silence cut duration < 3.8s, got %.2fs", info.Container.Duration)
	}

	// edit-ranges-and-actions: all row flags in one call.
	outRanges := r.path("out_ranges.mp4")
	rangeRes := liveDecode[client.EditResult](t, r.autoeditor(t,
		"edit", clip,
		"--output", outRanges,
		"--cut-out", "1.2s,2.2s",
		"--add-in", "0s,0.5s",
		"--set-speed", "1.5,0.5s,1s",
		"--set-action", "nil,3s,3.5s",
	))
	liveEqual(t, rangeRes.Output, outRanges)
	assertValidMedia(t, r, outRanges)

	// edit-transitions-and-markers: all row flags in one call.
	outTrans := r.path("out_trans.mp4")
	transRes := liveDecode[client.EditResult](t, r.autoeditor(t,
		"edit", clip,
		"--output", outTrans,
		"--transition", "dissolve:0.1s",
		"--marker", "0.5s,Intro,blue",
		"--chapters",
	))
	liveEqual(t, transRes.Output, outTrans)
	assertValidMedia(t, r, outTrans)

	// edit-timeline: all row flags in one call.
	outTimeline := r.path("out_timeline.mp4")
	tlRes := liveDecode[client.EditResult](t, r.autoeditor(t,
		"edit", clip,
		"--output", outTimeline,
		"--frame-rate", "ntsc",
		"--sample-rate", "44.1kHz",
		"--resolution", "320,180",
		"--background", "#101010",
	))
	liveEqual(t, tlRes.Output, outTimeline)
	tlInfo := assertValidMedia(t, r, outTimeline)
	if len(tlInfo.Audio) == 0 || tlInfo.Audio[0].SampleRate != 44100 {
		t.Fatalf("expected 44100Hz audio, got %#v", tlInfo.Audio)
	}

	// edit-container-streams: all row flags in one call.
	outStreams := r.path("out_streams.mp4")
	stRes := liveDecode[client.EditResult](t, r.autoeditor(t,
		"edit", clip,
		"--output", outStreams,
		"--no-audio",
		"--no-subtitles",
		"--no-data",
		"--no-faststart",
		"--fragmented",
		"--no-chapters",
	))
	liveEqual(t, stRes.Output, outStreams)
	stInfo := assertValidMedia(t, r, outStreams)
	if len(stInfo.Video) == 0 || len(stInfo.Audio) != 0 {
		t.Fatalf("expected video-only output, got %#v", stInfo)
	}

	// edit-container-audio-only: all row flags in one call.
	outAudio := r.path("out_audio_only.mp4")
	audRes := liveDecode[client.EditResult](t, r.autoeditor(t,
		"edit", clip,
		"--output", outAudio,
		"--no-video",
		"--faststart",
		"--no-fragmented",
	))
	liveEqual(t, audRes.Output, outAudio)
	audInfo := assertValidMedia(t, r, outAudio)
	if len(audInfo.Video) != 0 || len(audInfo.Audio) == 0 {
		t.Fatalf("expected audio-only output, got %#v", audInfo)
	}

	// Codec-disallowed sample rate maps to USAGE_INVALID (exit 2) rather than RUNTIME.
	r.fail(t, "USAGE_INVALID", 2, "edit", clip, "--output", r.path("bad_sr.mp4"), "--sample-rate", "500")
}

func assertValidMedia(t *testing.T, r liveRun, path string) client.MediaInfo {
	t.Helper()
	got := liveDecode[struct{ Files []client.MediaInfo }](t, r.autoeditor(t, "info", "media", path))
	liveEqual(t, len(got.Files), 1)
	liveEqual(t, got.Files[0].Type, "media")
	return got.Files[0]
}
