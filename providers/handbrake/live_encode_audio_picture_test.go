package handbrake

import "testing"

func TestLiveEncodeAudioTracks(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("audio-tracks.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--quality", "28",
		"--audio", "1,2",
		"--aencoder", "av_aac,copy:ac3",
		"--audio-copy-mask", "aac,ac3,truehd",
		"--audio-fallback", "av_aac",
		"--ab", "128,0",
		"--mixdown", "stereo,mono",
		"--normalize-mix", "0,0",
		"--arate", "48,auto",
		"--drc", "1.5,1.0",
		"--gain", "1.0,0",
		"--aname", "Main,Surround",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, len(scanned.Titles[0].AudioTracks), 2)
	liveEqual(t, scanned.Titles[0].AudioTracks[0].CodecName, "aac")
	liveEqual(t, scanned.Titles[0].AudioTracks[0].Name, "Main")
	liveEqual(t, scanned.Titles[0].AudioTracks[0].SampleRate, 48000)
	liveEqual(t, scanned.Titles[0].AudioTracks[1].CodecName, "ac3")
	liveEqual(t, scanned.Titles[0].AudioTracks[1].Name, "Surround")
}

func TestLiveEncodeAudioQualityDither(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("audio-quality.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--quality", "28",
		"--audio-lang-list", "eng,fra",
		"--all-audio",
		"--aencoder", "av_aac,flac16",
		"--aq", "2,0",
		"--ac", "0,5",
		"--adither", "auto,triangular",
		"--keep-aname",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, len(scanned.Titles[0].AudioTracks), 2)
	liveEqual(t, scanned.Titles[0].AudioTracks[0].CodecName, "aac")
	liveEqual(t, scanned.Titles[0].AudioTracks[0].Name, "English AAC")
	liveEqual(t, scanned.Titles[0].AudioTracks[1].CodecName, "flac")
}

func TestLiveEncodeAudioFirstNaming(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("audio-first.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--quality", "28",
		"--audio-lang-list", "eng",
		"--first-audio",
		"--no-keep-aname",
		"--automatic-naming-behaviour", "unnamed",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, len(scanned.Titles[0].AudioTracks), 1)
	liveEqual(t, scanned.Titles[0].AudioTracks[0].LanguageCode, "eng")
	if scanned.Titles[0].AudioTracks[0].Name == "English AAC" {
		t.Fatal("--no-keep-aname preserved original track name")
	}
}

func TestLiveEncodePictureResizeCrop(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("resize-crop.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--quality", "28",
		"--width", "160", "--height", "120",
		"--crop-mode", "custom", "--crop", "6:6:8:8",
		"--anamorphic", "none",
		"--modulus", "2",
		"--color-range", "limited",
		"--color-matrix", "709",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, scanned.Titles[0].Width, 160)
	liveEqual(t, scanned.Titles[0].Height, 120)
	liveEqual(t, scanned.Titles[0].Color.Range, 1)
	liveEqual(t, scanned.Titles[0].Color.Matrix, 1)
}

func TestLiveEncodePictureBoundsAuto(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("bounds-auto.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--quality", "28",
		"--max-width", "240", "--max-height", "180",
		"--crop-mode", "auto",
		"--crop-threshold-pixels", "9",
		"--crop-threshold-frames", "4",
		"--anamorphic", "auto",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, scanned.Titles[0].Width, 240)
	liveEqual(t, scanned.Titles[0].Height, 180)
}

func TestLiveEncodePictureLooseAnamorphic(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("loose-anam.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--quality", "28",
		"--width", "240",
		"--anamorphic", "loose", "--itu-par",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, scanned.Titles[0].Width, 240)
	if scanned.Titles[0].PARNum <= 0 || scanned.Titles[0].PARDen <= 0 {
		t.Fatalf("missing PAR: %d:%d", scanned.Titles[0].PARNum, scanned.Titles[0].PARDen)
	}
}

func TestLiveEncodePictureCustomDisplay(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("custom-disp.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--quality", "28",
		"--anamorphic", "custom",
		"--display-width", "480",
		"--keep-display-aspect", "--no-itu-par",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	if scanned.Titles[0].PARNum == scanned.Titles[0].PARDen {
		t.Fatalf("expected non-square PAR from --display-width 480, got %d:%d", scanned.Titles[0].PARNum, scanned.Titles[0].PARDen)
	}
}

func TestLiveEncodePictureCustomPAR(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("custom-par.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--quality", "28",
		"--anamorphic", "custom",
		"--pixel-aspect", "4:3",
		"--no-keep-display-aspect",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, scanned.Titles[0].PARNum, 4)
	liveEqual(t, scanned.Titles[0].PARDen, 3)
}
