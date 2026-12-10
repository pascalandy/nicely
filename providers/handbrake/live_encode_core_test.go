package handbrake

import "testing"

func TestLiveEncodeBasic(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("basic.mkv")
	r.encodeOK(t, in, out)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, len(scanned.Titles), 1)
	liveEqual(t, scanned.Titles[0].Container, "matroska,webm")
	liveEqual(t, scanned.Titles[0].DurationSeconds, 2)
}

func TestLiveEncodePresetDestination(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("dest.mp4")
	r.encodeOK(t, in, out,
		"--preset", "Fast 1080p30",
		"--format", "av_mp4",
		"--markers", "--optimize", "--ipod-atom", "--align-av",
		"--keep-metadata",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, len(scanned.Titles), 1)
	liveEqual(t, scanned.Titles[0].Container, "mov,mp4,m4a,3gp,3g2,mj2")
	liveEqual(t, scanned.Titles[0].Chapters[0].Name, "Chapter 1")
	liveEqual(t, scanned.Titles[0].Metadata["Name"], "Sample Clip")
}

func TestLiveEncodeInlineParameterSets(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("inline-ps.mp4")
	r.encodeOK(t, in, out,
		"--preset", "Fast 1080p30",
		"--format", "av_mp4",
		"--inline-parameter-sets",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, scanned.Titles[0].Container, "mov,mp4,m4a,3gp,3g2,mj2")
	liveEqual(t, scanned.Titles[0].VideoCodec, "h264")
}

func TestLiveEncodeDestinationDisable(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("dest-disable.mp4")
	r.encodeOK(t, in, out,
		"--format", "av_mp4",
		"--no-markers", "--no-optimize", "--no-ipod-atom", "--no-metadata",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, scanned.Titles[0].Container, "mov,mp4,m4a,3gp,3g2,mj2")
	liveEqual(t, scanned.Titles[0].Metadata["Name"], "")
	liveEqual(t, scanned.Titles[0].Chapters[0].Name, "")
}

func TestLiveEncodeChapters(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("chapters.mkv")
	r.encodeOK(t, in, out, "--title", "1", "--chapters", "1", "--angle", "1", "--markers")
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, scanned.Titles[0].DurationSeconds, 1)
	liveEqual(t, len(scanned.Titles[0].Chapters), 1)
}

func TestLiveEncodeTimeRange(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("range.mkv")
	r.encodeOK(t, in, out, "--start-at", "seconds:0", "--stop-at", "seconds:1")
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, scanned.Titles[0].DurationSeconds, 1)
}

func TestLiveEncodePreviewStart(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("preview-start.mkv")
	r.encodeOK(t, in, out, "--previews", "4:0", "--start-at-preview", "1")
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, scanned.Titles[0].VideoCodec, "h264")
	liveEqual(t, scanned.Titles[0].DurationSeconds, 2)
}

func TestLiveEncodeVideoQuality(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("hevc10.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x265_10bit",
		"--encoder-preset", "ultrafast",
		"--encoder-tune", "fastdecode",
		"--encoder-profile", "main10",
		"--encoder-level", "auto",
		"--encopts", "aq-mode=1",
		"--quality", "28",
		"--rate", "24",
		"--rate-mode", "cfr",
		"--hdr-dynamic-metadata", "all",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, scanned.Titles[0].VideoCodec, "hevc")
	liveEqual(t, scanned.Titles[0].Color.BitDepth, 10)
	liveEqual(t, scanned.Titles[0].FPSNum/scanned.Titles[0].FPSDen, 24)
}

func TestLiveEncodeVideoBitrateMultipass(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("multipass.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264",
		"--vb", "400",
		"--multi-pass", "--turbo",
		"--rate", "24",
		"--rate-mode", "pfr",
		"--no-hdr-dynamic-metadata",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, scanned.Titles[0].VideoCodec, "h264")
	liveEqual(t, scanned.Titles[0].FPSNum/scanned.Titles[0].FPSDen, 24)
}

func TestLiveEncodeVideoVFRSinglepass(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("vfr.mkv")
	r.encodeOK(t, in, out,
		"--no-multi-pass", "--no-turbo",
		"--rate-mode", "vfr",
		"--disable-hw-decoding", "--disable-qsv-decoding",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, scanned.Titles[0].VideoCodec, "h264")
	liveEqual(t, scanned.Titles[0].DurationSeconds, 2)
}

func TestLiveEncodeHWQSVOptions(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("qsv-opts.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--quality", "28",
		"--enable-hw-decoding", "qsv",
		"--enable-qsv-decoding",
		"--qsv-async-depth", "4",
		"--qsv-adapter", "0",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, scanned.Titles[0].VideoCodec, "h264")
	liveEqual(t, scanned.Titles[0].Width, 320)
	liveEqual(t, scanned.Titles[0].Height, 240)
}
