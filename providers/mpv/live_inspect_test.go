package mpv

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/pascalandy/nicely/providers/mpv/client"
)

func TestLiveInspectMedia(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")

	raw := r.mpv(t, "inspect", sample, "--property", "video-params")
	got := liveDecode[client.InspectResult](t, raw)
	liveEqual(t, got.Filename, "sample.mp4")
	if got.Width == nil || *got.Width != 160 || got.Height == nil || *got.Height != 120 {
		t.Fatalf("unexpected dimensions: %v x %v", got.Width, got.Height)
	}
	if got.Duration == nil || *got.Duration < 0.9 {
		t.Fatalf("unexpected duration: %v", got.Duration)
	}
	if len(got.Tracks) != 2 {
		t.Fatalf("expected 2 tracks, got %d", len(got.Tracks))
	}
	if got.Properties["video-params"] == nil {
		t.Fatalf("expected video-params in properties: %#v", got.Properties)
	}
}

func TestLiveInspectSubtitles(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	sub := r.makeSubtitleSRT(t, "sub.srt")

	raw := r.mpv(t, "inspect", sample, "--sub-file", sub)
	got := liveDecode[client.InspectResult](t, raw)
	foundSub := false
	for _, tr := range got.Tracks {
		if tr.Type == "sub" && tr.External {
			foundSub = true
		}
	}
	if !foundSub {
		t.Fatalf("expected external subtitle track, got %#v", got.Tracks)
	}
}

func TestLiveInspectRawvideo(t *testing.T) {
	r := newLiveRun(t)
	yuv := r.makeRawYUV(t, "raw.yuv")

	raw := r.mpv(t, "inspect", yuv,
		"--demuxer", "rawvideo",
		"--rawvideo-width", "16",
		"--rawvideo-height", "16",
		"--rawvideo-format", "yuv420p",
		"--rawvideo-fps", "10",
	)
	got := liveDecode[client.InspectResult](t, raw)
	if got.Width == nil || *got.Width != 16 || got.Height == nil || *got.Height != 16 {
		t.Fatalf("unexpected rawvideo dimensions: %v x %v", got.Width, got.Height)
	}
}

func TestLiveInspectSocket(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	sock := r.startIPCServer(t, sample)

	var raw []byte
	for range 10 {
		out, _, exit := r.invoke(t, false, "mpv", "inspect", "--socket", sock, "--property", "title")
		if exit == 0 {
			raw = out
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(raw) == 0 {
		t.Fatal("could not inspect live mpv socket within bounded retries")
	}
	got := liveDecode[client.InspectResult](t, raw)
	if got.Fullscreen == nil || !*got.Fullscreen {
		t.Fatalf("expected fullscreen=true on live socket, got %v", got.Fullscreen)
	}
	if got.Pause == nil || !*got.Pause {
		t.Fatalf("expected pause=true on live socket, got %v", got.Pause)
	}
	liveEqual(t, got.Properties["title"], any("LiveIPC"))
}

func TestLiveInspectSlowHTTP(t *testing.T) {
	r := newLiveRun(t)
	wav := r.makeAudioOnlyWAV(t, "delayed.wav")
	body, err := os.ReadFile(wav)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		time.Sleep(2500 * time.Millisecond)
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	raw := r.mpv(t, "inspect", srv.URL+"/delayed.wav")
	got := liveDecode[client.InspectResult](t, raw)
	if got.FileFormat == "" || len(got.Tracks) == 0 {
		t.Fatalf("expected valid metadata for delayed HTTP WAV, got %#v", got)
	}
}
