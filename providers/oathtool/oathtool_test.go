package oathtool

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
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// rfcHex is the public test key of RFC 4226.
const rfcHex = "3132333435363738393031323334353637383930\n"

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

// fake installs an oathtool that answers its version, writes its arguments in the returned file, then runs body.
func fake(t *testing.T, version, body string) string {
	t.Helper()
	bin := t.TempDir()
	seen := filepath.Join(bin, "seen")
	script := "#!/bin/sh\n[ \"$1\" = --version ] && { echo 'oathtool (OATH Toolkit) " + version + "'; exit 0; }\necho \"$*\" > '" + seen + "'\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "oathtool"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return seen
}

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "key.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func run(t *testing.T, path string, args []string, flags map[string]string) contract.Outcome {
	t.Helper()
	call := provider.Call{Path: "oathtool " + path, Args: args, Flags: flags, JSON: true, Printer: testPrinter(t)}
	return Provider.Handlers[call.Path](t.Context(), call)
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestPrerequisite(t *testing.T) {
	key := write(t, rfcHex)
	check := func(t *testing.T) {
		for path := range Provider.Handlers {
			for _, json := range []bool{true, false} {
				out := Provider.Handlers[path](t.Context(), provider.Call{Path: path, Args: []string{key, "755224"}, JSON: json, Printer: testPrinter(t)})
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
		fake(t, "2.6.14", "exit 9")
		check(t)
	})
}

// TestArguments proves that each flag reaches oathtool, and that the key itself never does.
func TestArguments(t *testing.T) {
	key := write(t, rfcHex)
	for _, tc := range []struct {
		path, body, want string
		args             []string
		flags            map[string]string
	}{
		{"hotp generate", "echo 84755224; echo 94287082", "--hotp --counter=7 --digits=8 --base32 --window=1 -- @KEY", []string{key}, map[string]string{"counter": "7", "count": "2", "digits": "8", "base32": "true"}},
		{"hotp check", "echo 3", "--hotp --counter=0 --hex --window=10 -- @KEY 969429", []string{key, "969429"}, map[string]string{"window": "10"}},
		{"totp generate", "echo 081804", "--totp=SHA512 --now=@1111111109 --start-time=@30 --time-step-size=60s --digits=6 --hex --window=0 -- @KEY", []string{key}, map[string]string{"algorithm": "sha512", "now": "2005-03-18T01:58:29Z", "start-time": "@30", "step": "60"}},
		{"totp check", "echo 0", "--totp=SHA1 --now=@1111111109 --start-time=@0 --time-step-size=30s --hex --window=0 -- @KEY 081804", []string{key, "081804"}, map[string]string{"now": "2005-03-17T20:58:29-05:00"}},
	} {
		seen := fake(t, "2.6.15", tc.body)
		if out := run(t, tc.path, tc.args, tc.flags); len(out.Errors) != 0 {
			t.Fatalf("%s: %+v", tc.path, out)
		}
		got, err := os.ReadFile(seen)
		if err != nil {
			t.Fatal(err)
		}
		if want := strings.Replace(tc.want, "KEY", key, 1); strings.TrimSpace(string(got)) != want {
			t.Fatalf("%s: got %q, want %q", tc.path, got, want)
		}
	}
}

func TestAnswers(t *testing.T) {
	key := write(t, rfcHex)
	fake(t, "2.6.15", "echo 081804; echo 050471")
	data := run(t, "totp generate", []string{key}, map[string]string{"now": "@1111111109", "count": "2"}).Data.(fields)
	codes := data["codes"].([]fields)
	if data["code"] != "081804" || data["code_number"] != 81804 || data["seconds_left"] != int64(1) || data["time"] != "2005-03-18T01:58:29Z" ||
		len(codes) != 2 || codes[1]["counter"] != int64(37037037) || codes[1]["code"] != "050471" {
		t.Fatalf("%+v", data)
	}
	fake(t, "2.6.15", "echo 3")
	data = run(t, "hotp check", []string{key, "254676"}, map[string]string{"counter": "2", "window": "9"}).Data.(fields)
	if data["valid"] != true || data["matched_counter"] != int64(5) || data["next_counter"] != int64(6) {
		t.Fatalf("%+v", data)
	}
	fake(t, "2.6.15", "echo 755224")
	before := time.Now().Unix()
	data = run(t, "totp generate", []string{key}, nil).Data.(fields)
	at, err := time.Parse(time.RFC3339, data["time"].(string))
	if err != nil || at.Unix() < before || at.Unix() > time.Now().Unix() || data["counter"] != at.Unix()/30 {
		t.Fatalf("%+v %v", data, err)
	}
}

func TestText(t *testing.T) {
	key := write(t, rfcHex)
	for _, tc := range []struct{ path, body, count, want string }{
		{"hotp generate", "echo 055224; echo 287082", "2", "055224\n287082\n"},
		{"totp generate", "echo 755224", "1", "755224\n"},
		{"hotp check", "echo 0", "", "The code is valid. It matches counter 0.\n"},
		{"totp check", "echo 0", "", "The code is valid. Time steps away: 0.\n"},
	} {
		fake(t, "2.6.15", tc.body)
		var stdout bytes.Buffer
		path := "oathtool " + tc.path
		out := Provider.Handlers[path](t.Context(), provider.Call{Path: path, Args: []string{key, "755224"}, Flags: map[string]string{"count": tc.count}, Stdout: &stdout, Printer: testPrinter(t)})
		if len(out.Errors) != 0 || stdout.String() != tc.want {
			t.Fatalf("%s: %+v %q", tc.path, out, stdout.String())
		}
	}
}

// TestKeyPaths proves that oathtool gets the path as written, not a path cleaned as text.
func TestKeyPaths(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("far/inner", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("far/inner", "link"); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{"far/key.txt": rfcHex, "key.txt": "\n", "-key.txt": rfcHex, "-": rfcHex} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"link/../key.txt", "-key.txt", "-"} {
		for _, json := range []bool{true, false} {
			seen := fake(t, "2.6.15", "echo 755224")
			var stdout bytes.Buffer
			name := "oathtool hotp generate"
			out := Provider.Handlers[name](t.Context(), provider.Call{Path: name, Args: []string{path}, JSON: json, Stdout: &stdout, Printer: testPrinter(t)})
			if len(out.Errors) != 0 || !json && stdout.String() != "755224\n" {
				t.Fatalf("%s: %+v %q", path, out, stdout.String())
			}
			if got, err := os.ReadFile(seen); err != nil || !slices.Contains(strings.Fields(string(got)), "@"+path) {
				t.Fatalf("%s: got %q %v", path, got, err)
			}
		}
	}
}

// TestLongPath proves that a long path never hides the reason of a refusal.
func TestLongPath(t *testing.T) {
	fake(t, "2.6.15", "echo 755224")
	dir := filepath.Join(t.TempDir(), strings.Repeat("d", 120))
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if out := run(t, "hotp generate", []string{dir}, nil); len(out.Errors) != 1 || !strings.Contains(out.Errors[0].Message, "is not a regular file.") {
		t.Fatalf("%+v", out)
	}
}

func TestLargestCounter(t *testing.T) {
	fake(t, "2.6.15", "echo 891307")
	data, ok := run(t, "hotp generate", []string{write(t, rfcHex)}, map[string]string{"counter": "9007199254740991"}).Data.(fields)
	if !ok || data["counter"] != int64(9007199254740991) || data["code"] != "891307" {
		t.Fatalf("%+v", data)
	}
}

func TestCancels(t *testing.T) {
	key := write(t, rfcHex)
	started := filepath.Join(t.TempDir(), "started")
	fake(t, "2.6.15", ": > '"+started+"'; exec /bin/sleep 10")
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		_ = os.Remove(started)
		printer := testPrinter(t)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: started, Signal: tc.signal, Want: tc.want, Paths: []string{key}},
			func(ctx context.Context) contract.Outcome {
				path := "oathtool totp check"
				return Provider.Handlers[path](ctx, provider.Call{Path: path, Args: []string{key, "755224"}, JSON: true, Printer: printer})
			})
	}
}
