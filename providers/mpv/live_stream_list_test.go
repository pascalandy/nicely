package mpv

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/mpv/client"
)

func TestLiveStreamDump(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMP4(t, "sample.mp4")
	out := r.path("dumped.mp4")

	raw := r.mpv(t, "stream", "dump", sample, out)
	got := liveDecode[client.StreamDumpResult](t, raw)
	liveEqual(t, got.Output, out)
	orig, err := os.ReadFile(sample)
	if err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(orig, copied) {
		t.Fatalf("stream dump bytes differed from source (%d vs %d)", len(copied), len(orig))
	}

	zipPath := r.makeZipWithFile(t, "sample.zip", "sample.mp4", sample)
	zipOut := r.path("from-zip.mp4")
	zipRaw := r.mpv(t, "stream", "dump", "archive://"+zipPath+"|sample.mp4", zipOut)
	zipGot := liveDecode[client.StreamDumpResult](t, zipRaw)
	liveEqual(t, zipGot.Bytes, int64(len(orig)))
}

func TestLiveStreamRecord(t *testing.T) {
	r := newLiveRun(t)
	sample := r.makeSampleMKV(t, "sample.mkv")
	out := r.path("recorded.mkv")

	raw := r.mpv(t, "stream", "record", sample, out)
	got := liveDecode[client.StreamRecordResult](t, raw)
	liveEqual(t, got.Output, out)
	if got.Bytes <= 0 {
		t.Fatalf("expected non-empty recorded file, got %d bytes", got.Bytes)
	}
	r.mpv(t, "play", out, "--headless", "--frames", "1")
}

func TestLiveStatsDump(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")
	out := r.path("stats.txt")

	raw := r.mpv(t, "stats", short, out, "--frames", "2")
	got := liveDecode[client.StatsResult](t, raw)
	liveEqual(t, got.Output, out)
	if got.Bytes <= 0 || got.Events <= 0 {
		t.Fatalf("expected non-empty stats output: %#v", got)
	}
}

func TestLiveListVideoOutputs(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[client.ListResult](t, r.mpv(t, "list", "video-outputs"))
	assertListHas(t, got, "video-outputs", "null")
}

func TestLiveListAudioOutputs(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[client.ListResult](t, r.mpv(t, "list", "audio-outputs"))
	assertListHas(t, got, "audio-outputs", "pcm")
}

func TestLiveListVideoCodecs(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[client.ListResult](t, r.mpv(t, "list", "video-codecs"))
	assertListHas(t, got, "video-codecs", "libx264")
}

func TestLiveListAudioCodecs(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[client.ListResult](t, r.mpv(t, "list", "audio-codecs"))
	assertListHas(t, got, "audio-codecs", "aac")
}

func TestLiveListFormats(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[client.ListResult](t, r.mpv(t, "list", "formats"))
	assertListHas(t, got, "formats", "matroska")
}

func TestLiveListVideoFilters(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[client.ListResult](t, r.mpv(t, "list", "video-filters"))
	assertListHas(t, got, "video-filters", "format")
}

func TestLiveListAudioFilters(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[client.ListResult](t, r.mpv(t, "list", "audio-filters"))
	assertListHas(t, got, "audio-filters", "scaletempo")
}

func TestLiveListProfiles(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[client.ListResult](t, r.mpv(t, "list", "profiles"))
	assertListHas(t, got, "profiles", "low-latency")
}

func TestLiveListProtocols(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[client.ListResult](t, r.mpv(t, "list", "protocols"))
	assertListHas(t, got, "protocols", "file://")
}

func TestLiveListProperties(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[client.ListResult](t, r.mpv(t, "list", "properties"))
	assertListHas(t, got, "properties", "duration")
}

func TestLiveListScalers(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[client.ListResult](t, r.mpv(t, "list", "scalers"))
	assertListHas(t, got, "scalers", "lanczos")
}

