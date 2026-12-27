package hledger

import (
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
	for _, message := range []string{"This transaction is unbalanced.", "This multi-commodity transaction is unbalanced.", "This is not a valid date, please fix it.", "This regular expression is invalid or unsupported, please correct it:", "Balance assertion failed in assets:cash", "unexpected end of input"} {
		fake(t, "echo 'hledger: Error: "+message+"' >&2; exit 1")
		providertest.Refuses(t, Provider, call, invalid, filepath.Dir(main))
	}
	fake(t, "echo 'no new transactions found in data.journal' >&2")
	providertest.Refuses(t, Provider, call, invalid, filepath.Dir(main))
	call.Path = "hledger catchup"
	call.Args = []string{src, dest}
	providertest.Refuses(t, Provider, call, invalid, filepath.Dir(main))
	if err := os.WriteFile(dest, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}, filepath.Dir(main))
}

const appendEntry = `if [ "$1" = import ]; then
 echo 'entry' >> "${6#journal:}"
fi`

func TestImport(t *testing.T) {
	main := write(t, "main", "; base\n")
	src := write(t, "data", "; new\n")
	dest := main + ".copy"
	fake(t, appendEntry)
	call := provider.Call{Path: "hledger import", Args: []string{main, src, dest}, Printer: testPrinter(t), Flags: map[string]string{"dry-run": "true"}, JSON: true}
	if v := registry(t).Decide(handle(t.Context(), call)); v.Exit != 0 {
		t.Fatal(v)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("dry run created a file")
	}
	delete(call.Flags, "dry-run")
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	if v := registry(t).Decide(handle(t.Context(), call)); v.Exit != 0 {
		t.Fatal(v)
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
}

func TestCompetingWriter(t *testing.T) {
	for _, force := range []bool{false, true} {
		main := write(t, "main", "; base\n")
		src := write(t, "batch", "; new\n")
		dest := main + ".copy"
		call := provider.Call{Path: "hledger import", Args: []string{main, src, dest}, JSON: true, Printer: testPrinter(t)}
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
			t.Fatal(v)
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
