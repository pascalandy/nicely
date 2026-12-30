package csvkit

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/csvkit/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestStdoutModes(t *testing.T) {
	t.Run("json silent on success dry-run and refusal", func(t *testing.T) {
		c, r := fixture(t, "cut")
		c.Args = append(c.Args, "city")
		fake(t, "csvcut", `printf 'city\nRome\n'`)
		var out bytes.Buffer
		c.JSON = true
		c.Stdout = &out

		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 || out.Len() != 0 {
			t.Fatal(got, out.String())
		}
		dest := filepath.Join(filepath.Dir(c.Args[0]), "saved.csv")
		c.Flags = map[string]string{"output": dest, "dry-run": "true"}
		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 || out.Len() != 0 {
			t.Fatal(got, out.String())
		}
		delete(c.Flags, "dry-run")
		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 || out.Len() != 0 {
			t.Fatal(got, out.String())
		}
		if got := r.Decide(handle(t.Context(), c)); got.Lead != contract.ConfirmationRequired || got.Exit != 2 || out.Len() != 0 {
			t.Fatal(got, out.String())
		}
		c.Args = []string{c.Args[0], ""}
		if got := r.Decide(handle(t.Context(), c)); got.Lead != client.CodeInput || got.Exit != 2 || out.Len() != 0 {
			t.Fatal(got, out.String())
		}
	})

	t.Run("human prints on success and dry-run, silent on refusal", func(t *testing.T) {
		c, r := fixture(t, "cut")
		c.Args = append(c.Args, "city")
		fake(t, "csvcut", `printf 'city\nRome\n'`)
		var out bytes.Buffer
		c.JSON = false
		c.Stdout = &out

		dest := filepath.Join(filepath.Dir(c.Args[0]), "saved.csv")
		c.Flags = map[string]string{"output": dest, "dry-run": "true"}
		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 || !strings.Contains(out.String(), "Would write") {
			t.Fatal(got, out.String())
		}
		out.Reset()
		delete(c.Flags, "dry-run")
		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 || !strings.Contains(out.String(), "Wrote") {
			t.Fatal(got, out.String())
		}
		out.Reset()
		if got := r.Decide(handle(t.Context(), c)); got.Lead != contract.ConfirmationRequired || got.Exit != 2 || out.Len() != 0 {
			t.Fatal(got, out.String())
		}
		out.Reset()
		c.Args = []string{c.Args[0], ""}
		if got := r.Decide(handle(t.Context(), c)); got.Lead != client.CodeInput || got.Exit != 2 || out.Len() != 0 {
			t.Fatal(got, out.String())
		}
	})
}

func TestEnvIsolation(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	t.Setenv("PYTHONUTF8", "0")
	t.Setenv("PYTHONNOUSERSITE", "0")
	t.Setenv("PYTHONPATH", "/tmp/evil")
	t.Setenv("PYTHONSTARTUP", "/tmp/evil.py")
	t.Setenv("PYTHONINSPECT", "1")
	t.Setenv("PYTHONIOENCODING", "latin1")
	t.Setenv("PYTHONHOME", "/tmp/evilhome")

	checkEnv := `
[ "$LC_ALL" = "C.UTF-8" ] || exit 11
[ "$PYTHONUTF8" = "1" ] || exit 12
[ "$PYTHONNOUSERSITE" = "1" ] || exit 13
[ -z "${PYTHONPATH+x}" ] || exit 14
[ -z "${PYTHONSTARTUP+x}" ] || exit 15
[ -z "${PYTHONINSPECT+x}" ] || exit 16
[ -z "${PYTHONIOENCODING+x}" ] || exit 17
[ -z "${PYTHONHOME+x}" ] || exit 18
`
	t.Run("normal program", func(t *testing.T) {
		c, r := fixture(t, "cut")
		c.Args = append(c.Args, "city")
		fake(t, "csvcut", checkEnv+"printf 'city\\nRome\\n'\n")
		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
			t.Fatal(got)
		}
	})

	t.Run("database sql2csv probe", func(t *testing.T) {
		c, r := fixture(t, "create")
		dir := t.TempDir()
		dbBytes := make([]byte, 512)
		copy(dbBytes, "SQLite format 3\x00")
		binary.BigEndian.PutUint16(dbBytes[16:], 512)
		binary.BigEndian.PutUint32(dbBytes[28:], 1)
		seed := filepath.Join(dir, "seed.db")
		if err := os.WriteFile(seed, dbBytes, 0o600); err != nil {
			t.Fatal(err)
		}
		csvsqlScript := "#!/bin/sh\n" + checkEnv + `if [ "$1" = --version ]; then echo 'csvsql 2.2.0'; exit 0; fi
for a in "$@"; do
  case "$a" in
    --db=sqlite:///file:*)
      p="${a#--db=sqlite:///file:}"
      p="${p%%\?*}"
      /bin/cp '` + seed + `' "$p"
      ;;
  esac
done
`
		sql2csvScript := "#!/bin/sh\n" + checkEnv + `if [ "$1" = --version ]; then echo 'sql2csv 2.2.0'; exit 0; fi
printf 'c,t,v\n0,1,1\n'
`
		if err := os.WriteFile(filepath.Join(dir, "csvsql"), []byte(csvsqlScript), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "sql2csv"), []byte(sql2csvScript), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir)
		dest := filepath.Join(filepath.Dir(c.Args[0]), "out.db")
		c.Args = append(c.Args, dest)
		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
			t.Fatal(got)
		}
	})
}

func TestAllOwnCodesDeclared(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	if issues := contract.AuditManifest(m); len(issues) != 0 {
		t.Fatalf("AuditManifest issues: %v", issues)
	}
	r := m.Registry()
	expected := map[contract.Code]contract.ExitCode{
		client.CodeInput:          2,
		client.CodeRegex:          2,
		client.CodeKey:            2,
		client.CodeSQL:            2,
		client.CodeJSON:           2,
		client.CodeWorkbook:       2,
		client.CodeSheet:          2,
		client.CodeEncoding:       2,
		client.CodeRows:           2,
		client.CodeEmpty:          2,
		client.CodeColumns:        2,
		client.CodeDatabase:       2,
		client.CodeOutputConflict: 1,
		client.CodeLimit:          2,
	}
	if len(m.Errors) != len(expected) {
		t.Fatalf("manifest declares %d errors, expected %d", len(m.Errors), len(expected))
	}
	for code, wantExit := range expected {
		got := r.Decide(contract.Outcome{Errors: []contract.Problem{{Code: code}}})
		if got.Lead != code || got.Exit != wantExit {
			t.Fatalf("%s: got %+v, want exit %d", code, got, wantExit)
		}
	}
}
