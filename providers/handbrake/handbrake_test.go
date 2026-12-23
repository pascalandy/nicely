package handbrake

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func fakeHandBrakePath(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\necho 'HandBrake 20260607133641-test'\n"
	if err := os.WriteFile(filepath.Join(bin, "HandBrakeCLI"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func testCall(t *testing.T, path string, args ...string) provider.Call {
	t.Helper()
	catalogs, err := fs.Sub(Provider.Locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	l, err := i18n.Load(i18n.Locales(), catalogs)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{
		Path:    "handbrake " + path,
		Args:    args,
		Flags:   map[string]string{},
		Lists:   map[string][]string{},
		Mode:    contract.NonInteractive,
		JSON:    true,
		Stdout:  io.Discard,
		Printer: l.Printer("en"),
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

func assertVerdict(t *testing.T, o contract.Outcome, wantCode contract.Code, wantExit int) {
	t.Helper()
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	got := m.Registry().Decide(o)
	if got.Lead != wantCode || int(got.Exit) != wantExit {
		t.Fatalf("verdict = %#v, want code %q exit %d; errors = %v", got, wantCode, wantExit, o.Errors)
	}
}

func TestWriteDryRuns(t *testing.T) {
	fakeHandBrakePath(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "clip.mkv")
	out := filepath.Join(dir, "out.mkv")
	presetOut := filepath.Join(dir, "preset.json")
	queueFile := filepath.Join(dir, "queue.json")
	if err := os.WriteFile(in, []byte("sample"), 0o600); err != nil {
		t.Fatal(err)
	}
	queueJSON := `[{"Job":{"Source":{"Path":"` + in + `"},"Destination":{"File":"` + out + `"}}}]`
	if err := os.WriteFile(queueFile, []byte(queueJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		path string
		args []string
	}{
		{"encode", "encode", []string{in, out}},
		{"preset write", "preset write", []string{"My Preset", presetOut}},
		{"queue run", "queue run", []string{queueFile}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call := testCall(t, tc.path, tc.args...)
			call.Flags["dry-run"] = "true"
			o := runTestCall(t, call)
			assertVerdict(t, o, "", 0)
			plan, ok := o.Data.(fields)
			if !ok || plan["dry_run"] != true {
				t.Fatalf("unexpected dry-run plan: %#v", o.Data)
			}
			checks, ok := plan["pending_checks"].([]pendingCheck)
			if !ok || len(checks) == 0 || checks[0].ID != "handbrake.execute" {
				t.Fatalf("missing pending_checks: %#v", plan["pending_checks"])
			}
		})
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("dry-run created output %s", out)
	}
	if _, err := os.Stat(presetOut); !os.IsNotExist(err) {
		t.Fatalf("dry-run created preset %s", presetOut)
	}
}

func TestOverwriteRequiresConfirmation(t *testing.T) {
	fakeHandBrakePath(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "clip.mkv")
	out := filepath.Join(dir, "out.mkv")
	presetOut := filepath.Join(dir, "preset.json")
	queueFile := filepath.Join(dir, "queue.json")
	for _, p := range []string{in, out, presetOut} {
		if err := os.WriteFile(p, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	queueJSON := `[{"Job":{"Source":{"Path":"` + in + `"},"Destination":{"File":"` + out + `"}}}]`
	if err := os.WriteFile(queueFile, []byte(queueJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		path string
		args []string
	}{
		{"encode", "encode", []string{in, out}},
		{"preset write", "preset write", []string{"My Preset", presetOut}},
		{"queue run", "queue run", []string{queueFile}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call := testCall(t, tc.path, tc.args...)
			assertVerdict(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
		})
	}
}

func TestInteractiveDecline(t *testing.T) {
	fakeHandBrakePath(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "clip.mkv")
	out := filepath.Join(dir, "out.mkv")
	for _, p := range []string{in, out} {
		if err := os.WriteFile(p, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	call := testCall(t, "encode", in, out)
	call.Mode, call.JSON = contract.Interactive, false
	call.Stdin = bytes.NewBufferString("n\n")
	var prompt bytes.Buffer
	call.Stdout = &prompt
	assertVerdict(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
	if prompt.Len() == 0 {
		t.Fatal("expected confirmation prompt output")
	}
}

func TestValidationRejectsInvalidOptions(t *testing.T) {
	fakeHandBrakePath(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "clip.mkv")
	out := filepath.Join(dir, "out.mkv")
	if err := os.WriteFile(in, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		flags map[string]string
		code  contract.Code
	}{
		{"bad rate", map[string]string{"rate": "2000"}, contract.UsageInvalid},
		{"nan rate", map[string]string{"rate": "NaN"}, contract.UsageInvalid},
		{"inf rate", map[string]string{"rate": "Inf"}, contract.UsageInvalid},
		{"bad drc", map[string]string{"drc": "5.0"}, contract.UsageInvalid},
		{"nan drc", map[string]string{"drc": "NaN"}, contract.UsageInvalid},
		{"nan gain", map[string]string{"gain": "NaN"}, contract.UsageInvalid},
		{"nan quality", map[string]string{"quality": "NaN"}, contract.UsageInvalid},
		{"none encoder tune", map[string]string{"encoder-tune": "none"}, contract.UsageInvalid},
		{"bad crop", map[string]string{"crop": "1:2:3"}, contract.UsageInvalid},
		{"bad start-stop units", map[string]string{"start-at": "seconds:0", "stop-at": "frames:10"}, contract.UsageInvalid},
		{"bad previews", map[string]string{"previews": "0:0"}, contract.UsageInvalid},
		{"bad chapters", map[string]string{"chapters": "5-2"}, contract.UsageInvalid},
		{"display-width and pixel-aspect", map[string]string{"display-width": "640", "pixel-aspect": "1:1"}, "HANDBRAKE_INCOMPATIBLE_OPTIONS"},
		{"ipod-atom and inline-parameter-sets", map[string]string{"ipod-atom": "true", "inline-parameter-sets": "true"}, "HANDBRAKE_INCOMPATIBLE_OPTIONS"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			call := testCall(t, "encode", in, out)
			call.Flags = tc.flags
			call.Flags["dry-run"] = "true"
			assertVerdict(t, runTestCall(t, call), tc.code, 2)
		})
	}
}
