package things

import (
	"bytes"
	"context"
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0o700); err != nil {
		t.Fatal(err)
	}
}

func fake(t *testing.T, sql, cli string) (provider.Call, contract.Registry) {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	if sql != "" {
		write(t, filepath.Join(bin, "sqlite3"), []byte("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 3.55.0; exit; fi\n"+sql))
	}
	if cli != "" {
		write(t, filepath.Join(bin, "things-cli"), []byte("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 0.2.1; exit; fi\n"+cli))
	}
	path := filepath.Join(t.TempDir(), "db")
	b := make([]byte, 512)
	copy(b, "SQLite format 3\x00")
	binary.BigEndian.PutUint16(b[16:], 512)
	binary.BigEndian.PutUint32(b[28:], 1)
	write(t, path, b)
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "thingscli todos", Args: []string{path}, Flags: map[string]string{}, Printer: bundle.Printer("en")}, m.Registry()
}

const (
	goodSQL = `printf 'ok\n5\n'`
	goodCLI = `echo '[{"type":"to-do","title":"Milk","uuid":"abc"}]'`
)

func TestFailures(t *testing.T) {
	for _, tc := range []struct {
		name, sql, cli string
		code           contract.Code
		exit           int
	}{
		{"missing", goodSQL, goodCLI, "THINGSCLI_MISSING", 2},
		{"read", goodSQL, goodCLI, "THINGSCLI_READ", 2},
		{"empty", goodSQL, goodCLI, "THINGSCLI_INVALID", 2},
		{"wal", goodSQL, goodCLI, "THINGSCLI_WAL", 2},
		{"schema", "printf 'ok\\n0\\n'", goodCLI, "THINGSCLI_SCHEMA", 2},
		{"corrupt", "echo database disk image is malformed >&2; exit 1", goodCLI, "THINGSCLI_INVALID", 2},
		{"tag", goodSQL, "echo 'ValueError: Unrecognized tag type:' >&2; exit 1", "THINGSCLI_TAG", 2},
		{"no-cli", goodSQL, "", contract.PrereqMissing, 78},
		{"no-sql", "", goodCLI, contract.PrereqMissing, 78},
		{"unknown", goodSQL, "exit 1", contract.Runtime, 1},
		{"truncated", goodSQL, "echo '[{'", contract.Runtime, 1},
		{"format", goodSQL, goodCLI, contract.UsageInvalid, 2},
		{"project", goodSQL, goodCLI, contract.UsageInvalid, 2},
		{"area", goodSQL, goodCLI, contract.UsageInvalid, 2},
		{"blank", goodSQL, goodCLI, contract.UsageInvalid, 2},
		{"query", goodSQL, goodCLI, contract.UsageInvalid, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, r := fake(t, tc.sql, tc.cli)
			switch tc.name {
			case "missing":
				c.Args[0] += "-missing"
			case "read":
				c.Args[0] = t.TempDir()
			case "empty":
				write(t, c.Args[0], nil)
			case "wal":
				write(t, c.Args[0]+"-wal", nil)
			case "format", "project", "area":
				c.Flags[tc.name] = "?"
			case "blank":
				c.Flags["tag"] = " "
			case "query":
				c.Path = "thingscli search"
				c.Args = append(c.Args, " ")
			}
			o := read(t.Context(), c)
			v := r.Decide(o)
			if v.Lead != tc.code || int(v.Exit) != tc.exit || len(o.Errors) != 1 || o.Errors[0].Hint == "" {
				t.Fatalf("%+v %+v", v, o.Errors)
			}
		})
	}
}

func TestLocalized(t *testing.T) {
	c, _ := fake(t, goodSQL, goodCLI)
	var b bytes.Buffer
	c.Stdout = &b
	o := read(t.Context(), c)
	if len(o.Errors) > 0 || !strings.Contains(b.String(), "1 entry in json") || !strings.Contains(b.String(), "Milk") {
		t.Fatalf("%s %+v", b.String(), o)
	}
}

func TestCancel(t *testing.T) {
	for sig, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		marker := filepath.Join(t.TempDir(), "started")
		c, r := fake(t, goodSQL, ": > '"+marker+"'\nexec /bin/sleep 15")
		providertest.Cancels(t, r, providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{c.Args[0]}}, func(ctx context.Context) contract.Outcome { return read(ctx, c) })
	}
}
