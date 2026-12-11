package subliminal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

type noRemoteSchema struct{}

func (noRemoteSchema) Load(url string) (any, error) {
	return nil, fmt.Errorf("remote schema disallowed: %s", url)
}

func assertManifestSchema(t *testing.T, cmdPath string, dryRun bool, raw []byte) {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	cmd, found := m.Command(cmdPath)
	if !found {
		t.Fatalf("command %q not in manifest", cmdPath)
	}
	schema := cmd.Result.Schema
	if dryRun {
		schema = cmd.Result.DryRunSchema
	}
	schemaBytes, err := json.Marshal(schema)
	if err != nil {
		t.Fatalf("marshal schema: %v", err)
	}
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(string(schemaBytes)))
	if err != nil {
		t.Fatalf("unmarshal schema: %v", err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.UseLoader(noRemoteSchema{})
	if err := compiler.AddResource("urn:nicely:subliminal.json", doc); err != nil {
		t.Fatalf("add schema resource: %v", err)
	}
	compiled, err := compiler.Compile("urn:nicely:subliminal.json")
	if err != nil {
		t.Fatalf("compile schema: %v", err)
	}
	value, err := jsonschema.UnmarshalJSON(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("unmarshal answer JSON: %v: %s", err, raw)
	}
	if err := compiled.Validate(value); err != nil {
		t.Fatalf("answer for %q (dryRun=%v) broke manifest schema: %v\nJSON: %s", cmdPath, dryRun, err, raw)
	}
}

func renderOutcomeJSON(t *testing.T, out contract.Outcome) ([]byte, []byte) {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	ans := m.Registry().Finish(out, func(code contract.Code) contract.Problem { return contract.Problem{Code: code} })
	var outBuf, errBuf bytes.Buffer
	if err := ans.WriteJSON(&outBuf, &errBuf); err != nil {
		t.Fatal(err)
	}
	return outBuf.Bytes(), errBuf.Bytes()
}

func TestOfflineAnswersMatchManifestSchemasAndConfigGuards(t *testing.T) {
	isolateEnv(t)
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")
	outDir := filepath.Join(dir, "out")
	for _, d := range []string{cacheDir, outDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	vid := filepath.Join(dir, "Show.S01E01.mkv")
	sub := filepath.Join(outDir, "Show.S01E01.en.srt")
	if err := os.WriteFile(vid, []byte("v"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sub, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Cache clear dry-run and real run JSON must match manifest schemas.
	installFakeBin(t, "subliminal", `if [ "$1" = "--version" ]; then echo "subliminal, version 2.8.0"; exit 0; fi; echo "Subliminal's cache cleared."`)
	call, _ := makeCall(t, "subliminal cache clear", nil, map[string]string{"cache-dir": cacheDir, "dry-run": "true"}, nil)
	out, v := runHandler(t, call)
	if v.Exit != contract.ExitOK {
		t.Fatalf("cache clear dry-run: exit=%d", v.Exit)
	}
	stdout, _ := renderOutcomeJSON(t, out)
	assertManifestSchema(t, "subliminal cache clear", true, stdout)

	call, _ = makeCall(t, "subliminal cache clear", nil, map[string]string{"cache-dir": cacheDir, "force": "true"}, nil)
	out, v = runHandler(t, call)
	if v.Exit != contract.ExitOK {
		t.Fatalf("cache clear run: exit=%d", v.Exit)
	}
	stdout, _ = renderOutcomeJSON(t, out)
	assertManifestSchema(t, "subliminal cache clear", false, stdout)

	// Download dry-run and zero-download repeat (arrays must be [], never null) must match schemas.
	installFakeBin(t, "subliminal", `if [ "$1" = "--version" ]; then echo "subliminal, version 2.8.0"; exit 0; fi
printf "Collecting videos\n1 video collected / 0 video ignored / 0 error\nDownloading subtitles\n0 subtitle downloaded for Show.S01E01.mkv\n"`)
	call, _ = makeCall(t, "subliminal download", []string{vid}, map[string]string{"directory": outDir, "cache-dir": cacheDir, "dry-run": "true"}, map[string][]string{"language": {"en"}})
	out, v = runHandler(t, call)
	if v.Exit != contract.ExitOK {
		t.Fatalf("download dry-run: exit=%d errors=%+v", v.Exit, out.Errors)
	}
	stdout, _ = renderOutcomeJSON(t, out)
	assertManifestSchema(t, "subliminal download", true, stdout)

	call, _ = makeCall(t, "subliminal download", []string{vid}, map[string]string{"directory": outDir, "cache-dir": cacheDir}, map[string][]string{"language": {"en"}})
	out, v = runHandler(t, call)
	if v.Exit != contract.ExitOK {
		t.Fatalf("download 0-result run: exit=%d errors=%+v", v.Exit, out.Errors)
	}
	stdout, _ = renderOutcomeJSON(t, out)
	assertManifestSchema(t, "subliminal download", false, stdout)

	// Config [download] force = true without CLI --force requires confirmation (exit 2).
	forceCfg := filepath.Join(dir, "force.toml")
	if err := os.WriteFile(forceCfg, []byte("[download]\nforce = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	call, _ = makeCall(t, "subliminal download", []string{vid}, map[string]string{"config": forceCfg, "directory": outDir, "cache-dir": cacheDir}, map[string][]string{"language": {"en"}})
	_, v = runHandler(t, call)
	if v.Exit != contract.ExitUsage || v.Lead != contract.ConfirmationRequired {
		t.Fatalf("config force=true without CLI --force: exit=%d lead=%s", v.Exit, v.Lead)
	}

	// Unmapped tool failure surfaces clipped diagnostic detail and an actionable hint.
	installFakeBin(t, "subliminal", `if [ "$1" = "--version" ]; then echo "subliminal, version 2.8.0"; exit 0; fi; echo "fatal boom line" >&2; exit 9`)
	call, _ = makeCall(t, "subliminal download", []string{vid}, map[string]string{"directory": outDir, "cache-dir": cacheDir}, map[string][]string{"language": {"en"}})
	out, v = runHandler(t, call)
	if v.Exit != contract.ExitRuntime || v.Lead != contract.Runtime || len(out.Errors) != 1 || out.Errors[0].Message != "Subliminal failed: fatal boom line" {
		t.Fatalf("unexpected runtime outcome: exit=%d lead=%s errors=%+v", v.Exit, v.Lead, out.Errors)
	}
}
