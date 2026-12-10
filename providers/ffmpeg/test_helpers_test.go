package ffmpeg

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

var sampleBytes = []byte("sample-media-bytes")

func testCall(t *testing.T, subcommand string, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(Provider.Locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	catalogs, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{
		Path:    "ffmpeg " + subcommand,
		Args:    args,
		Flags:   map[string]string{},
		Lists:   map[string][]string{},
		JSON:    true,
		Mode:    contract.NonInteractive,
		Printer: catalogs.Printer("en"),
		Stdin:   bytes.NewReader(nil),
		Stdout:  &bytes.Buffer{},
		Stderr:  &bytes.Buffer{},
	}
}

func runTestCall(t *testing.T, call provider.Call) contract.Outcome {
	t.Helper()
	h := Provider.Handlers[call.Path]
	if h == nil {
		t.Fatalf("no handler for %q", call.Path)
	}
	return h(t.Context(), call)
}

func stubFFmpegOnPath(t *testing.T) {
	t.Helper()
	binDir := t.TempDir()
	stub := filepath.Join(binDir, "ffmpeg")
	script := "#!/bin/sh\necho \"ffmpeg version 9.1\"\n"
	if err := os.WriteFile(stub, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func localFiles(t *testing.T) testFiles {
	t.Helper()
	stubFFmpegOnPath(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "input.mp4")
	extra := filepath.Join(dir, "extra.srt")
	out := filepath.Join(dir, "output.mp4")
	writeSample(t, in)
	writeSample(t, extra)
	return testFiles{input: in, extra: extra, out: out}
}

func writeSample(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, sampleBytes, 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertUnchanged(t *testing.T, path string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, sampleBytes) {
		t.Fatalf("%s was modified", path)
	}
}

func assertCore(t *testing.T, o contract.Outcome, code contract.Code, exit contract.ExitCode) {
	t.Helper()
	got := contract.Core.Decide(o)
	if got.Lead != code || got.Exit != exit {
		t.Fatalf("verdict = %+v, want code=%s exit=%d. Errors: %+v", got, code, exit, o.Errors)
	}
}

func assertPlan(t *testing.T, o contract.Outcome, out string) fields {
	t.Helper()
	got := contract.Core.Decide(o)
	if got.Exit != 0 {
		t.Fatalf("dry-run failed: %+v errors=%+v", got, o.Errors)
	}
	data, ok := o.Data.(fields)
	if !ok {
		t.Fatalf("expected map data, got %T", o.Data)
	}
	if data["dry_run"] != true || data["output"] != out {
		t.Fatalf("unexpected dry-run data: %#v", data)
	}
	checks, ok := data["pending_checks"].([]pendingCheck)
	if !ok || len(checks) == 0 {
		t.Fatalf("missing pending_checks: %#v", data)
	}
	return data
}

func fieldsOf(k, v string) map[string]string {
	return map[string]string{k: v}
}
