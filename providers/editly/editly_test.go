package editly

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/providers/editly/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

const stubEditlyOK = `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "0.14.2"
  exit 0
fi
out=""
for arg in "$@"; do
  case "$arg" in
    --out=*) out="${arg#--out=}" ;;
  esac
done
if [ -n "$out" ]; then
  printf 'STUBMP4' > "$out"
fi
echo "250x250 15fps"
echo "Done. Output file can be found at:"
echo "$out"
`

type offlineEnv struct {
	dir  string
	img  string
	spec string
	out  string
}

func setupOffline(t *testing.T, editlyScript string, withXvfb bool) offlineEnv {
	t.Helper()
	bin := t.TempDir()
	writeBin := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if editlyScript != "" {
		writeBin("editly", editlyScript)
	}
	writeBin("ffmpeg", "#!/bin/sh\necho 'ffmpeg version 6.1.1'\n")
	writeBin("ffprobe", "#!/bin/sh\necho 'ffprobe version 6.1.1'\n")
	if withXvfb {
		writeBin("xvfb-run", "#!/bin/sh\nif [ \"$1\" = \"-a\" ]; then shift; fi\nexec \"$@\"\n")
	}
	t.Setenv("PATH", bin)
	t.Setenv("DISPLAY", ":0")
	dir := t.TempDir()
	img := filepath.Join(dir, "sample.png")
	if err := os.WriteFile(img, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.mp4")
	spec := filepath.Join(dir, "edit.json5")
	body := "{ outPath: '" + out + "', clips: [{ duration: 1, layers: [{ type: 'image', path: '" + img + "' }] }] }"
	if err := os.WriteFile(spec, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return offlineEnv{dir: dir, img: img, spec: spec, out: out}
}

func testCall(t *testing.T, sub string, args ...string) provider.Call {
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
		Path: "editly " + sub, Args: args, Flags: map[string]string{},
		Mode: contract.NonInteractive, JSON: true, Stdout: io.Discard, Printer: l.Printer("en"),
	}
}

func runCall(t *testing.T, call provider.Call) contract.Outcome {
	t.Helper()
	h := Provider.Handlers[call.Path]
	if h == nil {
		t.Fatalf("missing handler for %q", call.Path)
	}
	return h(t.Context(), call)
}

func assertVerdict(t *testing.T, o contract.Outcome, code contract.Code, exit int) {
	t.Helper()
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Registry().Decide(o); got.Lead != code || int(got.Exit) != exit {
		t.Fatalf("verdict = %#v, want code %q exit %d; errors=%v", got, code, exit, o.Errors)
	}
}

func TestDryRunComposeAndRenderAndParity(t *testing.T) {
	env := setupOffline(t, stubEditlyOK, true)

	compose := testCall(t, "compose", env.img, "title:Intro")
	compose.Flags["output"] = env.out
	compose.Flags["dry-run"] = "true"
	co := runCall(t, compose)
	assertVerdict(t, co, "", 0)
	plan := co.Data.(fields)
	if plan["dry_run"] != true || plan["output"] != env.out || plan["clip_count"] != 2 {
		t.Fatalf("unexpected compose plan: %#v", plan)
	}
	checks := plan["pending_checks"].([]pendingCheck)
	if len(checks) != 1 || checks[0].ID != "editly.execute" {
		t.Fatalf("unexpected pending_checks: %#v", checks)
	}

	render := testCall(t, "render", env.spec)
	render.Flags["dry-run"] = "true"
	ro := runCall(t, render)
	assertVerdict(t, ro, "", 0)
	rplan := ro.Data.(fields)
	if rplan["dry_run"] != true || rplan["spec"] != env.spec || rplan["output"] != env.out {
		t.Fatalf("unexpected render plan: %#v", rplan)
	}
	if _, err := os.Lstat(env.out); !os.IsNotExist(err) {
		t.Fatalf("dry run created output: %v", err)
	}

	// Pre-execution validation failures occur identically on dry-run and execution.
	badCases := []struct {
		name  string
		sub   string
		args  []string
		flags map[string]string
		code  contract.Code
	}{
		{"negative width", "compose", []string{env.img}, map[string]string{"output": env.out, "width": "-10"}, contract.UsageInvalid},
		{"zero transition duration", "compose", []string{env.img}, map[string]string{"output": env.out, "transition-duration": "0"}, contract.UsageInvalid},
		{"bad volume", "compose", []string{env.img}, map[string]string{"output": env.out, "output-volume": "1,aeval=0"}, contract.UsageInvalid},
		{"no extension output", "compose", []string{env.img}, map[string]string{"output": filepath.Join(env.dir, "plain")}, contract.UsageInvalid},
		{"json5 passed to compose", "compose", []string{env.spec}, map[string]string{"output": env.out}, contract.UsageInvalid},
		{"same input and output", "compose", []string{env.img}, map[string]string{"output": env.img}, contract.UsageInvalid},
		{"empty title text", "compose", []string{"title:"}, map[string]string{"output": env.out}, contract.UsageInvalid},
		{"missing clip", "compose", []string{filepath.Join(env.dir, "missing.png")}, map[string]string{"output": env.out}, client.CodeFileNotFound},
		{"remote clip denied", "compose", []string{"https://example.com/a.png"}, map[string]string{"output": env.out}, client.CodeRemoteRequestsDenied},
		{"missing spec", "render", []string{filepath.Join(env.dir, "missing.json5")}, nil, client.CodeFileNotFound},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			c := testCall(t, tc.sub, tc.args...)
			for k, v := range tc.flags {
				c.Flags[k] = v
			}
			c.Flags["dry-run"] = "true"
			assertVerdict(t, runCall(t, c), tc.code, 2)
		})
	}
}

