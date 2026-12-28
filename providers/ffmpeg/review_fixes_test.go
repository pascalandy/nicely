package ffmpeg

import (
	"os"
	"path/filepath"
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

func TestFrameOutsideRequestedCount(t *testing.T) {
	f := localFiles(t)
	dir := t.TempDir()
	if err := os.Symlink(f.input, dir+"/out-10.png"); err != nil {
		t.Fatal(err)
	}
	for _, count := range []string{"1", "10", ""} {
		c := testCall(t, "video frames", f.input, dir+"/out-%02d.png")
		c.Flags["dry-run"] = "true"
		if count != "" {
			c.Flags["frames"] = count
		}
		if plan := assertPlan(t, runTestCall(t, c), dir+"/out-%02d.png"); plan["confirmation_required"] != false {
			t.Fatal("input prompted for replacement")
		}
	}
}

func TestFramePaddingConsent(t *testing.T) {
	f := localFiles(t)
	for _, tc := range []struct {
		name      string
		collision bool
	}{{"x-1.png", false}, {"x-01.png", true}, {"x-001.png", false}} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(dir+"/"+tc.name, []byte("other"), 0o600); err != nil {
				t.Fatal(err)
			}
			c := testCall(t, "video frames", f.input, dir+"/x-%02d.png")
			c.Flags["frames"] = "1"
			c.Flags["dry-run"] = "true"
			o := runTestCall(t, c)
			plan := assertPlan(t, o, dir+"/x-%02d.png")
			if plan["confirmation_required"] != tc.collision {
				t.Fatal("an unrelated image prompted for replacement")
			}
		})
	}
}
