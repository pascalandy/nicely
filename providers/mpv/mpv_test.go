package mpv

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

type writeFixtures struct {
	dir, input, out, framesDir string
}

func setupStubMPV(t *testing.T) writeFixtures {
	t.Helper()
	bin := t.TempDir()
	stub := "#!/bin/sh\necho 'mpv v0.42.0 Copyright (C) 2000-2026 mpv'\n"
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

func newCall(t *testing.T, sub string, args ...string) provider.Call {
	t.Helper()
	catalogs, err := fs.Sub(Provider.Locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	l, err := i18n.Load(i18n.Locales(), catalogs)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{
		Path:    "mpv " + sub,
		Args:    args,
		Flags:   map[string]string{},
		Lists:   map[string][]string{},
		Mode:    contract.NonInteractive,
		JSON:    true,
		Stdout:  io.Discard,
		Printer: l.Printer("en"),
	}
}

func runCall(t *testing.T, call provider.Call) contract.Outcome {
	t.Helper()
	h := Provider.Handlers[call.Path]
	if h == nil {
		t.Fatalf("missing handler for %q", call.Path)
	}
	return h(t.Context(), call)
}

func assertVerdict(t *testing.T, o contract.Outcome, wantCode contract.Code, wantExit int) {
	t.Helper()
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	got := m.Registry().Decide(o)
	if got.Lead != wantCode || int(got.Exit) != wantExit {
		t.Fatalf("verdict = %#v, want code %q exit %d; errors=%v", got, wantCode, wantExit, o.Errors)
	}
}

func TestWriteDryRunsChangeNothing(t *testing.T) {
	f := setupStubMPV(t)
	cases := []struct {
		path string
		out  string
	}{
		{"encode", f.out},
		{"frame extract", f.framesDir},
		{"audio extract", filepath.Join(f.dir, "out.wav")},
		{"stream dump", filepath.Join(f.dir, "dump.mp4")},
		{"stream record", filepath.Join(f.dir, "rec.mkv")},
		{"stats", filepath.Join(f.dir, "stats.txt")},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			call := newCall(t, tc.path, f.input, tc.out)
			call.Flags["dry-run"] = "true"
			o := runCall(t, call)
			assertVerdict(t, o, "", 0)
			plan, ok := o.Data.(fields)
			if !ok || plan["dry_run"] != true || plan["output"] != tc.out {
				t.Fatalf("unexpected dry-run plan: %#v", o.Data)
			}
			checks, ok := plan["pending_checks"].([]pendingCheck)
			if !ok || len(checks) == 0 || checks[0].ID != "mpv.execute" {
				t.Fatalf("unexpected pending_checks: %#v", plan["pending_checks"])
			}
			if _, err := os.Lstat(tc.out); !os.IsNotExist(err) {
				t.Fatalf("dry-run created output %s", tc.out)
			}
		})
	}
}

func TestExistingOutputsRequireConfirmation(t *testing.T) {
	f := setupStubMPV(t)
	if err := os.WriteFile(f.out, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"encode", "audio extract", "stream dump", "stream record", "stats"} {
		t.Run(path, func(t *testing.T) {
			call := newCall(t, path, f.input, f.out)
			assertVerdict(t, runCall(t, call), contract.ConfirmationRequired, 2)
			data, err := os.ReadFile(f.out)
			if err != nil || string(data) != "existing" {
				t.Fatalf("existing file altered: %q %v", data, err)
			}
		})
	}
}

