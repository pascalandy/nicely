package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func installStubSubliminal(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	script := filepath.Join(bin, "subliminal")
	content := "#!/bin/sh\n" + body + "\n"
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func isolateConfig(t *testing.T) {
	t.Helper()
	t.Setenv("SUBLIMINAL_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
}

func TestParseDownloadOutputValidAndDrifted(t *testing.T) {
	raw := []byte("Collecting videos\n" +
		"'Ignored.S01E01.mkv' ignored - existing subtitles: en - age: 0 day\n" +
		"/tmp/bad.txt errored\n" +
		"1 video collected / 1 video ignored / 1 error\n" +
		"Downloading subtitles\n" +
		"These providers had an error and found no subtitles: opensubtitles.\n" +
		"1 subtitle downloaded for Show.S01E01.mkv\n" +
		"  - [ 94.6] English subtitle from gestdown (match on series, season, episode)\n")
	parsed, err := ParseDownloadOutput(raw)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if parsed.Collected != 1 || parsed.Ignored != 1 || parsed.Errors != 1 {
		t.Fatalf("counts got %d/%d/%d, want 1/1/1", parsed.Collected, parsed.Ignored, parsed.Errors)
	}
	if len(parsed.ErroredPaths) != 1 || parsed.ErroredPaths[0] != "/tmp/bad.txt" {
		t.Fatalf("errored paths: %v", parsed.ErroredPaths)
	}
	if len(parsed.FailedProviders) != 1 || parsed.FailedProviders[0] != "opensubtitles" {
		t.Fatalf("failed providers: %v", parsed.FailedProviders)
	}
	if len(parsed.Downloads) != 1 || parsed.Downloads[0].Count != 1 || len(parsed.Downloads[0].Subtitles) != 1 {
		t.Fatalf("downloads: %+v", parsed.Downloads)
	}
	if parsed.Downloads[0].Subtitles[0].Provider != "gestdown" || parsed.Downloads[0].Subtitles[0].Score != 94.6 {
		t.Fatalf("subtitle match: %+v", parsed.Downloads[0].Subtitles[0])
	}

	if _, err := ParseDownloadOutput([]byte("totally unexpected banner\n")); err == nil {
		t.Fatal("expected drifted output to fail")
	} else {
		var rt *RuntimeError
		if !errors.As(err, &rt) {
			t.Fatalf("want RuntimeError on drift, got %T: %v", err, err)
		}
	}
	if _, err := ParseDownloadOutput([]byte("Collecting videos\n")); err == nil {
		t.Fatal("expected missing summary to fail")
	}
}

func TestParseMultiVideoProviderErrors(t *testing.T) {
	line := "These providers had an error and were skipped for the rest of the download: podnapisi. " +
		"These providers had an error on some videos: addic7ed, tvsubtitles. Some subtitles can be missing."
	failed, discarded, ok := parseProviderErrorsLine(line)
	if !ok || len(discarded) != 1 || discarded[0] != "podnapisi" || len(failed) != 3 {
		t.Fatalf("got failed=%v discarded=%v ok=%v", failed, discarded, ok)
	}
}

func TestMapExitPatternsAndFallback(t *testing.T) {
	cases := []struct {
		name     string
		exit     int
		stderr   string
		wantCode string
	}{
		{"invalid-lang", 1, "ValueError: 'zz' is not a valid language\n", CodeInvalidLanguage},
		{"invalid-lang-click", 2, "Error: Invalid value for '-l' / '--language': zz is not a valid language\n", CodeInvalidLanguage},
		{"invalid-enc", 1, "LookupError: unknown encoding: bogus\n", CodeInvalidEncoding},
		{"missing-dir", 1, "FileNotFoundError: [Errno 2] No such file or directory: '/x'\n", CodeDirectoryNotFound},
		{"config-key", 2, "Error: Invalid value for '-c' / '--config': Invalid configuration file, the following keys are not supported: ['x']\n", CodeConfigInvalid},
		{"cache-dir", 2, "Error: Invalid value for '--cache-dir': Directory '/ro' is not writable.\n", "USAGE_INVALID"},
		{"age", 2, "Error: Invalid value for '-a' / '--age': 99z is not a valid age\n", "USAGE_INVALID"},
		{"min-score", 2, "Error: Invalid value for '-m' / '--min-score': 101 is not in the range 0<=x<=100.\n", "USAGE_INVALID"},
		{"max-workers", 2, "Error: Invalid value for '-w' / '--max-workers': 0 is not in the range 1<=x<=50.\n", "USAGE_INVALID"},
		{"provider", 2, "Error: Invalid value for '-p' / '--provider': 'x' is not one of ...\n", "USAGE_INVALID"},
		{"refiner", 2, "Error: Invalid value for '-r' / '--refiner': 'x' is not one of ...\n", "USAGE_INVALID"},
		{"name", 2, "Error: Invalid value for --name: Unsupported flag(s)\n", "USAGE_INVALID"},
		{"missing-opt", 2, "Error: Missing option '-l' / '--language'.\n", "USAGE_INVALID"},
		// Tool exit 75 must map to RUNTIME, never pass through.
		{"unknown-exit", 75, "weird failure\n", "RUNTIME"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := mapExit(rawResult{exit: tc.exit, stderr: []byte(tc.stderr)})
			if err == nil {
				t.Fatal("expected error")
			}
			var coded interface{ Code() string }
			if !errors.As(err, &coded) || coded.Code() != tc.wantCode {
				t.Fatalf("got %T (%v), want code %s", err, err, tc.wantCode)
			}
		})
	}
	warnings, err := mapExit(rawResult{exit: 0, stderr: []byte("Warning: Unused entries in the configuration file: ['provider.podnapisi.x']\n")})
	if err != nil || len(warnings) != 1 {
		t.Fatalf("want 1 config warning and nil error, got warnings=%v err=%v", warnings, err)
	}
}

func TestStubClearCacheAbsorbsExitLies(t *testing.T) {
	isolateConfig(t)
	cacheDir := t.TempDir()
	dbm := filepath.Join(cacheDir, "subliminal.dbm")
	if err := os.WriteFile(dbm, []byte("cached-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Stub simulates subliminal 2.8.0 printing success while leaving subliminal.dbm behind.
	installStubSubliminal(t, `printf "Subliminal's cache cleared.\n"`)
	c := NewDirect()
	res, err := c.ClearCache(t.Context(), CacheClearRequest{CacheDir: cacheDir})
	if err != nil {
		t.Fatalf("ClearCache failed: %v", err)
	}
	if !res.Cleared || res.RemovedCount != 1 {
		t.Fatalf("unexpected ClearCache result: %+v", res)
	}
	if _, err := os.Stat(dbm); !os.IsNotExist(err) {
		t.Fatalf("expected subliminal.dbm removed, stat err=%v", err)
	}
	// Repeat is idempotent and changes nothing.
	res2, err := c.ClearCache(t.Context(), CacheClearRequest{CacheDir: cacheDir})
	if err != nil || res2.Cleared || res2.RemovedCount != 0 {
		t.Fatalf("repeat ClearCache got %+v err=%v", res2, err)
	}
}

func TestStubClearCacheDriftAndDirFailure(t *testing.T) {
	isolateConfig(t)
	cacheDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(cacheDir, "subliminal.dbm"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	installStubSubliminal(t, `printf "unexpected line\n"`)
	if _, err := NewDirect().ClearCache(t.Context(), CacheClearRequest{CacheDir: cacheDir}); err == nil {
		t.Fatal("expected drift error")
	}

	badDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(badDir, "subliminal.dbm"), 0o755); err != nil {
		t.Fatal(err)
	}
	installStubSubliminal(t, `printf "Subliminal's cache cleared.\n"`)
	_, err := NewDirect().ClearCache(t.Context(), CacheClearRequest{CacheDir: badDir})
	var rt *RuntimeError
	if !errors.As(err, &rt) {
		t.Fatalf("expected RuntimeError on non-regular cache entry, got %v", err)
	}
}

func TestStubDownloadSuccessPartialAndExitLies(t *testing.T) {
	isolateConfig(t)
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(dir, "Show.S01E01.mkv")
	bad := filepath.Join(dir, "bad.txt")
	if err := os.WriteFile(video, []byte("vid"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("txt"), 0o600); err != nil {
		t.Fatal(err)
	}
	subPath := filepath.Join(outDir, "Show.S01E01.en.srt")

	// Partial batch: one video saved, one path errored, tool exits 0.
	installStubSubliminal(t, `printf "1\n00:00:01,000 --> 00:00:02,000\nHi\n" > "`+subPath+`"
printf "Collecting videos\n`+bad+` errored\n1 video collected / 0 video ignored / 1 error\nDownloading subtitles\n1 subtitle downloaded for Show.S01E01.mkv\n  - [ 94.6] English subtitle from gestdown (match on series, season, episode)\n"`)
	res, err := NewDirect().Download(t.Context(), DownloadRequest{
		Paths:     []string{video, bad},
		Languages: []string{"en"},
		Directory: outDir,
		CacheDir:  filepath.Join(dir, "cache"),
	})
	if err != nil {
		t.Fatalf("Download partial-batch failed: %v", err)
	}
	if len(res.Items) != 2 || res.Items[0].Error != nil || len(res.Items[0].SavedFiles) != 1 || res.Items[1].Error == nil {
		t.Fatalf("unexpected partial-batch items: %+v", res.Items)
	}
	var ve *VideoError
	if !errors.As(res.Items[1].Error, &ve) {
		t.Fatalf("want VideoError on item 1, got %T", res.Items[1].Error)
	}

	// Exit-lies: stub claims download but writes no file.
	_ = os.Remove(subPath)
	installStubSubliminal(t, `printf "Collecting videos\n1 video collected / 0 video ignored / 0 error\nDownloading subtitles\n1 subtitle downloaded for Show.S01E01.mkv\n  - [ 94.6] English subtitle from gestdown (match on series)\n"`)
	_, err = NewDirect().Download(t.Context(), DownloadRequest{
		Paths:     []string{video},
		Languages: []string{"en"},
		Directory: outDir,
		CacheDir:  filepath.Join(dir, "cache"),
	})
	var rt *RuntimeError
	if !errors.As(err, &rt) {
		t.Fatalf("expected RuntimeError when claimed file missing, got %v", err)
	}

	// Exit-lies: all providers failed with exit 0.
	installStubSubliminal(t, `printf "Collecting videos\n1 video collected / 0 video ignored / 0 error\nDownloading subtitles\nThese providers had an error and found no subtitles: opensubtitles.\n0 subtitle downloaded for Show.S01E01.mkv\n"`)
	_, err = NewDirect().Download(t.Context(), DownloadRequest{
		Paths:     []string{video},
		Languages: []string{"en"},
		Directory: outDir,
		CacheDir:  filepath.Join(dir, "cache"),
	})
	var pf *ProviderFailedError
	if !errors.As(err, &pf) || len(pf.Providers) != 1 || pf.Providers[0] != "opensubtitles" {
		t.Fatalf("expected ProviderFailedError, got %v", err)
	}
}
