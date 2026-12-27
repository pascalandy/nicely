package client

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEscapeFFReportEscapesPercent(t *testing.T) {
	got := escapeFFReport(`/tmp/dir:a'b\%p-%t-%%.log`)
	want := `/tmp/dir\:a\'b\\%%p-%%t-%%%%.log`
	if got != want {
		t.Fatalf("escapeFFReport got %q, want %q", got, want)
	}
}

func TestValidateFilterGraphBlocksFileWritingFilters(t *testing.T) {
	blocked := []string{
		"signalstats,metadata=print:file=side.txt",
		"signalstats,metadata@review=print:foo:bar:same_str:0:side.txt",
		"'metadata'=print:file=side.txt",
		`m\etadata=print:file=side.txt`,
		"[0:v]scale=64:64[v];[v]ametadata=print:file=side.txt[out]",
		"vidstabdetect",
		"vidstabtransform=input=transforms.trf:debug=1",
		"curves=plot=out.plt",
		"loudnorm=stats_file=stats.json",
		"paletteuse=debug_kdtree=tree.dot",
		"psnr=stats_file=psnr.log",
		"ssim=f=ssim.log",
		"xpsnr=stats_file=xpsnr.log",
		"libvmaf=log_path=vmaf.xml",
		"signature=filename=sig.bin",
		"deshake=filename=deshake.log",
		"firequalizer=dumpfile=fir.txt",
		"sendcmd=f=cmd.txt",
		"scale=file=side.txt",
	}
	for _, g := range blocked {
		if err := ValidateFilterGraph(g, "video-filter"); err == nil {
			t.Fatalf("expected filter graph %q to be rejected", g)
		}
	}

	allowed := []string{
		"scale=80:60",
		"scale=min(iw\\,640):min(ih\\,480)",
		"[0:v]null[v]",
		"[0:v][dec:0]hstack[stack]",
		"volume=0.8",
		"color=c=red:size=64x64:rate=10",
		"sine=sample_rate=8000:duration=125,arealtime",
	}
	for _, g := range allowed {
		if err := ValidateFilterGraph(g, "video-filter"); err != nil {
			t.Fatalf("expected filter graph %q to be allowed, got %v", g, err)
		}
	}

	if err := ValidateScaleArgs("64:64,metadata=print:file=side.txt", "scale"); err == nil {
		t.Fatal("expected chained filter in scale args to be rejected")
	}
	if err := ValidateScaleArgs("64:64", "scale"); err != nil {
		t.Fatalf("expected plain scale args to pass, got %v", err)
	}
}

func TestValidateSingleFileOutputFormatBlocksMultiFile(t *testing.T) {
	for _, fmtName := range []string{"dash", "hls", "hds", "segment", "stream_segment", "ssegment", "smoothstreaming", "tee", "fifo", "image2", "webm_chunk"} {
		if err := ValidateSingleFileOutputFormat(fmtName, "out.mkv"); err == nil {
			t.Fatalf("expected format %q to be rejected", fmtName)
		}
	}
	for _, out := range []string{"out.mpd", "out.m3u8", "out.png", "out.jpg", "out.y", "out.chk"} {
		if err := ValidateSingleFileOutputFormat("", out); err == nil {
			t.Fatalf("expected inferred extension %q to be rejected", out)
		}
	}

	dir := t.TempDir()
	target := filepath.Join(dir, "manifest.mpd")
	link := filepath.Join(dir, "alias.mkv")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSingleFileOutputFormat("", link); err == nil {
		t.Fatal("expected .mkv symlink pointing to .mpd to be rejected")
	}

	for _, ok := range [][2]string{{"", "out.mp4"}, {"", "out.mkv"}, {"matroska", "out.mpd"}, {"avi", "out.bin"}, {"h264", "out.h264"}} {
		if err := ValidateSingleFileOutputFormat(ok[0], ok[1]); err != nil {
			t.Fatalf("expected (%q, %q) to pass, got %v", ok[0], ok[1], err)
		}
	}
}

