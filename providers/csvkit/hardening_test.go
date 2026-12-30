package csvkit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/csvkit/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDialectValidation(t *testing.T) {
	c, r := fixture(t, "dialect")
	fake(t, "csvsql", `printf 'CREATE TABLE data (city VARCHAR);\n'`)
	for _, bad := range []string{"bogus", "postgres", "SQLITE"} {
		c.Args = []string{c.Args[0], bad}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodeInput, Exit: 2}, filepath.Dir(c.Args[0]))
	}
	for _, good := range []string{"sqlite", "mysql", "postgresql", "oracle", "mssql"} {
		c.Args = []string{c.Args[0], good}
		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
			t.Fatalf("%s: %+v", good, got)
		}
	}
}

func TestGroupsValidation(t *testing.T) {
	c, r := fixture(t, "groups")
	other := filepath.Join(filepath.Dir(c.Args[0]), "other.csv")
	if err := os.WriteFile(other, []byte("city\nLima\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, "csvstack", `printf 'group,city\none,Rome\ntwo,Lima\n'`)
	for _, bad := range []string{"onlyone", "a,b,c", ",b", "a, "} {
		c.Args = []string{c.Args[0], bad, other}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodeInput, Exit: 2}, filepath.Dir(c.Args[0]))
	}
	c.Args = []string{c.Args[0], "one,two", other}
	if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
		t.Fatal(got)
	}
}

func TestDelimitOptionsAndErrors(t *testing.T) {
	c, r := fixture(t, "delimit")
	c.Args = append(c.Args, ";")
	fake(t, "csvformat", `case "$*" in
	*"--out-quotechar=' --out-quoting=1 --out-escapechar=! --out-lineterminator=| --out-no-doublequote"*) printf 'city|Rome|' ;;
	*) echo "unexpected args: $*" >&2; exit 1 ;;
	esac`)
	c.Flags = map[string]string{
		"quote":          "'",
		"quoting":        "1",
		"escape":         "!",
		"terminator":     "|",
		"no-doublequote": "true",
	}
	if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
		t.Fatal(got)
	}
	c.Flags = map[string]string{"quoting": "6"}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodeInput, Exit: 2}, filepath.Dir(c.Args[0]))

	c.Flags = map[string]string{"no-doublequote": "true"}
	fake(t, "csvformat", `echo 'Error: need to escape, but no escapechar set' >&2; exit 1`)
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodeInput, Exit: 2}, filepath.Dir(c.Args[0]))
}

func TestFixedAndFromKeyErrors(t *testing.T) {
	c, _ := fixture(t, "fixed")
	dir := filepath.Dir(c.Args[0])
	fixed := filepath.Join(dir, "fixed.txt")
	badSchema := filepath.Join(dir, "bad.csv")
	goodSchema := filepath.Join(dir, "good.csv")
	if err := os.WriteFile(fixed, []byte("Rome007\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badSchema, []byte("foo,bar\n1,2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goodSchema, []byte("column,start,length\ncity,x,4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, "in2csv", `exit 1`)
	c.Args = []string{fixed, badSchema}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodeInput, Exit: 2}, dir)

	fake(t, "in2csv", `echo "ValueError: Error reading schema at line 2: invalid literal for int()" >&2; exit 1`)
	c.Args = []string{fixed, goodSchema}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodeInput, Exit: 2}, dir)

	fk, _ := fixture(t, "from-key")
	fkDir := filepath.Dir(fk.Args[0])
	nested := filepath.Join(fkDir, "nested.json")
	if err := os.WriteFile(nested, []byte(`{"rows":[{"id":"1"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	fk.Args = []string{nested, "missing"}
	fake(t, "in2csv", `echo "KeyError: 'missing'" >&2; exit 1`)
	providertest.Refuses(t, Provider, fk, contract.Verdict{Lead: client.CodeInput, Exit: 2}, fkDir)
}

func TestStderrOnExitZero(t *testing.T) {
	c, r := fixture(t, "cut")
	c.Args = append(c.Args, "city")
	dir := filepath.Dir(c.Args[0])
	dest := filepath.Join(dir, "out.csv")
	c.Flags = map[string]string{"output": dest}

	fake(t, "csvcut", `echo 'warning: benign stderr' >&2; printf 'city\nRome\n'`)
	if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
		t.Fatal(got)
	}
	if b, err := os.ReadFile(dest); err != nil || string(b) != "city\nRome\n" {
		t.Fatal(string(b), err)
	}
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}

	fake(t, "csvcut", `echo 'warning: truncated' >&2; printf 'city\n'`)
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("truncated exit-0 wrote output")
	}
}

func TestOutputConflictInHandler(t *testing.T) {
	c, r := fixture(t, "cut")
	c.Args = append(c.Args, "city")
	dir := filepath.Dir(c.Args[0])
	dest := filepath.Join(dir, "target.csv")
	if err := os.WriteFile(dest, []byte("before\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Flags = map[string]string{"output": dest, "force": "true"}
	fake(t, "csvcut", "/bin/rm -f '"+dest+"' && printf 'competing\\n' > '"+dest+"'\nprintf 'city\\nRome\\n'")
	if got := r.Decide(handle(t.Context(), c)); got.Lead != client.CodeOutputConflict || got.Exit != 1 {
		t.Fatal(got)
	}
	if b, err := os.ReadFile(dest); err != nil || string(b) != "competing\n" {
		t.Fatal(string(b), err)
	}
}
