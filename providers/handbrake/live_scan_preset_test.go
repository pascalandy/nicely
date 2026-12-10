package handbrake

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLiveScanAll(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	got := r.scan(t, in, "--title", "0", "--min-duration", "0", "--max-duration", "300", "--keep-duplicate-titles", "--previews", "4:0")
	if got.HandBrakeVersion == "" || len(got.Titles) != 1 {
		t.Fatalf("unexpected scan result: %#v", got)
	}
	title := got.Titles[0]
	liveEqual(t, title.Width, 320)
	liveEqual(t, title.Height, 240)
	liveEqual(t, len(title.AudioTracks), 2)
	liveEqual(t, len(title.SubtitleTracks), 1)
	liveEqual(t, len(title.Chapters), 2)
}

func TestLiveScanMainFeature(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	got := r.scan(t, in, "--main-feature", "--min-duration", "0")
	liveEqual(t, len(got.Titles), 1)
	liveEqual(t, got.Titles[0].VideoCodec, "h264")
}

func TestLivePresetList(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[struct {
		Presets []struct {
			Category string `json:"category"`
			Name     string `json:"name"`
		} `json:"presets"`
	}](t, r.handbrake(t, "preset", "list"))
	if len(got.Presets) < 20 {
		t.Fatalf("expected built-in presets, got %d", len(got.Presets))
	}
	found := false
	for _, p := range got.Presets {
		if p.Category == "General" && p.Name == "Fast 1080p30" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Fast 1080p30 missing from preset list")
	}
}

func TestLivePresetListImportFile(t *testing.T) {
	r := newLiveRun(t)
	presetFile := r.path("imported.json")
	r.handbrake(t, "preset", "write", "Nicely Custom HEVC", presetFile, "--preset", "H.265 MKV 1080p30", "--encoder", "x265_10bit", "--quality", "22")
	got := liveDecode[struct {
		Presets []struct {
			Name string `json:"name"`
		} `json:"presets"`
	}](t, r.handbrake(t, "preset", "list", "--preset-import-file", presetFile))
	found := false
	for _, p := range got.Presets {
		if p.Name == "Nicely Custom HEVC" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("imported preset missing from preset list")
	}
}

func TestLivePresetListImportGUI(t *testing.T) {
	r := newLiveRun(t)
	cfgRoot := r.path("xdg-config")
	guiPreset := filepath.Join(cfgRoot, "ghb", "presets.json")
	if err := os.MkdirAll(filepath.Dir(guiPreset), 0o700); err != nil {
		t.Fatal(err)
	}
	r.handbrake(t, "preset", "write", "Nicely GUI Preset", guiPreset, "--preset", "Fast 1080p30")
	// HandBrake GUI stores custom user presets with Type 1; Type 0 marks built-ins.
	data, err := os.ReadFile(guiPreset)
	if err != nil {
		t.Fatal(err)
	}
	updated := bytes.ReplaceAll(data, []byte(`"Type": 0`), []byte(`"Type": 1`))
	if err := os.WriteFile(guiPreset, updated, 0o600); err != nil {
		t.Fatal(err)
	}
	raw := r.handbrakeEnv(t, []string{"XDG_CONFIG_HOME=" + cfgRoot}, "preset", "list", "--preset-import-gui")
	got := liveDecode[struct {
		Presets []struct {
			Name string `json:"name"`
		} `json:"presets"`
	}](t, raw)
	found := false
	for _, p := range got.Presets {
		if p.Name == "Nicely GUI Preset" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("GUI preset missing from preset list")
	}
}

func TestLivePresetExport(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[struct {
		Preset struct {
			VersionMajor int              `json:"VersionMajor"`
			PresetList   []map[string]any `json:"PresetList"`
		} `json:"preset"`
	}](t, r.handbrake(t, "preset", "export", "Exported HEVC", "--description", "Test description", "--preset", "H.265 MKV 1080p30", "--encoder", "x265_10bit", "--quality", "21"))
	if got.Preset.VersionMajor <= 0 || len(got.Preset.PresetList) != 1 {
		t.Fatalf("unexpected exported preset: %#v", got.Preset)
	}
	liveEqual(t, got.Preset.PresetList[0]["PresetName"], "Exported HEVC")
	liveEqual(t, got.Preset.PresetList[0]["PresetDescription"], "Test description")
}

func TestLivePresetWrite(t *testing.T) {
	r := newLiveRun(t)
	out := r.path("written-preset.json")
	got := liveDecode[struct {
		Output string `json:"output"`
		Bytes  int64  `json:"bytes"`
	}](t, r.handbrake(t, "preset", "write", "Written HEVC", out, "--description", "Saved preset", "--preset", "H.265 MKV 1080p30", "--encoder", "x265_10bit", "--quality", "20"))
	liveEqual(t, got.Output, out)
	if got.Bytes < 500 {
		t.Fatalf("written preset file too small: %d", got.Bytes)
	}
	in, _, _ := r.sampleMKV(t)
	mkv := r.path("from-preset.mkv")
	r.encodeOK(t, in, mkv, "--preset-import-file", out, "--preset", "Written HEVC", "--encoder-preset", "ultrafast")
	scanned := r.scan(t, mkv, "--min-duration", "0")
	liveEqual(t, scanned.Titles[0].VideoCodec, "hevc")
}

