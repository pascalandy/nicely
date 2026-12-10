package handbrake

import "testing"

func TestLiveEncodeFiltersPrimary(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("filters-primary.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--quality", "28",
		"--comb-detect", "fast",
		"--deinterlace", "skip-spatial",
		"--detelecine", "default",
		"--hqdn3d", "light",
		"--chroma-smooth", "light", "--chroma-smooth-tune", "medium",
		"--unsharp", "light", "--unsharp-tune", "medium",
		"--deblock", "light", "--deblock-tune", "medium",
		"--rotate", "angle=90:hflip=0",
		"--pad", "top=2:bottom=2:color=black",
		"--colorspace", "bt709",
		"--grayscale",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, scanned.Titles[0].Width, 240)
	liveEqual(t, scanned.Titles[0].Height, 324)
	liveEqual(t, scanned.Titles[0].Color.Primary, 1)
	liveEqual(t, scanned.Titles[0].Color.Transfer, 1)
	liveEqual(t, scanned.Titles[0].Color.Matrix, 1)
}

func TestLiveEncodeFiltersAlt(t *testing.T) {
	r := newLiveRun(t)
	in := r.interlacedMKV(t)
	base := r.path("filters-alt-base.mkv")
	out := r.path("filters-alt.mkv")
	r.encodeOK(t, in, base, "--encoder", "x264", "--encoder-preset", "ultrafast", "--quality", "28")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--encoder-preset", "ultrafast", "--quality", "28",
		"--bwdif", "bob",
		"--nlmeans", "ultralight", "--nlmeans-tune", "film",
		"--lapsharp", "light", "--lapsharp-tune", "film",
	)
	if r.videoMD5(t, out) == r.videoMD5(t, base) {
		t.Fatal("bwdif/nlmeans/lapsharp filters produced identical video to unfiltered control")
	}
}

func TestLiveEncodeFiltersDecomb(t *testing.T) {
	r := newLiveRun(t)
	in := r.interlacedMKV(t)
	base := r.path("filters-decomb-base.mkv")
	out := r.path("filters-decomb.mkv")
	r.encodeOK(t, in, base, "--encoder", "x264", "--encoder-preset", "ultrafast", "--quality", "28")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--encoder-preset", "ultrafast", "--quality", "28",
		"--comb-detect", "default",
		"--decomb", "bob",
	)
	if r.videoMD5(t, out) == r.videoMD5(t, base) {
		t.Fatal("comb-detect/decomb filters produced identical video to unfiltered control")
	}
}

func TestLiveEncodeFiltersDisable(t *testing.T) {
	r := newLiveRun(t)
	in := r.interlacedMKV(t)
	base := r.path("filters-preset-base.mkv")
	out := r.path("filters-disable.mkv")
	r.encodeOK(t, in, base, "--preset", "Fast 1080p30", "--encoder-preset", "ultrafast")
	r.encodeOK(t, in, out,
		"--preset", "Fast 1080p30", "--encoder-preset", "ultrafast",
		"--no-comb-detect", "--no-deinterlace", "--no-bwdif",
		"--no-decomb", "--no-detelecine", "--no-hqdn3d",
		"--no-nlmeans", "--no-chroma-smooth", "--no-unsharp",
		"--no-lapsharp", "--no-deblock", "--no-grayscale",
	)
	if r.videoMD5(t, out) == r.videoMD5(t, base) {
		t.Fatal("filter disable flags produced identical video to preset default filters")
	}
}

func TestLiveEncodeSubtitlesTracks(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("subs-tracks.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--quality", "28",
		"--subtitle", "1",
		"--keep-subname",
		"--subname", "English CC",
		"--subtitle-forced", "1",
		"--subtitle-default", "1",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, len(scanned.Titles[0].SubtitleTracks), 1)
	liveEqual(t, scanned.Titles[0].SubtitleTracks[0].Name, "English CC")
	liveEqual(t, scanned.Titles[0].SubtitleTracks[0].Default, true)
}

func TestLiveEncodeSubtitlesLangAll(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("subs-lang-all.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--quality", "28",
		"--subtitle-lang-list", "eng",
		"--all-subtitles",
		"--no-keep-subname",
		"--subtitle-burned", "none",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, len(scanned.Titles[0].SubtitleTracks), 1)
	liveEqual(t, scanned.Titles[0].SubtitleTracks[0].LanguageCode, "eng")
	liveEqual(t, scanned.Titles[0].SubtitleTracks[0].Name, "")
}

func TestLiveEncodeSubtitlesFirstNative(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out := r.path("subs-first-native.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--quality", "28",
		"--subtitle-lang-list", "eng",
		"--first-subtitle",
		"--native-language", "eng",
		"--native-dub",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, len(scanned.Titles[0].SubtitleTracks), 1)
	liveEqual(t, scanned.Titles[0].SubtitleTracks[0].LanguageCode, "eng")
}

func TestLiveEncodeSubtitlesSRT(t *testing.T) {
	r := newLiveRun(t)
	in, srt, _ := r.sampleMKV(t)
	out := r.path("subs-srt.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--quality", "28",
		"--srt-file", srt,
		"--srt-codeset", "utf-8",
		"--srt-offset", "0",
		"--srt-lang", "eng",
		"--srt-default", "1",
		"--srt-burn", "1",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, len(scanned.Titles[0].SubtitleTracks), 0)
	liveEqual(t, scanned.Titles[0].Width, 320)
}

func TestLiveEncodeSubtitlesSSA(t *testing.T) {
	r := newLiveRun(t)
	in, _, ssa := r.sampleMKV(t)
	out := r.path("subs-ssa.mkv")
	r.encodeOK(t, in, out,
		"--encoder", "x264", "--quality", "28",
		"--ssa-file", ssa,
		"--ssa-offset", "0",
		"--ssa-lang", "eng",
		"--ssa-default", "1",
		"--ssa-burn", "1",
	)
	scanned := r.scan(t, out, "--min-duration", "0")
	liveEqual(t, len(scanned.Titles[0].SubtitleTracks), 0)
	liveEqual(t, scanned.Titles[0].Width, 320)
}
