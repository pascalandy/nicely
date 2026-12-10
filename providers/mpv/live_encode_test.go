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
	out := r.path("rawts.mkv")

	raw := r.mpv(t, "encode", sample, out, "--raw-timestamps", "--video-codec", "libx264", "--audio-codec", "aac")
	got := liveDecode[client.EncodeResult](t, raw)
	if got.Bytes <= 0 || got.VideoBytes <= 0 {
		t.Fatalf("unexpected rawts encode: %#v", got)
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
	out := r.path("filtered.mkv")

	raw := r.mpv(t, "encode", sample, out,
		"--video-codec", "libx264",
		"--audio-codec", "aac",
		"--vf", "hflip",
		"--af", "scaletempo",
		"--speed", "1.2",
		"--sub-file", sub,
	)
	got := liveDecode[client.EncodeResult](t, raw)
	if got.Bytes <= 0 || got.VideoBytes <= 0 {
		t.Fatalf("unexpected filtered encode: %#v", got)
	}
}
