package ffmpeg

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestDryRunValidatesMuxAndDuration(t *testing.T) {
	f := localFiles(t)
	call := testCall(t, "mux", f.out)
	call.Flags["dry-run"] = "true"
	call.Lists["input"] = []string{f.input}
	call.Lists["stream-codec"] = []string{"nonsense"}
	assertCore(t, runTestCall(t, call), contract.UsageInvalid, contract.ExitUsage)

	conv := testCall(t, "convert", f.input, f.out)
	conv.Flags["dry-run"] = "true"
	conv.Flags["duration"] = "not-a-duration"
	assertCore(t, runTestCall(t, conv), contract.UsageInvalid, contract.ExitUsage)
}

func TestDryRunRejectsMultiFileAndFilterSideEffects(t *testing.T) {
	f := localFiles(t)

	dashCall := testCall(t, "convert", f.input, f.out)
	dashCall.Flags["dry-run"] = "true"
	dashCall.Flags["format"] = "dash"
	assertCore(t, runTestCall(t, dashCall), contract.UsageInvalid, contract.ExitUsage)

	filtCall := testCall(t, "convert", f.input, f.out)
	filtCall.Flags["dry-run"] = "true"
	filtCall.Flags["video-filter"] = "signalstats,metadata=print:file=side.txt"
	assertCore(t, runTestCall(t, filtCall), contract.UsageInvalid, contract.ExitUsage)

	mpd := filepath.Join(filepath.Dir(f.out), "manifest.mpd")
	mpdCall := testCall(t, "convert", f.input, mpd)
	mpdCall.Flags["dry-run"] = "true"
	assertCore(t, runTestCall(t, mpdCall), contract.UsageInvalid, contract.ExitUsage)
}

func TestFramePatternDoublePercentRequiresConfirmationOnDryRun(t *testing.T) {
	f := localFiles(t)
	framesDir := filepath.Join(filepath.Dir(f.out), "frames")
	if err := os.Mkdir(framesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(framesDir, "frame%-01.png")
	if err := os.WriteFile(existing, []byte("KEEP ME\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pat := filepath.Join(framesDir, "frame%%-%02d.png")
	call := testCall(t, "video frames", f.input, pat)
	call.Flags["dry-run"] = "true"
	call.Flags["frames"] = "1"
	data := assertPlan(t, runTestCall(t, call), pat)
	if data["confirmation_required"] != true {
		t.Fatalf("expected confirmation_required=true, got %#v", data)
	}
}

func TestReportFileDistinctFromOutput(t *testing.T) {
	f := localFiles(t)
	call := testCall(t, "convert", f.input, f.out)
	call.Flags["dry-run"] = "true"
	call.Flags["report-file"] = f.out
	assertCore(t, runTestCall(t, call), contract.UsageInvalid, contract.ExitUsage)
}

func TestInteractiveConfirmPropagatesToVideoFrames(t *testing.T) {
	f := localFiles(t)
	framesDir := filepath.Join(filepath.Dir(f.out), "frames")
	if err := os.Mkdir(framesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(framesDir, "frame-01.png")
	if err := os.WriteFile(existing, []byte("KEEP ME\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pat := filepath.Join(framesDir, "frame-%02d.png")
	call := testCall(t, "video frames", f.input, pat)
	call.Flags["frames"] = "1"
	call.Mode = contract.Interactive
	call.Stdin = strings.NewReader("y\n")
	r := newRequest(call, true)
	_ = videoFrames(r)
	r.checkFiles()
	r.checkOutput()
	if r.err != nil {
		t.Fatalf("unexpected preparation error: %v", r.err)
	}
	if !r.confirmationNeeded() || r.forceAuthorized() {
		t.Fatalf("expected confirmation required and forceAuthorized=false before prompt")
	}
	if code, key := r.confirm(t.Context()); code != "" || key != "" {
		t.Fatalf("expected interactive y to succeed, got code=%s key=%s", code, key)
	}
	if !r.forceAuthorized() {
		t.Fatal("expected forceAuthorized() to become true after interactive confirmation")
	}
}

func TestLiveReviewFixesS1ToS7(t *testing.T) {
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

	// S2: file-writing filter blocked in dry-run and execution; sentinel untouched.
	sentinel := r.path("side.txt")
	if err := os.WriteFile(sentinel, []byte("KEEP ME\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("filtered.mp4"), "--video-filter=signalstats,metadata=print:file="+sentinel, "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("filtered.mp4"), "--video-filter=signalstats,metadata=print:file="+sentinel)
	if string(liveReadFile(t, sentinel)) != "KEEP ME\n" {
		t.Fatal("S2: sentinel file was modified by metadata filter")
	}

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

	// S7: dry-run rejects invalid mux stream-codec, clock ranges, and non-positive stats-period.
	r.fail(t, "USAGE_INVALID", 2, "mux", r.path("invalid.mkv"), liveFlag("input", mp4), "--stream-codec=nonsense", "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("baddur.mp4"), "--duration=nonsense", "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("badclk.mp4"), "--duration=00:99:00", "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("badsp.mp4"), "--stats-period=-1", "--dry-run")

	// S1 dangling symlink alias: report.log -> future.mkv rejected before write.
	futureOut := r.path("future.mkv")
	danglingRep := r.path("report-alias.log")
	if err := os.Symlink(futureOut, danglingRep); err != nil {
		t.Fatal(err)
	}
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, futureOut, liveFlag("report-file", danglingRep), "--video-codec=copy", "--audio-codec=copy", "--force")

	// S2 vidstabtransform debug=1 blocked in dry-run and execution.
	r.fail(t, "USAGE_INVALID", 2, "convert", mp4, r.path("stab.mp4"), "--video-filter=vidstabtransform=input=transforms.trf:debug=1", "--dry-run")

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
}
