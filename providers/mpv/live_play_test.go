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

	ipc, _ := r.runPlayAndInspect(t, []string{short, "--headless", "--fullscreen"})
	if ipc.Fullscreen == nil || !*ipc.Fullscreen {
		t.Fatalf("expected live mpv IPC fullscreen=true, got %v", ipc.Fullscreen)
	}
}

func TestLivePlayNoAudio(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	raw := r.mpv(t, "play", short, "--headless", "--no-audio", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	if !got.Played || got.AudioOutput != "" || got.SelectedAudioTrack != 0 || got.SelectedVideoTrack != 1 {
		t.Fatalf("expected video without audio, got %#v", got)
	}
}

func TestLivePlayNoVideo(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	raw := r.mpv(t, "play", short, "--headless", "--no-video")
	got := liveDecode[client.PlayResult](t, raw)
	if !got.Played || got.VideoOutput != "" || got.SelectedVideoTrack != 0 || got.SelectedAudioTrack != 1 {
		t.Fatalf("expected audio without video, got %#v", got)
	}
}

func TestLivePlayRange(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")

	ipc, _ := r.runPlayAndInspect(t, []string{sample, "--headless", "--start", "0.2", "--end", "0.5"}, "options/start", "options/end")
	liveEqual(t, ipc.Properties["options/start"], any("0.2"))
	liveEqual(t, ipc.Properties["options/end"], any("0.5"))
}

func TestLivePlayLengthFrames(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")

	ipc, _ := r.runPlayAndInspect(t, []string{sample, "--headless", "--no-audio", "--start", "0.1", "--length", "0.4", "--frames", "2"}, "options/start", "options/length", "options/frames")
	liveEqual(t, ipc.Properties["options/start"], any("0.1"))
	liveEqual(t, ipc.Properties["options/length"], any("0.4"))
	liveEqual(t, ipc.Properties["options/frames"], any(float64(2)))
}

func TestLivePlaySubtitle(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")
	sub := r.makeSubtitleSRT(t, "sub.srt")

	raw := r.mpv(t, "play", short, "--headless", "--sub-file", sub, "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.SelectedSubTrack, 1)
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
	env := liveDecode[liveEnvelope](t, raw)
	liveEqual(t, len(env.Results), 2)
	liveEqual(t, env.Results[0].Input, a)
	liveEqual(t, env.Results[1].Input, b)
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
	env := liveDecode[liveEnvelope](t, raw)
	if len(env.Results) != 1 || env.Results[0].Input != b {
		t.Fatalf("expected playlist-start=1 to play only %s, got %#v", b, env.Results)
	}
}

func TestLivePlayPlaylistUnsafe(t *testing.T) {
	r := newLiveRun(t)
	pl := r.path("unsafe.m3u")
	if err := os.WriteFile(pl, []byte("av://lavfi:testsrc=duration=0.2:size=32x32:rate=10\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Without --load-unsafe-playlists, mpv blocks av:// entries in playlists.
	r.fail(t, client.CodeInvalidMedia, 2, "play", "--headless", "--playlist", pl, "--frames", "1")

	raw := r.mpv(t, "play", "--headless", "--playlist", pl, "--load-unsafe-playlists", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	if !got.Played || got.VideoWidth != 32 || got.VideoHeight != 32 {
		t.Fatalf("expected 32x32 lavfi video from unsafe playlist, got %#v", got)
	}
}
