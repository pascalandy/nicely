package mupdftools

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/mupdftools/client"
	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
	"github.com/spf13/cobra"
)

func executeManifestCLI(t *testing.T, args ...string) error {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	p := testPrinter(t)
	root := &cobra.Command{Use: "ncly", SilenceErrors: true, SilenceUsage: true}
	command.AddGlobalFlags(root, p)
	command.AddManifest(root, p, p, m, func(contract.Command) func(*cobra.Command, []string) error {
		return func(*cobra.Command, []string) error { return nil }
	})
	root.SetArgs(append([]string{"mupdftools"}, args...))
	return root.Execute()
}

func TestManifestNumericBounds(t *testing.T) {
	for _, tc := range []struct {
		cmd, out, flag, typ        string
		below, above, bad, wantRng string
		valid                      []string
	}{
		{"render-page", "out.png", "--page", "integer", "0", "1000000000", "abc", "between 1 and 999999999", []string{"1", "999999999"}},
		{"render-page", "out.png", "--resolution", "integer", "0", "1201", "dpi", "between 1 and 1200", []string{"1", "1200"}},
		{"draw-svg", "out.svg", "--page", "integer", "0", "1000000000", "abc", "between 1 and 999999999", []string{"1", "999999999"}},
		{"read-scan", "out.txt", "--resolution", "integer", "71", "1201", "high", "between 72 and 1200", []string{"72", "1200"}},
		{"clean", "out.pdf", "--garbage", "integer", "-1", "5", "max", "between 0 and 4", []string{"0", "4"}},
		{"split-poster", "out.pdf", "--columns", "integer", "0", "21", "two", "between 1 and 20", []string{"1", "20"}},
		{"split-poster", "out.pdf", "--rows", "integer", "0", "21", "two", "between 1 and 20", []string{"1", "20"}},
		{"split-poster", "out.pdf", "--margin", "number", "-0.5", "14400.5", "wide", "between 0 and 14400", []string{"0", "12.5", "14400"}},
		{"trim", "out.pdf", "--margin", "number", "-14400.5", "14400.5", "NaN", "between -14400 and 14400", []string{"-14400", "-12.5", "0", "14400"}},
		{"extract-resource", "out.png", "--object", "integer", "0", "1000000000", "obj", "between 1 and 999999999", []string{"1", "999999999"}},
	} {
		t.Run(tc.cmd+" "+tc.flag, func(t *testing.T) {
			exec := func(v string) error { return executeManifestCLI(t, tc.cmd, "in.pdf", tc.out, tc.flag, v) }
			failMsg := func(v, want string) string {
				var fail *command.Failure
				if err := exec(v); !errors.As(err, &fail) || len(fail.Outcome.Errors) != 1 {
					t.Fatalf("%s=%s: got %v, want single command failure", tc.flag, v, err)
				}
				got := fail.Outcome.Errors[0]
				if got.Code != contract.UsageInvalid || !strings.Contains(got.Message, want) {
					t.Fatalf("%s=%s: got %+v, want %q", tc.flag, v, got, want)
				}
				return got.Message
			}
			low, high, bad := failMsg(tc.below, tc.wantRng), failMsg(tc.above, tc.wantRng), failMsg(tc.bad, "Expected type "+tc.typ)
			if low == bad || high == bad {
				t.Fatalf("range and type diagnostics must differ: %q / %q / %q", low, high, bad)
			}
			for _, v := range tc.valid {
				if err := exec(v); err != nil {
					t.Fatalf("%s=%s unexpectedly failed: %v", tc.flag, v, err)
				}
			}
		})
	}
}

func TestRunScriptDryRunPendingChecks(t *testing.T) {
	dir := t.TempDir()
	script, marker := write(t, dir, "stamp.js", "print('ran');"), filepath.Join(dir, "executed")
	fakeTool(t, probeOK, ": > '"+marker+"'")

	out := run(t, "mupdftools run-script", []string{script, filepath.Join(dir, "out.txt")}, map[string]string{"dry-run": "true"})
	if len(out.Errors) != 0 {
		t.Fatalf("unexpected dry-run errors: %+v", out.Errors)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("dry-run executed mutool script")
	}
	checks, ok := out.Data.(fields)["pending_checks"].([]provider.PendingCheck)
	if !ok {
		t.Fatalf("unexpected pending_checks: %T", out.Data.(fields)["pending_checks"])
	}
	for _, c := range checks {
		if c.ID == "script.execution" && strings.TrimSpace(c.Message) != "" {
			return
		}
	}
	t.Fatalf("missing script.execution pending check in %+v", checks)
}

const fakePagesBody = `case "$1" in
  pages) printf 'doc.pdf:\n<page pagenum="1"><MediaBox l="0" b="0" r="200" t="100"/></page>\n<page pagenum="2"><MediaBox l="0" b="0" r="300" t="200"/></page>\n' ;;
  run) echo '[]' ;;
esac`

