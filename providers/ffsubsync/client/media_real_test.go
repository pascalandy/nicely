package client

import (
	"bytes"
	"context"
	"encoding/binary"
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
	// Cut inside actual chunks. File percentages can land in either stream.
	for _, id := range []string{"00dc", "01wb"} {
		pos := bytes.Index(data, []byte("movi")) + 4
		cut := 0
		for pos >= 4 && pos+8 <= len(data) {
			size := int(binary.LittleEndian.Uint32(data[pos+4:]))
			if string(data[pos:pos+4]) == id && pos > len(data)/2 && size > 16 {
				cut = pos + 8 + size - 1
				break
			}
			pos += 8 + size + size%2
		}
		if cut <= 0 || cut >= len(data) {
			t.Fatalf("missing AVI chunk %s", id)
		}
		if err := os.WriteFile(avi, data[:cut], 0o600); err != nil {
			t.Fatal(err)
		}
		scanMedia(t, ctx, avi, false)
	}
}

func TestHighFrameRateMedia(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("real media regression requires FFmpeg")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	path := t.TempDir() + "/fast.mkv"
	// Matroska's millisecond clock gives consecutive frames equal timestamps.
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=64x64:r=2000:d=0.1", "-f", "lavfi", "-i", "sine=duration=1", "-c:v", "ffv1", "-c:a", "flac", path)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("MKV: %v: %s", err, b)
	}
	scanMedia(t, ctx, path, true)
}

func scanMedia(t *testing.T, ctx context.Context, path string, want bool) {
	t.Helper()
	scan := exec.CommandContext(ctx, "ffmpeg", mediaArgs(path, "serialize")...)
	var diagnostics bytes.Buffer
	scan.Stderr = &diagnostics
	progress, err := scan.Output()
	if ctx.Err() != nil || (err == nil && completeMedia(path, diagnostics.Bytes(), progress)) != want {
		t.Fatalf("%s: %v %s", path, err, diagnostics.String())
	}
}

func TestMediaDiagnostics(t *testing.T) {
	const timestamp = "[null @ 0xabc] [error] Application provided invalid, non monotonically increasing dts to muxer in stream 0: 17 >= 17\n" +
		"[null @ 0xabc] [error] pts (146) < dts (187) in stream 0\n"
	for _, bad := range []string{"", "[in#0/avi @ 0x123] [warning] Packet corrupt (stream = 1, dts = 355).", "[mp3 @ 0x123] [error] invalid frame", "[null @ 0xabc] [error] other failure"} {
		if completeMedia("movie.mkv", []byte(timestamp+bad), []byte("progress=end")) != (bad == "") {
			t.Errorf("unexpected scan result for %q", bad)
		}
	}
}
