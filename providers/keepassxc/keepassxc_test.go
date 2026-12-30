package keepassxc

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

func validKDBX3() []byte {
	var b bytes.Buffer
	b.WriteString("\x03\xd9\xa2\x9a\x67\xfb\x4b\xb5\x01\x00\x03\x00")
	field := func(id byte, data []byte) {
		b.WriteByte(id)
		_ = binary.Write(&b, binary.LittleEndian, uint16(len(data)))
		b.Write(data)
	}
	field(2, []byte{0x31, 0xc1, 0xf2, 0xe6, 0xbf, 0x71, 0x43, 0x50, 0xbe, 0x58, 0x05, 0x21, 0x6a, 0xfc, 0x5a, 0xff})
	field(3, []byte{1, 0, 0, 0})
	field(4, make([]byte, 32))
	field(5, make([]byte, 32))
	field(6, []byte{1, 0, 0, 0, 0, 0, 0, 0})
	field(7, make([]byte, 16))
	field(8, make([]byte, 32))
	field(9, make([]byte, 32))
	field(10, []byte{2, 0, 0, 0})
	field(0, []byte("\r\n\r\n"))
	b.Write(make([]byte, 16))
	return b.Bytes()
}

func writeValidDB(t *testing.T, path string) string {
	t.Helper()
	if err := os.WriteFile(path, validKDBX3(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func fake(t *testing.T, body string) {
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'keepassxc-cli 2.8.0'; exit; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "keepassxc-cli"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func fixture(t *testing.T) (provider.Call, contract.Registry) {
	t.Helper()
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
	d := t.TempDir()
	p := filepath.Join(d, "pass")
	if err := os.WriteFile(p, []byte("sample\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "keepassxc db-create", Flags: map[string]string{"password-file": p}, Args: []string{filepath.Join(d, "result")}, Printer: bundle.Printer("en"), JSON: true}, m.Registry()
}

func TestRefusals(t *testing.T) {
	c, r := fixture(t)
	dir := filepath.Dir(c.Args[0])
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
	fake(t, "exit 99")
	if err := os.WriteFile(c.Args[0], []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "KEEPASSXC_OUTPUT_EXISTS", Exit: 2}, dir)
	c.Args[0] = dir + "/gone/../new"
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
	c.Path = "keepassxc db-info"
	c.Args[0] = writeValidDB(t, filepath.Join(dir, "base.kdbx"))
	for diagnostic, want := range map[string]contract.Verdict{
		"Error while reading the database: Invalid credentials were provided, please try again.": {Lead: "KEEPASSXC_UNLOCK_FAILED", Exit: 2},
		"Could not find entry with path Missing.":                                                {Lead: "KEEPASSXC_NOT_FOUND", Exit: 2},
		"No results for that search term.":                                                       {Lead: "KEEPASSXC_NOT_FOUND", Exit: 2},
		"Error while reading the database: Failed to read database file.":                        {Lead: "USAGE_INVALID", Exit: 2},
		"Error while reading the database: No root group":                                        {Lead: "USAGE_INVALID", Exit: 2},
		"Group G not found.":                             {Lead: "KEEPASSXC_NOT_FOUND", Exit: 2},
		"Entry E not found.":                             {Lead: "KEEPASSXC_NOT_FOUND", Exit: 2},
		"Could not find group with path Nope.":           {Lead: "KEEPASSXC_NOT_FOUND", Exit: 2},
		"Could not find attachment with name nope.":      {Lead: "KEEPASSXC_NOT_FOUND", Exit: 2},
		"ERROR: unknown attribute Nope.":                 {Lead: "KEEPASSXC_NOT_FOUND", Exit: 2},
		"Entry with path Test has no TOTP set up.":       {Lead: "KEEPASSXC_NOT_FOUND", Exit: 2},
		"Group Group already exists!":                    {Lead: "KEEPASSXC_NAME_EXISTS", Exit: 2},
		"Attachment note already exists for entry Test.": {Lead: "KEEPASSXC_NAME_EXISTS", Exit: 2},
		"Could not create entry with path Test.":         {Lead: "KEEPASSXC_NAME_EXISTS", Exit: 2},
		"unknown":                                        {Lead: contract.Runtime, Exit: 1},
	} {
		fake(t, "echo '"+diagnostic+"' >&2; exit 1")
		if got := r.Decide(handle(t.Context(), c)); got != want {
			t.Fatalf("%q: %+v want %+v", diagnostic, got, want)
		}
	}
}

func TestCancels(t *testing.T) {
	for sig, want := range map[syscall.Signal]contract.Verdict{syscall.SIGINT: {Lead: contract.Interrupted, Exit: 130}, syscall.SIGTERM: {Lead: contract.Terminated, Exit: 143}} {
		c, r := fixture(t)
		marker := filepath.Join(t.TempDir(), "started")
		fake(t, `: > "`+marker+`"; exec /bin/sleep 60`)
		providertest.Cancels(t, r, providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{filepath.Dir(c.Args[0])}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}

func TestPublication(t *testing.T) {
	c, r := fixture(t)
	fake(t, `if [ "$1" = db-create ]; then read -r a; read -r b; [ "$a" = sample ] && [ "$b" = sample ] || exit 1; echo staged > "$4"; else echo truncated; fi`)
	if got := r.Decide(handle(t.Context(), c)); got.Lead != contract.Runtime {
		t.Fatal(got)
	}
	if _, err := os.Stat(c.Args[0]); !os.IsNotExist(err) {
		t.Fatal("published invalid output")
	}
	fake(t, `if [ "$1" = db-create ]; then echo staged > "$4"; else echo '<KeePassFile><Root><Group><UUID>root</UUID></Group></Root></KeePassFile>'; fi`)
	var buf bytes.Buffer
	c.JSON = false
	c.Stdout = &buf
	if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 || !strings.Contains(buf.String(), "Saved") {
		t.Fatal(got, buf.String())
	}
}

func TestOutputPaths(t *testing.T) {
	c, r := fixture(t)
	dir := filepath.Dir(c.Args[0])
	t.Chdir(dir)
	if err := os.MkdirAll("a/b", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a/b", "link"); err != nil {
		t.Fatal(err)
	}
	fake(t, `if [ "$1" = db-create ]; then echo staged > "$4"; else echo '<KeePassFile><Root><Group><UUID>root</UUID></Group></Root></KeePassFile>'; fi`)
	for _, path := range []string{"-output", "link/../new"} {
		c.Args[0] = path
		c.Flags["dry-run"] = "true"
		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
			t.Fatal(got)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("dry run wrote output")
		}
		delete(c.Flags, "dry-run")
		if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
			t.Fatal(got)
		}
	}
	if b, err := os.ReadFile("a/new"); err != nil || string(b) != "staged\n" {
		t.Fatal(err)
	}
	fake(t, `if [ "$1" = db-create ]; then echo staged > "$4"; echo competing > other; else echo '<KeePassFile><Root><Group><UUID>root</UUID></Group></Root></KeePassFile>'; fi`)
	c.Args[0] = "other"
	if got := r.Decide(handle(t.Context(), c)); got.Lead != "KEEPASSXC_OUTPUT_EXISTS" {
		t.Fatal(got)
	}
	if b, err := os.ReadFile("other"); err != nil || string(b) != "competing\n" {
		t.Fatal(err)
	}
}
