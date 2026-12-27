package things

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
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
		write(t, filepath.Join(bin, "sqlite3"), []byte("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 3.55.0; exit; fi\n"+backupSQL+sql))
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
	backupSQL = `
case "$6" in
 .backup*) /bin/cp "$5" "${5%/*}/copy.sqlite"; exit $? ;;
 SELECT*) echo 0; exit ;;
esac
`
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
		{"journal", goodSQL, goodCLI, "THINGSCLI_WAL", 2},
		{"wal", goodSQL, goodCLI, "THINGSCLI_WAL_INVALID", 2},
		{"schema", "printf 'ok\\n0\\n'", goodCLI, "THINGSCLI_SCHEMA", 2},
		{"corrupt", "echo database disk image is malformed >&2; exit 1", goodCLI, "THINGSCLI_INVALID", 2},
		{"malformed", "echo malformed database schema >&2; exit 1", goodCLI, "THINGSCLI_INVALID", 2},
		{"tag", goodSQL, "echo 'ValueError: Unrecognized tag type:' >&2; exit 1", "THINGSCLI_TAG", 2},
		{"no-cli", goodSQL, "", contract.PrereqMissing, 78},
		{"no-sql", "", goodCLI, contract.PrereqMissing, 78},
		{"unknown", goodSQL, "exit 1", contract.Runtime, 1},
		{"truncated", goodSQL, "echo '[{'", contract.Runtime, 1},
		{"format", goodSQL, goodCLI, contract.UsageInvalid, 2},
		{"project", goodSQL, goodCLI, "THINGSCLI_PROJECT", 2},
		{"area", goodSQL, goodCLI, "THINGSCLI_AREA", 2},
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
			case "journal":
				write(t, c.Args[0]+"-journal", []byte("active"))
			case "wal":
				write(t, c.Args[0]+"-wal", []byte("cut"))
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
		tmp := t.TempDir()
		t.Setenv("TMPDIR", tmp)
		marker := filepath.Join(t.TempDir(), "started")
		c, r := fake(t, goodSQL, ": > '"+marker+"'\nexec /bin/sleep 15")
		providertest.Cancels(t, r, providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{c.Args[0], tmp}}, func(ctx context.Context) contract.Outcome { return read(ctx, c) })
	}
}

func TestDatabasePaths(t *testing.T) {
	c, r := fake(t, goodSQL, goodCLI)
	b, err := os.ReadFile(c.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("real/child", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/child", "link"); err != nil {
		t.Fatal(err)
	}
	write(t, "real/db", b)
	write(t, "db", nil)
	write(t, "-db", b)
	write(t, "short", b[:70])
	b[31] = 2
	write(t, "length", b)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	for path, want := range map[string]contract.Code{
		"link/../db": "", "missing/../db": "THINGSCLI_MISSING", "-db": "", "short": "THINGSCLI_INVALID", "length": "THINGSCLI_INVALID",
	} {
		c.Args = []string{path}
		o := read(t.Context(), c)
		if got := r.Decide(o); got.Lead != want {
			t.Errorf("%s: got %+v, want %s", path, got, want)
		}
		if files, err := os.ReadDir(tmp); err != nil || len(files) != 0 {
			t.Fatalf("private copies left: %v %v", files, err)
		}
	}
}

func TestPrivateBackup(t *testing.T) {
	c, _ := fake(t, goodSQL, `
case "$2" in */copy.sqlite) ;; *) exit 3 ;; esac
[ -f "$2" ] && [ -f "${2%/*}/source.sqlite-wal" ] || exit 1
echo '[{"type":"area","title":"Work","uuid":"legacy-id","items":[{"type":"project","title":"Trip","uuid":"project-id"}]}]'
`)
	original := c.Args[0]
	var plan struct{ Fixtures map[string][]byte }
	raw, err := os.ReadFile("live.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	wal := plan.Fixtures["active.sqlite-wal"]
	if len(wal) < 64 {
		t.Fatal("missing WAL fixture")
	}
	write(t, original, plan.Fixtures["active.sqlite"])
	write(t, original+"-wal", wal)
	c.Path = "thingscli areas"
	c.Flags["recursive"] = "true"
	o := read(t.Context(), c)
	if len(o.Errors) > 0 {
		t.Fatal(o.Errors)
	}
	data, ok := o.Data.(map[string]any)
	if !ok {
		t.Fatal(o.Data)
	}
	items, ok := data["items"].([]map[string]any)
	if !ok || len(items) != 1 || items[0]["items"] == nil || data["content"] != nil {
		t.Fatalf("wrong answer: %+v", data)
	}
	files, err := os.ReadDir(filepath.Dir(original))
	if err != nil || len(files) != 2 {
		t.Fatalf("changed source directory: %v %v", files, err)
	}
	got, err := os.ReadFile(original + "-wal")
	if err != nil || !bytes.Equal(got, wal) {
		t.Fatal("changed source WAL")
	}

	wal[len(wal)-1] ^= 1
	write(t, original+"-wal", wal)
	o = read(t.Context(), c)
	if len(o.Errors) != 1 || o.Errors[0].Code != "THINGSCLI_WAL_INVALID" {
		t.Fatal("accepted altered WAL frame")
	}
}