func TestFrameConflictAndRemoveMetadataRequireConfirmation(t *testing.T) {
	f := setupStubMPV(t)
	if err := os.MkdirAll(f.framesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	existingFrame := filepath.Join(f.framesDir, "00000001.png")
	if err := os.WriteFile(existingFrame, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	call := newCall(t, "frame extract", f.input, f.framesDir)
	assertVerdict(t, runCall(t, call), contract.ConfirmationRequired, 2)

	metaCall := newCall(t, "encode", f.input, f.out)
	metaCall.Lists["remove-metadata"] = []string{"comment"}
	assertVerdict(t, runCall(t, metaCall), contract.ConfirmationRequired, 2)

	metaCall.Flags["dry-run"] = "true"
	plan := runCall(t, metaCall).Data.(fields)
	checks := plan["pending_checks"].([]pendingCheck)
	if plan["confirmation_required"] != true || !slices.ContainsFunc(checks, func(c pendingCheck) bool { return c.ID == "mpv.confirm" }) {
		t.Fatalf("dry run omitted pending confirmation: %#v", plan)
	}
	metaCall.Flags["force"] = "true"
	forced := runCall(t, metaCall).Data.(fields)
	if forced["confirmation_required"] != false {
		t.Fatalf("forced dry run still requested confirmation: %#v", forced)
	}
}

func TestWriteDryRunRequiresMPV(t *testing.T) {
	f := setupStubMPV(t)
	t.Setenv("PATH", t.TempDir())
	call := newCall(t, "encode", f.input, f.out)
	call.Flags["dry-run"] = "true"
	o := runCall(t, call)
	assertVerdict(t, o, contract.PrereqMissing, 78)
	if len(o.Errors) != 1 || o.Errors[0].Hint == "" {
		t.Fatalf("expected prerequisite hint, got %v", o.Errors)
	}
}

func TestDryRunRejectsMissingInputAndBadFlags(t *testing.T) {
	f := setupStubMPV(t)
	missingCall := newCall(t, "encode", filepath.Join(f.dir, "missing.mp4"), f.out)
	missingCall.Flags["dry-run"] = "true"
	assertVerdict(t, runCall(t, missingCall), "MPV_FILE_NOT_FOUND", 2)

	badSpeed := newCall(t, "encode", f.input, f.out)
	badSpeed.Flags["speed"] = "0"
	badSpeed.Flags["dry-run"] = "true"
	assertVerdict(t, runCall(t, badSpeed), contract.UsageInvalid, 2)

	badAppend := newCall(t, "audio extract", f.input, f.out)
	badAppend.Flags["append"] = "true"
	badAppend.Flags["dry-run"] = "true"
	assertVerdict(t, runCall(t, badAppend), contract.UsageInvalid, 2)

	bothInspect := newCall(t, "inspect", f.input)
	bothInspect.Flags["socket"] = "/tmp/s.sock"
	assertVerdict(t, runCall(t, bothInspect), contract.UsageInvalid, 2)

	// Dry-run validation parity on stream dump, stream record, stats, and play.
	badDump := newCall(t, "stream dump", f.input, filepath.Join(f.dir, "d.mp4"))
	badDump.Lists["http-header"] = []string{"NoColon"}
	badDump.Flags["dry-run"] = "true"
	assertVerdict(t, runCall(t, badDump), contract.UsageInvalid, 2)

	badRec := newCall(t, "stream record", f.input, filepath.Join(f.dir, "r.mkv"))
	badRec.Flags["start"] = "notatime"
	badRec.Flags["dry-run"] = "true"
	assertVerdict(t, runCall(t, badRec), contract.UsageInvalid, 2)

	badStats := newCall(t, "stats", f.input, filepath.Join(f.dir, "s.txt"))
	badStats.Flags["frames"] = "-5"
	badStats.Flags["dry-run"] = "true"
	assertVerdict(t, runCall(t, badStats), contract.UsageInvalid, 2)

	playDry := newCall(t, "play", f.input)
	playDry.Flags["headless"] = "true"
	playDry.Flags["ipc-server"] = filepath.Join(f.dir, "p.sock")
	playDry.Flags["dry-run"] = "true"
	assertVerdict(t, runCall(t, playDry), "", 0)

	regTarget := filepath.Join(f.dir, "existing.txt")
	if err := os.WriteFile(regTarget, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	badIPC := newCall(t, "play", f.input)
	badIPC.Flags["ipc-server"] = regTarget
	assertVerdict(t, runCall(t, badIPC), contract.UsageInvalid, 2)
}

func TestInteractiveDeclineChangesNothing(t *testing.T) {
	f := setupStubMPV(t)
	if err := os.WriteFile(f.out, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	call := newCall(t, "encode", f.input, f.out)
	call.Mode, call.JSON = contract.Interactive, false
	call.Stdin = bytes.NewBufferString("n\n")
	var out bytes.Buffer
	call.Stdout = &out
	assertVerdict(t, runCall(t, call), contract.ConfirmationRequired, 2)
	if out.Len() == 0 {
		t.Fatal("expected confirmation prompt on stdout")
	}
	data, err := os.ReadFile(f.out)
	if err != nil || string(data) != "keep" {
		t.Fatalf("declined write modified output: %q %v", data, err)
	}
}
