package khard

import (
	"context"
	"io/fs"
	"os"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func testCall(t *testing.T, dir string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	b, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/contact.yaml", []byte("First name: Alice"), 0o600); err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "khard new", Printer: b.Printer("en"), JSON: true, Args: []string{dir + "/contact.yaml", dir + "/out.vcf"}}
}

func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(bin+"/khard", []byte("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'khard 0.22.0'; exit 0; fi\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestRefusals(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	c := testCall(t, dir)
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
	fake(t, "exit 9")
	c.Args[1] = c.Args[0]
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
	c.Args[1] = dir + "/out.vcf"
	if err := os.WriteFile(dir+"/out.vcf", []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}, dir)
}

func TestMalformed(t *testing.T) {
	for _, script := range []string{"exit 0", "exit 9"} {
		fake(t, script)
		dir := t.TempDir()
		o := handle(t.Context(), testCall(t, dir))
		if len(o.Errors) != 1 || o.Errors[0].Code != contract.Runtime {
			t.Fatal(o)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
			t.Fatal(files, err)
		}
	}
}

func TestCancel(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sig  syscall.Signal
		code contract.Code
		exit contract.ExitCode
	}{{syscall.SIGINT, contract.Interrupted, 130}, {syscall.SIGTERM, contract.Terminated, 143}} {
		dir := t.TempDir()
		marker := t.TempDir() + "/start"
		fake(t, ": > \""+marker+"\"\nexec /bin/sleep 10")
		c := testCall(t, dir)
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: tc.sig, Want: contract.Verdict{Lead: tc.code, Exit: tc.exit}, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}

func TestReport(t *testing.T) {
	c := testCall(t, t.TempDir())
	c.Path = "khard list"
	c.Args = c.Args[:1]
	fake(t, "printf 'test-c\\tZoë\\tÉtoile\\n東京\\tVide\\n'")
	o := handle(t.Context(), c)
	if len(o.Errors) != 0 || o.Data.(map[string]any)["text"] != "test-c\tZoë\tÉtoile\n東京\tVide\n" {
		t.Fatal(o)
	}
	fake(t, "exit 1")
	o = handle(t.Context(), c)
	if len(o.Errors) != 0 || o.Data.(map[string]any)["found"] != false {
		t.Fatal(o)
	}
	fake(t, "echo 'Error: Could not parse file broken.vcf' >&2; exit 1")
	o = handle(t.Context(), c)
	if len(o.Errors) != 1 || o.Errors[0].Code != contract.UsageInvalid {
		t.Fatal(o)
	}
}

func TestExport(t *testing.T) {
	dir := t.TempDir()
	c := testCall(t, dir)
	c.Path = "khard export"
	card := "BEGIN:VCARD\nVERSION:3.0\nUID:test\nFN:Alice\nEND:VCARD\n"
	if err := os.WriteFile(c.Args[0], []byte(card), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, "for last do :; done\nprintf '%s' '"+card+"' > \"$last\"")
	c.Flags = map[string]string{"dry-run": "true"}
	if o := handle(t.Context(), c); len(o.Errors) != 0 {
		t.Fatal(o)
	}
	if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	c.Flags = nil
	if o := handle(t.Context(), c); len(o.Errors) != 0 {
		t.Fatal(o)
	}
	got, err := os.ReadFile(c.Args[1])
	if err != nil || string(got) != card {
		t.Fatal(string(got), err)
	}
	c.Flags = map[string]string{"force": "true"}
	fake(t, "for last do :; done\necho BEGIN:VCARD > \"$last\"")
	if o := handle(t.Context(), c); len(o.Errors) != 1 || o.Errors[0].Code != contract.Runtime {
		t.Fatal(o)
	}
	got, err = os.ReadFile(c.Args[1])
	if err != nil || string(got) != card {
		t.Fatal(string(got), err)
	}
}

const sample = "BEGIN:VCARD\nVERSION:3.0\nUID:test\nFN:Alice\nEND:VCARD\n"

func TestWriteConfirmations(t *testing.T) {
	fake(t, "exit 9")
	dir := t.TempDir()
	c := testCall(t, dir)
	src, dst := dir+"/source", dir+"/target"
	for _, path := range []string{src, dst} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{src + "/a.vcf", dir + "/occupied"} {
		if err := os.WriteFile(path, []byte(sample), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for op, args := range map[string][]string{
		"new":    {c.Args[0], dir + "/occupied"},
		"copy":   {src + "/a.vcf", dir + "/occupied"},
		"export": {src + "/a.vcf", dir + "/occupied"},
		"move":   {src, dst, "Alice", dir + "/result"},
		"remove": {src, "Alice", dir + "/result"},
	} {
		c.Path = "khard " + op
		c.Args = args
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}, dir)
	}
}

func TestBookGuards(t *testing.T) {
	fake(t, "exit 9")
	dir := t.TempDir()
	c := testCall(t, dir)
	c.Path = "khard move"
	c.Flags = map[string]string{"force": "true"}
	src, dst, out := dir+"/source", dir+"/target", dir+"/result"
	for _, path := range []string{src, dst} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(src+"/a.vcf", []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(src, dir+"/alias"); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{src, src + "/.", "Alice", out},
		{src, dir + "/alias", "Alice", out},
		{src, dst, "Alice", dir + "/alias/out"},
		{src, dst, "Alice", src + "/out"},
		{src, dst, "Alice", dst + "/out"},
		{src, dst, "Alice", dst},
	} {
		c.Args = args
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
	}
	c.Args = []string{src, dst, "Alice", out}
	if err := os.Symlink(src+"/a.vcf", dst+"/link.vcf"); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
}

func TestChangedBook(t *testing.T) {
	dir := t.TempDir()
	c := testCall(t, dir)
	src := dir + "/source"
	if err := os.Mkdir(src, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src+"/a.vcf", []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Path = "khard remove"
	c.Args = []string{src, "Alice", dir + "/result"}
	c.Flags = map[string]string{"force": "true"}
	fake(t, `if [ "$3" = filename ]; then echo "${2%/*}/source/a.vcf"; fi`)
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
}

func TestPublicationRace(t *testing.T) {
	dir := t.TempDir()
	c := testCall(t, dir)
	c.Path = "khard export"
	if err := os.WriteFile(c.Args[0], []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, "for last do :; done\nprintf '%s' '"+sample+"' > \"$last\"\nprintf keep > '"+c.Args[1]+"'")
	o := handle(t.Context(), c)
	if len(o.Errors) != 1 || o.Errors[0].Code != contract.ConfirmationRequired {
		t.Fatal(o)
	}
	if data, err := os.ReadFile(c.Args[1]); err != nil || string(data) != "keep" {
		t.Fatal(string(data), err)
	}
}

func TestMoveIntegrity(t *testing.T) {
	dir := t.TempDir()
	c := testCall(t, dir)
	src, dst := dir+"/source", dir+"/target"
	for _, path := range []string{src, dst} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(src+"/a.vcf", []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst+"/kept.vcf", []byte("BEGIN:VCARD\nVERSION:3.0\nUID:keep\nFN:Bob\nEND:VCARD\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Path = "khard move"
	c.Args = []string{src, dst, "Alice", dir + "/result"}
	c.Flags = map[string]string{"force": "true"}
	for _, change := range []string{
		`printf 'BEGIN:VCARD\nVERSION:3.0\nUID:test\nFN:Eve\nEND:VCARD\n' > "$root/target/test.vcf"`,
		`printf 'BEGIN:VCARD\nVERSION:3.0\nUID:other\nFN:Alice\nEND:VCARD\n' > "$root/target/test.vcf"`,
		`printf 'BEGIN:VCARD\nVERSION:3.0\nUID:keep\nFN:Eve\nEND:VCARD\n' > "$root/target/kept.vcf"`,
	} {
		fake(t, `root=${2%/*}
if [ "$3" = filename ]; then echo "$root/source/a.vcf"; exit 0; fi
/bin/mv "$root/source/a.vcf" "$root/target/test.vcf"
`+change)
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
	}
}

func TestInvalidInputs(t *testing.T) {
	dir := t.TempDir()
	c := testCall(t, dir)
	want := contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}
	fake(t, "exit 9")
	for _, input := range []string{"First name: [unclosed", "foo", "[]"} {
		if err := os.WriteFile(c.Args[0], []byte(input), 0o600); err != nil {
			t.Fatal(err)
		}
		providertest.Refuses(t, Provider, c, want, dir)
	}
	if err := os.WriteFile(c.Args[0], []byte("Note: only a note"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, "echo 'You must either enter a name or an organisation' >&2; exit 1")
	providertest.Refuses(t, Provider, c, want, dir)
	c.Path = "khard list"
	c.Args = c.Args[:1]
	for _, script := range []string{
		"echo 'Error in config file: Invalid line' >&2; exit 3",
		"echo 'The path missing to the address book Local is not a directory' >&2; exit 1",
	} {
		fake(t, script)
		o := handle(t.Context(), c)
		if len(o.Errors) != 1 || o.Errors[0].Code != contract.UsageInvalid {
			t.Fatal(o)
		}
	}
}
