package ffmpeg

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestLiveAudioJobs(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.sampleMP4(t, "sample.mp4")
	wav := r.sampleWAV(t, "tone.wav")

	extracted := r.path("track.mp3")
	r.ffmpeg(t, "audio", "extract", mp4, extracted, "--codec=libmp3lame", "--bitrate=128k")
	extInfo := r.inspect(t, extracted)
	if len(extInfo.Streams) != 1 || extInfo.Streams[0].Type != "audio" { // job: audio-extract
		t.Fatalf("audio-extract failed: %+v", extInfo)
	}

	converted := r.path("converted.ogg")
	r.ffmpeg(t, "audio", "convert", wav, converted,
		"--codec=libvorbis", "--sample-rate=22050", "--channels=2",
		"--sample-format=fltp", "--channel-layout=stereo", "--guess-layout-max=2",
		"--quality=4", "--filter=volume=0.8",
	)
	convInfo := r.inspect(t, converted)
	if len(convInfo.Streams) != 1 || convInfo.Streams[0].Type != "audio" { // job: audio-convert
		t.Fatalf("audio-convert failed: %+v", convInfo)
	}

	id3Out := r.path("id3.mp3")
	r.ffmpeg(t, "audio", "convert", wav, id3Out, "--codec=libmp3lame", "--id3v2-version=3")
	if !bytes.HasPrefix(liveReadFile(t, id3Out), []byte("ID3")) { // job: audio-convert-id3
		t.Fatal("audio-convert-id3 did not write ID3 header")
	}

	muted := r.path("muted.mp4")
	r.ffmpeg(t, "audio", "strip", mp4, muted, "--force")
	mutedInfo := r.inspect(t, muted)
	if len(mutedInfo.Streams) != 1 || mutedInfo.Streams[0].Type != "video" { // job: audio-strip
		t.Fatalf("audio-strip failed: %+v", mutedInfo)
	}
}

func TestLiveVideoJobs(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.sampleMP4(t, "sample.mp4")

	gifOut := r.path("clip.gif")
	r.ffmpeg(t, "video", "gif", mp4, gifOut, "--fps=5", "--width=80", "--duration=1")
	if !bytes.HasPrefix(liveReadFile(t, gifOut), []byte("GIF89a")) { // job: video-gif
		t.Fatal("video-gif did not produce GIF89a header")
	}

	framePattern := r.path("frame-%03d.png")
	framesRes := liveDecode[liveWrite](t, r.ffmpeg(t, "video", "frames", mp4, framePattern, "--rate=2", "--size=80x60", "--frames=3"))
	if len(framesRes.Outputs) != 3 || !liveHas(r.inspect(t, framesRes.Outputs[0]).Streams[0].Details, "80x60") { // job: video-frames
		t.Fatalf("video-frames expected 3 80x60 files, got %v", framesRes.Outputs)
	}

	fromImg := r.path("from-images.mp4")
	r.ffmpeg(t, "video", "from-images", framePattern, fromImg, "--rate=2", "--video-codec=libx264", "--pixel-format=yuv420p")
	if r.inspect(t, fromImg).Streams[0].Codec != "h264" { // job: video-from-images
		t.Fatal("video-from-images did not produce h264")
	}

	globImg := r.path("from-images-glob.mp4")
	r.ffmpeg(t, "video", "from-images", r.path("frame-*.png"), globImg,
		"--pattern-type=glob", "--framerate=12", "--size=64x48", "--video-codec=libx264", "--pixel-format=yuv420p",
	)
	globInfo := r.inspect(t, globImg)
	if globInfo.Streams[0].Codec != "h264" || !liveHas(globInfo.Streams[0].Details, "64x48") { // job: video-from-images-glob
		t.Fatalf("video-from-images-glob failed: %+v", globInfo)
	}

	scaled := r.path("scaled.mp4")
	r.ffmpeg(t, "video", "scale", mp4, scaled,
		"--autorotate", "--apply-cropping=all", "--filter=scale=80:60",
		"--rate=12", "--fps-mode=cfr", "--force-fps",
		"--aspect=4:3", "--autoscale", "--pixel-format=yuv420p", "--video-codec=libx264",
	)
	if r.inspect(t, scaled).Streams[0].Codec != "h264" { // job: video-scale
		t.Fatal("video-scale failed")
	}

	clamped := r.path("scaled-fpsmax.mp4")
	r.ffmpeg(t, "video", "scale", mp4, clamped,
		"--filter=scale=80:60", "--fps-max=24", "--fps-mode=cfr",
		"--pixel-format=yuv420p", "--video-codec=libx264",
	)
	if r.inspect(t, clamped).Streams[0].Codec != "h264" { // job: video-scale-fpsmax
		t.Fatal("video-scale-fpsmax failed")
	}

	sized := r.path("scaled-size.mp4")
	r.ffmpeg(t, "video", "scale", mp4, sized,
		"--size=80x60", "--sws-flags=lanczos", "--pixel-format=yuv420p", "--video-codec=libx264",
	)
	sizedInfo := r.inspect(t, sized)
	if sizedInfo.Streams[0].Codec != "h264" || !liveHas(sizedInfo.Streams[0].Details, "80x60") { // job: video-scale-size
		t.Fatalf("video-scale-size expected 80x60 h264, got %+v", sizedInfo)
	}

	twoPass := r.path("twopass.mp4")
	passLog := r.path("twopass-log")
	r.ffmpeg(t, "video", "two-pass", mp4, twoPass, "--video-codec=libx264", "--video-bitrate=180k", "--audio-codec=aac", liveFlag("pass-log-file", passLog))
	if r.inspect(t, twoPass).Streams[0].Codec != "h264" { // job: video-two-pass
		t.Fatal("video-two-pass failed")
	}
}

