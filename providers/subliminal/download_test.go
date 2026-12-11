package subliminal

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/subliminal/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestConfirmationRequiredForCacheClearAndOverwrite(t *testing.T) {
	isolateEnv(t)
	installFakeBin(t, "subliminal", `if [ "$1" = "--version" ]; then echo "subliminal, version 2.8.0"; exit 0; fi; echo "Subliminal's cache cleared."`)

	cacheDir := t.TempDir()
	dbm := filepath.Join(cacheDir, "subliminal.dbm")
	if err := os.WriteFile(dbm, []byte("cached"), 0o600); err != nil {
		t.Fatal(err)
	}
	call, _ := makeCall(t, "subliminal cache clear", nil, map[string]string{"cache-dir": cacheDir}, nil)
	_, v := runHandler(t, call)
	if v.Exit != contract.ExitUsage || v.Lead != contract.ConfirmationRequired {
		t.Fatalf("cache clear without --force: exit=%d lead=%s", v.Exit, v.Lead)
	}
	if _, err := os.Stat(dbm); err != nil {
		t.Fatalf("cache file should remain untouched: %v", err)
	}
	call, _ = makeCall(t, "subliminal cache clear", nil, map[string]string{"cache-dir": cacheDir, "force": "true"}, nil)
	_, v = runHandler(t, call)
	if v.Exit != contract.ExitOK {
		t.Fatalf("cache clear with --force: exit=%d lead=%s", v.Exit, v.Lead)
	}
	if _, err := os.Stat(dbm); !os.IsNotExist(err) {
		t.Fatalf("expected cache file removed, stat err=%v", err)
	}

	dir := t.TempDir()
	vid := filepath.Join(dir, "Show.S01E01.mkv")
	sub := filepath.Join(dir, "Show.S01E01.en.srt")
	if err := os.WriteFile(vid, []byte("v"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sub, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	call, _ = makeCall(t, "subliminal download", []string{vid}, map[string]string{"force-external-subtitles": "true"}, map[string][]string{"language": {"en"}})
	_, v = runHandler(t, call)
	if v.Exit != contract.ExitUsage || v.Lead != contract.ConfirmationRequired {
		t.Fatalf("overwrite without --force: exit=%d lead=%s", v.Exit, v.Lead)
	}
}

func TestOfflineOwnCodesAndWarnings(t *testing.T) {
	isolateEnv(t)
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	vid := filepath.Join(dir, "Show.S01E01.mkv")
	bad := filepath.Join(dir, "bad.txt")
	if err := os.WriteFile(vid, []byte("v"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(outDir, "Show.S01E01.en.srt")

	installFakeBin(t, "subliminal", `if [ "$1" = "--version" ]; then echo "subliminal, version 2.8.0"; exit 0; fi; echo "LookupError: unknown encoding: badenc" >&2; exit 1`)
	call, _ := makeCall(t, "subliminal download", []string{vid}, map[string]string{"directory": outDir, "encoding": "badenc"}, map[string][]string{"language": {"en"}})
	_, v := runHandler(t, call)
	if v.Exit != contract.ExitUsage || v.Lead != client.CodeInvalidEncoding {
		t.Fatalf("invalid encoding: exit=%d lead=%s", v.Exit, v.Lead)
	}

	installFakeBin(t, "subliminal", `if [ "$1" = "--version" ]; then echo "subliminal, version 2.8.0"; exit 0; fi
printf "Collecting videos\n1 video collected / 0 video ignored / 0 error\nDownloading subtitles\nThese providers had an error and found no subtitles: opensubtitles.\n0 subtitle downloaded for Show.S01E01.mkv\n"`)
	call, _ = makeCall(t, "subliminal download", []string{vid}, map[string]string{"directory": outDir}, map[string][]string{"language": {"en"}})
	_, v = runHandler(t, call)
	if v.Exit != contract.ExitRuntime || v.Lead != client.CodeProviderFailed {
		t.Fatalf("provider failed: exit=%d lead=%s", v.Exit, v.Lead)
	}

	installFakeBin(t, "subliminal", `if [ "$1" = "--version" ]; then echo "subliminal, version 2.8.0"; exit 0; fi
printf "Warning: Unused entries in the configuration file: ['provider.podnapisi.x']\n" >&2
printf "1\n00:00:01,000 --> 00:00:02,000\nHi\n" > "`+sub+`"
printf "Collecting videos\n`+bad+` errored\n1 video collected / 0 video ignored / 1 error\nDownloading subtitles\nThese providers had an error and found no subtitles: opensubtitles.\n1 subtitle downloaded for Show.S01E01.mkv\n  - [ 94.6] English subtitle from gestdown (match on series)\n"`)
	call, _ = makeCall(t, "subliminal download", []string{vid, bad}, map[string]string{"directory": outDir}, map[string][]string{"language": {"en"}})
	out, v := runHandler(t, call)
	if v.Exit != contract.ExitRuntime || v.Lead != contract.Runtime {
		t.Fatalf("partial batch: exit=%d lead=%s", v.Exit, v.Lead)
	}
	if len(out.Results) != 2 || len(out.Results[0].Errors) != 0 || len(out.Results[1].Errors) != 1 || out.Results[1].Errors[0].Code != client.CodeVideoError {
		t.Fatalf("partial batch items: %+v", out.Results)
	}
	if len(out.Warnings) != 2 || out.Warnings[0].Code != client.WarnConfigWarning || out.Warnings[1].Code != client.WarnProviderWarning {
		t.Fatalf("expected config and provider warnings, got %+v", out.Warnings)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	ans := m.Registry().Finish(out, func(code contract.Code) contract.Problem { return contract.Problem{Code: code} })
	var outBuf, errBuf bytes.Buffer
	if err := ans.WriteJSON(&outBuf, &errBuf); err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(errBuf.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid JSON answer: %v", err)
	}
}
