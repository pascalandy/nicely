package mpv

import (
	"testing"

	"github.com/pascalandy/nicely/providers/mpv/client"
)

func TestLiveEncodeMedia(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	out := r.path("encoded.mkv")

	raw := r.mpv(t, "encode", sample, out,
		"--format", "matroska",
		"--format-opt", "live=0",
		"--video-codec", "libx264",
		"--video-opt", "crf=28",
		"--audio-codec", "aac",
		"--audio-opt", "b=96000",
	)
	got := liveDecode[client.EncodeResult](t, raw)
	liveEqual(t, got.Output, out)
	if got.Bytes <= 0 || got.VideoBytes <= 0 || got.AudioBytes <= 0 {
		t.Fatalf("unexpected encode byte counts: %#v", got)
	}

	probe := liveDecode[client.InspectResult](t, r.mpv(t, "inspect", out))
	liveEqual(t, len(probe.Tracks), 2)
}

func TestLiveEncodeVideoOnly(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	out := r.path("video-only.mkv")

	raw := r.mpv(t, "encode", sample, out, "--video-codec", "libx264", "--no-audio")
	got := liveDecode[client.EncodeResult](t, raw)
	if got.Bytes <= 0 || got.VideoBytes <= 0 || got.AudioBytes != 0 {
		t.Fatalf("unexpected video-only encode: %#v", got)
	}
}

func TestLiveEncodeAudioOnly(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	out := r.path("audio-only.mka")

	raw := r.mpv(t, "encode", sample, out, "--audio-codec", "aac", "--no-video")
	got := liveDecode[client.EncodeResult](t, raw)
	if got.Bytes <= 0 || got.AudioBytes <= 0 || got.VideoBytes != 0 {
		t.Fatalf("unexpected audio-only encode: %#v", got)
	}
}

func TestLiveEncodeTrim(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	out := r.path("trimmed.mkv")

	raw := r.mpv(t, "encode", sample, out, "--video-codec", "libx264", "--audio-codec", "aac", "--start", "0.2", "--length", "0.5")
	got := liveDecode[client.EncodeResult](t, raw)
	if got.Bytes <= 0 {
		t.Fatalf("expected non-empty trimmed encode: %#v", got)
	}
	probe := liveDecode[client.InspectResult](t, r.mpv(t, "inspect", out))
	if probe.Duration == nil || *probe.Duration > 0.8 {
		t.Fatalf("expected trimmed duration <= 0.8s, got %v", probe.Duration)
	}
}

func TestLiveEncodeRawts(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMKV(t, "sample.mkv")
	baseline := r.path("no-rawts.mkv")
	out := r.path("rawts.mkv")

	r.mpv(t, "encode", sample, baseline, "--start", "0.5", "--video-codec", "libx264", "--audio-codec", "aac")
	raw := r.mpv(t, "encode", sample, out, "--start", "0.5", "--raw-timestamps", "--video-codec", "libx264", "--audio-codec", "aac")
	got := liveDecode[client.EncodeResult](t, raw)
	basePTS := r.probeFirstVideoPTS(t, baseline)
	rawPTS := r.probeFirstVideoPTS(t, out)
	if got.Bytes <= 0 || basePTS > 0.05 || rawPTS < 0.45 {
		t.Fatalf("expected --raw-timestamps to preserve start PTS >= 0.45s (got base=%f raw=%f)", basePTS, rawPTS)
	}
}

func TestLiveEncodeMetadata(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	out := r.path("meta.mkv")

	raw := r.mpv(t, "encode", sample, out,
		"--video-codec", "libx264",
		"--audio-codec", "aac",
		"--copy-metadata", "yes",
		"--set-metadata", "title=Retagged",
		"--remove-metadata", "comment",
		"--force",
	)
	got := liveDecode[client.EncodeResult](t, raw)
	if got.Bytes <= 0 {
		t.Fatalf("unexpected metadata encode: %#v", got)
	}
	probe := liveDecode[client.InspectResult](t, r.mpv(t, "inspect", out))
	liveEqual(t, probe.MediaTitle, "Retagged")
	liveEqual(t, probe.Metadata["TITLE"], "Retagged")
	if _, exists := probe.Metadata["comment"]; exists {
		t.Fatalf("comment metadata was not removed: %#v", probe.Metadata)
	}
	if _, exists := probe.Metadata["COMMENT"]; exists {
		t.Fatalf("COMMENT metadata was not removed: %#v", probe.Metadata)
	}
}

func TestLiveEncodeFilters(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	sub := r.makeSubtitleSRT(t, "sub.srt")
	baseOut := r.path("base-filt.mkv")
	out := r.path("filtered.mkv")

	baseGot := liveDecode[client.EncodeResult](t, r.mpv(t, "encode", sample, baseOut,
		"--video-codec", "libx264", "--audio-codec", "aac",
		"--vf", "scale=80:60", "--af", "scaletempo,format=srate=22050",
	))
	raw := r.mpv(t, "encode", sample, out,
		"--video-codec", "libx264",
		"--audio-codec", "aac",
		"--vf", "scale=80:60",
		"--af", "scaletempo,format=srate=22050",
		"--speed", "2.0",
		"--sub-file", sub,
	)
	got := liveDecode[client.EncodeResult](t, raw)
	probe := liveDecode[client.InspectResult](t, r.mpv(t, "inspect", out))
	var audioRate int
	for _, tr := range probe.Tracks {
		if tr.Type == "audio" {
			audioRate = tr.SampleRate
		}
	}
	if probe.Width == nil || *probe.Width != 80 || probe.Height == nil || *probe.Height != 60 ||
		audioRate != 22050 || got.AudioBytes >= baseGot.AudioBytes ||
		baseGot.SelectedSubTrack != 0 || got.SelectedSubTrack != 1 {
		t.Fatalf("expected 80x60, 22050Hz, reduced audio bytes at 2x speed, and selected sub track 1: probe=%#v got=%#v base=%#v", probe, got, baseGot)
	}
}
