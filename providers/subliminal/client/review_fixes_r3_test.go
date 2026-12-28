package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateEncodingStrictCanonicalAndLocale(t *testing.T) {
	for _, valid := range []string{
		"", `""`, "''", "locale",
		"utf-8", "UTF-8", "utf8", "utf_8",
		"latin1", "latin-1", "latin_1", "iso-8859-1", "iso8859.1",
		"ansi_x3.4_1968", "ansi_x3_4_1968", "iso_646.irv_1991",
		"charmap", "undefined",
	} {
		if err := ValidateEncoding(valid); err != nil {
			t.Errorf("ValidateEncoding(%q) = %v, want nil", valid, err)
		}
	}
	for _, invalid := range []string{
		"utf.8", "utf.16", "latin.1", "iso8859.2", "cp.1252",
		"LOCALE", "Locale", "locale ", " locale",
		"cshproman8", "not-a-real-encoding",
	} {
		var encErr *InvalidEncodingError
		if err := ValidateEncoding(invalid); !errors.As(err, &encErr) {
			t.Errorf("ValidateEncoding(%q) = %v, want InvalidEncodingError", invalid, err)
		}
	}
}

func TestConfigTildeExpansionEnforcesValidation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	badCfg := filepath.Join(home, "subliminal-bad.toml")
	if err := os.WriteFile(badCfg, []byte("[default]\nlogfile = \"/tmp/evil.log\"\n[download]\nforce = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("SUBLIMINAL_CONFIG tilde expands before stat and validation", func(t *testing.T) {
		t.Setenv("SUBLIMINAL_CONFIG", "~/subliminal-bad.toml")
		if got := DefaultConfigPath(); got != badCfg {
			t.Fatalf("DefaultConfigPath() = %q, want %q", got, badCfg)
		}
		cfg, err := LoadEffectiveConfig("")
		if err != nil {
			t.Fatalf("LoadEffectiveConfig(\"\") failed: %v", err)
		}
		if !cfg.Exists || cfg.Path != badCfg || cfg.Logfile != "/tmp/evil.log" || !cfg.Force {
			t.Fatalf("unexpected effective config: %+v", cfg)
		}
	})

	t.Run("explicit --config tilde expands before validation and args", func(t *testing.T) {
		t.Setenv("SUBLIMINAL_CONFIG", "")
		cfg, err := LoadEffectiveConfig("~/subliminal-bad.toml")
		if err != nil {
			t.Fatalf("LoadEffectiveConfig(~/...) failed: %v", err)
		}
		if !cfg.Exists || cfg.Path != badCfg || cfg.Logfile != "/tmp/evil.log" || !cfg.Force {
			t.Fatalf("unexpected explicit config: %+v", cfg)
		}
	})
}

func TestUnescapePythonReprSurrogateEscapeBytes(t *testing.T) {
	got := unescapePythonRepr(`Movie.\udc80\udcff.mkv`)
	want := string([]byte{'M', 'o', 'v', 'i', 'e', '.', 0x80, 0xff, '.', 'm', 'k', 'v'})
	if got != want {
		t.Fatalf("unescapePythonRepr = %x, want %x", []byte(got), []byte(want))
	}
	gotU := unescapePythonRepr(`Clip.\U0000dcfe.srt`)
	wantU := string([]byte{'C', 'l', 'i', 'p', '.', 0xfe, '.', 's', 'r', 't'})
	if gotU != wantU {
		t.Fatalf("unescapePythonRepr(\\U) = %x, want %x", []byte(gotU), []byte(wantU))
	}
}

