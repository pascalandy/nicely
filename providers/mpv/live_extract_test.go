package mpv

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/mpv/client"
)

func TestLiveFrameExtractPNG(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	dir := r.path("frames-png")

	raw := r.mpv(t, "frame", "extract", sample, dir,
		"--format", "png",
		"--png-compression", "5",
		"--png-filter", "3",
		"--high-bit-depth", "no",
		"--tag-colorspace", "yes",
		"--frames", "2",
	)
	got := liveDecode[client.FrameExtractResult](t, raw)
	liveEqual(t, got.Format, "png")
	liveEqual(t, got.FrameCount, 2)
	liveEqual(t, len(got.Files), 2)
	info, err := os.Stat(got.Files[0])
	if err != nil || info.Size() == 0 {
		t.Fatalf("missing png frame %s: %v", got.Files[0], err)
	}
}

func TestLiveFrameExtractJPEG(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	dir := r.path("frames-jpeg")

	raw := r.mpv(t, "frame", "extract", sample, dir,
		"--format", "jpg",
		"--jpeg-quality", "80",
		"--jpeg-source-chroma", "yes",
		"--frames", "1",
	)
	got := liveDecode[client.FrameExtractResult](t, raw)
	liveEqual(t, got.Format, "jpg")
	liveEqual(t, got.FrameCount, 1)

	// Verify --format jpeg also discovers mpv's .jpg output cleanly.
	jpegDir := r.path("frames-jpeg-alias")
	jpegRaw := r.mpv(t, "frame", "extract", sample, jpegDir, "--format", "jpeg", "--frames", "1")
	jpegGot := liveDecode[client.FrameExtractResult](t, jpegRaw)
	liveEqual(t, jpegGot.Format, "jpeg")
	liveEqual(t, jpegGot.FrameCount, 1)
}

func TestLiveFrameExtractWebP(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	dir := r.path("frames-webp")

	raw := r.mpv(t, "frame", "extract", sample, dir,
		"--format", "webp",
		"--webp-lossless",
		"--webp-quality", "85",
		"--webp-compression", "3",
		"--frames", "1",
	)
	got := liveDecode[client.FrameExtractResult](t, raw)
	liveEqual(t, got.Format, "webp")
	liveEqual(t, got.FrameCount, 1)
}

func TestLiveFrameExtractJXL(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	dir := r.path("frames-jxl")

	raw := r.mpv(t, "frame", "extract", sample, dir,
		"--format", "jxl",
		"--jxl-distance", "1.5",
		"--jxl-effort", "3",
		"--frames", "1",
	)
	got := liveDecode[client.FrameExtractResult](t, raw)
	liveEqual(t, got.Format, "jxl")
	liveEqual(t, got.FrameCount, 1)
}

func TestLiveFrameExtractAVIF(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	dir := r.path("frames-avif")

	raw := r.mpv(t, "frame", "extract", sample, dir,
		"--format", "avif",
		"--avif-encoder", "libaom-av1",
		"--avif-pixfmt", "yuv420p",
		"--frames", "1",
	)
	got := liveDecode[client.FrameExtractResult](t, raw)
	liveEqual(t, got.Format, "avif")
	liveEqual(t, got.FrameCount, 1)
}

func TestLiveAudioExtractWAV(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	out := r.path("audio.wav")

	raw := r.mpv(t, "audio", "extract", sample, out)
	got := liveDecode[client.AudioExtractResult](t, raw)
	liveEqual(t, got.Output, out)
	liveEqual(t, got.Format, "wav")
	liveEqual(t, got.SampleRate, 44100)
	liveEqual(t, got.Channels, 1)
	if got.Bytes < 100000 {
		t.Fatalf("unexpected wav byte size: %d", got.Bytes)
	}
}

func TestLiveAudioExtractPCMAppend(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")
	out := r.path("audio.pcm")

	first := liveDecode[client.AudioExtractResult](t, r.mpv(t, "audio", "extract", short, out, "--raw"))
	liveEqual(t, first.Format, "pcm")
	second := liveDecode[client.AudioExtractResult](t, r.mpv(t, "audio", "extract", short, out, "--raw", "--append", "--force"))
	liveEqual(t, second.Bytes, first.Bytes*2)
}
