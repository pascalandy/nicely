package clamav

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/clamav/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fakeHead reads the options of a call. As in clamscan, --stdout moves the errors off stderr. say gives a verdict to the first file, and total ends the scan.
const fakeHead = `#!/bin/sh
[ "$1" = --version ] && { echo "ClamAV 1.5.5/27800/Fri Dec 25 09:00:00 2026"; exit 0; }
for a; do case "$a" in
--file-list=*) list=${a#*=} ;;
--tempdir=*) temp=${a#*=} ;;
--copy=*) copy=${a#*=} ;;
--stdout) exec 2>&1 ;;
esac; done
IFS= read -r first < "$list"
say() { echo "$first: $1"; }
total() { printf '\n----------- SCAN SUMMARY -----------\nKnown viruses: %s\nEngine version: 1.5.5\n' "$1"; }
`

const infected = "say 'Test.Alpha FOUND'; total 1; exit 1"

func fake(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "clamscan"), []byte(fakeHead+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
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

func write(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// run calls a handler in JSON mode.
func run(t *testing.T, path string, flags map[string]string, args ...string) contract.Outcome {
	t.Helper()
	return Provider.Handlers[path](t.Context(), provider.Call{Path: path, Args: args, Flags: flags, JSON: true, Printer: testPrinter(t)})
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

// TestScanAccountsForEachFile gives a verdict to each file, although clamscan exits 1 as for a full scan.
func TestScanAccountsForEachFile(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, name := range []string{"-a: OK", "b", "c", "d", "tree/e", "tree/sub/f", "x.zip", "y.zip"} {
		write(t, name, name)
	}
	if err := os.Symlink("../b", "tree/link"); err != nil {
		t.Fatal(err)
	}
	fake(t, `n=0; while IFS= read -r f; do case $n in
0) echo "$f: Test.Alpha FOUND"; echo "$f: Test.Alpha FOUND"; echo "$f: Test.Body FOUND" ;;
1) echo "$f: Access denied" ;;
2) echo "$f: Heuristics.Limits.Exceeded.MaxFileSize FOUND"; echo "$f: Virus(es) detected ERROR" ;;
4) echo "$f: OK" ;;
5) echo "$f: Heuristics.Encrypted.Zip FOUND" ;;
6) echo "$f: Heuristics.Encrypted.Zip FOUND"; echo "$f: Test.Body FOUND" ;;
esac; n=$((n+1)); done < "$list"; echo '***  The virus database is older than 7 days!  ***' >&2; total 5; exit 1`)
	out := run(t, "clamav scan", nil, "-a: OK", "b", "c", "d", "tree", "x.zip", "y.zip")
	if v := registry(t).Decide(out); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
		t.Fatalf("got %+v", v)
	}
	codes := []contract.Code{"", client.CodePermissionDenied, client.CodeScanLimit, contract.Runtime, "", client.CodeEncrypted, ""}
	for i, item := range out.Results {
		got := contract.Code("")
		if len(item.Errors) > 0 {
			got = item.Errors[0].Code
		}
		if got != codes[i] {
			t.Errorf("result %d: got %q, want %q", i, got, codes[i])
		}
	}
	data := out.Data.(fields)
	for key, want := range map[string]int{"files": 7, "infected": 2, "clean": 1, "failed": 4, "skipped": 2, "listed": 7, "match_count": 3} {
		if data[key] != want {
			t.Errorf("%s: got %v, want %d", key, data[key], want)
		}
	}
	if got := out.Results[0].Data.(fields)["matches"].([]string); !slices.Equal(got, []string{"Test.Alpha", "Test.Body"}) {
		t.Errorf("matches: %v", got)
	}
	if len(out.Warnings) != 1 || out.Warnings[0].Code != client.WarningDatabaseOld {
		t.Errorf("warnings: %+v", out.Warnings)
	}
	if out := run(t, "clamav scan", map[string]string{"infected": "true"}, "-a: OK", "tree"); len(out.Results) != 2 {
		t.Errorf("--infected lists %d results", len(out.Results))
	}
}

// TestAllMatches finds a second signature only when the call passes the flag on.
func TestAllMatches(t *testing.T) {
	bad := write(t, filepath.Join(t.TempDir(), "bad.txt"), "bad")
	fake(t, `case "$*" in *--allmatch*) say 'Test.Body FOUND' ;; esac; `+infected)
	for flag, want := range map[string]int{"true": 2, "false": 1} {
		if data, ok := run(t, "clamav scan", map[string]string{"all-matches": flag}, bad).Data.(fields); !ok || data["match_count"] != want {
			t.Errorf("%s: %+v", flag, data)
		}
	}
}

// TestCertificates keeps the installed certificates for a signed database only.
func TestCertificates(t *testing.T) {
	dir := t.TempDir()
	bad := write(t, filepath.Join(dir, "bad.txt"), "bad")
	write(t, filepath.Join(dir, "plain/rules.hsb"), "x")
	write(t, filepath.Join(dir, "signed/rules.hsb"), "x")
	write(t, filepath.Join(dir, "signed/daily.CVD"), "x")
	// The fake finds a virus when the call replaces the certificates.
	fake(t, `case "$*" in *--cvdcertsdir=*) `+infected+` ;; *) say OK; total 1 ;; esac`)
	for name, want := range map[string]int{"plain": 1, "plain/rules.hsb": 1, "signed": 0, "signed/daily.CVD": 0} {
		out := run(t, "clamav scan", map[string]string{"database": filepath.Join(dir, name)}, bad)
		if data, ok := out.Data.(fields); !ok || data["infected"] != want {
			t.Errorf("%s: %+v", name, out)
		}
	}
}

func TestInspect(t *testing.T) {
	bad := write(t, filepath.Join(t.TempDir(), "bad.zip"), "bad")
	temp := filepath.Join(t.TempDir(), "odd[1]*")
	if err := os.Mkdir(temp, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", temp)
	hash := strings.Repeat("a", 64)
	fake(t, `/bin/mkdir "$temp/a"; echo '{"FileName":"0","FilePath":"/x","FileSize":3,"FileType":"CL_TYPE_ZIP","sha2-256":"`+hash+
		`","ContainedObjects":[{"FilePath":"/y","ContainedObjects":[{"FileName":"in"}]}]}' > "$temp/a/metadata.json"; `+infected)
	out := run(t, "clamav inspect", nil, bad)
	if len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
	data := out.Data.(fields)
	text, err := json.Marshal(data["metadata"])
	want := `{"ContainedObjects":[{"ContainedObjects":[{"FileName":"in"}]}],"FileName":"bad.zip","FileSize":3,"FileType":"CL_TYPE_ZIP","sha2-256":"` + hash + `"}`
	if err != nil || string(text) != want {
		t.Errorf("metadata: %s %v", text, err)
	}
	if data["contained_files"] != 2 || data["bytes"] != int64(3) || data["sha256"] != hash || data["infected"] != true {
		t.Errorf("data: %+v", data)
	}
}

func TestText(t *testing.T) {
	bad := write(t, filepath.Join(t.TempDir(), "bad.txt"), "bad")
	fake(t, infected)
	var stdout bytes.Buffer
	out := handleScan(t.Context(), provider.Call{Path: "clamav scan", Args: []string{bad}, Stdout: &stdout, Printer: testPrinter(t)})
	if len(out.Errors) != 0 || !strings.Contains(stdout.String(), "infected, Test.Alpha") || !strings.Contains(stdout.String(), "Infected: 1.") {
		t.Fatalf("%+v %q", out, stdout.String())
	}
}
