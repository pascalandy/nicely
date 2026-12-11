package editly

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func TestLiveTuningTransitionAndTiming(t *testing.T) {
	r := newLiveRun(t)
	fx := r.makeFixtures(t)
	bluePNG := r.makeColorPNG(t, "blue.png", "blue")
	redPNG := r.makeColorPNG(t, "red.png", "red")

	// Transition name on compose deterministically selects dummy vs fade (never random fallback).
	fadeOut := r.path("tr-fade.mp4")
	r.editlyOK(t, nil, "compose", bluePNG, redPNG,
		"--output", fadeOut, "--transition-name", "fade", "--transition-duration", "1",
		"--clip-duration", "2", "--fast")
	dummyOut := r.path("tr-dummy.mp4")
	r.editlyOK(t, nil, "compose", bluePNG, redPNG,
		"--output", dummyOut, "--transition-name", "dummy", "--transition-duration", "1",
		"--clip-duration", "2", "--fast")
	dummyStart := r.frameHashAt(t, dummyOut, "0.5")
	dummyBefore := r.frameHashAt(t, dummyOut, "1.3")
	dummyAfter := r.frameHashAt(t, dummyOut, "1.7")
	dummyEnd := r.frameHashAt(t, dummyOut, "2.5")
	fadeMid := r.frameHashAt(t, fadeOut, "1.3")
	if dummyStart == dummyEnd || dummyBefore != dummyStart || dummyAfter != dummyEnd || fadeMid == dummyStart || fadeMid == dummyEnd {
		t.Fatalf("--transition-name check failed: dummy=(%s,%s,%s,%s) fadeMid=%s", dummyStart, dummyBefore, dummyAfter, dummyEnd, fadeMid)
	}

	// Render with --transition-name and --font-path preserves sibling spec defaults.
	mergedSpec := writeLiveFile(t, r.path("merged-defaults.json5"), `{
		fast: true,
		defaults: {
			transition: { duration: 0.9 },
			layer: { text: 'PreservedTitle' },
		},
		clips: [
			{ duration: 2, layers: [{ type: 'title' }] },
			{ duration: 2, layers: [{ type: 'title' }] },
		],
	}`)
	mergedOut := r.path("merged-defaults.mp4")
	r.editlyOK(t, nil, "render", mergedSpec, "--output", mergedOut, "--transition-name", "fade", "--font-path", fx.font)
	mergedDur, err := strconv.ParseFloat(r.probe(t, mergedOut).Format.Duration, 64)
	if err != nil || mergedDur < 2.95 || mergedDur > 3.25 {
		t.Fatalf("merged render duration = %v (%v), want ~3.1s preserving defaults.transition.duration=0.9", mergedDur, err)
	}

	// Transition duration 0.9s on two 2.0s clips yields ~3.1s (default 0.5s would yield ~3.5s).
	trDurOut := r.path("tr-dur.mp4")
	r.editlyOK(t, nil, "compose", "title:A", "title:B",
		"--output", trDurOut, "--transition-name", "fade", "--transition-duration", "0.9",
		"--clip-duration", "2", "--fast")
	dur, err := strconv.ParseFloat(r.probe(t, trDurOut).Format.Duration, 64)
	if err != nil || dur < 2.95 || dur > 3.25 {
		t.Fatalf("transition-duration video length = %v (%v), want ~3.1s", dur, err)
	}

	// Clip duration controls single-clip length (default is 4.0s).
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

	// 1s audio looped over a 2.5s video stays audible after 1.5s; non-looped tail is silent.
	noLoopOut := r.path("no-loop-audio.mp4")
	r.editlyOK(t, nil, "compose", "title:NoLoop", "--output", noLoopOut,
		"--clip-duration", "2.5", "--audio-file-path", fx.audio, "--fast")
	loopOut := r.path("loop-audio.mp4")
	r.editlyOK(t, nil, "compose", "title:Loop", "--output", loopOut,
		"--clip-duration", "2.5", "--audio-file-path", fx.audio, "--loop-audio", "--fast")
	noLoopTailDB := r.measureMeanVolumeDB(t, noLoopOut, "1.5", "0.8")
	loopTailDB := r.measureMeanVolumeDB(t, loopOut, "1.5", "0.8")
	if loopTailDB <= -45.0 || noLoopTailDB >= -60.0 || loopTailDB-noLoopTailDB < 30.0 {
		t.Fatalf("--loop-audio tail loudness failed: looped=%.2f dB, unlooped=%.2f dB", loopTailDB, noLoopTailDB)
	}

	keepOut := r.path("keep-source.mp4")
	r.editlyOK(t, nil, "compose", fx.video, "--output", keepOut, "--keep-source-audio", "--fast")
	if !r.probe(t, keepOut).hasCodecType("audio") {
		t.Fatalf("expected audio stream with --keep-source-audio")
	}

	// Attenuating --output-volume by -20dB lowers measured mean loudness by at least 12 dB.
	baseVolOut := r.path("base-vol.mp4")
	r.editlyOK(t, nil, "compose", fx.video, "--output", baseVolOut,
		"--keep-source-audio", "--audio-file-path", fx.audio, "--fast")
	volOut := r.path("output-vol.mp4")
	r.editlyOK(t, nil, "compose", fx.video, "--output", volOut,
		"--keep-source-audio", "--audio-file-path", fx.audio, "--output-volume", "-20dB", "--fast")
	baseDB := r.measureMeanVolumeDB(t, baseVolOut, "0.1", "0.8")
	quietDB := r.measureMeanVolumeDB(t, volOut, "0.1", "0.8")
	if quietDB > baseDB-12.0 {
		t.Fatalf("--output-volume -20dB did not attenuate audio: base=%.2f dB, attenuated=%.2f dB", baseDB, quietDB)
	}
}

func TestLiveTuningRemoteFastVerbose(t *testing.T) {
	r := newLiveRun(t)
	fx := r.makeFixtures(t)
	pngBytes, err := os.ReadFile(fx.image)
	if err != nil {
		t.Fatal(err)
	}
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
	sawVerboseMarker := false
	for _, line := range gotVerb.VerboseLines {
		if _, ok := strings.CutPrefix(line, "Writing frame:"); ok || line == "Cleanup" {
			sawVerboseMarker = true
			break
		}
	}
	if !sawVerboseMarker {
		t.Fatalf("expected editly verbose frame or cleanup marker in verbose_lines: %#v", gotVerb.VerboseLines)
	}
}
