package hledger

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/hledger/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestBatchRefusals(t *testing.T) {
	src := write(t, "batch.journal", "; data\n")
	main := write(t, "main.journal", "; original\n")
	dest := main + ".new"
	call := provider.Call{Path: "hledger import", Args: []string{main, src, dest}, Printer: testPrinter(t)}
	invalid := contract.Verdict{Lead: client.Invalid, Exit: 2}
	for _, message := range []string{
		"This transaction is unbalanced.",
		"This multi-commodity transaction is unbalanced.",
		"This is not a valid date, please fix it.",
		"This regular expression is invalid or unsupported, please correct it:",
		"Balance assertion failed in assets:cash",
		"unexpected end of input",
		`aregister needs an ACCTPAT argument to select an account, but "assets:missing" did not match any account.`,
		"No relevant transactions found. Check your investments query",
		"Need some transactions classed as investment and not pnl, but the pnl query matches any transaction - will be unable to compute the rates of return",
	} {
		fake(t, "echo 'hledger: Error: "+message+"' >&2; exit 1")
		providertest.Refuses(t, Provider, call, invalid, filepath.Dir(main))
	}
	fake(t, "echo 'no new transactions found in data.journal' >&2")
	providertest.Refuses(t, Provider, call, invalid, filepath.Dir(main))
	assertVerdict(t, call, invalid)
	for _, body := range []string{"exit 0", "if [ \"$1\" = import ]; then printf partial >> \"${6#journal:}\"; fi"} {
		fake(t, body)
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.Runtime, Exit: 1}, filepath.Dir(main))
	}
	call.Path = "hledger catchup"
	call.Args = []string{src, dest}
	fake(t, "echo 'no new transactions found in data.journal' >&2")
	providertest.Refuses(t, Provider, call, invalid, filepath.Dir(main))
	assertVerdict(t, call, invalid)
	if err := os.WriteFile(dest, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	confirm := contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}
	providertest.Refuses(t, Provider, call, confirm, filepath.Dir(main))
	assertVerdict(t, call, confirm)
}

const appendEntry = `if [ "$1" = import ]; then
 echo 'entry' >> "${6#journal:}"
fi`

func TestImport(t *testing.T) {
	main := write(t, "main", "; base\n")
	src := write(t, "data", "; new\n")
	dest := main + ".copy"
	fake(t, appendEntry)
	printer := testPrinter(t)
	var plain, quiet bytes.Buffer
	call := provider.Call{Path: "hledger import", Args: []string{main, src, dest}, Printer: printer, Flags: map[string]string{"dry-run": "true"}, JSON: true, Stdout: &quiet}
	if v := registry(t).Decide(handle(t.Context(), call)); v.Exit != 0 || quiet.Len() != 0 {
		t.Fatalf("%+v %q", v, quiet.String())
	}
	call.JSON, call.Stdout = false, &plain
	if v := registry(t).Decide(handle(t.Context(), call)); v.Exit != 0 || plain.Len() == 0 {
		t.Fatalf("%+v %q", v, plain.String())
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("dry run created a file")
	}
	delete(call.Flags, "dry-run")
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	quiet.Reset()
	call.JSON, call.Stdout = true, &quiet
	if v := registry(t).Decide(handle(t.Context(), call)); v.Exit != 0 || quiet.Len() != 0 {
		t.Fatalf("%+v %q", v, quiet.String())
	}
	info, err := os.Stat(dest)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal(info, err)
	}
	for path, want := range map[string]string{main: "; base\n", src: "; new\n", dest: "; base\nentry\n"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatal(path, string(got), err)
		}
	}
	plain.Reset()
	call = provider.Call{Path: "hledger import", Args: []string{main, src, main + ".plain"}, Printer: printer, Stdout: &plain}
	if v := registry(t).Decide(handle(t.Context(), call)); v.Exit != 0 || plain.Len() == 0 {
		t.Fatalf("%+v %q", v, plain.String())
	}
}

func TestCompetingWriter(t *testing.T) {
	for _, jsonMode := range []bool{false, true} {
		for _, force := range []bool{false, true} {
			main := write(t, "main", "; base\n")
			src := write(t, "batch", "; new\n")
			dest := main + ".copy"
			var buf bytes.Buffer
			call := provider.Call{Path: "hledger import", Args: []string{main, src, dest}, JSON: jsonMode, Printer: testPrinter(t), Stdout: &buf}
			want := contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}
			if force {
				if err := os.WriteFile(dest, []byte("old"), 0o600); err != nil {
					t.Fatal(err)
				}
				call.Flags = map[string]string{"force": "true"}
				want = contract.Verdict{Lead: client.Conflict, Exit: 1}
			}
			fake(t, appendEntry+"\necho concurrent > '"+dest+"'")
			if v := registry(t).Decide(handle(t.Context(), call)); v.Lead != want.Lead || v.Exit != want.Exit {
				t.Fatalf("json=%v force=%v: %+v", jsonMode, force, v)
			}
			if jsonMode && buf.Len() != 0 {
				t.Fatalf("json mode wrote stdout: %q", buf.String())
			}
			if b, err := os.ReadFile(dest); err != nil || string(b) != "concurrent\n" {
				t.Fatal(err, string(b))
			}
			files, err := os.ReadDir(filepath.Dir(main))
			if err != nil || len(files) != 2 {
				t.Fatal(files, err)
			}
		}
	}
}

func TestIncludeBoundary(t *testing.T) {
	fake(t, "exit 0")
	for _, tc := range []struct {
		text  string
		valid bool
	}{
		{"; comment\rinclude a.journal", false},
		{"; comment\r!include a.journal", false},
		{"; comment\r\n!include a.journal", false},
		{"; comment\ninclude a.journal", false},
		{"; comment\r2024-01-01 Sale\r    included:sales  5 USD\r    assets\r", true},
		{"!include a.journal", false},
		{"!include\ta.journal", false},
		{"include\u00a0a.journal", false},
		{"\ufeff!include\u00a0a.journal", false},
		{"include a.journal", false},
		{"\ufeffinclude\ta.journal", false},
		{"2024-01-01 Sale\n    included:sales  5 USD\n    assets\n", true},
	} {
		call := provider.Call{Path: "hledger check", Args: []string{write(t, "sample", tc.text)}, Printer: testPrinter(t)}
		if v := registry(t).Decide(handle(t.Context(), call)); (v.Exit == 0) != tc.valid {
			t.Fatal(tc.text, v)
		}
	}
}
