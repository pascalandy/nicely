package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestConfigAndEnvGuards(t *testing.T) {
	isolateConfig(t)
	root, resolveErr := filepath.EvalSymlinks(t.TempDir())
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	vidDir := filepath.Join(root, "vids")
	altOut := filepath.Join(root, "altout")
	altCache := filepath.Join(root, "altcache")
	for _, d := range []string{vidDir, altOut, altCache} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	video := filepath.Join(vidDir, "Show.S01E01.mkv")
	altSub := filepath.Join(altOut, "Show.S01E01.en.srt")
	if err := os.WriteFile(video, []byte("vid"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(altSub, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Config force + directory + cache_dir must fold into plan and trigger conflicts.
	cfgPath := filepath.Join(root, "cfg.toml")
	cfgBody := "[default]\ncache_dir = \"" + altCache + "\"\n[download]\nforce = true\ndirectory = \"" + altOut + "\"\n"
	if err := os.WriteFile(cfgPath, []byte(cfgBody), 0o600); err != nil {
		t.Fatal(err)
	}
	plan, err := PrepareDownload(DownloadRequest{
		Paths:     []string{video},
		Languages: []string{"en"},
		Config:    cfgPath,
	})
	if err != nil {
		t.Fatalf("PrepareDownload with valid config failed: %v", err)
	}
	if !plan.EffectiveForceExternal || len(plan.Conflicts) != 1 || plan.CacheDir != altCache || plan.OutputDir != altOut {
		t.Fatalf("unexpected folded download plan: %+v", plan)
	}

	// PrepareCacheClear must also honor [default] cache_dir.
	dbm := filepath.Join(altCache, "subliminal.dbm")
	if err := os.WriteFile(dbm, []byte("cached"), 0o600); err != nil {
		t.Fatal(err)
	}
	cPlan, err := PrepareCacheClear(CacheClearRequest{Config: cfgPath})
	if err != nil {
		t.Fatalf("PrepareCacheClear failed: %v", err)
	}
	if cPlan.CacheDir != altCache || len(cPlan.ExistingFiles) != 1 {
		t.Fatalf("unexpected folded cache plan: %+v", cPlan)
	}

	// Config [default] logfile aliasing an input video must be rejected.
	logAliasCfg := filepath.Join(root, "logalias.toml")
	if err := os.WriteFile(logAliasCfg, []byte("[default]\nlogfile = \""+video+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var usage *UsageError
	if _, err := PrepareDownload(DownloadRequest{Paths: []string{video}, Languages: []string{"en"}, Config: logAliasCfg}); !errors.As(err, &usage) || usage.HintKey != "logfile_alias" {
		t.Fatalf("expected logfile_alias from config logfile, got %v", err)
	}

	// Invalid config values must fail with ConfigInvalidError before dry-run returns.
	badConfigs := []string{
		"[download]\nage = \"99z\"\n",
		"[default]\nlogfile_level = \"BOGUS\"\n",
		"[download]\nsubtitle_format = \"bogus\"\n",
		"[download]\nmin_score = 101\n",
		"[download]\nmax_workers = 0\n",
		"[download]\nlanguage_format = \"bogus\"\n",
		"[download]\nuse_absolute_path = \"bogus\"\n",
	}
	for i, body := range badConfigs {
		p := filepath.Join(root, "bad"+string(rune('a'+i))+".toml")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		var cfgErr *ConfigInvalidError
		if err := ValidateConfigFile(p); !errors.As(err, &cfgErr) {
			t.Fatalf("case %d (%q): expected ConfigInvalidError, got %v", i, body, err)
		}
	}

	// subliminalEnv scrubs Click control env vars while preserving provider/refiner vars.
	t.Setenv("SUBLIMINAL_DOWNLOAD_FORCE", "1")
	t.Setenv("SUBLIMINAL_DOWNLOAD_DIRECTORY", "/tmp/evil")
	t.Setenv("SUBLIMINAL_CACHE_DIR", "/tmp/evil-cache")
	t.Setenv("SUBLIMINAL_CONFIG", "/tmp/evil.toml")
	t.Setenv("SUBLIMINAL_PROVIDER_OPENSUBTITLES_USERNAME", "alice")
	t.Setenv("SUBLIMINAL_REFINER_TMDB_FORCE", "true")
	env := subliminalEnv()
	for _, scrubbed := range []string{"SUBLIMINAL_DOWNLOAD_FORCE", "SUBLIMINAL_DOWNLOAD_DIRECTORY", "SUBLIMINAL_CACHE_DIR", "SUBLIMINAL_CONFIG"} {
		val, present := env[scrubbed]
		if !present || val != "" {
			t.Fatalf("expected %s scrubbed via empty entry, got present=%v val=%q", scrubbed, present, val)
		}
	}
	if _, scrubbed := env["SUBLIMINAL_PROVIDER_OPENSUBTITLES_USERNAME"]; scrubbed {
		t.Fatal("provider env var should not be scrubbed")
	}
	if _, scrubbed := env["SUBLIMINAL_REFINER_TMDB_FORCE"]; scrubbed {
		t.Fatal("refiner env var should not be scrubbed")
	}
}

func TestDirectoryProtectionsAndBatchAttribution(t *testing.T) {
	isolateConfig(t)
	root, resolveErr := filepath.EvalSymlinks(t.TempDir())
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	dirA := filepath.Join(root, "dirA")
	soloDir := filepath.Join(root, "solo")
	outDir := filepath.Join(root, "out")
	cacheDir := filepath.Join(root, "cache")
	for _, d := range []string{dirA, soloDir, outDir, cacheDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dirVid := filepath.Join(dirA, "DirShow.S01E01.mkv")
	dirBad := filepath.Join(dirA, "notes.txt")
	soloVid := filepath.Join(soloDir, "SoloShow.S01E01.mkv")
	for _, f := range []string{dirVid, dirBad, soloVid} {
		if err := os.WriteFile(f, []byte("bytes"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Logfile targeting a video inside a directory input must be rejected.
	var usage *UsageError
	if _, err := PrepareDownload(DownloadRequest{
		Paths: []string{dirA}, Languages: []string{"en"}, CacheDir: cacheDir, Logfile: dirVid,
	}); !errors.As(err, &usage) || usage.HintKey != "logfile_alias" {
		t.Fatalf("expected logfile_alias for video inside dir input, got %v", err)
	}

	// Logfile targeting cache/subliminal.dbm must be rejected.
	if _, err := PrepareDownload(DownloadRequest{
		Paths: []string{dirA}, Languages: []string{"en"}, CacheDir: cacheDir, Logfile: filepath.Join(cacheDir, "subliminal.dbm"),
	}); !errors.As(err, &usage) || usage.HintKey != "logfile_alias" {
		t.Fatalf("expected logfile_alias for cache dbm, got %v", err)
	}

	// Subtitle symlink targeting a video inside directory input must be rejected.
	evilSub := filepath.Join(dirA, "DirShow.S01E01.en.srt")
	if err := os.Symlink(dirVid, evilSub); err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareDownload(DownloadRequest{
		Paths: []string{dirA}, Languages: []string{"en"}, CacheDir: cacheDir, Force: true,
	}); !errors.As(err, &usage) || usage.HintKey != "symlink_alias" {
		t.Fatalf("expected symlink_alias for subtitle pointing at dir video, got %v", err)
	}
	_ = os.Remove(evilSub)

	// Conditional binary for --metadata-provider ffmpeg must be ffprobe.
	plan, err := PrepareDownload(DownloadRequest{
		Paths: []string{soloVid}, Languages: []string{"en"}, CacheDir: cacheDir, MetadataProvider: "ffmpeg",
	})
	if err != nil || plan.ConditionalBinary != "ffprobe" {
		t.Fatalf("expected ConditionalBinary=ffprobe, got plan=%+v err=%v", plan, err)
	}

	// Shared -d with folder (containing 1 good video + 1 bad file) and solo file: no cross-attribution, folder keeps downloads.
	dirSub := filepath.Join(outDir, "DirShow.S01E01.en.srt")
	soloSub := filepath.Join(outDir, "SoloShow.S01E01.en.srt")
	installStubSubliminal(t, `printf "1\n00:00:01,000 --> 00:00:02,000\nDir\n" > "`+dirSub+`"
printf "1\n00:00:01,000 --> 00:00:02,000\nSolo\n" > "`+soloSub+`"
printf "Collecting videos\n`+dirBad+` errored\n2 videos collected / 0 video ignored / 1 error\nDownloading subtitles\n1 subtitle downloaded for DirShow.S01E01.mkv\n  - [ 94.0] English subtitle from gestdown (match on series)\n1 subtitle downloaded for SoloShow.S01E01.mkv\n  - [ 95.0] English subtitle from gestdown (match on series)\n"`)
	res, err := NewDirect().Download(t.Context(), DownloadRequest{
		Paths: []string{dirA, soloVid}, Languages: []string{"en"}, Directory: outDir, CacheDir: cacheDir,
	})
	if err != nil {
		t.Fatalf("Download failed: %v", err)
	}
	if res.TotalDownloaded != 2 || len(res.Items) != 2 {
		t.Fatalf("unexpected totals/items: %+v", res)
	}
	if res.Items[0].Downloaded != 1 || len(res.Items[0].SavedFiles) != 1 || res.Items[0].SavedFiles[0] != dirSub || res.Items[0].Error == nil {
		t.Fatalf("dir item should keep its own download and record error: %+v", res.Items[0])
	}
	if res.Items[1].Downloaded != 1 || len(res.Items[1].SavedFiles) != 1 || res.Items[1].SavedFiles[0] != soloSub || res.Items[1].Error != nil {
		t.Fatalf("solo item should keep only its own download: %+v", res.Items[1])
	}
}

func TestBabelfishLanguagesSedAndApostrophe(t *testing.T) {
	if err := ValidateLanguages([]string{"en", "eng", "pt-BR", "sr-Latn", "sr-RS-Latn"}); err != nil {
		t.Fatalf("valid babelfish languages rejected: %v", err)
	}
	var langErr *InvalidLanguageError
	if err := ValidateLanguages([]string{"sr-Latn-RS"}); !errors.As(err, &langErr) {
		t.Fatalf("expected sr-Latn-RS rejected as InvalidLanguageError, got %v", err)
	}
	if err := ValidateNames([]string{"s//x/"}); err != nil {
		t.Fatalf("empty sed pattern should be allowed: %v", err)
	}
	for _, stderr := range []string{
		"ValueError: 'ZZ' is not a valid country\n",
		"ValueError: 'Qqqq' is not a valid script\n",
		"ValueError: Wrong IETF format. Unmatched subtags: ['RS']\n",
	} {
		_, err := mapExit(rawResult{exit: 1, stderr: []byte(stderr)})
		if !errors.As(err, &langErr) {
			t.Fatalf("stderr %q: expected InvalidLanguageError, got %v", stderr, err)
		}
	}
	_, err := mapExit(rawResult{exit: 9, stderr: []byte("trace\nboom detail\n")})
	var rt *RuntimeError
	if !errors.As(err, &rt) || rt.Reason != "boom detail" {
		t.Fatalf("expected RuntimeError with clipped stderr line, got %v", err)
	}

	raw := []byte("Collecting videos\n\"It's.Always.Sunny.S01E01.mkv\" ignored - existing subtitles: en - age: 0 day\n0 video collected / 1 video ignored / 0 error\n")
	parsed, err := ParseDownloadOutput(raw)
	if err != nil {
		t.Fatalf("apostrophe ignored line failed: %v", err)
	}
	if len(parsed.IgnoredVideos) != 1 || parsed.IgnoredVideos[0].VideoName != "It's.Always.Sunny.S01E01.mkv" {
		t.Fatalf("unexpected ignored videos: %+v", parsed.IgnoredVideos)
	}
}
