package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/gzip"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/record"
	hello "github.com/pascalandy/nicely/testdata/providers/hello"
	"github.com/pascalandy/nicely/testdata/providers/keyed"
)

// addLanguageTestCommands registers test applets needed by the language suite.
func addLanguageTestCommands(cmds map[string]func()) {
	cmds["gzip-external"] = func() { shortCleanup(); provider.Main(gzip.Provider) }
	cmds["fake-gzip"] = fakeGzipMain
}

func repoRoot() string { return filepath.Join("..", "..") }

// hasCoreCatalog reports whether core ships a catalog file for lang.
func hasCoreCatalog(lang string) bool {
	_, err := os.Stat(filepath.Join(repoRoot(), "internal", "cli", "locales", lang+".toml"))
	return err == nil
}

// activeLanguages returns every released translation that has a core catalog.
// Without any, a language test would pass and prove nothing, so it fails.
func activeLanguages(t *testing.T) []string {
	t.Helper()
	var langs []string
	for _, lang := range i18n.ReleasedTranslations() {
		if hasCoreCatalog(lang) {
			langs = append(langs, lang)
		}
	}
	if len(langs) == 0 {
		t.Fatal("no released translation has a core catalog")
	}
	return langs
}

// langHarness shares the compiled test binary and read-only fixture folders.
type langHarness struct {
	binDir        string
	toolsDir      string
	nclyPath      string
	pathWithTools string
	pathNoGzip    string
}

func newLangHarness(t *testing.T) *langHarness {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	toolsDir := filepath.Join(root, "tools")
	for _, d := range []string{binDir, toolsDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"ncly", "hello-external", "keyed-external", "gzip-external", "fake-gzip"} {
		if err := os.Symlink(self, filepath.Join(binDir, name)); err != nil {
			t.Fatal(err)
		}
	}
	fakeGzip := filepath.Join(binDir, "fake-gzip")
	gzipScript := fmt.Sprintf("#!/bin/sh\nexec '%s' \"$@\"\n", fakeGzip)
	if err := os.WriteFile(filepath.Join(toolsDir, "gzip"), []byte(gzipScript), 0o755); err != nil {
		t.Fatal(err)
	}
	sysDirs := cleanSystemPath()
	parts := append([]string{binDir, toolsDir}, sysDirs...)
	return &langHarness{
		binDir:        binDir,
		toolsDir:      toolsDir,
		nclyPath:      filepath.Join(binDir, "ncly"),
		pathWithTools: strings.Join(parts, string(filepath.ListSeparator)),
		pathNoGzip:    binDir,
	}
}

// cleanSystemPath keeps system folders that contain no ncly-* executable.
func cleanSystemPath() []string {
	var kept []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		matches, _ := filepath.Glob(filepath.Join(dir, "ncly-*"))
		if len(matches) > 0 {
			continue
		}
		if !slices.Contains(kept, dir) {
			kept = append(kept, dir)
		}
	}
	return kept
}

