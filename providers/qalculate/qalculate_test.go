package qalculate

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/qalculate/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const (
	marker = "No user-defined variable or function with the specified name exist."
	four   = "echo '1 + 3 = 4'"
	plain  = "echo 4"
)

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// fake installs a qalc that answers the version, the full mode, and the terse mode.
func fake(t *testing.T, version, full, terse string) {
	t.Helper()
	script := "#!/bin/sh\ncase \" $* \" in\n*' --version '*) echo '" + version + "' ;;\n*' -t '*) " + terse + " ;;\n*) " + full + " ;;\nesac\n"
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "qalc"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("QALCULATE_USER_DIR", t.TempDir())
}

func write(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func run(t *testing.T, path string, args []string, flags map[string]string) contract.Outcome {
	t.Helper()
	call := provider.Call{Path: "qalculate " + path, Args: args, Flags: flags, JSON: true, Printer: testPrinter(t)}
	return Provider.Handlers[call.Path](t.Context(), call)
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestPrerequisite(t *testing.T) {
	script := write(t, "a.qalc", "1 + 3\n")
	check := func(t *testing.T) {
		for path := range Provider.Handlers {
			arg := "sin"
			if path == "qalculate run" {
				arg = script
			}
			for _, json := range []bool{true, false} {
				out := Provider.Handlers[path](t.Context(), provider.Call{Path: path, Args: []string{arg}, JSON: json, Printer: testPrinter(t)})
				if v := registry(t).Decide(out); v.Lead != contract.PrereqMissing || v.Exit != contract.ExitHuman {
					t.Fatalf("%s: got %+v", path, v)
				}
			}
		}
	}
	t.Run("missing", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		check(t)
	})
	t.Run("older release", func(t *testing.T) {
		fake(t, "5.12.0", "exit 9", "exit 9")
		check(t)
	})
}

// TestPrivateFolder proves that the shadows load first, and that qalc never sees the folder of the user.
func TestPrivateFolder(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	fake(t, "5.13.1", `{ echo "$QALCULATE_USER_DIR"; echo "$*"; while read -r l; do echo "$l"; done < "$3"; read -r r < "$QALCULATE_USER_DIR/rates.json"; echo "$r"; [ -e "$QALCULATE_USER_DIR/qalc.cfg" ] && echo leaked; } > '`+seen+"'; "+four, plain)
	user := os.Getenv("QALCULATE_USER_DIR")
	for name, text := range map[string]string{"rates.json": "new rates\n", "qalc.cfg": "state\n"} {
		if err := os.WriteFile(filepath.Join(user, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if out := run(t, "calculate", []string{"-1 + 5"}, map[string]string{"base": "16"}); len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
	data, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSpace(string(data)), "\n")
	private := got[0]
	want := []string{
		private, "+u8 -f " + private + "/shadows -m 10000 -b 16 -s twos off -s fractions off -- -1 + 5",
		`function command error("ncly refuses this function")`, `function export error("ncly refuses this function")`, `function plot error("ncly refuses this function")`, "new rates",
	}
	if private == user || !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	if _, err := os.Stat(private); !os.IsNotExist(err) {
		t.Fatalf("the private folder stays: %v", err)
	}
	if entries, _ := os.ReadDir(user); len(entries) != 2 {
		t.Fatalf("the user folder changed: %v", entries)
	}
}

func TestWarnings(t *testing.T) {
	fake(t, "5.13.1", "echo 'It has been 88 days since the exchange rates last were updated.'; echo 'warning: odd'; "+four, plain)
	out := run(t, "calculate", []string{"1 + 3"}, nil)
	if len(out.Errors) != 0 || len(out.Warnings) != 2 || out.Warnings[0].Code != client.CodeNotice || out.Warnings[1].Code != client.CodeOldRates {
		t.Fatalf("%+v", out)
	}
	if !strings.Contains(out.Warnings[1].Message, "88") {
		t.Fatalf("%q", out.Warnings[1].Message)
	}
}

func TestCommaNotice(t *testing.T) {
	fake(t, "5.13.1", "echo '3,14 = [3  14]'", "echo '[3  14]'")
	if out := run(t, "calculate", []string{"3,14"}, nil); len(out.Warnings) != 1 || out.Warnings[0].Code != client.CodeNotice {
		t.Fatalf("%+v", out)
	}
}

// TestLongBases proves that a number past the precision is never called exact.
func TestLongBases(t *testing.T) {
	for digits, want := range map[int]bool{100: false, 101: true} {
		fake(t, "5.13.1", "echo 'x = 0 = 0 = -"+strings.Repeat("9", digits)+" = 0'", "echo '0 = 0 = -"+strings.Repeat("9", digits)+" = 0'")
		if out := run(t, "bases", []string{"x"}, nil); len(out.Errors) != 0 || out.Data.(fields)["approximate"] != want {
			t.Fatalf("%d digits: %+v", digits, out)
		}
	}
}

// TestScriptPaths proves that run opens the same file as the system, and not a path cleaned as text.
func TestScriptPaths(t *testing.T) {
	base := t.TempDir()
	t.Chdir(base)
	if err := os.MkdirAll("far/inner", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("far/inner", "link"); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{"far/a.qalc": "1 + 3\n", "a.qalc": "command\n", "-a.qalc": "1 + 3\n"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fake(t, "5.13.1", four+"; echo '"+marker+"'", plain+"; echo '"+marker+"'")
	for _, path := range []string{"link/../a.qalc", "-a.qalc"} {
		if out := run(t, "run", []string{path}, nil); len(out.Errors) != 0 {
			t.Fatalf("%s: %+v", path, out)
		}
	}
	if out := run(t, "run", []string{"missing/../a.qalc"}, nil); len(out.Errors) != 1 || out.Errors[0].Code != client.CodeFileNotFound {
		t.Fatalf("%+v", out)
	}
}

func TestRunLines(t *testing.T) {
	script := write(t, "a.qalc", "# start\nv := 4\n\nv + 1\n")
	fake(t, "5.13.1", "echo '"+marker+"'; echo 'v + 1 = 5'; echo '"+marker+"'", "echo '"+marker+"'; echo 5; echo '"+marker+"'")
	out := run(t, "run", []string{script}, nil)
	data := out.Data.(fields)
	items := data["lines"].([]fields)
	if len(out.Errors) != 0 || data["last_number"] != 5.0 || data["result_count"] != 1 || len(items) != 2 || items[1]["line"] != 4 || items[1]["result"] != "5" {
		t.Fatalf("%+v", out)
	}
}

func TestText(t *testing.T) {
	end := "; echo; echo 'For more information about a specific function, variable'"
	for _, tc := range []struct{ path, arg, full, terse, want string }{
		{"calculate", "1 + 3", four, plain, "4\n"},
		{"bases", "4", "echo '4 = 0100 = 04 = 4 = 0x4'", "echo '0100 = 04 = 4 = 0x4'", "Binary: 0100\nOctal: 04\nDecimal: 4\nHexadecimal: 0x4\n"},
		{"bases", "0-5", "echo '0 - 5 = 1111 1011 = -05 = -5 = -0x5'", "echo '1111 1011 = -05 = -5 = -0x5'", "Binary: 1111 1011\nOctal: -05\nDecimal: -5\nHexadecimal: -0x5\n"},
		{"functions", "sin", "printf 'sin / sine (Sine (x))\\tabs\\n'" + end, "", "sin / sine: Sine (x)\nabs\n"},
		{"units", "zorg", "echo 'No matching item found.'", "", "Nothing matches.\n"},
		{"info", "m", "printf '\\nUnit:\\t\\tMeter\\nNames:\\tm\\n\\nPrefix\\nNames:\\tm / milli\\n'", "", "unit: Meter\nNames:\tm\nprefix\nNames:\tm / milli\n"},
	} {
		fake(t, "5.13.1", tc.full, tc.terse+":")
		if tc.terse != "" {
			fake(t, "5.13.1", tc.full, tc.terse)
		}
		var stdout bytes.Buffer
		path := "qalculate " + tc.path
		out := Provider.Handlers[path](t.Context(), provider.Call{Path: path, Args: []string{tc.arg}, Stdout: &stdout, Printer: testPrinter(t)})
		if len(out.Errors) != 0 || stdout.String() != tc.want {
			t.Fatalf("%s: %+v %q", tc.path, out, stdout.String())
		}
	}
}

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	started, kept := filepath.Join(dir, "started"), write(t, "kept.txt", "kept\n")
	fake(t, "5.13.1", ": > '"+started+"'; exec /bin/sleep 10", plain)
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		_ = os.Remove(started)
		printer := testPrinter(t)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: started, Signal: tc.signal, Want: tc.want, Paths: []string{kept}},
			func(ctx context.Context) contract.Outcome {
				return handleCalculate(ctx, provider.Call{Path: "qalculate calculate", Args: []string{"1 + 3"}, JSON: true, Printer: printer})
			})
	}
}
