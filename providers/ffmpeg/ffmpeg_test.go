package ffmpeg

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

type testFiles struct {
	input, extra, out string
}

type writeCase struct {
	path  string
	args  []string
	flags map[string]string
	lists map[string][]string
}

func writes(f testFiles) []writeCase {
	return []writeCase{
		{path: "convert", args: []string{f.input, f.out}},
		{path: "remux", args: []string{f.input, f.out}},
		{path: "trim", args: []string{f.input, f.out}},
		{path: "concat", args: []string{f.out}, lists: map[string][]string{"input": {f.input}}},
		{path: "mux", args: []string{f.out}, lists: map[string][]string{"input": {f.input}}},
		{path: "filter", args: []string{f.out}, flags: fieldsOf("graph", "[0:v]null[v]"), lists: map[string][]string{"input": {f.input}}},
		{path: "audio extract", args: []string{f.input, f.out}},
		{path: "audio convert", args: []string{f.input, f.out}},
		{path: "audio strip", args: []string{f.input, f.out}},
		{path: "video gif", args: []string{f.input, f.out}},
		{path: "video frames", args: []string{f.input, f.out}},
		{path: "video from-images", args: []string{filepath.Join(filepath.Dir(f.input), "frame-%03d.png"), f.out}},
		{path: "video scale", args: []string{f.input, f.out}},
		{path: "video two-pass", args: []string{f.input, f.out}, flags: fieldsOf("video-bitrate", "200k")},
		{path: "subtitle add", args: []string{f.input, f.out}, flags: fieldsOf("subtitle", f.extra)},
		{path: "subtitle extract", args: []string{f.input, f.out}},
		{path: "subtitle strip", args: []string{f.input, f.out}},
		{path: "metadata set", args: []string{f.input, f.out}},
		{path: "attachment add", args: []string{f.input, f.out}, flags: fieldsOf("file", f.extra)},
		{path: "attachment extract", args: []string{f.input, f.out}},
		{path: "generate", args: []string{f.out}, flags: fieldsOf("video-source", "testsrc=duration=1")},
		{path: "capture", args: []string{f.out}, flags: map[string]string{"input-format": "alsa", "source": "default", "duration": "0.1"}},
		{path: "sdp", args: []string{f.input, f.out}},
	}
}

func applyWriteCase(call *provider.Call, tc writeCase) {
	maps.Copy(call.Flags, tc.flags)
	maps.Copy(call.Lists, tc.lists)
}

func TestWriteDryRuns(t *testing.T) {
	f := localFiles(t)
	sample := []string{"extra.srt", "input.mp4"}
	for _, tc := range writes(f) {
		t.Run(tc.path, func(t *testing.T) {
			call := testCall(t, tc.path, tc.args...)
			applyWriteCase(&call, tc)
			call.Flags["dry-run"] = "true"
			assertPlan(t, runTestCall(t, call), f.out)
			entries, err := os.ReadDir(filepath.Dir(f.out))
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, entry := range entries {
				names = append(names, entry.Name())
			}
			if !slices.Equal(names, sample) {
				t.Fatalf("dry run left files %v, want %v", names, sample)
			}
			assertUnchanged(t, f.input)
		})
	}
}