// installLangProviders exports hello, keyed, and gzip into an extensions folder.
func (h *langHarness) installLangProviders(t *testing.T, dataDir string, slugs ...string) {
	t.Helper()
	all := map[string]provider.Provider{
		"hello": hello.Provider,
		"keyed": keyed.Provider,
		"gzip":  gzip.Provider,
	}
	extDir := filepath.Join(dataDir, "nicely", "extensions")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, slug := range slugs {
		p, ok := all[slug]
		if !ok {
			t.Fatalf("unknown provider fixture %q", slug)
		}
		if err := provider.Export(p, extDir); err != nil {
			t.Fatal(err)
		}
		bin := filepath.Join(h.binDir, slug+"-external")
		script := fmt.Sprintf("#!/bin/sh\nexec '%s' \"$@\"\n", bin)
		if err := os.WriteFile(filepath.Join(extDir, "ncly-"+slug), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

type envOpts struct {
	home      string
	configDir string
	dataDir   string
	stateDir  string
	cacheDir  string
	path      string
	extra     map[string]string
}

// buildEnv constructs a clean environment free of host locale or CI overrides.
func buildEnv(opts envOpts) []string {
	vals := map[string]string{
		"HOME":            opts.home,
		"XDG_CONFIG_HOME": opts.configDir,
		"XDG_DATA_HOME":   opts.dataDir,
		"XDG_STATE_HOME":  opts.stateDir,
		"XDG_CACHE_HOME":  opts.cacheDir,
		"PATH":            opts.path,
		"TMPDIR":          os.TempDir(),
	}
	if user := os.Getenv("USER"); user != "" {
		vals["USER"] = user
	}
	for k, v := range opts.extra {
		if v == "" {
			delete(vals, k)
			continue
		}
		vals[k] = v
	}
	out := make([]string, 0, len(vals))
	for k, v := range vals {
		out = append(out, k+"="+v)
	}
	slices.Sort(out)
	return out
}

// runNcly runs the shared ncly binary and returns exit code, stdout, and stderr.
func (h *langHarness) runNcly(t *testing.T, dir string, env []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(h.nclyPath, args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	var exitErr *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exitErr):
		code = exitErr.ExitCode()
	default:
		t.Fatalf("run ncly %v: %v", args, err)
	}
	return code, stdout.String(), stderr.String()
}

// loadOwnerPrinter loads catalogs from repo-relative locale folders for lang.
func loadOwnerPrinter(t *testing.T, lang string, relDirs ...string) *i18n.Printer {
	t.Helper()
	folders := make([]fs.FS, 0, len(relDirs))
	for _, rel := range relDirs {
		folders = append(folders, os.DirFS(filepath.Join(repoRoot(), filepath.FromSlash(rel))))
	}
	cats, err := i18n.Load(folders...)
	if err != nil {
		t.Fatal(err)
	}
	return cats.Printer(lang)
}

// seedTestKeychain writes initial stored keys into the scratch test keychain.
func seedTestKeychain(t *testing.T, homeDir string, accounts map[string]string) {
	t.Helper()
	var b strings.Builder
	for _, acct := range slices.Sorted(func(yield func(string) bool) {
		for k := range accounts {
			if !yield(k) {
				return
			}
		}
	}) {
		line, err := json.Marshal(callRecord{Call: "set", Account: acct, Key: accounts[acct]})
		if err != nil {
			t.Fatal(err)
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	if err := os.WriteFile(filepath.Join(homeDir, "test-keychain.jsonl"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

// seedSampleRuns writes two deterministic run records into stateDir.
// run-alpha carries a 1.5 MB artifact to exercise localized size formatting.
func seedSampleRuns(t *testing.T, stateDir string) {
	t.Helper()
	dir := filepath.Join(stateDir, "nicely", "runs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t1, t2 := "2026-10-06T12:00:00Z", "2026-10-06T12:00:02Z"
	records := []record.Record{
		{
			FormatVersion: record.FormatVersion,
			RunID:         "run-alpha",
			Path:          "agent run",
			Status:        record.Completed,
			StartedAt:     t1,
			UpdatedAt:     t2,
			NclyVersion:   "v1.0.0",
			Attempts:      1,
			Inputs:        map[string]any{"task": "demo"},
			Resolved:      map[string]any{"model": "demo"},
			Tools:         map[string]string{"codex": "0.163.0"},
			Items: []record.Item{{
				Key: "item-1",
				Steps: []record.Step{{
					ID:         "generate",
					Effect:     record.EffectPaid,
					Status:     record.StepCompleted,
					StartedAt:  &t1,
					FinishedAt: &t2,
					Artifacts: []record.Artifact{{
						Path:      "report.md",
						SizeBytes: 1_500_000,
						SHA256:    "0000000000000000000000000000000000000000000000000000000000000000",
					}},
				}},
			}},
		},
		{
			FormatVersion: record.FormatVersion,
			RunID:         "run-beta",
			Path:          "transcript run youtube",
			Status:        record.Failed,
			StartedAt:     "2026-10-05T08:00:00Z",
			UpdatedAt:     "2026-10-05T08:00:05Z",
			NclyVersion:   "v1.0.0",
			Attempts:      2,
			Inputs:        map[string]any{"url": "https://example.com/v"},
			Items: []record.Item{
				{Key: "https://example.com/1"},
				{Key: "https://example.com/2"},
			},
		},
	}
	for _, rec := range records {
		data, err := json.Marshal(rec)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, rec.RunID+".json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
