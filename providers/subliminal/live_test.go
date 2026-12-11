package subliminal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/subliminal/client"
)

func TestLiveCacheClear(t *testing.T) {
	r := newLiveRun(t)
	dbm := filepath.Join(r.cacheDir, "subliminal.dbm")
	if err := os.WriteFile(dbm, []byte("seeded-dbm-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Dry run reports pending_checks and leaves cache intact.
	dryRaw := r.ok(t, "cache", "clear", "--cache-dir", r.cacheDir, "--dry-run")
	assertManifestSchema(t, "subliminal cache clear", true, dryRaw)
	dry := liveDecode[struct {
		DryRun               bool              `json:"dry_run"`
		ExistingFiles        []string          `json:"existing_files"`
		ConfirmationRequired bool              `json:"confirmation_required"`
		PendingChecks        []json.RawMessage `json:"pending_checks"`
	}](t, dryRaw)
	if !dry.DryRun || len(dry.ExistingFiles) != 1 || !dry.ConfirmationRequired || len(dry.PendingChecks) == 0 {
		t.Fatalf("unexpected cache clear dry-run: %+v", dry)
	}
	if _, err := os.Stat(dbm); err != nil {
		t.Fatalf("dry-run should not remove cache file: %v", err)
	}

	// Missing --force in non-interactive mode fails with CONFIRMATION_REQUIRED (exit 2).
	r.fail(t, false, "CONFIRMATION_REQUIRED", 2, "cache", "clear", "--cache-dir", r.cacheDir)

	// Real clear with --force removes subliminal.dbm (compensating for subliminal 2.8.0 bug).
	clearedRaw := r.ok(t, "cache", "clear", "--cache-dir", r.cacheDir, "--force")
	assertManifestSchema(t, "subliminal cache clear", false, clearedRaw)
	cleared := liveDecode[struct {
		Cleared      bool     `json:"cleared"`
		RemovedCount int      `json:"removed_count"`
		RemovedFiles []string `json:"removed_files"`
	}](t, clearedRaw)
	if !cleared.Cleared || cleared.RemovedCount != 1 || len(cleared.RemovedFiles) != 1 {
		t.Fatalf("unexpected cache clear result: %+v", cleared)
	}
	if _, err := os.Stat(dbm); !os.IsNotExist(err) {
		t.Fatalf("expected subliminal.dbm deleted on disk, stat err=%v", err)
	}

	// Repeat changes nothing.
	repeat := liveDecode[struct {
		Cleared      bool `json:"cleared"`
		RemovedCount int  `json:"removed_count"`
	}](t, r.ok(t, "cache", "clear", "--cache-dir", r.cacheDir, "--force"))
	if repeat.Cleared || repeat.RemovedCount != 0 {
		t.Fatalf("expected repeat cache clear to change nothing: %+v", repeat)
	}

	// Config warning and invalid config failure paths.
	unusedCfg := filepath.Join(r.dir, "unused.toml")
	if err := os.WriteFile(unusedCfg, []byte("[provider.podnapisi]\nbogus = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	warnEnv := liveDecode[liveEnvelope](t, r.ok(t, "cache", "clear", "--cache-dir", r.cacheDir, "--config", unusedCfg, "--force"))
	if len(warnEnv.Warnings) != 1 || warnEnv.Warnings[0].Code != client.WarnConfigWarning {
		t.Fatalf("expected SUBLIMINAL_CONFIG_WARNING, got %+v", warnEnv.Warnings)
	}
	badCfg := filepath.Join(r.dir, "bad.toml")
	if err := os.WriteFile(badCfg, []byte("[[[broken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.fail(t, false, client.CodeConfigInvalid, 2, "cache", "clear", "--cache-dir", r.cacheDir, "--config", badCfg, "--force")

	// Clean PATH reports PREREQ_MISSING (exit 78).
	r.fail(t, true, "PREREQ_MISSING", 78, "cache", "clear", "--cache-dir", r.cacheDir, "--force")
}

func TestLiveDownload(t *testing.T) {
	r := newLiveRun(t)
	vidDir := filepath.Join(r.dir, "videos")
	outDir := filepath.Join(r.dir, "subs")
	if err := os.MkdirAll(vidDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(vidDir, "The.Big.Bang.Theory.S01E01.720p.HDTV.x264.mkv")
	if err := os.WriteFile(video, []byte("dummy-video-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Dry run leaves output directory empty and reports pending_checks.
	dryRaw := r.ok(t, "download", "-l", "en", "-p", "gestdown", "-R", "ALL", "-d", outDir, "--cache-dir", r.cacheDir, "--dry-run", video)
	assertManifestSchema(t, "subliminal download", true, dryRaw)
	dry := liveDecode[struct {
		DryRun        bool              `json:"dry_run"`
		PendingChecks []json.RawMessage `json:"pending_checks"`
	}](t, dryRaw)
	if !dry.DryRun || len(dry.PendingChecks) == 0 {
		t.Fatalf("unexpected download dry-run: %+v", dry)
	}
	if entries, err := os.ReadDir(outDir); err != nil || len(entries) != 0 {
		t.Fatalf("dry-run modified outDir: entries=%v err=%v", entries, err)
	}

	// Real live download from anonymous open provider gestdown.
	gotRaw := r.ok(t, "download", "-l", "en", "-p", "gestdown", "-R", "ALL", "-d", outDir, "--cache-dir", r.cacheDir, video)
	assertManifestSchema(t, "subliminal download", false, gotRaw)
	got := liveDecode[struct {
		Downloaded int `json:"downloaded"`
		Results    []struct {
			OK         bool                   `json:"ok"`
			SavedFiles []string               `json:"saved_files"`
			Subtitles  []client.SubtitleMatch `json:"subtitles"`
		} `json:"results"`
	}](t, gotRaw)
	if got.Downloaded != 1 || len(got.Results) != 1 || !got.Results[0].OK || len(got.Results[0].SavedFiles) != 1 {
		t.Fatalf("unexpected live download result: %+v", got)
	}
	savedPath := got.Results[0].SavedFiles[0]
	if info, err := os.Stat(savedPath); err != nil || info.Size() == 0 {
		t.Fatalf("saved subtitle missing or empty at %q: err=%v", savedPath, err)
	}

	// Repeat without --force skips existing subtitle cleanly (idempotent).
	repeatRaw := r.ok(t, "download", "-l", "en", "-p", "gestdown", "-R", "ALL", "-d", outDir, "--cache-dir", r.cacheDir, video)
	assertManifestSchema(t, "subliminal download", false, repeatRaw)
	repeat := liveDecode[struct {
		Ignored    int `json:"ignored"`
		Downloaded int `json:"downloaded"`
	}](t, repeatRaw)
	if repeat.Ignored != 1 || repeat.Downloaded != 0 {
		t.Fatalf("expected repeat download to skip existing subtitle: %+v", repeat)
	}

	// Overwrite with --force-external-subtitles without --force requires confirmation (exit 2).
	r.fail(t, false, "CONFIRMATION_REQUIRED", 2, "download", "-l", "en", "-p", "gestdown", "-R", "ALL", "--force-external-subtitles", "-d", outDir, "--cache-dir", r.cacheDir, video)

	// Failure paths: invalid language, invalid encoding, missing directory, invalid config.
	r.fail(t, false, client.CodeInvalidLanguage, 2, "download", "-l", "zz", "-p", "gestdown", "-R", "ALL", "-d", outDir, "--cache-dir", r.cacheDir, video)
	beforeSub, err := os.ReadFile(savedPath)
	if err != nil {
		t.Fatal(err)
	}
	r.fail(t, false, client.CodeInvalidEncoding, 2, "download", "-l", "en", "-p", "gestdown", "-R", "ALL", "--force", "-e", "not-a-real-encoding", "-d", outDir, "--cache-dir", r.cacheDir, video)
	if afterSub, err := os.ReadFile(savedPath); err != nil || string(afterSub) != string(beforeSub) {
		t.Fatalf("invalid encoding modified existing subtitle: len before=%d after=%d err=%v", len(beforeSub), len(afterSub), err)
	}
	r.fail(t, false, client.CodeDirectoryNotFound, 2, "download", "-l", "en", "-p", "gestdown", "-R", "ALL", "-d", filepath.Join(r.dir, "nope"), "--cache-dir", r.cacheDir, video)
	badKeyCfg := filepath.Join(r.dir, "badkey.toml")
	if err := os.WriteFile(badKeyCfg, []byte("[download]\nbogus_key = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.fail(t, false, client.CodeConfigInvalid, 2, "download", "--config", badKeyCfg, "-l", "en", "-p", "gestdown", "-R", "ALL", "-d", outDir, "--cache-dir", r.cacheDir, video)

	// Deterministic provider failure (exit-lies absorbed) and partial provider warning.
	partialCfg := filepath.Join(r.dir, "partial.toml")
	if err := os.WriteFile(partialCfg, []byte("[provider.opensubtitles]\nusername = \"onlyuser\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.fail(t, false, client.CodeProviderFailed, 1, "download", "--config", partialCfg, "-l", "en", "-p", "opensubtitles", "-R", "ALL", "--force", "-d", outDir, "--cache-dir", r.cacheDir, video)

	warnOut := liveDecode[liveEnvelope](t, r.ok(t, "download", "--config", partialCfg, "-l", "en", "-p", "opensubtitles", "-p", "gestdown", "-R", "ALL", "--force", "-d", outDir, "--cache-dir", r.cacheDir, video))
	if len(warnOut.Warnings) != 1 || warnOut.Warnings[0].Code != client.WarnProviderWarning {
		t.Fatalf("expected SUBLIMINAL_PROVIDER_WARNING, got %+v", warnOut.Warnings)
	}

	// Partial-batch failure: one good video + one non-video path asserts per-item ok and exit 1.
	badFile := filepath.Join(vidDir, "notes.txt")
	if err := os.WriteFile(badFile, []byte("not a video"), 0o600); err != nil {
		t.Fatal(err)
	}
	batchErr := r.fail(t, false, "RUNTIME", 1, "download", "-l", "en", "-p", "gestdown", "-R", "ALL", "--force", "-d", outDir, "--cache-dir", r.cacheDir, video, badFile)
	batch := liveDecode[struct {
		Results []struct {
			OK     bool          `json:"ok"`
			Errors []liveProblem `json:"errors"`
		} `json:"results"`
	}](t, batchErr)
	if len(batch.Results) != 2 || !batch.Results[0].OK || batch.Results[1].OK || len(batch.Results[1].Errors) != 1 || batch.Results[1].Errors[0].Code != client.CodeVideoError {
		t.Fatalf("unexpected partial-batch results: %+v", batch.Results)
	}

	// Clean PATH fails with PREREQ_MISSING (exit 78).
	r.fail(t, true, "PREREQ_MISSING", 78, "download", "-l", "en", "-p", "gestdown", "-d", outDir, "--cache-dir", r.cacheDir, video)
}
