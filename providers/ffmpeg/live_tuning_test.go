package ffmpeg

import (
	"path/filepath"
	"testing"
)

func TestLiveTuningCoreControls(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.sampleMP4(t, "sample.mp4")

	stagedOut := r.path("staged.mp4")
	staged := liveDecode[liveWrite](t, r.ffmpeg(t, "convert", mp4, stagedOut, "--video-codec=copy", "--audio-codec=copy"))
	if staged.SizeBytes <= 0 { // job: tuning-banner-overwrite
		t.Fatal("staged overwrite failed")
	}

	pat := r.path("noover-%03d.png")
	noOver := liveDecode[liveWrite](t, r.ffmpeg(t, "video", "frames", mp4, pat, "--frames=1"))
	if len(noOver.Outputs) != 1 { // job: tuning-no-overwrite
		t.Fatalf("expected 1 frame under -n, got %v", noOver.Outputs)
	}

	statsOut := r.path("stats-level.mp4")
	r.ffmpeg(t, "convert", mp4, statsOut, "--log-level=info", "--log-repeat", "--log-level-prefix", "--stats", "--stats-period=0.5", "--video-codec=copy", "--audio-codec=copy")
	if len(r.inspect(t, statsOut).Streams) != 2 { // job: tuning-loglevel-stats
		t.Fatal("loglevel/stats tuning failed")
	}

	progRes := liveDecode[struct {
		Valid    bool
		Progress map[string]any
	}](t, r.ffmpeg(t, "verify", mp4, "--progress"))
	if !progRes.Valid || progRes.Progress["status"] != "end" { // job: tuning-progress
		t.Fatalf("expected progress status=end, got %+v", progRes)
	}

	reportLog := r.path("ffreport.log")
	reportOut := r.path("reported.mp4")
	r.ffmpeg(t, "convert", mp4, reportOut, liveFlag("report-file", reportLog), "--log-level=info", "--video-codec=copy", "--audio-codec=copy")
	stray, err := filepath.Glob(r.path("ffmpeg-*.log"))
	if err != nil {
		t.Fatal(err)
	}
	if len(liveReadFile(t, reportLog)) == 0 || len(stray) != 0 { // job: tuning-report
		t.Fatalf("report-file empty or stray logs created: %v", stray)
	}

	benchRes := liveDecode[struct {
		Valid     bool
		Benchmark map[string]any
	}](t, r.ffmpeg(t, "verify", mp4, "--benchmark", "--benchmark-all"))
	if !benchRes.Valid || benchRes.Benchmark == nil { // job: tuning-benchmark
		t.Fatalf("expected benchmark metrics, got %+v", benchRes)
	}

	benchPrefOut := r.path("bench-prefixed.mp4")
	benchPref := liveDecode[liveWrite](t, r.ffmpeg(t, "convert", mp4, benchPrefOut,
		"--video-codec=copy", "--audio-codec=copy", "--benchmark", "--log-level-prefix",
	))
	if benchPref.Benchmark == nil || len(r.inspect(t, benchPrefOut).Streams) != 2 {
		t.Fatalf("expected prefixed benchmark metrics and valid output, got %+v", benchPref)
	}
}

