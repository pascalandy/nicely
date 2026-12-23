package autoeditor

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

type testFixture struct {
	dir     string
	input   string
	model   string
	font    string
	out     string
	sidecar string
	ytdlp   string
}

func stubPrograms(t *testing.T, autoEditorBody, ytDlpBody string) string {
	t.Helper()
	bin := t.TempDir()
	if autoEditorBody != "" {
		writeExec(t, filepath.Join(bin, "auto-editor"), autoEditorBody)
	}
	if ytDlpBody != "" {
		writeExec(t, filepath.Join(bin, "yt-dlp"), ytDlpBody)
	}
	t.Setenv("PATH", bin)
	return bin
}

func defaultStubs(t *testing.T) testFixture {
	t.Helper()
	ae := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo '31.12.0'; exit 0; fi\nexit 0\n"
	yt := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo '2026.11.23'; exit 0; fi\nexit 0\n"
	stubPrograms(t, ae, yt)
	dir := t.TempDir()
	f := testFixture{
		dir:     dir,
		input:   filepath.Join(dir, "clip.mp4"),
		model:   filepath.Join(dir, "model.bin"),
		font:    filepath.Join(dir, "font.ttf"),
		out:     filepath.Join(dir, "out.mp4"),
		sidecar: filepath.Join(dir, "clip.srt"),
		ytdlp:   filepath.Join(dir, "custom-ytdlp"),
	}
	writeSample(t, f.input)
	writeSample(t, f.model)
	writeSample(t, f.font)
	writeExec(t, f.ytdlp, yt)
	return f
}

func writeSample(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("sample"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeExec(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
}

func testCall(t *testing.T, sub string, args ...string) provider.Call {
	t.Helper()
	catalogs, err := fs.Sub(Provider.Locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := i18n.Load(i18n.Locales(), catalogs)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{
		Path:    "autoeditor " + sub,
		Args:    args,
		Flags:   map[string]string{},
		Lists:   map[string][]string{},
		Mode:    contract.NonInteractive,
		JSON:    true,
		Stdout:  io.Discard,
		Printer: loaded.Printer("en"),
	}
}

func runTestCall(t *testing.T, call provider.Call) contract.Outcome {
	t.Helper()
	h := Provider.Handlers[call.Path]
	if h == nil {
		t.Fatalf("no handler registered for %q", call.Path)
	}
	return h(t.Context(), call)
}

func assertCore(t *testing.T, o contract.Outcome, code contract.Code, exit int) {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if got := m.Registry().Decide(o); got.Lead != code || int(got.Exit) != exit {
		t.Fatalf("verdict = %#v, want code %q exit %d; errors=%v", got, code, exit, o.Errors)
	}
}

func assertDryRunPlan(t *testing.T, o contract.Outcome, wantConfirm bool) fields {
	t.Helper()
	assertCore(t, o, "", 0)
	plan, ok := o.Data.(fields)
	if !ok || plan["dry_run"] != true {
		t.Fatalf("unexpected dry-run payload: %#v", o.Data)
	}
	checks, ok := plan["pending_checks"].([]pendingCheck)
	if !ok || len(checks) == 0 || checks[0].ID != "autoeditor.execute" || checks[0].Message == "" {
		t.Fatalf("unexpected pending_checks: %#v", plan["pending_checks"])
	}
	if plan["confirmation_required"] != wantConfirm {
		t.Fatalf("confirmation_required = %v, want %v", plan["confirmation_required"], wantConfirm)
	}
	return plan
}
