package editly

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
)

func TestLiveTuningTransitionAndTiming(t *testing.T) {
	r := newLiveRun(t)

	// Transition name on a JSON5 spec without defaults also exercises staged defaults injection.
	noDefSpec := writeLiveFile(t, r.path("nodef.json5"), `{
		fast: true,
		clips: [
			{ duration: 1, layers: [{ type: 'title', text: 'One' }] },
			{ duration: 1, layers: [{ type: 'title', text: 'Two' }] },
		],
	}`)
	trOut := r.path("tr-name.mp4")
	gotName := r.editlyOK(t, nil, "render", noDefSpec, "--output", trOut, "--transition-name", "fade")
	if gotName.SizeBytes <= 0 {
		t.Fatalf("expected non-empty transition-name output: %#v", gotName)
	}

	// Transition duration shortens total clip length from 2.0s to ~1.6s.
	trDurOut := r.path("tr-dur.mp4")
	r.editlyOK(t, nil, "compose", "title:A", "title:B",
		"--output", trDurOut, "--transition-name", "fade", "--transition-duration", "0.4",
		"--clip-duration", "1", "--fast")
	dur, err := strconv.ParseFloat(r.probe(t, trDurOut).Format.Duration, 64)
	if err != nil || dur < 1.3 || dur > 1.9 {
		t.Fatalf("transition-duration video length = %v (%v), want ~1.6s", dur, err)
	}

	// Clip duration controls single-clip length.
	clipDurOut := r.path("clip-dur.mp4")
	r.editlyOK(t, nil, "compose", "title:OneSec", "--output", clipDurOut, "--clip-duration", "1", "--fast")
	clipDur, err := strconv.ParseFloat(r.probe(t, clipDurOut).Format.Duration, 64)
	if err != nil || clipDur < 0.8 || clipDur > 1.3 {
		t.Fatalf("clip-duration video length = %v (%v), want ~1.0s", clipDur, err)
	}
}

func TestLiveTuningDimensionsAndFPS(t *testing.T) {
	r := newLiveRun(t)
	fx := r.makeFixtures(t)

	widthOut := r.path("width.mp4")
	gotW := r.editlyOK(t, nil, "compose", fx.image, "--output", widthOut, "--width", "160", "--clip-duration", "1")
	if gotW.Width != 160 || r.probe(t, widthOut).Streams[0].Width != 160 {
		t.Fatalf("width mismatch: result=%#v", gotW)
	}

	heightOut := r.path("height.mp4")
	gotH := r.editlyOK(t, nil, "compose", fx.image, "--output", heightOut, "--width", "160", "--height", "120", "--clip-duration", "1")
	probeH := r.probe(t, heightOut)
	if gotH.Height != 120 || probeH.Streams[0].Height != 120 {
		t.Fatalf("height mismatch: result=%#v probe=%#v", gotH, probeH)
	}

	fpsOut := r.path("fps.mp4")
	gotFPS := r.editlyOK(t, nil, "compose", fx.image, "--output", fpsOut, "--width", "128", "--height", "96", "--fps", "12", "--clip-duration", "1")
	probeFPS := r.probe(t, fpsOut)
	if gotFPS.FPS != 12 || probeFPS.Streams[0].RFrameRate != "12/1" {
		t.Fatalf("fps mismatch: result=%#v probe=%#v", gotFPS, probeFPS)
	}
}

func TestLiveTuningAudioOptions(t *testing.T) {
	r := newLiveRun(t)
	fx := r.makeFixtures(t)

	loopOut := r.path("loop-audio.mp4")
	r.editlyOK(t, nil, "compose", "title:Loop", "--output", loopOut,
		"--clip-duration", "2", "--audio-file-path", fx.audio, "--loop-audio", "--fast")
	if !r.probe(t, loopOut).hasCodecType("audio") {
		t.Fatalf("expected audio stream with --loop-audio")
	}

	keepOut := r.path("keep-source.mp4")
	r.editlyOK(t, nil, "compose", fx.video, "--output", keepOut, "--keep-source-audio", "--fast")
	if !r.probe(t, keepOut).hasCodecType("audio") {
		t.Fatalf("expected audio stream with --keep-source-audio")
	}

	volOut := r.path("output-vol.mp4")
	r.editlyOK(t, nil, "compose", fx.video, "--output", volOut,
		"--keep-source-audio", "--audio-file-path", fx.audio, "--output-volume", "-6dB", "--fast")
	if !r.probe(t, volOut).hasCodecType("audio") {
		t.Fatalf("expected audio stream with --output-volume")
	}
}

func TestLiveTuningRemoteFastVerbose(t *testing.T) {
	r := newLiveRun(t)
	fx := r.makeFixtures(t)
	pngBytes, err := os.ReadFile(fx.image)
	if err != nil {
		t.Fatal(err)
	}
	// Local fixture server for live --allow-remote-requests verification.
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	t.Cleanup(srv.Close)
	remoteURL := srv.URL + "/sample.png"

	deniedOut := r.path("remote-denied.mp4")
	r.editlyFail(t, nil, "EDITLY_REMOTE_REQUESTS_DENIED", 2, "compose", remoteURL, "--output", deniedOut, "--clip-duration", "1", "--fast")
	if hits.Load() != 0 {
		t.Fatalf("denied remote URL hit server %d times", hits.Load())
	}

	allowedOut := r.path("remote-ok.mp4")
	gotRemote := r.editlyOK(t, nil, "compose", remoteURL, "--output", allowedOut, "--allow-remote-requests", "--clip-duration", "1", "--fast")
	if hits.Load() == 0 || gotRemote.SizeBytes <= 0 {
		t.Fatalf("remote render did not fetch image: hits=%d res=%#v", hits.Load(), gotRemote)
	}

	fastOut := r.path("fast.mp4")
	gotFast := r.editlyOK(t, nil, "compose", "title:Fast", "--output", fastOut, "--clip-duration", "1", "--fast")
	if !gotFast.Fast || gotFast.Width != 250 || gotFast.FPS != 15 {
		t.Fatalf("unexpected --fast output: %#v", gotFast)
	}

	verbOut := r.path("verbose.mp4")
	gotVerb := r.editlyOK(t, nil, "compose", "title:Verbose", "--output", verbOut, "--clip-duration", "1", "--fast", "--editly-verbose")
	if len(gotVerb.VerboseLines) == 0 {
		t.Fatalf("expected verbose_lines with --editly-verbose: %#v", gotVerb)
	}
}