func TestLiveTuningEngineAndQueues(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.sampleMP4(t, "sample.mp4")

	resOut := r.path("resources.mp4")
	r.ffmpeg(t, "convert", mp4, resOut,
		"--max-alloc=1073741824", "--cpu-flags=all", "--cpu-count=2", "--time-limit=30",
		"--video-codec=copy", "--audio-codec=copy",
	)
	if len(r.inspect(t, resOut).Streams) != 2 { // job: tuning-resources
		t.Fatal("resource tuning failed")
	}

	unkOut := r.path("unknown.mp4")
	r.ffmpeg(t, "remux", mp4, unkOut, "--ignore-unknown", "--copy-unknown", "--recast-media", "--find-stream-info")
	if len(r.inspect(t, unkOut).Streams) != 2 { // job: tuning-unknown-streams
		t.Fatal("unknown-streams tuning failed")
	}

	filtOut := r.path("filt-engine.mp4")
	r.ffmpeg(t, "filter", filtOut, liveFlag("input", mp4),
		"--graph=[0:v]null[v]", "--map=[v]",
		"--filter-threads=2", "--filter-buffered-frames=32", "--filter-complex-threads=2", "--auto-conversion-filters",
	)
	if len(r.inspect(t, filtOut).Streams) != 1 { // job: tuning-filter-engine
		t.Fatal("filter-engine tuning failed")
	}

	reinit := liveDecode[struct{ Valid bool }](t, r.ffmpeg(t, "verify", mp4, "--reinit-filter=0", "--drop-changed=0", "--discard=none"))
	if !reinit.Valid { // job: tuning-filter-reinit
		t.Fatal("filter-reinit tuning failed")
	}

	tsOut := r.path("timestamps.mp4")
	r.ffmpeg(t, "remux", mp4, tsOut,
		"--copy-ts", "--start-at-zero", "--copy-tb=1",
		"--dts-delta-threshold=10", "--dts-error-threshold=10", "--frame-drop-threshold=-1.1",
		"--copy-inkf", "--copy-prior-ss=1",
	)
	if len(r.inspect(t, tsOut).Streams) != 2 { // job: tuning-timestamps
		t.Fatal("timestamps tuning failed")
	}

	tbOut := r.path("timebase.mp4")
	r.ffmpeg(t, "convert", mp4, tbOut, "--time-base=1/1000", "--enc-time-base=demux", "--video-codec=libx264", "--audio-codec=aac")
	if len(r.inspect(t, tbOut).Streams) != 2 { // job: tuning-timebase
		t.Fatal("timebase tuning failed")
	}

	muxOut := r.path("queues.mp4")
	r.ffmpeg(t, "remux", mp4, muxOut,
		"--thread-queue-size=64", "--mux-delay=0.7", "--mux-preload=0.5",
		"--max-muxing-queue-size=256", "--muxing-queue-data-threshold=52428800",
	)
	if len(r.inspect(t, muxOut).Streams) != 2 { // job: tuning-muxing-queues
		t.Fatal("muxing queues tuning failed")
	}

	rr := liveDecode[struct{ Valid bool }](t, r.ffmpeg(t, "verify", mp4,
		"--read-rate=100", "--read-rate-initial-burst=0.5", "--read-rate-catchup=200",
	))
	if !rr.Valid { // job: tuning-readrate
		t.Fatal("readrate tuning failed")
	}
}

func TestLiveTuningHardwareAcceleration(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.sampleMP4(t, "sample.mp4")

	vaapiFull := liveDecode[struct{ Valid bool }](t, r.ffmpeg(t, "verify", mp4,
		"--init-hw-device=vaapi=va:/dev/dri/renderD128",
		"--filter-hw-device=va",
		"--hwaccel=vaapi",
		"--hwaccel-device=/dev/dri/renderD128",
		"--hwaccel-output-format=vaapi",
	))
	if !vaapiFull.Valid { // job: tuning-hwaccel-vaapi
		t.Fatal("vaapi hwaccel tuning failed")
	}

	vaDev := liveDecode[struct{ Valid bool }](t, r.ffmpeg(t, "verify", mp4, "--vaapi-device=/dev/dri/renderD128"))
	if !vaDev.Valid { // job: tuning-hwaccel-vaapi-device
		t.Fatal("vaapi-device tuning failed")
	}

	qsvDev := liveDecode[struct{ Valid bool }](t, r.ffmpeg(t, "verify", mp4, "--qsv-device=/dev/dri/renderD128"))
	if !qsvDev.Valid { // job: tuning-hwaccel-qsv-device
		t.Fatal("qsv-device tuning failed")
	}
}
