package wireguard

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/wireguard/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// The first iteration of RFC 7748, section 5.2: the scalar 9 on the base point gives basePoint.
// madeHex is the same scalar with the fixed bits that wg genkey sets.
const (
	zeros     = "000000000000000000000000000000000000000000000000000000000000"
	rawHex    = "09" + zeros + "00"
	madeHex   = "08" + zeros + "40"
	basePoint = "422c8e7a6227d7bca1350b3e2bb7279f7897b87bb6854b783c60e80311ae3079"
)

func line(t *testing.T, digits string) string {
	t.Helper()
	raw, err := hex.DecodeString(digits)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(raw) + "\n"
}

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

// fake installs a wg that answers its version, saves its arguments and its stdin, then runs body.
func fake(t *testing.T, version, body string) string {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\n[ \"$1\" = --version ] && { echo 'wireguard-tools v" + version + " - https://example.com/'; exit 0; }\n" +
		"echo \"$*\" > '" + bin + "/args'\n/bin/cat > '" + bin + "/stdin'\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "wg"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return bin
}

// good answers each verb with a right key.
func good(t *testing.T) string {
	t.Helper()
	private, public := strings.TrimSpace(line(t, madeHex)), strings.TrimSpace(line(t, basePoint))
	return "case $1 in pubkey) echo '" + public + "';; *) echo '" + private + "';; esac"
}

func write(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newCall(t *testing.T, verb string, args ...string) provider.Call {
	t.Helper()
	return provider.Call{Path: "wireguard " + verb, Args: args, Flags: map[string]string{}, JSON: true, Printer: testPrinter(t)}
}

func run(t *testing.T, call provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := Provider.Handlers[call.Path](t.Context(), call)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
}

func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, e := range entries {
		list = append(list, e.Name())
	}
	return strings.Join(list, " ")
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

// TestKeys proves the saved bytes, the mode under an open umask, and that no answer holds a key.
func TestKeys(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	private, public := line(t, madeHex), line(t, basePoint)
	for _, json := range []bool{true, false} {
		for verb, want := range map[string]string{"genkey": private, "genpsk": private, "pubkey": public} {
			dir := t.TempDir()
			output := filepath.Join(dir, "new")
			bin := fake(t, "1.0.20260223", good(t))
			call := newCall(t, verb, output)
			stdin := ""
			if verb == "pubkey" {
				call.Args = []string{write(t, filepath.Join(t.TempDir(), "in"), private+"\r\n \n"), output}
				stdin = private
			}
			var stdout bytes.Buffer
			call.JSON, call.Stdout = json, &stdout
			v, data := run(t, call)
			got, err := os.ReadFile(output)
			if err != nil || v.Exit != 0 || string(got) != want || data["bytes_written"] != int64(45) || names(t, dir) != "new" {
				t.Fatalf("%s: %+v %v %v %s", verb, v, data, err, names(t, dir))
			}
			if info, err := os.Stat(output); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("%s: wrong mode %v %v", verb, info.Mode(), err)
			}
			if json == (stdout.Len() != 0) || !json && !strings.Contains(stdout.String(), " key saved in ") {
				t.Errorf("%s: wrong text %q", verb, stdout.String())
			}
			for name, value := range data {
				if text, ok := value.(string); ok && strings.Contains(text, strings.TrimSpace(want)) {
					t.Errorf("%s: %s holds the key", verb, name)
				}
			}
			if strings.Contains(stdout.String(), strings.TrimSpace(want)) {
				t.Errorf("%s: the text holds the key", verb)
			}
			args, _ := os.ReadFile(filepath.Join(bin, "args"))
			sent, _ := os.ReadFile(filepath.Join(bin, "stdin"))
			if string(args) != verb+"\n" || string(sent) != stdin {
				t.Errorf("%s: wg got other arguments or another stdin", verb)
			}
		}
	}
	if now := syscall.Umask(0o022); now != 0o022 {
		t.Errorf("the umask changed to %o", now)
	}
}

func TestUnclamped(t *testing.T) {
	fake(t, "1.0.20260223", good(t))
	dir := t.TempDir()
	for name, tc := range map[string]struct {
		digits  string
		clamped bool
	}{"raw": {rawHex, false}, "made": {madeHex, true}} {
		var stdout bytes.Buffer
		call := newCall(t, "pubkey", write(t, filepath.Join(dir, name), line(t, tc.digits)), filepath.Join(dir, name+".pub"))
		call.JSON, call.Stdout = false, &stdout
		v, data := run(t, call)
		if v.Exit != 0 || data["clamped"] != tc.clamped || strings.Contains(stdout.String(), "does not look like") == tc.clamped {
			t.Errorf("%s: %+v %v %q", name, v, data, stdout.String())
		}
	}
}

// TestPaths covers a dry run, a leading dash, shell characters, and a link before "..".
func TestPaths(t *testing.T) {
	fake(t, "1.0.20260223", good(t))
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	write(t, "-in", line(t, madeHex))
	write(t, "real/in", line(t, madeHex))
	for output, file := range map[string]string{"-x": "-x", "a b;$(date)": "a b;$(date)", "link/../y": "real/y"} {
		for _, args := range [][]string{{"genkey"}, {"pubkey", "-in"}, {"pubkey", "link/../in"}} {
			call := newCall(t, args[0], append(args[1:], output)...)
			call.Flags["dry-run"] = "true"
			v, data := run(t, call)
			checks, _ := data["pending_checks"].([]provider.PendingCheck)
			if v.Exit != 0 || data["overwrite"] != false || len(checks) != 2 || checks[0].ID != "publication.link" || checks[1].ID != "output.private" {
				t.Errorf("dry run of %q: %+v %v", output, v, data)
			}
			if _, err := os.Lstat(file); err == nil {
				t.Fatalf("the dry run wrote %q", file)
			}
			delete(call.Flags, "dry-run")
			if v, _ := run(t, call); v.Exit != 0 {
				t.Errorf("%q: %+v", output, v)
			}
			if err := os.Remove(file); err != nil {
				t.Error(err)
			}
		}
	}
}

func TestPrerequisite(t *testing.T) {
	dir := t.TempDir()
	input := write(t, filepath.Join(dir, "in"), line(t, madeHex))
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for name, set := range map[string]func(*testing.T){
		"missing": func(t *testing.T) { t.Setenv("PATH", t.TempDir()) },
		"older":   func(t *testing.T) { fake(t, "1.0.20250521", "exit 9") },
	} {
		t.Run(name, func(t *testing.T) {
			set(t)
			for _, args := range [][]string{{"genkey"}, {"genpsk"}, {"pubkey", input}} {
				call := newCall(t, args[0], append(args[1:], filepath.Join(dir, "new"))...)
				providertest.Refuses(t, Provider, call, want, dir)
			}
		})
	}
}

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		signal os.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		dir, marker := t.TempDir(), filepath.Join(t.TempDir(), "started")
		fake(t, "1.0.20260223", ": > '"+marker+"'; exec /bin/sleep 60")
		call := newCall(t, "pubkey", write(t, filepath.Join(dir, "in"), line(t, madeHex)), filepath.Join(dir, "new"))
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return Provider.Handlers[call.Path](ctx, call)
		})
	}
}

func TestCompetingWriter(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "new")
	fake(t, "1.0.20260223", "echo other > '"+output+"'\n"+good(t))
	v, _ := run(t, newCall(t, "genkey", output))
	if raw, _ := os.ReadFile(output); v.Lead != client.CodeOutputExists || v.Exit != contract.ExitUsage || string(raw) != "other\n" || names(t, dir) != "new" {
		t.Errorf("%+v %q %s", v, raw, names(t, dir))
	}
}