func TestLiveSubtitlesMetadataAndAttachments(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.sampleMP4(t, "sample.mp4")
	srt := liveWriteFile(t, r.path("caption.srt"), []byte("1\n00:00:00,000 --> 00:00:01,000\nHello\n"))

	subbed := r.path("subbed.mkv")
	r.ffmpeg(t, "subtitle", "add", mp4, subbed, liveFlag("subtitle", srt),
		"--subtitle-codec=srt", "--fix-sub-duration", "--fix-sub-duration-heartbeat", "--canvas-size=160x120", "--language=eng")
	if len(r.inspect(t, subbed).Streams) != 3 { // job: subtitle-add
		t.Fatal("subtitle-add did not add subtitle stream")
	}

	subOut := r.path("extracted.srt")
	r.ffmpeg(t, "subtitle", "extract", subbed, subOut, "--stream=0:s:0", "--subtitle-bsf=null", "--subtitle-codec=srt", "--format=srt")
	if !bytes.Contains(liveReadFile(t, subOut), []byte("Hello")) { // job: subtitle-extract
		t.Fatal("subtitle-extract missing caption text")
	}

	noSub := r.path("nosub.mkv")
	r.ffmpeg(t, "subtitle", "strip", subbed, noSub, "--force")
	if len(r.inspect(t, noSub).Streams) != 2 { // job: subtitle-strip
		t.Fatal("subtitle-strip did not remove subtitle stream")
	}

	tagged := r.path("tagged.mkv")
	r.ffmpeg(t, "metadata", "set", mp4, tagged,
		"--tag=title=Updated", "--stream-tag=a:0=language=eng",
		"--keep-metadata=title", "--keep-stream-metadata=v=handler_name",
		"--map-metadata=0", "--map-chapters=0",
		"--disposition=a:0=default", "--timestamp=now", "--stream-copy",
	)
	tagInfo := r.inspect(t, tagged)
	if tagInfo.Metadata["title"] != "Updated" || tagInfo.Streams[1].Language != "eng" { // job: metadata-set
		t.Fatalf("metadata-set did not update global and stream tags: %+v", tagInfo)
	}

	dispOut := r.path("display-hdr.mkv")
	r.ffmpeg(t, "metadata", "set", mp4, dispOut,
		"--display-rotation=90", "--display-hflip", "--display-vflip",
		"--mastering-display=G(13250,34500)B(7500,3000)R(34000,16000)WP(15635,16450)L(10000000,1)",
		"--content-light=1000,400", "--stereo3d=sbsl", "--stream-copy",
	)
	if len(r.inspect(t, dispOut).Streams) != 2 { // job: metadata-display-hdr
		t.Fatal("metadata-display-hdr failed")
	}

	tcOut := r.path("timecode.mov")
	r.ffmpeg(t, "metadata", "set", mp4, tcOut, "--timecode=01:02:03:04", "--rate=25", "--size=160x120")
	tcInfo := r.inspect(t, tcOut)
	if len(tcInfo.Streams) < 2 || !liveHas(tcInfo.Streams[0].Details, "160x120") { // job: metadata-timecode
		t.Fatalf("metadata-timecode failed: %+v", tcInfo)
	}

	attFile := liveWriteFile(t, r.path("note.txt"), []byte("attached-payload"))
	attMKV := r.path("attached.mkv")
	r.ffmpeg(t, "attachment", "add", mp4, attMKV, liveFlag("file", attFile), "--mime-type=text/plain")
	if len(r.inspect(t, attMKV).Streams) != 3 { // job: attachment-add
		t.Fatal("attachment-add did not embed attachment stream")
	}

	dumped := r.path("dumped.txt")
	r.ffmpeg(t, "attachment", "extract", attMKV, dumped, "--stream=t:0", "--log-level=error")
	liveEqual(t, string(liveReadFile(t, dumped)), "attached-payload") // job: attachment-extract

	attFile2 := liveWriteFile(t, r.path("second.txt"), []byte("second-payload"))
	attMKV2 := r.path("attached2.mkv")
	r.ffmpeg(t, "attachment", "add", attMKV, attMKV2, liveFlag("file", attFile2), "--mime-type=text/plain")
	allDir := r.path("all-attachments")
	if err := os.MkdirAll(allDir, 0o700); err != nil {
		t.Fatal(err)
	}
	allRes := liveDecode[liveWrite](t, r.ffmpeg(t, "attachment", "extract-all", attMKV2, allDir, "--log-level=error"))
	if len(allRes.Outputs) != 2 || string(liveReadFile(t, filepath.Join(allDir, "second.txt"))) != "second-payload" { // job: attachment-extract-all
		t.Fatalf("attachment-extract-all unexpected outputs: %+v", allRes)
	}
}

