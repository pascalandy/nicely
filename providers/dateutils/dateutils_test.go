package dateutils

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/dateutils/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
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

// probing is a run of the client that adds nothing, to see how dateadd reads the values.
const probing = `case "$*" in *+0d) probe=1;; *) probe=;; esac
echo_lines() { while IFS= read -r line; do echo "$line"; done; }
`

// fake installs a dateadd that answers its version, adds its arguments to the returned file, then runs body.
func fake(t *testing.T, version, body string) string {
	t.Helper()
	bin := t.TempDir()
	seen := filepath.Join(bin, "seen")
	script := "#!/bin/sh\n[ \"$1\" = --version ] && { echo 'dateadd " + version + "'; exit 0; }\necho \"$*\" >> '" + seen + "'\n" + probing + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "dateadd"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return seen
}

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func run(t *testing.T, name string, args []string, flags map[string]string, formats ...string) contract.Outcome {
	t.Helper()
	call := provider.Call{
		Path: "dateutils " + name, Args: args, Flags: flags, Lists: map[string][]string{"input-format": formats},
		JSON: true, Printer: testPrinter(t),
	}
	return Provider.Handlers[call.Path](t.Context(), call)
}

func answer(t *testing.T, out contract.Outcome) fields {
	t.Helper()
	data, ok := out.Data.(fields)
	if !ok || len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
	return data
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestPrerequisite(t *testing.T) {
	file := write(t, "2026-01-31\n")
	calls := map[string][]string{"add": {"2026-01-31", "1d"}, "add-list": {file, "1d"}, "add-text": {file, "1d"}, "add-durations": {"2026-01-31", file}}
	check := func(t *testing.T) {
		for name, args := range calls {
			for _, json := range []bool{true, false} {
				path := "dateutils " + name
				out := Provider.Handlers[path](t.Context(), provider.Call{Path: path, Args: args, JSON: json, Printer: testPrinter(t)})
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
		fake(t, "0.4.10", "exit 9")
		check(t)
	})
}

// TestArguments proves that each flag and each duration reaches dateadd in the form that it reads as the caller means it.
func TestArguments(t *testing.T) {
	const body = `[ "$*" = "-- 2026-01-31T11:30:05 +1rs" ] && { echo 2026-01-31T11:30:06; exit 0; }
[ -n "$probe" ] && { while IFS= read -r line; do echo 2026-01-31T10:00:00; done; exit 0; }; echo 2026-03-02T10:00:00`
	for _, tc := range []struct {
		name    string
		args    []string
		flags   map[string]string
		formats []string
		want    string
	}{
		{"plain", []string{"2026-01-31", "1MO", "2-3w"}, nil, nil, "-- 2026-01-31 +1mo +2d -3w"},
		{"sign holds", []string{"2026-01-31", "-1y2mo+5b"}, nil, nil, "-- 2026-01-31 -1y -2mo +5b"},
		{"many business days", []string{"2026-01-31", "-600b1d"}, nil, nil, "-- 2026-01-31 -250b -250b -100b -1d"},
		{"more business days", []string{"2026-01-31", "600b"}, nil, nil, "-- 2026-01-31 +600b"},
		{"time", []string{"2026-01-31T10:00", "1h30m5s1rs"}, nil, nil, "-- 2026-01-31T10:00 +1h +30m +5s +1rs"},
		{"seconds since the epoch", []string{"@0", "1d"}, nil, nil, "-- 1970-01-01T00:00:00Z +1d"},
		{
			"flags",
			[]string{"31/01", "1d"},
			map[string]string{"format": "%F %T", "base": "2026-05-05", "from-zone": "Asia/Tokyo", "zone": "America/Toronto"},
			[]string{"%d/%m", "%F"},
			"--input-format=%d/%m\x01 --input-format=%F\x01 --base=2026-05-05 --from-zone=Asia/Tokyo --format=%F %T --zone=America/Toronto -- 31/01\x01 +1d",
		},
	} {
		seen := fake(t, "0.4.11", body)
		answer(t, run(t, "add", tc.args, tc.flags, tc.formats...))
		got, err := os.ReadFile(seen)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(string(got)), "\n")
		if last := lines[len(lines)-1]; last != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, last, tc.want)
		}
	}
}

func TestAdd(t *testing.T) {
	fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; echo 2461101.500000; exit 2`)
	out := run(t, "add", []string{"2026-02-28", "1", "d"}, nil)
	if v := registry(t).Decide(out); v != (contract.Verdict{Lead: client.CodeInvalidDuration, Exit: contract.ExitUsage}) {
		t.Fatalf("a unit after a space: %+v", v)
	}
	out = run(t, "add", []string{"2026-02-28", "2d"}, map[string]string{"format": "jdn"})
	data := answer(t, out)
	if data["number"] != 2461101.5 || data["length"] != 14 || data["adjusted"] != true || len(out.Warnings) != 1 || out.Warnings[0].Code != client.CodeDateAdjusted {
		t.Fatalf("%+v", out)
	}
	fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; echo February`)
	for _, locale := range []string{"en_US", "en_GB", "en_CA", "en_AU"} {
		data := answer(t, run(t, "add", []string{"2026-01-31", "1d"}, map[string]string{"locale": locale, "format": "%B"}))
		if data["result"] != "February" {
			t.Fatalf("%s: %+v", locale, data)
		}
	}
}

func TestText(t *testing.T) {
	path := write(t, "2026-01-31\n")
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"add":           {[]string{"2026-01-31", "0d"}, "2026-01-31\n"},
		"add-list":      {[]string{path, "0d"}, "2026-01-31\n"},
		"add-text":      {[]string{write(t, "no date\n"), "0d"}, "no date\n"},
		"add-durations": {[]string{"2026-01-31", write(t, "0d\n")}, "2026-01-31\n"},
	} {
		fake(t, "0.4.11", `case "$*" in *"-- 2026-01-31 +0d"|*"-- 2026-01-31") echo 2026-01-31;; *) echo_lines;; esac`)
		var stdout bytes.Buffer
		full := "dateutils " + name
		out := Provider.Handlers[full](t.Context(), provider.Call{Path: full, Args: tc.args, Stdout: &stdout, Printer: testPrinter(t)})
		if len(out.Errors) != 0 || stdout.String() != tc.want {
			t.Fatalf("%s: %+v %q", name, out, stdout.String())
		}
	}
}

// TestPaths proves that the client opens the path as written, not a path cleaned as text.
func TestPaths(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("far/inner", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("far/inner", "link"); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{"far/d.txt": "2026-01-31\n", "d.txt": "wrong\n", "-d.txt": "2026-01-31\n"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fake(t, "0.4.11", "echo_lines")
	for _, path := range []string{"link/../d.txt", "-d.txt"} {
		if data := answer(t, run(t, "add-list", []string{path, "1d"}, nil)); data["count"] != 1 {
			t.Fatalf("%s: %+v", path, data)
		}
	}
}

func TestCancels(t *testing.T) {
	path := write(t, "2026-01-31\n")
	started := filepath.Join(t.TempDir(), "started")
	fake(t, "0.4.11", ": > '"+started+"'; exec /bin/sleep 10")
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		_ = os.Remove(started)
		printer := testPrinter(t)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: started, Signal: tc.signal, Want: tc.want, Paths: []string{path}},
			func(ctx context.Context) contract.Outcome {
				name := "dateutils add-list"
				return Provider.Handlers[name](ctx, provider.Call{Path: name, Args: []string{path, "1d"}, JSON: true, Printer: printer})
			})
	}
}
