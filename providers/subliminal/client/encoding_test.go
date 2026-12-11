package client

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestEncodingTableSortedAndValidation(t *testing.T) {
	if !slices.IsSorted(pythonCanonicalTextCodecs) {
		t.Fatal("pythonCanonicalTextCodecs must be sorted for binary search")
	}
	if !slices.IsSorted(pythonTextEncodingAliases) {
		t.Fatal("pythonTextEncodingAliases must be sorted for binary search")
	}
	for _, good := range []string{"", `""`, "''", "utf-8", "UTF-8", "utf_8_sig", "latin-1", "iso-8859-1", "cp1252", "windows-1252", "shift-jis", "gb18030", "locale"} {
		if err := ValidateEncoding(good); err != nil {
			t.Fatalf("valid encoding %q rejected: %v", good, err)
		}
	}
	var encErr *InvalidEncodingError
	for _, bad := range []string{"not-a-real-encoding", "base64", "hex", "zlib", "bz2", "utf-\xff"} {
		if err := ValidateEncoding(bad); !errors.As(err, &encErr) {
			t.Fatalf("bad encoding %q: expected InvalidEncodingError, got %v", bad, err)
		}
	}
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "badenc.toml")
	if err := os.WriteFile(cfgPath, []byte("[download]\nencoding = \"not-a-real-encoding\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var cfgErr *ConfigInvalidError
	if err := ValidateConfigFile(cfgPath); !errors.As(err, &cfgErr) {
		t.Fatalf("expected ConfigInvalidError for bad config encoding, got %v", err)
	}
}

func TestOrphanZeroByteSubtitleCleanupOnFailure(t *testing.T) {
	isolateConfig(t)
	root := t.TempDir()
	outDir := filepath.Join(root, "out")
	cacheDir := filepath.Join(root, "cache")
	for _, d := range []string{outDir, cacheDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	video := filepath.Join(root, "Show.S01E01.mkv")
	keepSub := filepath.Join(outDir, "Other.S01E01.en.srt")
	orphanSub := filepath.Join(outDir, "Show.S01E01.en.srt")
	if err := os.WriteFile(video, []byte("vid"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keepSub, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	installStubSubliminal(t, `: > "`+orphanSub+`"; echo "boom while saving" >&2; exit 1`)
	_, err := NewDirect().Download(t.Context(), DownloadRequest{
		Paths:     []string{video},
		Languages: []string{"en"},
		Directory: outDir,
		CacheDir:  cacheDir,
	})
	var rt *RuntimeError
	if !errors.As(err, &rt) {
		t.Fatalf("expected RuntimeError, got %v", err)
	}
	if _, statErr := os.Stat(orphanSub); !os.IsNotExist(statErr) {
		t.Fatalf("expected 0-byte orphan subtitle removed, stat err=%v", statErr)
	}
	if data, readErr := os.ReadFile(keepSub); readErr != nil || string(data) != "keep" {
		t.Fatalf("existing subtitle should stay untouched: data=%q err=%v", data, readErr)
	}
}

func TestMissingSubliminalConfigAndEs419(t *testing.T) {
	root := t.TempDir()
	xdgCfg := filepath.Join(root, "xdg-cfg")
	subCfgDir := filepath.Join(xdgCfg, "subliminal")
	if err := os.MkdirAll(subCfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(root, "Show.S01E01.mkv")
	if err := os.WriteFile(video, []byte("vid"), 0o600); err != nil {
		t.Fatal(err)
	}
	defaultCfg := filepath.Join(subCfgDir, "subliminal.toml")
	if err := os.WriteFile(defaultCfg, []byte("[default]\nlogfile = \""+video+"\"\n[download]\nforce = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	missingCfg := filepath.Join(root, "does-not-exist.toml")
	t.Setenv("XDG_CONFIG_HOME", xdgCfg)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("SUBLIMINAL_CONFIG", missingCfg)

	plan, err := PrepareDownload(DownloadRequest{
		Paths:     []string{video},
		Languages: []string{"es-419"},
	})
	if err != nil {
		t.Fatalf("PrepareDownload with missing SUBLIMINAL_CONFIG and es-419 failed: %v", err)
	}
	if plan.ConfigPath != missingCfg || plan.EffectiveForceExternal {
		t.Fatalf("expected missingCfg passed explicitly without loading default config: %+v", plan)
	}
	args := buildDownloadArgs(DownloadRequest{Paths: []string{video}, Languages: []string{"es-419"}}, plan)
	if len(args) < 2 || args[0] != "--config" || args[1] != missingCfg {
		t.Fatalf("expected explicit --config %q in args, got %v", missingCfg, args)
	}

	raw := []byte("Collecting videos\n'Show\\x20\\u00e9.mkv' ignored - existing subtitles: en - age: 0 day\n0 video collected / 1 video ignored / 0 error\n")
	parsed, err := ParseDownloadOutput(raw)
	if err != nil || len(parsed.IgnoredVideos) != 1 || parsed.IgnoredVideos[0].VideoName != "Show é.mkv" {
		t.Fatalf("expected hex/unicode repr unescape, got parsed=%+v err=%v", parsed, err)
	}
}