func TestStagedOutputRejectsAuxiliaryFiles(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "out.mkv")
	if err := os.WriteFile(dest, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	staged, err := stageOutput(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer staged.cleanup()
	if err := os.WriteFile(staged.path, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staged.stageDir, "side.m4s"), []byte("extra"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := staged.publish(t.Context()); err == nil {
		t.Fatal("expected publish to fail when auxiliary files exist in staging directory")
	}
	staged.cleanup()
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != "original" {
		t.Fatalf("expected original dest intact, got %q err=%v", got, err)
	}
	if _, err := os.Stat(staged.stageDir); !os.IsNotExist(err) {
		t.Fatalf("expected staging directory removed, stat err=%v", err)
	}
}

func TestFramePatternUnescapesDoublePercent(t *testing.T) {
	if !MatchesFramePattern("frame%%-%02d.png", "frame%-01.png") {
		t.Fatal("expected escaped percent frame pattern to match single percent filename")
	}
	if MatchesFramePattern("frame%%-%02d.png", "frame%%-01.png") {
		t.Fatal("expected frame%%-%02d.png not to match literal %%")
	}
	if !MatchesFramePattern("frame%%-%02d%%.png", "frame%-01%.png") {
		t.Fatal("expected trailing %% to unescape")
	}

	dir := t.TempDir()
	expandedDir := filepath.Join(dir, "dir%")
	if err := os.Mkdir(expandedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(expandedDir, "frame%-01.png")
	if err := os.WriteFile(sentinel, []byte("KEEP ME\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pat := filepath.Join(dir, "dir%%", "frame%%-%02d.png")
	if got := PatternDir(pat); got != expandedDir+string(os.PathSeparator) {
		t.Fatalf("PatternDir(%q) = %q, want %q", pat, got, expandedDir+string(os.PathSeparator))
	}
	matches, err := PatternMatches(pat)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || matches[0] != sentinel {
		t.Fatalf("PatternMatches(%q) = %v, want [%s]", pat, matches, sentinel)
	}
	if err := ValidateFramePattern(filepath.Join(dir, "sub%02d", "frame.png"), "output"); err == nil {
		t.Fatal("expected %02d in directory component to be rejected")
	}
	if err := ValidateFramePattern(filepath.Join(dir, "f%02d-%02d.png"), "output"); err == nil {
		t.Fatal("expected multiple frame number placeholders to be rejected")
	}
}

func TestValidateDuration(t *testing.T) {
	for _, valid := range []string{"", "0", "0.5", "-0.5", "+12", "125", "100000", "1.", "100ms", "250us", "1.5s", "00:00:01.5", "00:00:0.5", "0:0:0.5", "00:00:01.", "01:30", "100:00:00", "9999:00:00.5", "00:59:59.999"} {
		if err := ValidateDuration(valid, "duration"); err != nil {
			t.Fatalf("expected duration %q valid, got %v", valid, err)
		}
	}
	for _, bad := range []string{"nonsense", "notatime", "--5", ".", ".5", "00:00:.5", "00:00:000.5", "00:000:00.5", "000:00.5", "00:000.5", "10000:00:00.5", "1:2:3:4", "10m", "1:xx", "00:99:00", "00:00:60", "99:00"} {
		if err := ValidateDuration(bad, "duration"); err == nil {
			t.Fatalf("expected duration %q invalid", bad)
		}
	}
	if err := ValidateNonNegativeDuration("-1", "duration"); err == nil {
		t.Fatal("expected negative duration rejected")
	}
	if err := ValidateNonNegativeDuration("0", "duration"); err != nil {
		t.Fatalf("expected zero non-negative duration valid, got %v", err)
	}
	for _, bad := range []string{"-1", "0", "0.0", "00:00:00", "0ms", "0.1us", "0.9us", "0.0000009", "0.0009ms"} {
		if err := ValidatePositiveDuration(bad, "stats-period"); err == nil {
			t.Fatalf("expected non-positive stats-period %q rejected", bad)
		}
	}
	for _, good := range []string{"0.5", "1us", "0.000001", "0.001ms"} {
		if err := ValidatePositiveDuration(good, "stats-period"); err != nil {
			t.Fatalf("expected positive stats-period %q valid, got %v", good, err)
		}
	}
}

func TestDistinctPathsCatchesDanglingAndDotDotSymlinkAlias(t *testing.T) {
	dir := t.TempDir()
	future := filepath.Join(dir, "future.mkv")
	link := filepath.Join(dir, "report.log")
	if err := os.Symlink(future, link); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDistinctPaths(future, link, "report-file"); err == nil {
		t.Fatal("expected dangling symlink alias to nonexistent target to be rejected")
	}

	// S9: directory symlink + ".." must resolve filesystem symlink before lexical clean.
	realSub := filepath.Join(dir, "real", "sub")
	if err := os.MkdirAll(realSub, 0o755); err != nil {
		t.Fatal(err)
	}
	bridge := filepath.Join(dir, "bridge")
	if err := os.Symlink(realSub, bridge); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(dir, "real", "source.mkv")
	if err := os.WriteFile(existing, []byte("media"), 0o600); err != nil {
		t.Fatal(err)
	}
	dotdotExisting := bridge + "/../source.mkv"
	if err := ValidateDistinctPaths(dotdotExisting, existing, "output"); err == nil {
		t.Fatal("expected bridge/../source.mkv and real/source.mkv to be detected as same file")
	}
	dotdotFuture := bridge + "/../new.mkv"
	realFuture := filepath.Join(dir, "real", "new.mkv")
	if err := ValidateDistinctPaths(dotdotFuture, realFuture, "report-file"); err == nil {
		t.Fatal("expected bridge/../new.mkv and real/new.mkv to be detected as same nonexistent target")
	}
}

func TestFrameOutputRejectsPlanarY(t *testing.T) {
	if err := ValidateFrameOutputFormat("frame-%02d.y"); err == nil {
		t.Fatal("expected planar .y pattern rejected")
	}
	dir := t.TempDir()
	link := filepath.Join(dir, "alias.png")
	if err := os.Symlink(filepath.Join(dir, "target.y"), link); err != nil {
		t.Fatal(err)
	}
	if err := ValidateFrameOutputFormat(link); err == nil {
		t.Fatal("expected symlink to .y rejected")
	}
	if err := ValidateFrameOutputFormat("frame-%02d.png"); err != nil {
		t.Fatalf("expected png pattern allowed, got %v", err)
	}
}

func TestRequestValidationBeforeExecution(t *testing.T) {
	if err := (MuxReq{Output: "out.mkv", StreamCodecs: []string{"nonsense"}}).Validate(); err == nil {
		t.Fatal("expected MuxReq.Validate to reject invalid stream-codec")
	}
	if err := (ConvertReq{Output: "out.mp4", Duration: "nonsense"}).Validate(); err == nil {
		t.Fatal("expected ConvertReq.Validate to reject malformed duration")
	}
	if err := (CaptureReq{Output: "out.wav", InputFormat: "lavfi", Source: "sine,ametadata=print:file=side.txt", Duration: "1"}).Validate(); err == nil {
		t.Fatal("expected CaptureReq.Validate to reject lavfi file-writing filter")
	}
}
