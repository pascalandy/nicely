package mpv

import (
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"github.com/pascalandy/nicely/providers/mpv/client"
)

func TestLivePlayTitle(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	ipc, _ := r.runPlayAndInspect(t, []string{short, "--headless", "--title", "Nicely Window"}, "title")
	liveEqual(t, ipc.Properties["title"], any("Nicely Window"))
}

func TestLivePlayVideoFilter(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	raw := r.mpv(t, "play", short, "--headless", "--vf", "scale=80:60", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	if got.VideoWidth != 80 || got.VideoHeight != 60 {
		t.Fatalf("expected scale=80:60 output, got %dx%d", got.VideoWidth, got.VideoHeight)
	}
}

func TestLivePlayAudioFilterSpeed(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	ipc, raw := r.runPlayAndInspect(t, []string{short, "--headless", "--af", "scaletempo,format=srate=22050", "--speed", "1.5"}, "speed")
	got := liveDecode[client.PlayResult](t, raw)
	if got.AudioSampleRate != 22050 || ipc.Properties["speed"] != any(1.5) {
		t.Fatalf("expected 22050Hz and speed 1.5, got rate=%d speed=%#v", got.AudioSampleRate, ipc.Properties["speed"])
	}
}

func TestLivePlayAlang(t *testing.T) {
	r := newLiveRun(t)
	multi := r.makeMultiTrackMKV(t, "multi-alang.mkv")

	raw := r.mpv(t, "play", multi, "--headless", "--alang", "jpn", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.SelectedAudioTrack, 2)
}

func TestLivePlaySlang(t *testing.T) {
	r := newLiveRun(t)
	multi := r.makeMultiTrackMKV(t, "multi-slang.mkv")

	raw := r.mpv(t, "play", multi, "--headless", "--slang", "fra", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.SelectedSubTrack, 2)
}

func TestLivePlayProfileUntimed(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	ipc, _ := r.runPlayAndInspect(t, []string{short, "--headless", "--profile", "low-latency", "--untimed"}, "untimed", "options/video-latency-hacks")
	if ipc.Properties["untimed"] != any(true) || ipc.Properties["options/video-latency-hacks"] != any(true) {
		t.Fatalf("expected low-latency + untimed active, got %#v", ipc.Properties)
	}
}

func TestLivePlayHwdec(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	ipc, _ := r.runPlayAndInspect(t, []string{short, "--headless", "--hwdec", "auto-safe", "--hwdec-codecs", "h264,mpeg2video"}, "hwdec", "hwdec-codecs")
	hwList, ok := ipc.Properties["hwdec"].([]any)
	if !ok || len(hwList) != 1 || hwList[0] != "auto-safe" || ipc.Properties["hwdec-codecs"] != any("h264,mpeg2video") {
		t.Fatalf("expected hwdec=[auto-safe] and hwdec-codecs=h264,mpeg2video, got %#v", ipc.Properties)
	}
}

func TestLivePlayRawvideo(t *testing.T) {
	r := newLiveRun(t)
	yuv := r.makeRawYUV(t, "raw.yuv")

	raw := r.mpv(t, "play", yuv, "--headless", "--frames", "1",
		"--demuxer", "rawvideo",
		"--rawvideo-width", "16",
		"--rawvideo-height", "16",
		"--rawvideo-format", "yuv420p",
		"--rawvideo-fps", "10",
	)
	got := liveDecode[client.PlayResult](t, raw)
	if got.VideoWidth != 16 || got.VideoHeight != 16 || got.PixelFormat != "yuv420p" {
		t.Fatalf("expected 16x16 yuv420p rawvideo, got %#v", got)
	}
}

func TestLivePlayHTTPHeaders(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")
	data, err := os.ReadFile(short)
	if err != nil {
		t.Fatal(err)
	}
	var sawHeader atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("X-Nicely-Test") == "mpv-ok, v2" && req.Header.Get("X-Nicely-Second") == "present" {
			sawHeader.Store(true)
		}
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)

	raw := r.mpv(t, "play", srv.URL+"/short.mp4", "--headless",
		"--http-header", "X-Nicely-Test: mpv-ok, v2",
		"--http-header", "X-Nicely-Second: present",
		"--frames", "1",
	)
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
	if !sawHeader.Load() {
		t.Fatal("local HTTP server did not receive both custom HTTP headers")
	}
}

func TestLivePlayIPCServer(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	ipc, _ := r.runPlayAndInspect(t, []string{short, "--headless"})
	liveEqual(t, ipc.Filename, "short.mp4")
}
