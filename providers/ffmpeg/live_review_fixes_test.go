package ffmpeg

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

func TestLiveReviewFixesS1ToS9(t *testing.T) {
	r := newLiveRun(t)
	mp4 := r.sampleMP4(t, "sample.mp4")

	// S1: --report-file=%p.mp4 writes literally %p.mp4 and never clobbers ffmpeg.mp4.
	inputAlias := r.path("ffmpeg.mp4")
	origBytes := liveReadFile(t, mp4)
	if err := os.WriteFile(inputAlias, origBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	reportOut := r.path("report-out.mp4")
	reportLit := r.path("%p.mp4")
	r.ffmpeg(t, "convert", inputAlias, reportOut, liveFlag("report-file", reportLit), "--video-codec=copy", "--audio-codec=copy")
	if !bytes.Equal(liveReadFile(t, inputAlias), origBytes) {
		t.Fatal("S1: input ffmpeg.mp4 was modified by percent report-file")
	}
	repData := liveReadFile(t, reportLit)
	if len(repData) == 0 || !bytes.Contains(repData, []byte("ffmpeg started on")) {
		t.Fatalf("S1: expected literal report file %s to contain ffmpeg report, got %d bytes", reportLit, len(repData))
	}

	// S2: file-writing filters blocked in dry-run and execution; sentinel untouched.
	sentinel := r.path("side.txt")
	if err := os.WriteFile(sentinel, []byte("KEEP ME\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("filtered.mp4"), "--video-filter=signalstats,metadata=print:file="+sentinel, "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("filtered.mp4"), "--video-filter=signalstats,metadata=print:file="+sentinel)
	if string(liveReadFile(t, sentinel)) != "KEEP ME\n" {
		t.Fatal("S2: sentinel file was modified by metadata filter")
	}
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("stab.mp4"), "--video-filter=vidstabtransform=input=transforms.trf:debug=1", "--dry-run")

	// S3: multi-file dash muxer blocked in dry-run and execution; existing segment untouched.
	dashDir := r.path("dash")
	if err := os.Mkdir(dashDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dashSeg := filepath.Join(dashDir, "init-stream0.m4s")
	if err := os.WriteFile(dashSeg, []byte("KEEP ME\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, filepath.Join(dashDir, "manifest.mpd"), "--format=dash", "--video-codec=libx264", "--audio-codec=aac", "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, filepath.Join(dashDir, "manifest.mpd"), "--format=dash", "--video-codec=libx264", "--audio-codec=aac")
	if string(liveReadFile(t, dashSeg)) != "KEEP ME\n" {
		t.Fatal("S3: existing dash segment was modified")
	}

	// S4: escaped %% in image2 pattern triggers confirmation and populates outputs.
	framesDir := r.path("frames-s4")
	if err := os.Mkdir(framesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	frameSentinel := filepath.Join(framesDir, "frame%-01.png")
	if err := os.WriteFile(frameSentinel, []byte("KEEP ME\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	framePat := filepath.Join(framesDir, "frame%%-%02d.png")
	dryFrame := liveDecode[struct {
		DryRun               bool `json:"dry_run"`
		ConfirmationRequired bool `json:"confirmation_required"`
	}](t, r.ffmpeg(t, "video", "frames", mp4, framePat, "--frames=1", "--dry-run"))
	if !dryFrame.DryRun || !dryFrame.ConfirmationRequired {
		t.Fatalf("S4: expected confirmation_required=true on dry-run, got %+v", dryFrame)
	}
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "video", "frames", mp4, framePat, "--frames=1")
	if string(liveReadFile(t, frameSentinel)) != "KEEP ME\n" {
		t.Fatal("S4: frame sentinel was overwritten without --force")
	}
	res := liveDecode[liveWrite](t, r.ffmpeg(t, "video", "frames", mp4, framePat, "--frames=1", "--force"))
	if !slices.Contains(res.Outputs, frameSentinel) {
		t.Fatalf("S4: expected outputs to include %s, got %v", frameSentinel, res.Outputs)
	}

	// S5: verify detects corrupted secondary video stream.
	multi := r.path("multi-video.mp4")
	r.ffmpeg(t, "mux", multi, liveFlag("input", mp4), liveFlag("input", mp4), "--map=0:v:0", "--map=1:v:0", "--stream-copy")
	probeOut, err := exec.CommandContext(t.Context(), "ffprobe", "-v", "error", "-select_streams", "v:1", "-show_packets", "-show_entries", "packet=pos,size", "-of", "json", multi).Output()
	if err != nil {
		t.Fatalf("ffprobe multi-video: %v", err)
	}
	var probed struct {
		Packets []struct {
			Pos  string `json:"pos"`
			Size string `json:"size"`
		} `json:"packets"`
	}
	if err := json.Unmarshal(probeOut, &probed); err != nil || len(probed.Packets) == 0 {
		t.Fatalf("parse ffprobe packets: err=%v out=%s", err, probeOut)
	}
	pos, _ := strconv.Atoi(probed.Packets[0].Pos)
	size, _ := strconv.Atoi(probed.Packets[0].Size)
	rawMulti := liveReadFile(t, multi)
	for i := pos; i < pos+size && i < len(rawMulti); i++ {
		rawMulti[i] = 0
	}
	if err := os.WriteFile(multi, rawMulti, 0o600); err != nil {
		t.Fatal(err)
	}
	r.fail(t, "FFMPEG_ERROR_RATE_EXCEEDED", 1, "verify", multi, "--strict-error")

	// S7 & S10: dry-run rejects invalid mux stream-codec, clock ranges/widths, fractional-only clock, and sub-microsecond stats-period.
	r.fail(t, "USAGE_INVALID", 2, "mux", r.path("invalid.mkv"), liveFlag("input", mp4), "--stream-codec=nonsense", "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("baddur.mp4"), "--duration=nonsense", "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("badclk.mp4"), "--duration=00:99:00", "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("badfrac.mp4"), "--duration=00:00:.5", "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "generate", r.path("wide-sec.mkv"), "--video-source=testsrc2=size=32x32:rate=10:duration=0.6", "--video-codec=ffv1", "--duration=00:00:000.5", "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "generate", r.path("wide-min.mkv"), "--video-source=testsrc2=size=32x32:rate=10:duration=0.6", "--video-codec=ffv1", "--duration=00:000:00.5", "--dry-run")
	r.ffmpeg(t, "generate", r.path("one-digit.mkv"), "--video-source=testsrc2=size=32x32:rate=10:duration=0.6", "--video-codec=ffv1", "--duration=00:00:0.5", "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("badsp.mp4"), "--stats-period=-1", "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("badsp-us.mp4"), "--stats-period=0.1us", "--dry-run")

	// S1 dangling symlink alias: report.log -> future.mkv rejected before write.
	futureOut := r.path("future.mkv")
	danglingRep := r.path("report-alias.log")
	if err := os.Symlink(futureOut, danglingRep); err != nil {
		t.Fatal(err)
	}
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, futureOut, liveFlag("report-file", danglingRep), "--video-codec=copy", "--audio-codec=copy", "--force")

	// S8 planar .y frame export blocked in dry-run and execution; input .U untouched.
	planarIn := r.path("frame-01.U")
	if err := os.WriteFile(planarIn, origBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	r.fail(t, "USAGE_INVALID", 2, "video", "frames", planarIn, r.path("frame-%02d.y"), "--frames=1", "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "video", "frames", planarIn, r.path("frame-%02d.y"), "--frames=1")
	if !bytes.Equal(liveReadFile(t, planarIn), origBytes) {
		t.Fatal("S8: planar input frame-01.U was modified")
	}

	// S9 directory symlink + .. alias: bridge/../source-control.mkv vs real/source-control.mkv rejected.
	realSub := filepath.Join(r.path("dotdot"), "real", "sub")
	if err := os.MkdirAll(realSub, 0o755); err != nil {
		t.Fatal(err)
	}
	bridge := filepath.Join(r.path("dotdot"), "bridge")
	if err := os.Symlink(realSub, bridge); err != nil {
		t.Fatal(err)
	}
	realSrc := filepath.Join(r.path("dotdot"), "real", "source-control.mkv")
	if err := os.WriteFile(realSrc, origBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	dotdotSrc := bridge + "/../source-control.mkv"
	r.fail(t, "USAGE_INVALID", 2, "convert", dotdotSrc, realSrc, "--video-codec=ffv1", "--video-filter=negate", "--force", "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "convert", dotdotSrc, realSrc, "--video-codec=ffv1", "--video-filter=negate", "--force")
	if !bytes.Equal(liveReadFile(t, realSrc), origBytes) {
		t.Fatal("S9: source-control.mkv was modified through directory symlink .. alias")
	}
}
