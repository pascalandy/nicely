package csvkit

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/csvkit/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDocumentPaths(t *testing.T) {
	c, r := fixture(t, "cut")
	root := t.TempDir()
	t.Chdir(root)
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("?#%", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("-input.csv", []byte("city\nRome\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Args = []string{"-input.csv", "city"}
	fake(t, "csvcut", `[ "$3" = "./-input.csv" ] || exit 1
printf 'city\nRome\n'`)
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for _, path := range []string{"link/../ok.csv", "-data.csv", "?#%/out?#%.csv"} {
		c.Flags = map[string]string{"output": path, "dry-run": "true"}
		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
			t.Fatal(path, got)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("dry run wrote a file")
		}
		delete(c.Flags, "dry-run")
		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
			t.Fatal(path, got)
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatal(path, info, err)
		}
		b, err := os.ReadFile(path)
		if err != nil || string(b) != "city\nRome\n" {
			t.Fatal(string(b), err)
		}
	}
	if _, err := os.Stat("real/ok.csv"); err != nil {
		t.Fatal(err)
	}
	c.Flags = map[string]string{"output": "missing/../bad.csv"}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodeInput, Exit: 2}, root)
}

func TestTruncatedSuccessAndRace(t *testing.T) {
	c, r := fixture(t, "cut")
	c.Args = append(c.Args, "city")
	dir := filepath.Dir(c.Args[0])
	path := filepath.Join(dir, "out.csv")
	c.Flags = map[string]string{"output": path}
	fake(t, "csvcut", `printf 'city\n"Ro'`)
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
	fake(t, "csvcut", `printf "city\n"`)
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
	fake(t, "csvcut", "printf other > '"+path+"'\nprintf 'city\\nRome\\n'")
	if got := r.Decide(handle(t.Context(), c)); got.Lead != contract.ConfirmationRequired {
		t.Fatal(got)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "other" {
		t.Fatal(string(data), err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 {
		t.Fatal(files, err)
	}
}

func TestQueryRule(t *testing.T) {
	c, _ := fixture(t, "query")
	fake(t, "csvsql", "exit 1")
	for _, sql := range []string{"DROP TABLE data", "SELECT 1; SELECT 2", "values (1)"} {
		c.Args = []string{c.Args[0], sql}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodeInput, Exit: 2}, filepath.Dir(c.Args[0]))
	}
}

func TestDocumentLimit(t *testing.T) {
	c, r := fixture(t, "cut")
	c.Args = append(c.Args, "city")
	path := filepath.Join(t.TempDir(), "big.csv")
	if err := os.WriteFile(path, []byte("city\n"+strings.Repeat("x", 8<<20)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, "csvcut", "exec /bin/cat '"+path+"'")
	if got := r.Decide(handle(t.Context(), c)); got.Lead != client.CodeLimit || got.Exit != 2 {
		t.Fatal(got)
	}
	dest := path + ".out"
	c.Flags = map[string]string{"output": dest}
	if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
		t.Fatal(got)
	}
	if info, err := os.Stat(dest); err != nil || info.Size() != (8<<20)+6 {
		t.Fatal(info, err)
	}
}

func TestEmptyPathBothModes(t *testing.T) {
	c, _ := fixture(t, "cut")
	c.Args = append(c.Args, "city")
	c.Flags = map[string]string{"output": c.Args[0] + ".out"}
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, filepath.Dir(c.Args[0]))
}

func TestDiagnosticRules(t *testing.T) {
	cases := []struct {
		job, bin, pattern string
		extra             []string
		code              contract.Code
	}{
		{"cut", "csvcut", "ColumnIdentifierError:", []string{"city"}, client.CodeInput},
		{"delimit", "csvformat", "need to escape, but no escapechar set", []string{";"}, client.CodeInput},
		{"cut", "csvcut", "KeyError: missing", []string{"city"}, client.CodeInput},
		{"regex", "csvgrep", "PatternError:", []string{"city", "a"}, client.CodeRegex},
		{"keyed", "csvjson", "is not unique in the key column", []string{"city"}, client.CodeKey},
		{"query", "csvsql", "no such table:", []string{"SELECT 1"}, client.CodeSQL},
		{"query", "csvsql", "no such column:", []string{"SELECT 1"}, client.CodeSQL},
		{"query", "csvsql", "syntax error", []string{"SELECT 1"}, client.CodeSQL},
		{"ndjson", "in2csv", "JSONDecodeError:", nil, client.CodeJSON},
		{"convert", "in2csv", "BadZipFile:", nil, client.CodeWorkbook},
		{"sheet", "in2csv", "KeyError: Worksheet absent", []string{"absent"}, client.CodeSheet},
		{"cut", "csvcut", `Your file is not "utf-8-sig" encoded`, []string{"city"}, client.CodeEncoding},
	}
	for _, tc := range cases {
		c, r := fixture(t, tc.job)
		c.Args = append(c.Args, tc.extra...)
		fake(t, tc.bin, "echo '"+tc.pattern+"' >&2; exit 1")
		if got := r.Decide(handle(t.Context(), c)); got.Lead != tc.code || got.Exit != 2 {
			t.Fatalf("%s (%s): %+v", tc.job, tc.pattern, got)
		}
	}
}

func TestChecks(t *testing.T) {
	c, _ := fixture(t, "check")
	fake(t, "csvclean", `printf 'line_number,msg,a,b\n1,"Expected 2 columns, found 1 columns",x,\n' >&2; exit 1`)
	result := handle(t.Context(), c)
	if len(result.Errors) > 0 || result.Data.(fields)["passed"] != false || result.Data.(fields)["issues"] != 1 {
		t.Fatal(result)
	}
}

func TestSortUsesPermutation(t *testing.T) {
	c, _ := fixture(t, "sort")
	if err := os.WriteFile(c.Args[0], []byte("id,n\n007,10\n001,2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Args = append(c.Args, "n")
	fake(t, "csvsort", `printf 'id,n,__csvkit_order__\n1,2,row-2\n7,10,row-1\n'`)
	result := handle(t.Context(), c)
	if len(result.Errors) > 0 || result.Data.(fields)["output"] != "id,n\n001,2\n007,10\n" {
		t.Fatal(result)
	}
}

func TestDropAll(t *testing.T) {
	c, r := fixture(t, "drop")
	c.Args = append(c.Args, "1")
	fake(t, "csvcut", `printf '\n\n'`)
	if got := r.Decide(handle(t.Context(), c)); got.Lead != client.CodeColumns || got.Exit != 2 {
		t.Fatal(got)
	}
}