func TestEveryExistingOutputRequiresConfirmation(t *testing.T) {
	f := localFiles(t)
	writeSample(t, f.out)
	for _, tc := range writes(f) {
		t.Run(tc.path, func(t *testing.T) {
			call := testCall(t, tc.path, tc.args...)
			applyWriteCase(&call, tc)
			assertCore(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
			assertUnchanged(t, f.out)
		})
	}
}

func TestDestructiveOptionsRequireConfirmation(t *testing.T) {
	f := localFiles(t)
	for _, tc := range []struct {
		name  string
		path  string
		flags map[string]string
	}{
		{"audio strip", "audio strip", nil},
		{"subtitle strip", "subtitle strip", nil},
		{"remux strip video", "remux", fieldsOf("strip-video", "true")},
		{"remux strip audio", "remux", fieldsOf("strip-audio", "true")},
		{"remux strip subtitles", "remux", fieldsOf("strip-subtitles", "true")},
		{"remux strip data", "remux", fieldsOf("strip-data", "true")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call := testCall(t, tc.path, f.input, f.out)
			maps.Copy(call.Flags, tc.flags)
			assertCore(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
			call.Flags["dry-run"] = "true"
			plan := assertPlan(t, runTestCall(t, call), f.out)
			if plan["confirmation_required"] != true {
				t.Fatalf("expected confirmation_required=true, got %#v", plan)
			}
			call.Flags["force"] = "true"
			forced := assertPlan(t, runTestCall(t, call), f.out)
			if forced["confirmation_required"] != false {
				t.Fatalf("expected confirmation_required=false with --force, got %#v", forced)
			}
		})
	}
}

func TestInteractiveDecline(t *testing.T) {
	f := localFiles(t)
	call := testCall(t, "audio strip", f.input, f.out)
	call.Mode, call.JSON = contract.Interactive, false
	call.Stdin = bytes.NewBufferString("n\n")
	var prompt bytes.Buffer
	call.Stdout = &prompt
	assertCore(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
	if prompt.Len() == 0 {
		t.Fatal("expected confirmation prompt")
	}
	if _, err := os.Lstat(f.out); !os.IsNotExist(err) {
		t.Fatalf("declined operation touched output: %v", err)
	}
}

func TestDryRunValidatesOptions(t *testing.T) {
	f := localFiles(t)
	for _, tc := range []writeCase{
		{path: "convert", args: []string{f.input, f.out}, flags: fieldsOf("target", "invalid")},
		{path: "convert", args: []string{f.input, f.out}, flags: fieldsOf("vstats-version", "9")},
		{path: "convert", args: []string{f.input, f.out}, flags: fieldsOf("copy-tb", "5")},
		{path: "video scale", args: []string{f.input, f.out}, flags: fieldsOf("fps-mode", "bad")},
		{path: "video gif", args: []string{f.input, f.out}, flags: fieldsOf("fps", "0")},
		{path: "video frames", args: []string{f.input, f.out}, flags: fieldsOf("frames", "0")},
		{path: "generate", args: []string{f.out}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			call := testCall(t, tc.path, tc.args...)
			applyWriteCase(&call, tc)
			call.Flags["dry-run"] = "true"
			assertCore(t, runTestCall(t, call), contract.UsageInvalid, 2)
		})
	}
}

func TestTwoPassExistingLogsRequireConfirmation(t *testing.T) {
	f := localFiles(t)
	for _, tc := range []struct {
		name, codec, suffix string
	}{
		{"x264-log", "libx264", "-0.log"},
		{"x264-mbtree", "libx264", "-0.log.mbtree"},
		{"x265-cutree", "libx265", "-0.log.cutree"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefix := filepath.Join(t.TempDir(), "passlog")
			existing := prefix + tc.suffix
			writeSample(t, existing)
			call := testCall(t, "video two-pass", f.input, f.out)
			call.Flags["video-codec"] = tc.codec
			call.Flags["video-bitrate"] = "200k"
			call.Flags["pass-log-file"] = prefix
			assertCore(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
			assertUnchanged(t, existing)

			call.Flags["dry-run"] = "true"
			plan := assertPlan(t, runTestCall(t, call), f.out)
			if plan["confirmation_required"] != true {
				t.Fatalf("expected confirmation_required=true, got %#v", plan)
			}
		})
	}
}

func TestInspectAndBenchmarkRejectQuietLogLevels(t *testing.T) {
	f := localFiles(t)
	for _, lvl := range []string{"quiet", "panic", "fatal"} {
		ccall := testCall(t, "convert", f.input, f.out)
		ccall.Flags["log-level"] = lvl
		assertCore(t, runTestCall(t, ccall), contract.UsageInvalid, 2)
	}
	for _, lvl := range []string{"error", "warning"} {
		call := testCall(t, "inspect", f.input)
		call.Flags["log-level"] = lvl
		assertCore(t, runTestCall(t, call), contract.UsageInvalid, 2)

		vcall := testCall(t, "verify", f.input)
		vcall.Flags["benchmark"] = "true"
		vcall.Flags["log-level"] = lvl
		assertCore(t, runTestCall(t, vcall), contract.UsageInvalid, 2)
	}
}

func TestAttachmentExtractAllDryRunAndConfirmation(t *testing.T) {
	f := localFiles(t)
	outDir := t.TempDir()
	call := testCall(t, "attachment extract-all", f.input, outDir)
	call.Flags["dry-run"] = "true"
	plan := assertPlan(t, runTestCall(t, call), outDir)
	if plan["confirmation_required"] != false {
		t.Fatalf("expected empty dir confirmation_required=false, got %#v", plan)
	}

	seeded := filepath.Join(outDir, "existing.txt")
	writeSample(t, seeded)
	delete(call.Flags, "dry-run")
	assertCore(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
	assertUnchanged(t, seeded)
}
