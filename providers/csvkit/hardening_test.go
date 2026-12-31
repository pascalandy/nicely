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
	c, r := fixture(t, "fixed")
	dir := filepath.Dir(c.Args[0])
	fixed := filepath.Join(dir, "fixed.txt")
	dest := filepath.Join(dir, "out.csv")
	if err := os.WriteFile(fixed, []byte("Rome007\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, "in2csv", `printf 'city,id\nRome,007\n'`)
	zero := filepath.Join(dir, "zero.csv")
	if err := os.WriteFile(zero, []byte("column,start,length\ncity,0,4\nid,4,3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Args = []string{fixed, zero}
	if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
		t.Fatalf("zero-based schema: %+v", got)
	}
	badSchemas := map[string]string{
		"missing-headers":  "foo,bar\n1,2\n",
		"header-only":      "column,start,length\n",
		"zero-length":      "column,start,length\nx,1,0\n",
		"negative-length":  "column,start,length\nx,1,-1\n",
		"negative-start":   "column,start,length\nx,-1,2\n",
		"mixed-origin":     "column,start,length\nx,1,2\ny,0,2\n",
		"bad-start":        "column,start,length\nx,a,2\n",
		"bad-length":       "column,start,length\nx,1,x\n",
		"empty-column":     "column,start,length\n,1,2\n",
		"duplicate-column": "column,start,length\ncity,1,4\ncity,5,3\n",
		"malformed-row":    "column,start,length\ncity,1\n",
		"out-of-bounds":    "column,start,length\nx,1,100\n",
	}
	for name, body := range badSchemas {
		schema := filepath.Join(dir, name+".csv")
		if err := os.WriteFile(schema, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		c.Args = []string{fixed, schema}
		c.Flags = map[string]string{"output": dest}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodeInput, Exit: 2}, dir)
		dry := c
		dry.Flags = map[string]string{"output": dest, "dry-run": "true"}
		if got := r.Decide(handle(t.Context(), dry)); got.Lead != client.CodeInput || got.Exit != 2 {
			t.Fatalf("%s dry-run: %+v", name, got)
		}
	}

	validSchema := filepath.Join(dir, "valid.csv")
	if err := os.WriteFile(validSchema, []byte("column,start,length\ncity,1,4\nid,5,3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string][]byte{
		"empty-input":      []byte(""),
		"whitespace-input": []byte("   \n"),
		"short-second":     []byte("Rome007\nLima\n"),
		"blank-interior":   []byte("Rome007\n\nLima008\n"),
		"invalid-utf8":     {0xff, 0xfe, 'a', 'b', 'c', 'd', 'e', '\n'},
	} {
		in := filepath.Join(dir, name+".txt")
		if err := os.WriteFile(in, body, 0o600); err != nil {
			t.Fatal(err)
		}
		c.Args = []string{in, validSchema}
		c.Flags = map[string]string{"output": dest}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodeInput, Exit: 2}, dir)
	}
	for name, body := range map[string][]byte{
		"bom-line":     []byte("\xef\xbb\xbfRome007\n"),
		"crlf-multi":   []byte("Rome007\r\nLima008\r\n"),
		"unicode-rune": []byte("Été!007\n"),
	} {
		in := filepath.Join(dir, name+".txt")
		if err := os.WriteFile(in, body, 0o600); err != nil {
			t.Fatal(err)
		}
		c.Args = []string{in, validSchema}
		c.Flags = nil
		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
			t.Fatalf("%s: %+v", name, got)
		}
	}

	fk, fkReg := fixture(t, "from-key")
	fkDir := filepath.Dir(fk.Args[0])
	nested := filepath.Join(fkDir, "nested.json")
	if err := os.WriteFile(nested, []byte(`{"rows":[{"id":"1"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	fk.Args = []string{nested, "Worksheet absent"}
	fake(t, "in2csv", `echo "KeyError: 'Worksheet absent'" >&2; exit 1`)
	providertest.Refuses(t, Provider, fk, contract.Verdict{Lead: client.CodeInput, Exit: 2}, fkDir)
	fkDry := fk
	fkDry.Flags = map[string]string{"dry-run": "true"}
	if got := fkReg.Decide(handle(t.Context(), fkDry)); got.Lead != client.CodeInput || got.Exit != 2 {
		t.Fatalf("from-key dry-run: %+v", got)
	}

	sh, shReg := fixture(t, "sheet")
	shDir := filepath.Dir(sh.Args[0])
	sh.Args = append(sh.Args, "Worksheet absent")
	fake(t, "in2csv", `echo "KeyError: 'Worksheet absent does not exist.'" >&2; exit 1`)
	providertest.Refuses(t, Provider, sh, contract.Verdict{Lead: client.CodeSheet, Exit: 2}, shDir)
	shDry := sh
	shDry.Flags = map[string]string{"dry-run": "true"}
	if got := shReg.Decide(handle(t.Context(), shDry)); got.Lead != client.CodeSheet || got.Exit != 2 {
		t.Fatalf("sheet dry-run: %+v", got)
	}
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
