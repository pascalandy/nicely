package ffmpeg

import "testing"

func TestLiveRemuxAndTrim(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.sampleMP4(t, "sample.mp4")

	mapOut := r.path("video-only.mkv")
	r.ffmpeg(t, "remux", mp4, mapOut, "--map=0:v:0")
	mapInfo := r.inspect(t, mapOut)
	if len(mapInfo.Streams) != 1 || mapInfo.Streams[0].Type != "video" { // job: remux-map
		t.Fatalf("remux-map failed: %+v", mapInfo)
	}

	bsfOut := r.path("annexb.h264")
	r.ffmpeg(t, "remux", mp4, bsfOut, "--strip-audio", "--force", "--video-bsf=h264_mp4toannexb", "--video-tag=avc1", "--format=h264")
	if len(liveReadFile(t, bsfOut)) == 0 { // job: remux-bsf-tag
		t.Fatal("remux-bsf-tag produced empty output")
	}

	dnOut := r.path("no-data.mp4")
	r.ffmpeg(t, "remux", mp4, dnOut, "--strip-data", "--force")
	if len(r.inspect(t, dnOut).Streams) != 2 { // job: remux-strip-data
		t.Fatal("remux-strip-data lost streams")
	}

	trimOut := r.path("trim-range.mp4")
	r.ffmpeg(t, "trim", mp4, trimOut, "--start=0.2", "--end=0.8", "--accurate-seek", "--seek-timestamp=0", "--stream-copy")
	if len(r.inspect(t, trimOut).Streams) != 2 { // job: trim-range
		t.Fatal("trim-range lost streams")
	}

	tailOut := r.path("trim-tail.mp4")
	r.ffmpeg(t, "trim", mp4, tailOut, "--start-eof=-0.5", "--duration=0.4", "--video-codec=libx264", "--audio-codec=aac")
	if len(r.inspect(t, tailOut).Streams) != 2 { // job: trim-tail
		t.Fatal("trim-tail lost streams")
	}
}

