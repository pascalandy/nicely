package client

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestRealMediaCuts(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("real media regression requires FFmpeg")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	for _, ext := range []string{".flac", ".mp3"} {
		path := t.TempDir() + "/tone" + ext
		cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=12", path)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, b)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, pct := range []int{100, 30, 55, 80} {
			if err := os.WriteFile(path, data[:len(data)*pct/100], 0o600); err != nil {
				t.Fatal(err)
			}
			scan := exec.CommandContext(ctx, "ffmpeg", mediaArgs(path, "serialize")...)
			var diagnostics bytes.Buffer
			scan.Stderr = &diagnostics
			progress, err := scan.Output()
			if ctx.Err() != nil {
				t.Fatal(ctx.Err())
			}
			if ok := err == nil && completeMedia(path, diagnostics.Bytes(), progress); ok != (pct == 100) {
				t.Fatalf("%s %d%%: %v %s %s", ext, pct, err, diagnostics.String(), progress)
			}
		}
	}
	avi := t.TempDir() + "/tone.avi"
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "testsrc=size=160x120:rate=10:duration=12", "-f", "lavfi", "-i", "sine=frequency=440:duration=12", "-shortest", "-c:v", "mpeg4", "-c:a", "mp3", avi)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("AVI: %v: %s", err, b)
	}
	data, err := os.ReadFile(avi)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(avi, data[:len(data)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	scan := exec.CommandContext(ctx, "ffmpeg", mediaArgs(avi, "serialize")...)
	var diagnostics bytes.Buffer
	scan.Stderr = &diagnostics
	progress, scanErr := scan.Output()
	if scanErr == nil && completeMedia(avi, diagnostics.Bytes(), progress) {
		t.Fatal("truncated AVI must not be accepted as complete")
	}
}
