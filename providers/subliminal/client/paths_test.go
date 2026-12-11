package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveSymlinkChainDanglingAndParentAlias(t *testing.T) {
	root := t.TempDir()
	realSub := filepath.Join(root, "real", "sub")
	if err := os.MkdirAll(realSub, 0o755); err != nil {
		t.Fatal(err)
	}
	dirLink := filepath.Join(root, "link")
	if err := os.Symlink(realSub, dirLink); err != nil {
		t.Fatal(err)
	}
	// Dangling relative chain hopping through directory symlink with ..
	hop1 := filepath.Join(root, "hop1")
	hop2 := filepath.Join(root, "hop2")
	if err := os.Symlink("link/../sibling.srt", hop2); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("hop2", hop1); err != nil {
		t.Fatal(err)
	}
	resolved, exists, err := ResolveSymlinkChain(hop1)
	if err != nil {
		t.Fatalf("ResolveSymlinkChain failed: %v", err)
	}
	if exists {
		t.Fatal("expected dangling symlink to report exists=false")
	}
	wantParent, err := filepath.EvalSymlinks(filepath.Join(root, "real"))
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(wantParent, "sibling.srt")
	if resolved != want {
		t.Fatalf("resolved=%q, want %q", resolved, want)
	}

	// Symlink loop exceeds 40 hops.
	loopA := filepath.Join(root, "loopA")
	loopB := filepath.Join(root, "loopB")
	if err := os.Symlink("loopB", loopA); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("loopA", loopB); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ResolveSymlinkChain(loopA); err == nil {
		t.Fatal("expected symlink loop error")
	}
}

func TestSymlinkAliasAndProtectionGuards(t *testing.T) {
	isolateConfig(t)
	root := t.TempDir()
	realVideos := filepath.Join(root, "real", "videos")
	outDir := filepath.Join(root, "out")
	if err := os.MkdirAll(realVideos, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(realVideos, "Show.S01E01.mkv")
	if err := os.WriteFile(video, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	dirLink := filepath.Join(root, "vlink")
	if err := os.Symlink(realVideos, dirLink); err != nil {
		t.Fatal(err)
	}

	// Logfile aliasing input video via directory-symlink .. traversal must be rejected.
	aliasLog := dirLink + "/../videos/Show.S01E01.mkv"
	var logUsage *UsageError
	if err := ValidateLogfile(aliasLog, []string{video}); !errors.As(err, &logUsage) || logUsage.HintKey != "logfile_alias" {
		t.Fatalf("expected logfile_alias UsageError, got %v", err)
	}

	// Subtitle symlink pointing to the input video must be rejected.
	evilSub := filepath.Join(outDir, "Show.S01E01.en.srt")
	if err := os.Symlink(aliasLog, evilSub); err != nil {
		t.Fatal(err)
	}
	_, err := PrepareDownload(DownloadRequest{
		Paths:     []string{video},
		Languages: []string{"en"},
		Directory: outDir,
	})
	var usage *UsageError
	if !errors.As(err, &usage) || usage.HintKey != "symlink_alias" {
		t.Fatalf("expected symlink_alias UsageError, got %v", err)
	}

	// Replace with dangling subtitle symlink targeting a valid parent: flagged as conflict.
	_ = os.Remove(evilSub)
	if err := os.Symlink(dirLink+"/../fresh.srt", evilSub); err != nil {
		t.Fatal(err)
	}
	plan, err := PrepareDownload(DownloadRequest{
		Paths:     []string{video},
		Languages: []string{"en"},
		Directory: outDir,
	})
	if err != nil {
		t.Fatalf("expected dangling symlink with valid parent to plan, got %v", err)
	}
	if len(plan.Conflicts) != 1 {
		t.Fatalf("expected 1 conflict for dangling subtitle symlink, got %v", plan.Conflicts)
	}

	// Cache directory containing a symlinked subliminal.dbm must be rejected.
	cacheDir := filepath.Join(root, "cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(video, filepath.Join(cacheDir, "subliminal.dbm")); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateCacheDir(cacheDir); err == nil {
		t.Fatal("expected symlinked subliminal.dbm to be rejected")
	}
}

func TestValidatorsAndConfigCheck(t *testing.T) {
	if err := ValidateLanguages([]string{"en", "pt-BR", "sr-Latn", "eng"}); err != nil {
		t.Fatalf("valid languages rejected: %v", err)
	}
	var badLang *InvalidLanguageError
	if err := ValidateLanguages([]string{"notalang"}); !errors.As(err, &badLang) {
		t.Fatalf("expected InvalidLanguageError, got %v", err)
	}
	if err := ValidateAge("1w2d4h"); err != nil {
		t.Fatalf("valid age rejected: %v", err)
	}
	if err := ValidateAge("2d1w"); err == nil {
		t.Fatal("expected out-of-order age rejected")
	}
	if err := ValidateCategories("hi,n,fo"); err != nil {
		t.Fatalf("valid categories rejected: %v", err)
	}
	if err := ValidateCategories("hi,hi"); err == nil {
		t.Fatal("expected duplicate categories rejected")
	}
	if err := ValidateNames([]string{"s/foo/bar/gi", "s#a#b#"}); err != nil {
		t.Fatalf("valid sed names rejected: %v", err)
	}
	if err := ValidateNames([]string{"Movie A", "Movie B"}); err == nil {
		t.Fatal("expected mixed static names rejected")
	}
	if err := ValidateNames([]string{"s/a/b/z"}); err == nil {
		t.Fatal("expected bad sed flag rejected")
	}

	dir := t.TempDir()
	badToml := filepath.Join(dir, "bad.toml")
	if err := os.WriteFile(badToml, []byte("[[[broken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var cfgErr *ConfigInvalidError
	if err := ValidateConfigFile(badToml); !errors.As(err, &cfgErr) {
		t.Fatalf("expected ConfigInvalidError on malformed TOML, got %v", err)
	}
	badKey := filepath.Join(dir, "badkey.toml")
	if err := os.WriteFile(badKey, []byte("[download]\nbogus_key = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateConfigFile(badKey); !errors.As(err, &cfgErr) {
		t.Fatalf("expected ConfigInvalidError on unsupported download key, got %v", err)
	}
	warnCfg := filepath.Join(dir, "warn.toml")
	if err := os.WriteFile(warnCfg, []byte("[provider.podnapisi]\nbogus = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateConfigFile(warnCfg); err != nil {
		t.Fatalf("expected unknown provider key to pass validation for runtime warning, got %v", err)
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
	} else {
		var rt *RuntimeError
		if !errors.As(err, &rt) {
			t.Fatalf("want RuntimeError on cache drift, got %T: %v", err, err)
		}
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