func TestLiveEncoderPresets(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[struct {
		Encoder string   `json:"encoder"`
		Values  []string `json:"values"`
	}](t, r.handbrake(t, "encoder", "presets", "x265_10bit"))
	liveEqual(t, got.Encoder, "x265_10bit")
	if !slices.Contains(got.Values, "medium") {
		t.Fatalf("x265_10bit presets missing medium: %v", got.Values)
	}
}

func TestLiveEncoderTunes(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[struct {
		Encoder string   `json:"encoder"`
		Values  []string `json:"values"`
	}](t, r.handbrake(t, "encoder", "tunes", "x264"))
	liveEqual(t, got.Encoder, "x264")
	if slices.Contains(got.Values, "none") || !slices.Contains(got.Values, "film") {
		t.Fatalf("unexpected x264 tunes: %v", got.Values)
	}
}

func TestLiveEncoderProfiles(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[struct {
		Encoder string   `json:"encoder"`
		Values  []string `json:"values"`
	}](t, r.handbrake(t, "encoder", "profiles", "x265_10bit"))
	liveEqual(t, got.Encoder, "x265_10bit")
	if !slices.Contains(got.Values, "main10") {
		t.Fatalf("x265_10bit profiles missing main10: %v", got.Values)
	}
}

func TestLiveEncoderLevels(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[struct {
		Encoder string   `json:"encoder"`
		Values  []string `json:"values"`
	}](t, r.handbrake(t, "encoder", "levels", "x264"))
	liveEqual(t, got.Encoder, "x264")
	if !slices.Contains(got.Values, "4.1") {
		t.Fatalf("x264 levels missing 4.1: %v", got.Values)
	}
}

func TestLiveQueueRun(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out1 := r.path("queued-1.mkv")
	out2 := r.path("queued-2.mkv")
	queue := liveWrite(t, r.path("queue.json"), `[`+queueJobJSON(in, out1, "ultrafast")+`,`+queueJobJSON(in, out2, "ultrafast")+`]`)
	got := liveDecode[struct {
		QueueFile string   `json:"queue_file"`
		Outputs   []string `json:"outputs"`
	}](t, r.handbrake(t, "queue", "run", queue))
	liveEqual(t, got.QueueFile, queue)
	liveEqual(t, len(got.Outputs), 2)
	liveEqual(t, got.Outputs[0], out1)
	liveEqual(t, got.Outputs[1], out2)
	for _, out := range got.Outputs {
		scanned := r.scan(t, out, "--min-duration", "0")
		liveEqual(t, scanned.Titles[0].VideoCodec, "h264")
		liveEqual(t, scanned.Titles[0].DurationSeconds, 2)
	}
}

func TestLiveQueuePartialFailureCleansUp(t *testing.T) {
	r := newLiveRun(t)
	in, _, _ := r.sampleMKV(t)
	out1 := r.path("partial-1.mkv")
	out2 := r.path("partial-2.mkv")
	queue := liveWrite(t, r.path("partial-queue.json"), `[`+queueJobJSON(in, out1, "ultrafast")+`,`+queueJobJSON(in, out2, "bogus_preset")+`]`)
	r.fail(t, "HANDBRAKE_ENCODE_FAILED", 1, "queue", "run", queue)
	for _, out := range []string{out1, out2} {
		if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("partial queue left output %s (err=%v)", out, err)
		}
	}
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if _, staged := strings.CutPrefix(entry.Name(), ".ncly-handbrake-"); staged {
			t.Fatalf("staged temp file left behind: %s", entry.Name())
		}
	}
}

func queueJobJSON(in, out, preset string) string {
	return `{"Job":{"Audio":{"AudioList":[{"Bitrate":128,"Encoder":"av_aac","Mixdown":"mono","Track":0}],"CopyMask":["copy:aac"],"FallbackEncoder":"av_aac"},"Destination":{"ChapterMarkers":true,"File":"` + out + `","Mux":"mkv","Options":{"IpodAtom":false,"Optimize":false}},"Filters":{"FilterList":[{"ID":11,"Settings":{"mode":0}}]},"PAR":{"Den":1,"Num":1},"SequenceID":0,"Source":{"Path":"` + in + `","Range":{"End":2,"Start":1,"Type":"chapter"},"Title":1},"Subtitle":{"Search":{"Burn":false,"Default":false,"Enable":false,"Forced":false},"SubtitleList":[]},"Video":{"Encoder":"x264","Level":"auto","MultiPass":false,"Preset":"` + preset + `","Profile":"auto","Quality":28.0,"Turbo":false}}}`
}