func TestSymlinkDotDotPaths(t *testing.T) {
	dir := t.TempDir()
	realDir := filepath.Join(dir, "real")
	subDir := filepath.Join(realDir, "sub")
	if err := os.MkdirAll(subDir, 0o700); err != nil {
		t.Fatal(err)
	}
	target := write(t, realDir, "target.pdf", "%PDF-1.7")
	link := filepath.Join(dir, "link")
	if err := os.Symlink(subDir, link); err != nil {
		t.Fatal(err)
	}
	viaLink, missingViaLink := link+"/../target.pdf", link+"/../missing.pdf"

	// Symlink followed by .. must resolve through the symlink target in both modes.
	for _, jsonMode := range []bool{true, false} {
		pngTool(t, "")
		outPath := filepath.Join(dir, "out-"+map[bool]string{true: "json", false: "human"}[jsonMode]+".png")
		var buf bytes.Buffer
		got := Provider.Handlers["mupdftools render-page"](t.Context(), provider.Call{
			Path: "mupdftools render-page", Args: []string{viaLink, outPath}, JSON: jsonMode, Stdout: &buf, Printer: testPrinter(t),
		})
		if len(got.Errors) != 0 {
			t.Fatalf("render-page symlink/.. (json=%t): %+v", jsonMode, got.Errors)
		}
		if _, err := os.Stat(outPath); err != nil {
			t.Fatalf("missing output %s: %v", outPath, err)
		}
		fakeTool(t, probeOK, fakePagesBody)
		buf.Reset()
		got = Provider.Handlers["mupdftools list-pages"](t.Context(), provider.Call{
			Path: "mupdftools list-pages", Args: []string{viaLink}, JSON: jsonMode, Stdout: &buf, Printer: testPrinter(t),
		})
		if len(got.Errors) != 0 {
			t.Fatalf("list-pages symlink/.. (json=%t): %+v", jsonMode, got.Errors)
		}
	}

	fakeTool(t, probeOK, "")
	want := contract.Verdict{Lead: client.CodeFileNotFound, Exit: contract.ExitUsage}
	refuseOut := filepath.Join(dir, "refused.pdf")
	providertest.Refuses(t, Provider, provider.Call{
		Path: "mupdftools clean", Args: []string{missingViaLink, refuseOut}, Printer: testPrinter(t),
	}, want, target)
	var humanBuf bytes.Buffer
	gotHuman := Provider.Handlers["mupdftools clean"](t.Context(), provider.Call{
		Path: "mupdftools clean", Args: []string{missingViaLink, refuseOut}, Stdout: &humanBuf, Printer: testPrinter(t),
	})
	if v := registry(t).Decide(gotHuman); v != want {
		t.Fatalf("human refusal symlink/.. = %+v, want %+v", v, want)
	}
	if _, err := os.Lstat(refuseOut); err == nil {
		t.Fatal("refusal wrote output file")
	}
}

func TestStdoutSilenceInJSONAndTextInHumanMode(t *testing.T) {
	dir := t.TempDir()
	doc, script := write(t, dir, "doc.pdf", "%PDF-1.7"), write(t, dir, "stamp.js", "print('hello');")
	for _, tc := range []struct {
		name  string
		setup func()
		path  string
		args  func(string) []string
		flags map[string]string
	}{
		{"read list-pages", func() { fakeTool(t, probeOK, fakePagesBody) }, "mupdftools list-pages", func(string) []string { return []string{doc} }, nil},
		{"read show-object", func() { fakeTool(t, probeOK, `echo '1 0 obj <</Type /Page>>'`) }, "mupdftools show-object", func(string) []string { return []string{doc, "1"} }, nil},
		{"write render-page", func() { pngTool(t, "") }, "mupdftools render-page", func(tag string) []string { return []string{doc, filepath.Join(dir, "r-"+tag+".png")} }, nil},
		{"dry-run render-page", func() { pngTool(t, "") }, "mupdftools render-page", func(tag string) []string { return []string{doc, filepath.Join(dir, "d-"+tag+".png")} }, map[string]string{"dry-run": "true"}},
		{"dry-run run-script", func() { fakeTool(t, probeOK, "") }, "mupdftools run-script", func(tag string) []string { return []string{script, filepath.Join(dir, "sd-"+tag+".txt")} }, map[string]string{"dry-run": "true"}},
		{"write run-script", func() { fakeTool(t, probeOK, `echo 'hello'; echo 'done' > "$3"`) }, "mupdftools run-script", func(tag string) []string { return []string{script, filepath.Join(dir, "s-"+tag+".txt")} }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup()
			var jsonBuf, humanBuf bytes.Buffer
			if got := Provider.Handlers[tc.path](t.Context(), provider.Call{
				Path: tc.path, Args: tc.args("json"), Flags: tc.flags, JSON: true, Stdout: &jsonBuf, Printer: testPrinter(t),
			}); len(got.Errors) != 0 || jsonBuf.Len() != 0 {
				t.Fatalf("JSON mode: errors=%+v stdout=%q", got.Errors, jsonBuf.String())
			}
			if got := Provider.Handlers[tc.path](t.Context(), provider.Call{
				Path: tc.path, Args: tc.args("human"), Flags: tc.flags, Stdout: &humanBuf, Printer: testPrinter(t),
			}); len(got.Errors) != 0 {
				t.Fatalf("human mode error: %+v", got.Errors)
			}
			out := strings.TrimSpace(humanBuf.String())
			if out == "" || strings.HasPrefix(out, "{") || strings.Contains(out, `"contract_version"`) {
				t.Fatalf("unexpected human stdout: %q", out)
			}
		})
	}
}