func TestLiveCaptureJobs(t *testing.T) {
	r := newLiveRun(t)

	audioCap := r.path("cap-audio.wav")
	r.ffmpeg(t, "capture", audioCap, "--input-format=alsa", "--source=default", "--channels=1", "--duration=0.2")
	audioInfo := r.inspect(t, audioCap)
	if len(audioInfo.Streams) != 1 || audioInfo.Streams[0].Type != "audio" || !liveHas(audioInfo.Streams[0].Details, "mono") { // job: capture-audio
		t.Fatalf("capture-audio failed: %+v", audioInfo)
	}

	disp := os.Getenv("DISPLAY")
	if disp == "" {
		disp = ":0"
	}
	screenCap := r.path("cap-screen.mp4")
	r.ffmpeg(t, "capture", screenCap,
		"--input-format=x11grab", liveFlag("source", disp),
		"--video-size=64x64", "--framerate=10", "--duration=0.2",
		"--video-codec=libx264", "--pixel-format=yuv420p",
	)
	screenInfo := r.inspect(t, screenCap)
	if len(screenInfo.Streams) != 1 || screenInfo.Streams[0].Codec != "h264" || !liveHas(screenInfo.Streams[0].Details, "64x64") { // job: capture-screen
		t.Fatalf("capture-screen failed: %+v", screenInfo)
	}
}
