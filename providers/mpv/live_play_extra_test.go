package mpv

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/pascalandy/nicely/providers/mpv/client"
)

func TestLivePlayTitle(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	raw := r.mpv(t, "play", short, "--headless", "--title", "Nicely Window", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
}

func TestLivePlayVideoFilter(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	raw := r.mpv(t, "play", short, "--headless", "--vf", "format:colormatrix=bt.709", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
}

func TestLivePlayAudioFilterSpeed(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	raw := r.mpv(t, "play", short, "--headless", "--af", "scaletempo", "--speed", "1.2", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
}

func TestLivePlayAlang(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")

	raw := r.mpv(t, "play", sample, "--headless", "--alang", "en,eng", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
}

func TestLivePlaySlang(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")

	raw := r.mpv(t, "play", sample, "--headless", "--slang", "en,fr", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
}

func TestLivePlayProfileUntimed(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	raw := r.mpv(t, "play", short, "--headless", "--profile", "low-latency", "--untimed", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
}

func TestLivePlayHwdec(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	raw := r.mpv(t, "play", short, "--headless", "--hwdec", "no", "--hwdec-codecs", "h264,mpeg2video", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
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
	liveEqual(t, got.Played, true)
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
	sock := filepath.Join(t.TempDir(), "play.sock")

	raw := r.mpv(t, "play", short, "--headless", "--ipc-server", sock, "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	liveEqual(t, got.Played, true)
}
