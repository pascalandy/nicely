package mpv

import (
	"archive/zip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func (r liveRun) runFFmpeg(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(r.ctx, "ffmpeg", append([]string{"-v", "error", "-y"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg %v failed: %v: %s", args, err, out)
	}
}

func (r liveRun) probeFirstVideoPTS(t *testing.T, media string) float64 {
	t.Helper()
	cmd := exec.CommandContext(r.ctx, "ffprobe",
		"-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "packet=pts_time",
		"-of", "csv=p=0",
		media,
	)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ffprobe %s failed: %v", media, err)
	}
	first := strings.TrimSpace(strings.Split(string(out), "\n")[0])
	pts, err := strconv.ParseFloat(first, 64)
	if err != nil {
		t.Fatalf("parse pts_time %q: %v", first, err)
	}
	return pts
}

func (r liveRun) makeSampleMP4(t *testing.T, name string) string {
	t.Helper()
	dst := r.path(name)
	r.runFFmpeg(t,
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100",
		"-t", "1",
		"-c:v", "libx264", "-g", "5", "-pix_fmt", "yuv420p",
		"-c:a", "aac",
		"-metadata", "title=DemoTitle",
		"-metadata", "comment=DemoComment",
		"-metadata:s:a:0", "language=eng",
		dst,
	)
	return dst
}

func (r liveRun) makeSampleMKV(t *testing.T, name string) string {
	t.Helper()
	dst := r.path(name)
	r.runFFmpeg(t,
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100",
		"-t", "3",
		"-c:v", "libx264", "-g", "5", "-pix_fmt", "yuv420p",
		"-c:a", "aac",
		"-metadata", "title=DemoMKV",
		"-metadata", "comment=DemoComment",
		dst,
	)
	return dst
}

func (r liveRun) makeMultiTrackMKV(t *testing.T, name string) string {
	t.Helper()
	subEng := r.makeSubtitleSRT(t, name+".eng.srt")
	subFra := r.makeSubtitleSRT(t, name+".fra.srt")
	dst := r.path(name)
	r.runFFmpeg(t,
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100",
		"-f", "lavfi", "-i", "sine=frequency=660:sample_rate=44100",
		"-i", subEng,
		"-i", subFra,
		"-t", "1",
		"-map", "0:v", "-map", "1:a", "-map", "2:a", "-map", "3:s", "-map", "4:s",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a", "aac",
		"-c:s", "srt",
		"-metadata:s:a:0", "language=fra",
		"-metadata:s:a:1", "language=jpn",
		"-metadata:s:s:0", "language=eng",
		"-metadata:s:s:1", "language=fra",
		dst,
	)
	return dst
}

func (r liveRun) makeShortMP4(t *testing.T, name string) string {
	t.Helper()
	dst := r.path(name)
	r.runFFmpeg(t,
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100",
		"-t", "0.2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a", "aac",
		dst,
	)
	return dst
}

func (r liveRun) makeVideoOnlyMP4(t *testing.T, name string) string {
	t.Helper()
	dst := r.path(name)
	r.runFFmpeg(t,
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-t", "0.5", "-an",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		dst,
	)
	return dst
}

func (r liveRun) makeAudioOnlyWAV(t *testing.T, name string) string {
	t.Helper()
	dst := r.path(name)
	r.runFFmpeg(t,
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100",
		"-t", "0.5", "-ac", "1",
		dst,
	)
	return dst
}

func (r liveRun) makeRawYUV(t *testing.T, name string) string {
	t.Helper()
	dst := r.path(name)
	r.runFFmpeg(t,
		"-f", "lavfi", "-i", "testsrc=size=16x16:rate=10",
		"-t", "0.2", "-pix_fmt", "yuv420p", "-f", "rawvideo",
		dst,
	)
	return dst
}

func (r liveRun) makeSubtitleSRT(t *testing.T, name string) string {
	t.Helper()
	dst := r.path(name)
	content := "1\n00:00:00,000 --> 00:00:01,000\nHello Nicely\n"
	if err := os.WriteFile(dst, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dst
}

func (r liveRun) makeZipWithFile(t *testing.T, zipName, memberName, srcPath string) string {
	t.Helper()
	dst := r.path(zipName)
	data, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create(memberName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return dst
}

func (r liveRun) startIPCServer(t *testing.T, media string) string {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "live.sock")
	cmd := exec.CommandContext(r.ctx, "mpv",
		"--no-config", "--load-scripts=no", "--ytdl=no", "--input-terminal=no",
		"--vo=null", "--ao=null", "--pause=yes", "--keep-open=yes",
		"--fs", "--title=LiveIPC",
		"--input-ipc-server="+sock,
		"--", media,
	)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	return sock
}
