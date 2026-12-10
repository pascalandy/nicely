package mpv

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/mpv/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestEncodeRejectsMultiFileMuxersAndSideOptions(t *testing.T) {
	f := setupStubMPV(t)
	segPath := filepath.Join(f.dir, "seg-000.ts")
	if err := os.WriteFile(segPath, []byte("keep-segment"), 0o600); err != nil {
		t.Fatal(err)
	}

	symlinkToM3U8 := filepath.Join(f.dir, "alias.mkv")
	if err := os.Symlink(filepath.Join(f.dir, "target.m3u8"), symlinkToM3U8); err != nil {
		t.Fatal(err)
	}
	symlinkToY := filepath.Join(f.dir, "alias-y.mkv")
	if err := os.Symlink(filepath.Join(f.dir, "target.y"), symlinkToY); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name      string
		out       string
		format    string
		formatOpt []string
		dryRun    bool
	}{
		{name: "hls format", out: filepath.Join(f.dir, "out.m3u8"), format: "hls"},
		{name: "hls dry-run", out: filepath.Join(f.dir, "out.m3u8"), format: "hls", dryRun: true},
		{name: "hds format", out: filepath.Join(f.dir, "out.mkv"), format: "hds"},
		{name: "hds dry-run", out: filepath.Join(f.dir, "out.mkv"), format: "hds", dryRun: true},
		{name: "m3u8 ext", out: filepath.Join(f.dir, "out.m3u8")},
		{name: "mpd ext", out: filepath.Join(f.dir, "out.mpd")},
		{name: "f4m ext", out: filepath.Join(f.dir, "out.f4m")},
		{name: "y ext", out: filepath.Join(f.dir, "out.y")},
		{name: "y ext dry-run", out: filepath.Join(f.dir, "out.y"), dryRun: true},
		{name: "png image2 ext", out: filepath.Join(f.dir, "out.png")},
		{name: "chk webm_chunk ext", out: filepath.Join(f.dir, "out.chk")},
		{name: "symlink mkv to m3u8", out: symlinkToM3U8},
		{name: "symlink mkv to m3u8 dry-run", out: symlinkToM3U8, dryRun: true},
		{name: "symlink mkv to y", out: symlinkToY},
		{name: "symlink mkv to y dry-run", out: symlinkToY, dryRun: true},
		{name: "segment format", out: filepath.Join(f.dir, "out.mkv"), format: "segment"},
		{name: "hls_segment_filename", out: f.out, formatOpt: []string{"hls_segment_filename=" + segPath}},
		{name: "segment_list", out: f.out, formatOpt: []string{"segment_list=" + filepath.Join(f.dir, "list.txt")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			call := newCall(t, "encode", f.input, tc.out)
			if tc.format != "" {
				call.Flags["format"] = tc.format
			}
			if len(tc.formatOpt) > 0 {
				call.Lists["format-opt"] = tc.formatOpt
			}
			if tc.dryRun {
				call.Flags["dry-run"] = "true"
			}
			assertVerdict(t, runCall(t, call), contract.UsageInvalid, 2)
		})
	}
	data, err := os.ReadFile(segPath)
	if err != nil || string(data) != "keep-segment" {
		t.Fatalf("existing segment modified: %q %v", data, err)
	}
}

