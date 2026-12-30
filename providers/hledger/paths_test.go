package hledger

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/hledger/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestPaths(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("real/-book", []byte("; sample\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("target.txt", []byte("kept\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.txt", "dest-link"); err != nil {
		t.Fatal(err)
	}
	fake(t, "exit 1")
	call := provider.Call{Path: "hledger catchup", Printer: testPrinter(t)}
	invalid := contract.Verdict{Lead: client.Invalid, Exit: 2}
	for _, pair := range [][]string{{"link/../-book", "real/-book"}, {"missing/../real/-book", "out"}} {
		call.Args = pair
		providertest.Refuses(t, Provider, call, invalid, dir)
		assertVerdict(t, call, invalid)
	}
	// Symlink destination is rejected even with --dry-run --force.
	call.Args = []string{"real/-book", "dest-link"}
	call.Flags = map[string]string{"dry-run": "true", "force": "true"}
	assertVerdict(t, call, invalid)
	if got, err := os.ReadFile("target.txt"); err != nil || string(got) != "kept\n" {
		t.Fatalf("symlink target changed: %q %v", got, err)
	}
	t.Chdir(filepath.Join(dir, "real"))
	fake(t, "case \"$*\" in *journal:./-book*) echo assets;; *) exit 1;; esac")
	for _, jsonMode := range []bool{false, true} {
		var buf bytes.Buffer
		c := provider.Call{Path: "hledger accounts", Args: []string{"-book"}, JSON: jsonMode, Printer: testPrinter(t), Stdout: &buf}
		if v := registry(t).Decide(handle(t.Context(), c)); v.Exit != 0 {
			t.Fatalf("json=%v: %+v", jsonMode, v)
		}
		if jsonMode && buf.Len() != 0 {
			t.Fatalf("json mode wrote stdout: %q", buf.String())
		}
		if !jsonMode && buf.String() != "assets\n" {
			t.Fatalf("plain mode stdout=%q", buf.String())
		}
	}
}

func TestCheckpoint(t *testing.T) {
	src := write(t, "data.journal", "; sample\n")
	dest := src + ".dates"
	printer := testPrinter(t)
	call := provider.Call{Path: "hledger catchup", Args: []string{src, dest}, Printer: printer}
	for _, body := range []string{
		`for arg do case "$arg" in */data.journal) echo truncated > "${arg%/*}/.latest.data.journal";; esac; done`,
		`for arg do case "$arg" in */data.journal) printf '2024-01-01' > "${arg%/*}/.latest.data.journal";; esac; done`,
		`for arg do case "$arg" in */data.journal) : > "${arg%/*}/.latest.data.journal";; esac; done`,
	} {
		fake(t, body)
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.Runtime, Exit: 1}, filepath.Dir(src))
		assertVerdict(t, call, contract.Verdict{Lead: contract.Runtime, Exit: 1})
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Fatal("published malformed checkpoint")
		}
	}
	fake(t, `for arg do case "$arg" in */data.journal) echo 2024-01-01 > "${arg%/*}/.latest.data.journal";; esac; done`)
	var plain, quiet bytes.Buffer
	plan := provider.Call{Path: "hledger catchup", Args: []string{src, dest}, Flags: map[string]string{"dry-run": "true"}, Printer: printer, Stdout: &plain}
	if v := registry(t).Decide(handle(t.Context(), plan)); v.Exit != 0 || plain.Len() == 0 {
		t.Fatalf("%+v %q", v, plain.String())
	}
	plan.JSON, plan.Stdout = true, &quiet
	if v := registry(t).Decide(handle(t.Context(), plan)); v.Exit != 0 || quiet.Len() != 0 {
		t.Fatalf("%+v %q", v, quiet.String())
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("catchup dry run created file")
	}
	plain.Reset()
	call.Stdout = &plain
	if v := registry(t).Decide(handle(t.Context(), call)); v.Exit != 0 || plain.Len() == 0 {
		t.Fatalf("%+v %q", v, plain.String())
	}
	if b, err := os.ReadFile(dest); err != nil || string(b) != "2024-01-01\n" {
		t.Fatal(err, string(b))
	}
	quiet.Reset()
	call = provider.Call{Path: "hledger catchup", Args: []string{src, src + ".json"}, JSON: true, Printer: printer, Stdout: &quiet}
	if v := registry(t).Decide(handle(t.Context(), call)); v.Exit != 0 || quiet.Len() != 0 {
		t.Fatalf("%+v %q", v, quiet.String())
	}
}
