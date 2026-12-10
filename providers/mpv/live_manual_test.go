package mpv

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/mpv/client"
)

func TestLivePlayStdin(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")
	data, err := os.ReadFile(short)
	if err != nil {
		t.Fatal(err)
	}

	out, errOut, exit := r.invokeCustom(t, false, data, nil, "mpv", "play", "--stdin", "--headless", "--frames", "1")
	if exit != 0 {
		t.Fatalf("stdin play failed (exit=%d): out=%s err=%s", exit, out, errOut)
	}
	got := liveDecode[client.PlayResult](t, out)
	if !got.Played || got.VideoWidth != 160 || got.VideoHeight != 120 {
		t.Fatalf("unexpected stdin playback result: %#v", got)
	}
}

func TestLivePlayAid(t *testing.T) {
	r := newLiveRun(t)
	multi := r.makeMultiTrackMKV(t, "multi-aid.mkv")

	raw := r.mpv(t, "play", multi, "--headless", "--aid", "2", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.SelectedAudioTrack, 2)
}

func TestLivePlayPlaylistStartStandalone(t *testing.T) {
	r := newLiveRun(t)
	a := r.makeShortMP4(t, "first.mp4")
	b := r.makeShortMP4(t, "second.mp4")

	raw := r.mpv(t, "play", a, b, "--headless", "--playlist-start", "1", "--frames", "1")
	env := liveDecode[liveEnvelope](t, raw)
	if len(env.Results) != 1 || env.Results[0].Input != b {
		t.Fatalf("expected standalone playlist-start=1 to play only %s, got %#v", b, env.Results)
	}
}

func TestLivePlayPlaylistScoped(t *testing.T) {
	r := newLiveRun(t)
	pl := r.path("scoped.m3u")
	if err := os.WriteFile(pl, []byte("av://lavfi:testsrc=duration=0.2:size=32x32:rate=10\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	raw := r.mpv(t, "play", "--headless", "--playlist", pl, "--load-unsafe-playlists", "--scope-playlist", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	if !got.Played || got.VideoWidth != 32 || got.VideoHeight != 32 {
		t.Fatalf("expected 32x32 video from scoped unsafe playlist, got %#v", got)
	}
}

func TestLiveListVideoDecoders(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[client.ListResult](t, r.mpv(t, "list", "video-decoders"))
	assertListHas(t, got, "video-decoders", "h264")
}

func TestLivePlayKeepOpen(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	ipc, _ := r.runPlayAndInspect(t, []string{short, "--headless"}, "options/keep-open")
	liveEqual(t, ipc.Properties["options/keep-open"], any(true))
}

func TestLivePlayRawvideoSize(t *testing.T) {
	r := newLiveRun(t)
	yuv := r.makeRawYUV(t, "raw-size.yuv")

	raw := r.mpv(t, "play", yuv, "--headless", "--frames", "1",
		"--demuxer", "rawvideo",
		"--rawvideo-width", "16",
		"--rawvideo-height", "16",
	)
	got := liveDecode[client.PlayResult](t, raw)
	if got.VideoWidth != 16 || got.VideoHeight != 16 {
		t.Fatalf("expected 16x16 rawvideo output, got %dx%d", got.VideoWidth, got.VideoHeight)
	}
}

func TestLivePlayAudioFilterOnly(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	raw := r.mpv(t, "play", short, "--headless", "--af", "format=srate=22050", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.AudioSampleRate, 22050)
}

func TestLiveListAudioFilterHelp(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[client.ListResult](t, r.mpv(t, "list", "audio-filter-help", "--filter", "rubberband"))
	assertListHas(t, got, "audio-filter-help", "transients")
}

func TestLivePlayVideoFilterSws(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	ipc, playOut := r.runPlayAndInspect(t, []string{short, "--headless", "--vf", "scale=80:60", "--sws-allow-zimg", "no"}, "options/sws-allow-zimg")
	got := liveDecode[client.PlayResult](t, playOut)
	if ipc.Properties["options/sws-allow-zimg"] != any(false) || got.VideoWidth != 80 || got.VideoHeight != 60 {
		t.Fatalf("expected sws-allow-zimg=false and 80x60 output, got prop=%v size=%dx%d", ipc.Properties["options/sws-allow-zimg"], got.VideoWidth, got.VideoHeight)
	}
}