func TestEncodeRejectsFileProducingEncoderAndFilterOptions(t *testing.T) {
	f := setupStubMPV(t)
	sentinel := filepath.Join(f.dir, "external-sentinel.log")
	if err := os.WriteFile(sentinel, []byte("preserve-me-20-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		videoOpt []string
		audioOpt []string
		vf       []string
		af       []string
		dryRun   bool
	}{
		{name: "pass1 stats", videoOpt: []string{"b=500k", "flags=+pass1", "stats=" + sentinel}},
		{name: "pass1 stats dry-run", videoOpt: []string{"b=500k", "flags=+pass1", "stats=" + sentinel}, dryRun: true},
		{name: "pass1 numeric bitmask", videoOpt: []string{"flags=512"}},
		{name: "pass1 arithmetic expr", videoOpt: []string{"flags=256+256"}},
		{name: "pass1 hex expr", videoOpt: []string{"flags=0x200"}},
		{name: "passlogfile", videoOpt: []string{"passlogfile=" + sentinel}},
		{name: "x264-params nested pass and stats", videoOpt: []string{"x264-params=pass=1:stats=" + sentinel}},
		{name: "x265-params nested csv", videoOpt: []string{"x265-params=csv=" + sentinel}},
		{name: "audio-opt file path", audioOpt: []string{"dump=" + sentinel}},
		{name: "vf lavfi metadata print file", vf: []string{"lavfi=[metadata=mode=print:file=" + sentinel + "]"}},
		{name: "vf lavfi metadata positional sentinel", vf: []string{"lavfi=[metadata=print:foo:bar:same_str:0:" + sentinel + "]"}},
		{name: "vf lavfi metadata positional relative", vf: []string{"lavfi=[metadata=print:foo:bar:same_str:0:rel.txt]"}},
		{name: "vf lavfi quoted graph metadata", vf: []string{`lavfi=graph="metadata=print:foo:bar:same_str:0:rel.txt"`}},
		{name: "vf lavfi length-quoted graph metadata", vf: []string{"lavfi=graph=%40%metadata=print:foo:bar:same_str:0:rel.txt"}},
		{name: "vf lavfi instance metadata@review", vf: []string{"lavfi=[metadata@review=print:foo:bar:same_str:0:rel.txt]"}},
		{name: "af lavfi ametadata print file", af: []string{"lavfi=[ametadata=mode=print:file=" + sentinel + "]"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			call := newCall(t, "encode", f.input, f.out)
			call.Flags["video-codec"] = "libx264"
			call.Flags["no-audio"] = "true"
			if len(tc.videoOpt) > 0 {
				call.Lists["video-opt"] = tc.videoOpt
			}
			if len(tc.audioOpt) > 0 {
				call.Lists["audio-opt"] = tc.audioOpt
			}
			if len(tc.vf) > 0 {
				call.Lists["vf"] = tc.vf
			}
			if len(tc.af) > 0 {
				call.Lists["af"] = tc.af
			}
			if tc.dryRun {
				call.Flags["dry-run"] = "true"
			}
			assertVerdict(t, runCall(t, call), contract.UsageInvalid, 2)
		})
	}
	got, err := os.ReadFile(sentinel)
	if err != nil || string(got) != "preserve-me-20-bytes" {
		t.Fatalf("external sentinel altered: %q %v", got, err)
	}
}

func setupEncodeAndPlayStubMPV(t *testing.T) writeFixtures {
	t.Helper()
	bin := t.TempDir()
	stub := `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo 'mpv v0.42.0 Copyright (C) 2000-2026 mpv'
  exit 0
fi
for arg in "$@"; do
  case "$arg" in
    --o=*)
      out="${arg#--o=}"
      printf 'encoded-new' > "$out"
      echo '[encode] video: encoded 100 bytes'
      echo '[encode] audio: encoded 50 bytes'
      echo '[encode] muxing overhead 10 bytes'
      exit 0
      ;;
  esac
done
echo 'Exiting... (End of file)'
exit 0
`
	if err := os.WriteFile(filepath.Join(bin, "mpv"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	dir := t.TempDir()
	input := filepath.Join(dir, "input.mp4")
	if err := os.WriteFile(input, []byte("sample"), 0o600); err != nil {
		t.Fatal(err)
	}
	return writeFixtures{
		dir:       dir,
		input:     input,
		out:       filepath.Join(dir, "output.mkv"),
		framesDir: filepath.Join(dir, "frames"),
	}
}

func TestInteractiveConfirmPropagatesToOverwriteAndIPC(t *testing.T) {
	f := setupEncodeAndPlayStubMPV(t)
	if err := os.WriteFile(f.out, []byte("old-output"), 0o600); err != nil {
		t.Fatal(err)
	}
	var gotEncodeForce bool
	h := handler(func(r *request) execution {
		execFn := encodeMedia(r)
		return func(ctx context.Context, _ *client.Client) (report, error) {
			gotEncodeForce = r.forceAuthorized()
			return execFn(ctx, client.NewDirect())
		}
	}, true)
	enc := newCall(t, "encode", f.input, f.out)
	enc.Mode, enc.JSON = contract.Interactive, false
	enc.Stdin = bytes.NewBufferString("y\n")
	var encOut bytes.Buffer
	enc.Stdout = &encOut
	assertVerdict(t, h(t.Context(), enc), "", 0)
	if !gotEncodeForce {
		t.Fatal("interactive confirmation did not set forceAuthorized on encode")
	}
	got, err := os.ReadFile(f.out)
	if err != nil || string(got) != "encoded-new" {
		t.Fatalf("interactive confirmation did not overwrite output: %q %v", got, err)
	}

	sockDir, err := os.MkdirTemp("", "mpv-s2-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sockPath := filepath.Join(sockDir, "e.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	var gotPlayForce bool
	hp := handler(func(r *request) execution {
		execFn := playMedia(r)
		return func(ctx context.Context, _ *client.Client) (report, error) {
			gotPlayForce = r.forceAuthorized()
			return execFn(ctx, client.NewDirect())
		}
	}, true)
	play := newCall(t, "play", f.input)
	play.Flags["headless"] = "true"
	play.Flags["ipc-server"] = sockPath
	play.Mode, play.JSON = contract.Interactive, false
	play.Stdin = bytes.NewBufferString("y\n")
	var playOut bytes.Buffer
	play.Stdout = &playOut
	assertVerdict(t, hp(t.Context(), play), "", 0)
	if !gotPlayForce {
		t.Fatal("interactive confirmation did not set forceAuthorized on play")
	}
}
