package subliminal

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/subliminal/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func installFakeBin(t *testing.T, name, body string) string {
	t.Helper()
	bin := t.TempDir()
	path := filepath.Join(bin, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return bin
}

func isolateEnv(t *testing.T) {
	t.Helper()
	t.Setenv("SUBLIMINAL_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
}

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	cats, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return cats.Printer("en")
}

func makeCall(t *testing.T, path string, args []string, flags map[string]string, lists map[string][]string) (provider.Call, *bytes.Buffer) {
	t.Helper()
	if flags == nil {
		flags = map[string]string{}
	}
	if lists == nil {
		lists = map[string][]string{}
	}
	var out bytes.Buffer
	return provider.Call{
		Path:    path,
		Args:    args,
		Flags:   flags,
		Lists:   lists,
		Mode:    contract.NonInteractive,
		JSON:    true,
		Stdin:   bytes.NewReader(nil),
		Stdout:  &out,
		Stderr:  &bytes.Buffer{},
		Printer: testPrinter(t),
	}, &out
}

func runHandler(t *testing.T, call provider.Call) (contract.Outcome, contract.Verdict) {
	t.Helper()
	h, ok := Provider.Handlers[call.Path]
	if !ok {
		t.Fatalf("missing handler for %q", call.Path)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	out := h(t.Context(), call)
	return out, m.Registry().Decide(out)
}

func TestManifestAndCatalogValid(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatalf("provider.Check failed: %v", err)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatalf("manifest invalid: %v", err)
	}
	if m.Domain != "subliminal" || m.Name != "" {
		t.Fatalf("unexpected identity domain=%q name=%q", m.Domain, m.Name)
	}
}

func TestPrereqMissingOnCleanPath(t *testing.T) {
	isolateEnv(t)
	t.Setenv("PATH", t.TempDir())

	cacheDir := t.TempDir()
	call, _ := makeCall(t, "subliminal cache clear", nil, map[string]string{"cache-dir": cacheDir, "dry-run": "true"}, nil)
	out, v := runHandler(t, call)
	if v.Exit != contract.ExitHuman || v.Lead != contract.PrereqMissing {
		t.Fatalf("cache clear dry-run on empty PATH: exit=%d lead=%s errors=%+v", v.Exit, v.Lead, out.Errors)
	}

	dir := t.TempDir()
	vid := filepath.Join(dir, "Show.S01E01.mkv")
	if err := os.WriteFile(vid, []byte("v"), 0o600); err != nil {
		t.Fatal(err)
	}
	call, _ = makeCall(t, "subliminal download", []string{vid}, map[string]string{"dry-run": "true"}, map[string][]string{"language": {"en"}})
	out, v = runHandler(t, call)
	if v.Exit != contract.ExitHuman || v.Lead != contract.PrereqMissing {
		t.Fatalf("download dry-run on empty PATH: exit=%d lead=%s errors=%+v", v.Exit, v.Lead, out.Errors)
	}

	// Conditional metadata-provider ffmpeg requires ffprobe on PATH.
	installFakeBin(t, "subliminal", `if [ "$1" = "--version" ]; then echo "subliminal, version 2.8.0"; exit 0; fi`)
	call, _ = makeCall(t, "subliminal download", []string{vid}, map[string]string{"dry-run": "true", "metadata-provider": "ffmpeg"}, map[string][]string{"language": {"en"}})
	out, v = runHandler(t, call)
	if v.Exit != contract.ExitHuman || v.Lead != contract.PrereqMissing {
		t.Fatalf("download with missing ffprobe: exit=%d lead=%s errors=%+v", v.Exit, v.Lead, out.Errors)
	}
}

func TestDryRunParityRejectsInvalidInputs(t *testing.T) {
	isolateEnv(t)
	installFakeBin(t, "subliminal", `if [ "$1" = "--version" ]; then echo "subliminal, version 2.8.0"; exit 0; fi`)
	dir := t.TempDir()
	vid := filepath.Join(dir, "Show.S01E01.mkv")
	if err := os.WriteFile(vid, []byte("v"), 0o600); err != nil {
		t.Fatal(err)
	}
	badCfg := filepath.Join(dir, "bad.toml")
	if err := os.WriteFile(badCfg, []byte("[[[bad\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name     string
		flags    map[string]string
		lists    map[string][]string
		wantCode contract.Code
	}{
		{"bad-lang", nil, map[string][]string{"language": {"notalang"}}, client.CodeInvalidLanguage},
		{"bad-encoding", map[string]string{"encoding": "not-a-real-encoding"}, map[string][]string{"language": {"en"}}, client.CodeInvalidEncoding},
		{"bad-age", map[string]string{"age": "99z"}, map[string][]string{"language": {"en"}}, contract.UsageInvalid},
		{"bad-score", map[string]string{"min-score": "101"}, map[string][]string{"language": {"en"}}, contract.UsageInvalid},
		{"bad-workers", map[string]string{"max-workers": "0"}, map[string][]string{"language": {"en"}}, contract.UsageInvalid},
		{"bad-format", map[string]string{"subtitle-format": "bogus"}, map[string][]string{"language": {"en"}}, contract.UsageInvalid},
		{"bad-cats", map[string]string{"subtitle-categories": "hi,zz"}, map[string][]string{"language": {"en"}}, contract.UsageInvalid},
		{"bad-dir", map[string]string{"directory": filepath.Join(dir, "missing")}, map[string][]string{"language": {"en"}}, client.CodeDirectoryNotFound},
		{"bad-config", map[string]string{"config": badCfg}, map[string][]string{"language": {"en"}}, client.CodeConfigInvalid},
		{"bad-timeout", map[string]string{"timeout": "0s"}, map[string][]string{"language": {"en"}}, contract.UsageInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			call, _ := makeCall(t, "subliminal download", []string{vid}, tc.flags, tc.lists)
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.wantCode, Exit: contract.ExitUsage}, dir)
		})
	}
}

func TestConfigInvalidKeyClipped(t *testing.T) {
	isolateEnv(t)
	installFakeBin(t, "subliminal", `if [ "$1" = "--version" ]; then echo "subliminal, version 2.8.0"; exit 0; fi`)
	dir := t.TempDir()
	vid := filepath.Join(dir, "Show.S01E01.mkv")
	if err := os.WriteFile(vid, []byte("v"), 0o600); err != nil {
		t.Fatal(err)
	}
	longSection := strings.Repeat("k", 120)
	cfg := filepath.Join(dir, "long-key.toml")
	if err := os.WriteFile(cfg, []byte("["+longSection+"]\nfoo = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	call, _ := makeCall(t, "subliminal download", []string{vid}, map[string]string{"config": cfg, "dry-run": "true"}, map[string][]string{"language": {"en"}})
	out, v := runHandler(t, call)
	if v.Exit != contract.ExitUsage || v.Lead != client.CodeConfigInvalid {
		t.Fatalf("long config section: exit=%d lead=%s errors=%+v", v.Exit, v.Lead, out.Errors)
	}
	msg := out.Errors[0].Message
	if strings.Contains(msg, longSection) {
		t.Fatalf("refused config key was not clipped to 80 chars: %q", msg)
	}
	if !strings.Contains(msg, strings.Repeat("k", 80)+"…") {
		t.Fatalf("expected clipped 80-char key prefix with ellipsis, got %q", msg)
	}
}