func TestLiveListCommands(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[client.ListResult](t, r.mpv(t, "list", "commands"))
	assertListHas(t, got, "commands", "quit")
}

func TestLiveListKeys(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[client.ListResult](t, r.mpv(t, "list", "keys"))
	assertListHas(t, got, "keys", "SPACE")
}

func TestLiveTuningHeadlessIsolation(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	// Install poison user config, poison Lua script, and spy yt-dlp on PATH.
	cfgDir := filepath.Join(r.dir, "xdg-cfg", "mpv")
	scriptDir := filepath.Join(cfgDir, "scripts")
	spyBin := filepath.Join(r.dir, "spy-bin")
	if err := os.MkdirAll(scriptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(spyBin, 0o755); err != nil {
		t.Fatal(err)
	}
	luaSentinel := r.path("lua-ran.txt")
	ytdlSentinel := r.path("ytdl-ran.txt")
	if err := os.WriteFile(filepath.Join(cfgDir, "mpv.conf"), []byte("not-a-valid-poison-option=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	luaCode := "local f = io.open('" + luaSentinel + "', 'w'); if f then f:write('ran'); f:close() end\n"
	if err := os.WriteFile(filepath.Join(scriptDir, "poison.lua"), []byte(luaCode), 0o600); err != nil {
		t.Fatal(err)
	}
	spyYTDL := "#!/bin/sh\necho ran > '" + ytdlSentinel + "'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(spyBin, "yt-dlp"), []byte(spyYTDL), 0o700); err != nil {
		t.Fatal(err)
	}
	extraEnv := []string{
		"XDG_CONFIG_HOME=" + filepath.Join(r.dir, "xdg-cfg"),
		"PATH=" + spyBin + ":" + os.Getenv("PATH"),
	}
	out, errOut, exit := r.invokeCustom(t, false, nil, extraEnv, "mpv", "play", short, "--headless", "--frames", "1")
	if exit != 0 {
		t.Fatalf("headless isolation failed under poison config/script: exit=%d out=%s err=%s", exit, out, errOut)
	}
	_, luaErr := os.Lstat(luaSentinel)
	_, ytdlErr := os.Lstat(ytdlSentinel)
	if !os.IsNotExist(luaErr) || !os.IsNotExist(ytdlErr) {
		t.Fatalf("isolation leaked: luaErr=%v ytdlErr=%v", luaErr, ytdlErr)
	}
}

func TestLiveTuningTrackIDs(t *testing.T) {
	r := newLiveRun(t)
	multi := r.makeMultiTrackMKV(t, "multi-tracks.mkv")

	raw := r.mpv(t, "play", multi, "--headless", "--vid", "1", "--aid", "2", "--sid", "2", "--frames", "1")
	got := liveDecode[client.PlayResult](t, raw)
	if got.SelectedVideoTrack != 1 || got.SelectedAudioTrack != 2 || got.SelectedSubTrack != 2 {
		t.Fatalf("expected vid=1 aid=2 sid=2, got %#v", got)
	}
}

func TestLiveTuningMsgLevel(t *testing.T) {
	r := newLiveRun(t)
	short := r.makeShortMP4(t, "short.mp4")

	ipc, _ := r.runPlayAndInspect(t, []string{short, "--headless", "--msg-level", "all=status"}, "options/msg-level")
	levels, ok := ipc.Properties["options/msg-level"].(map[string]any)
	if !ok || levels["all"] != "status" {
		t.Fatalf("expected live msg-level all=status, got %#v", ipc.Properties["options/msg-level"])
	}
}

func assertListHas(t *testing.T, got client.ListResult, kind, want string) {
	t.Helper()
	liveEqual(t, got.Kind, kind)
	if got.Count == 0 || len(got.Items) != got.Count {
		t.Fatalf("unexpected count for %s: count=%d len=%d", kind, got.Count, len(got.Items))
	}
	found := false
	for _, it := range got.Items {
		if it.Name == want {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("%s list did not include %q", kind, want)
	}
}
