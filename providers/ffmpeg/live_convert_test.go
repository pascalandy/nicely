package ffmpeg

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLiveConvertCoreJobs(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.sampleMP4(t, "sample.mp4")

	basicOut := r.path("basic.mkv")
	basic := liveDecode[liveWrite](t, r.ffmpeg(t, "convert", mp4, basicOut))
	if basic.Output != basicOut || len(r.inspect(t, basicOut).Streams) != 2 { // job: convert-basic
		t.Fatalf("basic convert failed: %+v", basic)
	}

	codecOut := r.path("codec.mp4")
	codec := liveDecode[liveWrite](t, r.ffmpeg(t, "convert", mp4, codecOut,
		"--video-codec=libx264", "--video-bitrate=180k", "--profile=high",
		"--pixel-format=yuv420p", "--bits-per-raw-sample=8", "--audio-codec=aac",
	))
	if codec.Output != codecOut || r.inspect(t, codecOut).Streams[0].Codec != "h264" { // job: convert-codec-bitrate
		t.Fatalf("codec convert failed: %+v", codec)
	}

	rcOut := r.path("rate-control.mpg")
	r.ffmpeg(t, "convert", mp4, rcOut,
		"--video-codec=mpeg2video", "--video-bitrate=400k",
		"--min-rate=400k", "--max-rate=400k", "--buf-size=1835k", "--audio-codec=mp2",
	)
	if r.inspect(t, rcOut).Streams[0].Codec != "mpeg2video" { // job: convert-rate-control
		t.Fatal("convert-rate-control did not produce mpeg2video")
	}

	gopOut := r.path("gop.avi")
	r.ffmpeg(t, "convert", mp4, gopOut,
		"--format=avi", "--video-codec=mpeg4", "--video-bitrate=400k",
		"--gop-size=30", "--b-frames=2", "--lmax=2478",
		"--audio-codec=libmp3lame", "--audio-bitrate=128k",
	)
	gopInfo := r.inspect(t, gopOut)
	if len(gopInfo.Streams) != 2 || gopInfo.Streams[0].Codec != "mpeg4" || gopInfo.Streams[1].Codec != "mp3" { // job: convert-gop-bframes
		t.Fatalf("convert-gop-bframes unexpected output: %+v", gopInfo)
	}

	targetOut := r.path("vcd.mpg")
	target := liveDecode[liveWrite](t, r.ffmpeg(t, "convert", mp4, targetOut, "--target=pal-vcd", "--b-frames=2"))
	if target.Output != targetOut || r.inspect(t, targetOut).Streams[0].Codec != "mpeg1video" { // job: convert-target
		t.Fatalf("target convert failed: %+v", target)
	}

	bitOut := r.path("bitexact.mp4")
	bit := liveDecode[liveWrite](t, r.ffmpeg(t, "convert", mp4, bitOut,
		"--video-codec=copy", "--audio-codec=copy", "--limit-size=1048576", "--bitexact",
	))
	if bit.Output != bitOut || bit.SizeBytes <= 0 || bit.SizeBytes > 1048576 { // job: convert-size-bitexact
		t.Fatalf("bitexact convert failed: %+v", bit)
	}
}

func TestLiveConvertEncoderStatsAndPresets(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.sampleMP4(t, "sample.mp4")

	intra := "8,16,19,22,26,27,29,34,16,16,22,24,27,29,34,37,19,22,26,27,29,34,34,38,22,22,26,27,29,34,37,40,22,26,27,29,32,35,40,48,26,27,29,32,35,40,48,58,26,27,29,34,38,46,56,69,27,29,35,38,46,56,69,83"
	inter := "16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16,16"
	tunedOut := r.path("tuned.mpg")
	tuned := liveDecode[liveWrite](t, r.ffmpeg(t, "convert", mp4, tunedOut,
		"--video-codec=mpeg2video", "--audio-codec=mp2",
		"--force-key-frames=0.5", "--rc-override=0,5,10",
		liveFlag("intra-matrix", intra), liveFlag("inter-matrix", inter),
		liveFlag("chroma-intra-matrix", intra), "--reinit-opts=pts=500000|g=12",
	))
	if tuned.Output != tunedOut || tuned.SizeBytes <= 0 { // job: convert-encoder-tuning
		t.Fatalf("encoder tuning convert failed: %+v", tuned)
	}

	vstatsFile := r.path("vstats.log")
	vstatsOut := r.path("vstats.mp4")
	r.ffmpeg(t, "convert", mp4, vstatsOut, "--video-codec=libx264",
		liveFlag("vstats-file", vstatsFile), "--vstats-version=2")
	if len(liveReadFile(t, vstatsFile)) == 0 { // job: convert-vstats
		t.Fatal("vstats file is empty")
	}

	preLog := r.path("pre.log")
	postLog := r.path("post.log")
	muxLog := r.path("mux.log")
	statsOut := r.path("stats.mp4")
	r.ffmpeg(t, "convert", mp4, statsOut,
		liveFlag("stats-enc-pre", preLog), "--stats-enc-pre-fmt={fidx}",
		liveFlag("stats-enc-post", postLog), "--stats-enc-post-fmt={fidx}",
		liveFlag("stats-mux-pre", muxLog), "--stats-mux-pre-fmt={fidx}",
	)
	if len(liveReadFile(t, preLog)) == 0 || len(liveReadFile(t, postLog)) == 0 || len(liveReadFile(t, muxLog)) == 0 { // job: convert-stream-stats
		t.Fatal("expected non-empty stream stats files")
	}

	fpre := liveWriteFile(t, r.path("custom.ffpreset"), []byte("preset=ultrafast\n"))
	fpreOut := r.path("fpre.mp4")
	r.ffmpeg(t, "convert", mp4, fpreOut, "--video-codec=libx264", liveFlag("preset-file", fpre))
	if r.inspect(t, fpreOut).Streams[0].Codec != "h264" { // job: convert-preset-file
		t.Fatal("preset-file convert did not produce h264")
	}

	presetDir := r.path("presets")
	if err := os.MkdirAll(presetDir, 0o700); err != nil {
		t.Fatal(err)
	}
	liveWriteFile(t, filepath.Join(presetDir, "mpeg2video-demo.ffpreset"), []byte("g=12\n"))
	liveWriteFile(t, filepath.Join(presetDir, "mpeg2video-demo.avpreset"), []byte("g=12\n"))
	liveWriteFile(t, filepath.Join(presetDir, "mp2-demo.ffpreset"), []byte("b=64k\n"))
	liveWriteFile(t, filepath.Join(presetDir, "srt-demo.ffpreset"), []byte("\n"))
	sub := liveWriteFile(t, r.path("demo.srt"), []byte("1\n00:00:00,000 --> 00:00:01,000\nHi\n"))
	namedOut := r.path("named-presets.mkv")
	r.ffmpeg(t, "convert", mp4, namedOut,
		liveFlag("extra-input", sub), liveFlag("preset-dir", presetDir),
		"--video-codec=mpeg2video", "--video-preset=demo", "--preset=demo",
		"--audio-codec=mp2", "--audio-preset=demo",
		"--subtitle-codec=srt", "--subtitle-preset=demo",
	)
	if len(r.inspect(t, namedOut).Streams) != 3 { // job: convert-named-presets
		t.Fatal("named presets convert did not keep 3 streams")
	}
}