func TestOverwriteConfirmationAndInteractiveDecline(t *testing.T) {
	env := setupOffline(t, stubEditlyOK, true)
	if err := os.WriteFile(env.out, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	call := testCall(t, "compose", env.img)
	call.Flags["output"] = env.out
	assertVerdict(t, runCall(t, call), contract.ConfirmationRequired, 2)

	call.Flags["dry-run"] = "true"
	plan := runCall(t, call).Data.(fields)
	checks := plan["pending_checks"].([]pendingCheck)
	if plan["confirmation_required"] != true || !slices.ContainsFunc(checks, func(c pendingCheck) bool { return c.ID == "editly.confirm" }) {
		t.Fatalf("dry run missed pending confirmation: %#v", plan)
	}

	interactive := testCall(t, "render", env.spec)
	interactive.Mode, interactive.JSON = contract.Interactive, false
	interactive.Stdin = bytes.NewBufferString("n\n")
	var prompt bytes.Buffer
	interactive.Stdout = &prompt
	assertVerdict(t, runCall(t, interactive), contract.ConfirmationRequired, 2)
	if prompt.Len() == 0 {
		t.Fatal("expected confirmation prompt output")
	}

	data, err := os.ReadFile(env.out)
	if err != nil || string(data) != "keep" {
		t.Fatalf("existing output changed: %q %v", data, err)
	}

	forced := testCall(t, "compose", env.img)
	forced.Flags["output"] = env.out
	forced.Flags["force"] = "true"
	assertVerdict(t, runCall(t, forced), "", 0)
}

func TestOfflinePrerequisiteAndMappedErrors(t *testing.T) {
	env := setupOffline(t, stubEditlyOK, true)
	t.Setenv("PATH", t.TempDir())
	missing := testCall(t, "compose", env.img)
	missing.Flags["output"] = env.out
	missing.Flags["dry-run"] = "true"
	assertVerdict(t, runCall(t, missing), contract.PrereqMissing, 78)

	errorCases := []struct {
		name   string
		script string
		code   contract.Code
		exit   int
	}{
		{"invalid clip", "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo 0.14.2; exit 0; fi\necho 'Invalid file for clip x.mp4' >&2\nexit 2\n", client.CodeInvalidClip, 2},
		{"invalid transition", "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo 0.14.2; exit 0; fi\necho \"Caught error TypeError: Cannot read properties of undefined (reading 'glsl')\" >&2\nexit 1\n", client.CodeInvalidTransition, 2},
		{"display unavailable", "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo 0.14.2; exit 0; fi\necho 'Caught error Error: gl returned null, this probably means that some dependencies are not installed. See README.' >&2\nexit 1\n", client.CodeDisplayUnavailable, 78},
		{"invalid spec", "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo 0.14.2; exit 0; fi\necho 'Caught error SyntaxError: JSON5: bad' >&2\nexit 1\n", client.CodeInvalidSpec, 2},
	}
	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			e := setupOffline(t, tc.script, true)
			c := testCall(t, "compose", e.img)
			c.Flags["output"] = e.out
			assertVerdict(t, runCall(t, c), tc.code, tc.exit)
		})
	}
}

func TestStatusCommandReport(t *testing.T) {
	setupOffline(t, stubEditlyOK, true)
	okOut := runCall(t, testCall(t, "status"))
	assertVerdict(t, okOut, "", 0)

	if runtime.GOOS != "linux" {
		return
	}
	setupOffline(t, stubEditlyOK, false)
	t.Setenv("DISPLAY", "")
	failOut := runCall(t, testCall(t, "status"))
	assertVerdict(t, failOut, "", 78)
	rep := failOut.Data.(statusReport)
	if len(rep.Checks) != 1 || rep.Checks[0].Code != contract.PrereqMissing || rep.Checks[0].Status != "fail" {
		t.Fatalf("unexpected status report: %#v", rep)
	}
}
