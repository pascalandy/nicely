package mpv

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/mpv/client"
)

func TestLivePlayMedia(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")

	raw := r.mpv(t, "play", short)
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
	liveEqual(t, len(got.Inputs), 1)
}

func TestLivePlayHeadless(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	raw := r.mpv(t, "play", short, "--video-output", "null", "--audio-output", "null")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
	liveEqual(t, got.VideoOutput, "null")
	liveEqual(t, got.AudioOutput, "null")
}

func TestLivePlayFullscreen(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	raw := r.mpv(t, "play", short, "--headless", "--fullscreen", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
	liveEqual(t, got.Fullscreen, true)
}

func TestLivePlayNoAudio(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	raw := r.mpv(t, "play", short, "--headless", "--no-audio", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
}

func TestLivePlayNoVideo(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	raw := r.mpv(t, "play", short, "--headless", "--no-video")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
}

func TestLivePlayRange(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")

	raw := r.mpv(t, "play", sample, "--headless", "--start", "0.1", "--end", "0.3")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
}

func TestLivePlayLengthFrames(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")

	raw := r.mpv(t, "play", sample, "--headless", "--start", "0.1", "--length", "0.3", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
}

func TestLivePlaySubtitle(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")
	sub := r.makeSubtitleSRT(t, "sub.srt")

	raw := r.mpv(t, "play", short, "--headless", "--sub-file", sub, "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
}

func TestLivePlayPlaylist(t *testing.T) {
	r := newLiveRun(t)
	a := r.makeShortMP4(t, "a.mp4")
	b := r.makeShortMP4(t, "b.mp4")
	pl := r.path("list.m3u")
	if err := os.WriteFile(pl, []byte(a+"\n"+b+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	raw := r.mpv(t, "play", "--headless", "--playlist", pl, "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
	liveEqual(t, got.Playlist, pl)
}

func TestLivePlayPlaylistStart(t *testing.T) {
	r := newLiveRun(t)
	a := r.makeShortMP4(t, "a.mp4")
	b := r.makeShortMP4(t, "b.mp4")
	pl := r.path("list-start.m3u")
	if err := os.WriteFile(pl, []byte(a+"\n"+b+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	raw := r.mpv(t, "play", "--headless", "--playlist", pl, "--playlist-start", "1", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
}

func TestLivePlayPlaylistUnsafe(t *testing.T) {
	r := newLiveRun(t)
	a := r.makeShortMP4(t, "a.mp4")
	pl := r.path("unsafe.m3u")
	if err := os.WriteFile(pl, []byte(a+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	raw := r.mpv(t, "play", "--headless", "--playlist", pl, "--load-unsafe-playlists", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
}