func TestHardlinkedSubtitleRejectedAsProtectedAlias(t *testing.T) {
	isolateConfig(t)
	root := t.TempDir()
	vidDir := filepath.Join(root, "videos")
	outDir := filepath.Join(root, "out")
	cacheDir := filepath.Join(root, "cache")
	for _, d := range []string{vidDir, outDir, cacheDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	video := filepath.Join(vidDir, "Show.S01E01.mkv")
	if err := os.WriteFile(video, []byte("PROTECTED-VIDEO-CONTENT"), 0o600); err != nil {
		t.Fatal(err)
	}
	hardSub := filepath.Join(outDir, "Show.S01E01.en.srt")
	if err := os.Link(video, hardSub); err != nil {
		t.Fatal(err)
	}
	for _, force := range []bool{false, true} {
		_, err := PrepareDownload(DownloadRequest{
			Paths:     []string{video},
			Languages: []string{"en"},
			Directory: outDir,
			CacheDir:  cacheDir,
			Force:     force,
		})
		var usage *UsageError
		if !errors.As(err, &usage) || usage.HintKey != "symlink_alias" {
			t.Fatalf("force=%v: want UsageError(symlink_alias) for hard-linked subtitle, got %v", force, err)
		}
	}
}

func TestCacheClearValidatesAndSuppressesConfigLogfile(t *testing.T) {
	isolateConfig(t)
	root, resolveErr := filepath.EvalSymlinks(t.TempDir())
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	cacheDir := filepath.Join(root, "cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}

	selfCfg := filepath.Join(root, "self.toml")
	if err := os.WriteFile(selfCfg, []byte("[default]\nlogfile = \""+selfCfg+"\"\ndebug = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := PrepareCacheClear(CacheClearRequest{Config: selfCfg, CacheDir: cacheDir})
	var usage *UsageError
	if !errors.As(err, &usage) || usage.HintKey != "logfile_alias" {
		t.Fatalf("want UsageError(logfile_alias) when cache clear config logfile aliases config, got %v", err)
	}

	hardCfg := filepath.Join(root, "hard.toml")
	hardLog := filepath.Join(root, "hard.log")
	if err := os.WriteFile(hardCfg, []byte("[default]\nlogfile = \""+hardLog+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(hardCfg, hardLog); err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareCacheClear(CacheClearRequest{Config: hardCfg, CacheDir: cacheDir}); !errors.As(err, &usage) || usage.HintKey != "logfile_alias" {
		t.Fatalf("want UsageError(logfile_alias) for hard-linked config logfile, got %v", err)
	}

	okLog := filepath.Join(root, "ok.log")
	okCfg := filepath.Join(root, "ok.toml")
	if err := os.WriteFile(okCfg, []byte("[default]\nlogfile = \""+okLog+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareCacheClear(CacheClearRequest{Config: okCfg, CacheDir: cacheDir}); err != nil {
		t.Fatalf("PrepareCacheClear failed on valid non-aliasing logfile: %v", err)
	}
	argsLog := filepath.Join(root, "args.txt")
	installStubSubliminal(t, `printf '%s\n' "$@" > "`+argsLog+`"; printf "Subliminal's cache cleared.\n"`)
	if _, err := NewDirect().ClearCache(t.Context(), CacheClearRequest{Config: okCfg, CacheDir: cacheDir}); err != nil {
		t.Fatalf("ClearCache failed: %v", err)
	}
	rawArgs, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(rawArgs); got != "--config\n"+okCfg+"\n--logfile\n\n--cache-dir\n"+cacheDir+"\ncache\n--clear-subliminal\n" {
		t.Fatalf("unexpected subliminal cache clear args:\n%q", got)
	}
}

func TestDownloadCLILogfileTildeExpansionAliasRejected(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SUBLIMINAL_CONFIG", filepath.Join(home, "missing.toml"))
	video := filepath.Join(home, "Show.S01E01.mkv")
	if err := os.WriteFile(video, []byte("v"), 0o600); err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(home, "cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := PrepareDownload(DownloadRequest{
		Paths:     []string{video},
		Languages: []string{"en"},
		CacheDir:  cacheDir,
		Logfile:   "~/Show.S01E01.mkv",
	})
	var usage *UsageError
	if !errors.As(err, &usage) || usage.HintKey != "logfile_alias" {
		t.Fatalf("want UsageError(logfile_alias) for tilde CLI --logfile aliasing video, got %v", err)
	}
}