func TestLiveConcatMuxAndFilter(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.sampleMP4(t, "sample.mp4")
	shortAudio := r.path("short.wav")
	r.ffmpeg(t, "generate", shortAudio, "--audio-source=sine=frequency=220:duration=0.5:sample_rate=48000", "--duration=0.5", "--audio-codec=pcm_s16le")

	concatOut := r.path("joined.mp4")
	r.ffmpeg(t, "concat", concatOut, liveFlag("input", mp4), liveFlag("input", mp4), "--stream-copy")
	if len(r.inspect(t, concatOut).Streams) != 2 { // job: concat-files
		t.Fatal("concat-files lost streams")
	}

	loopOut := r.path("looped.mp4")
	r.ffmpeg(t, "concat", loopOut, liveFlag("input", mp4), "--stream-loop=1", "--duration=2.0", "--video-codec=libx264", "--audio-codec=aac")
	if len(r.inspect(t, loopOut).Streams) != 2 { // job: concat-loop
		t.Fatal("concat-loop lost streams")
	}

	muxOut := r.path("muxed.mp4")
	r.ffmpeg(t, "mux", muxOut,
		liveFlag("input", mp4), liveFlag("input", shortAudio),
		"--isync=0", "--its-offset=0", "--its-scale=1",
		"--map=0:v:0", "--map=1:a:0", "--audio-pad", "--shortest", "--shortest-buf-duration=1",
		"--video-codec=copy", "--audio-codec=aac",
	)
	if len(r.inspect(t, muxOut).Streams) != 2 { // job: mux-streams
		t.Fatal("mux-streams lost streams")
	}

	progOut := r.path("prog.ts")
	r.ffmpeg(t, "mux", progOut, liveFlag("input", mp4), "--program=title=P1:st=0:st=1", "--stream-id=0:100", "--stream-id=1:101", "--stream-copy")
	if len(r.inspect(t, progOut).Streams) != 2 { // job: mux-program
		t.Fatal("mux-program lost streams")
	}

	iamfOut := r.path("group.iamf")
	r.ffmpeg(t, "mux", iamfOut,
		liveFlag("input", shortAudio), "--map=0:a:0", "--audio-codec=libopus", "--audio-rate=48000",
		"--stream-group=type=iamf_audio_element:id=1:st=0:audio_element_type=channel,layer=ch_layout=mono",
		"--stream-group=type=iamf_mix_presentation:id=2:stg=0:annotations=en-us=mix,submix=parameter_id=100:parameter_rate=48000:default_mix_gain=0|element=stg=0:parameter_id=101:parameter_rate=48000:default_mix_gain=0:annotations=en-us=el|layout=sound_system=mono:integrated_loudness=0:digital_peak=0",
		"--stream-id=0:0",
	)
	if len(liveReadFile(t, iamfOut)) == 0 { // job: mux-stream-group
		t.Fatal("mux-stream-group produced empty IAMF output")
	}

	cover := r.path("cover.png")
	r.ffmpeg(t, "video", "frames", mp4, cover, "--frames=1")
	coverOut := r.path("with-cover.mp4")
	r.ffmpeg(t, "mux", coverOut,
		liveFlag("input", mp4), liveFlag("input", cover),
		"--map=0", "--map=1", "--stream-copy", "--disposition=v:1=attached_pic",
	)
	coverInfo := r.inspect(t, coverOut)
	if len(coverInfo.Streams) != 3 || coverInfo.Streams[2].Codec != "png" || !liveHas(coverInfo.Streams[2].Details, "(attached pic)") { // job: mux-cover-art
		t.Fatalf("mux-cover-art expected 3 streams with attached pic, got %+v", coverInfo)
	}

	multiOut := r.path("per-stream.mp4")
	r.ffmpeg(t, "mux", multiOut,
		liveFlag("input", mp4),
		"--map=0:v:0", "--map=0:a:0", "--map=0:a:0",
		"--stream-codec=v:0=copy", "--stream-codec=a:0=aac", "--stream-bitrate=a:0=96k",
		"--stream-channels=a:1=2", "--stream-codec=a:1=aac", "--stream-bitrate=a:1=128k",
	)
	multiInfo := r.inspect(t, multiOut)
	if len(multiInfo.Streams) != 3 || !liveHas(multiInfo.Streams[2].Details, "stereo") { // job: mux-per-stream-codecs
		t.Fatalf("mux-per-stream-codecs expected 3 streams with stereo second audio, got %+v", multiInfo)
	}

	filterOut := r.path("filtered.mp4")
	r.ffmpeg(t, "filter", filterOut,
		liveFlag("input", mp4),
		"--graph=[0:v]scale=80:60[v]", "--map=[v]",
		"--video-codec=libx264", "--pixel-format=yuv420p",
	)
	if len(r.inspect(t, filterOut).Streams) != 1 { // job: filter-complex
		t.Fatal("filter-complex did not produce 1 video stream")
	}

	loopbackOut := r.path("loopback.mp4")
	r.ffmpeg(t, "filter", loopbackOut,
		liveFlag("input", mp4),
		"--loopback-codec=libx264", "--loopback-stream=0:v:0", "--loopback-target=0:0",
		"--graph=[0:v][dec:0]hstack[stack]", "--map=[stack]",
		"--video-codec=libx264", "--pixel-format=yuv420p",
	)
	loopbackInfo := r.inspect(t, loopbackOut)
	if len(loopbackInfo.Streams) != 1 || !liveHas(loopbackInfo.Streams[0].Details, "320x120") { // job: filter-loopback
		t.Fatalf("filter-loopback expected 320x120 stacked video, got %+v", loopbackInfo)
	}

	sourceOut := r.path("filter-source.mkv")
	r.ffmpeg(t, "filter", sourceOut,
		"--graph=color=c=red:size=64x64:rate=10", "--duration=0.5",
		"--video-codec=libx264", "--pixel-format=yuv420p",
	)
	sourceInfo := r.inspect(t, sourceOut)
	if len(sourceInfo.Streams) != 1 || !liveHas(sourceInfo.Streams[0].Details, "64x64") { // job: filter-source
		t.Fatalf("filter-source expected 64x64 video, got %+v", sourceInfo)
	}
}
