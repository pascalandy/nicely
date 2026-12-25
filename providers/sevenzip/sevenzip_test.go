package sevenzip

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/sevenzip/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// fake answers like 7z 26.06 for one archive that holds docs, docs/c.txt, and a.txt. An extra script can act first.
const fake = `#!/bin/sh
if [ "$1" = i ]; then echo '7-Zip 26.06 (x64)'; exit 0; fi
[ "$LC_ALL" = C ] || exit 9
for last; do :; done
EXTRA
case "$1" in
l) printf '\n--\nPath = x\nType = 7z\n\n----------\nPath = docs\nSize = 0\nPacked Size = 0\nAttributes = D drwxr-xr-x\nCRC = \nEncrypted = -\n\nPath = docs/c.txt\nSize = 7\nPacked Size = \nAttributes = A -rw-r--r--\nCRC = EBAB958D\nEncrypted = -\n\nPath = a.txt\nSize = 6\nPacked Size = 13\nAttributes = A -rw-r--r--\nCRC = 363A3020\nEncrypted = -\n\n';;
t) printf '\nEverything is Ok\n\nFolders: 1\nFiles: 2\nSize:       13\nCompressed: 90\n';;
a) for out; do [ "$out" = -- ] && break; stage="$out"; done; echo archive > "$stage"
   printf '\nAdd new data to archive: 1 folder, 2 files, 13 bytes (1 KiB)\n';;
esac
`

const (
	noPassword = `printf '\nEnter password:\n'; echo 'Break signaled' >&2; exit 255`
	extracts   = `if [ "$1" = x ]; then for o; do case "$o" in -o*) d="${o#-o}";; esac; done; /bin/mkdir "$d/docs"; echo nested > "$d/docs/c.txt"; echo hello > "$d/a.txt"; MORE exit 0; fi`
)

func tool(t *testing.T, extra string) {
	t.Helper()
	bin := t.TempDir()
	put(t, filepath.Join(bin, "7z"), strings.Replace(fake, "EXTRA", extra, 1))
	if err := os.Chmod(filepath.Join(bin, "7z"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func put(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func printer(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func verdict(t *testing.T, call provider.Call) contract.Verdict {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	call.Printer = printer(t)
	return m.Registry().Decide(Provider.Handlers[call.Path](t.Context(), call))
}

type flags = map[string]string

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRefusalsInBothModes(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	in, archive := put(t, filepath.Join(dir, "in.txt"), "hello"), put(t, filepath.Join(dir, "x.7z"), "archive")
	put(t, filepath.Join(dir, "v.7z.001"), "volume")
	put(t, filepath.Join(dir, "a.txt"), "mine")
	empty, secret := put(t, filepath.Join(dir, "empty"), ""), put(t, filepath.Join(dir, "secret"), "word\n")
	at := func(name string) string { return filepath.Join(dir, name) }
	for name, tc := range map[string]struct {
		path  string
		args  []string
		flags flags
		lists map[string][]string
		want  contract.Code
	}{
		"missing input":        {"create", []string{at("o.7z"), at("nope")}, nil, nil, client.CodeFileNotFound},
		"occupied output":      {"create", []string{archive, in}, nil, nil, contract.ConfirmationRequired},
		"same path":            {"create", []string{in, in}, flags{"format": "7z", "force": "true"}, nil, contract.UsageInvalid},
		"unknown format":       {"create", []string{at("o.bin"), in}, nil, nil, contract.UsageInvalid},
		"level":                {"create", []string{at("o.7z"), in}, flags{"level": "10"}, nil, contract.UsageInvalid},
		"tar password":         {"create", []string{at("o.tar"), in}, flags{"password-file": secret}, nil, contract.UsageInvalid},
		"names in the clear":   {"create", []string{at("o.7z"), in}, flags{"encrypt-names": "true"}, nil, contract.UsageInvalid},
		"empty password":       {"create", []string{at("o.7z"), in}, flags{"password-file": empty}, nil, contract.UsageInvalid},
		"folder in gzip":       {"create", []string{at("o.gz"), dir}, nil, nil, contract.UsageInvalid},
		"exclude path":         {"create", []string{at("o.7z"), in}, nil, map[string][]string{"exclude": {"a/b"}}, contract.UsageInvalid},
		"missing parent":       {"create", []string{dir + "/gone/../o.7z", in}, nil, nil, contract.UsageInvalid},
		"volume size":          {"split", []string{at("o.7z"), in}, flags{"volume-size": "0"}, nil, contract.UsageInvalid},
		"occupied volume":      {"split", []string{at("v.7z"), in}, flags{"volume-size": "10m"}, nil, client.CodeOutputExists},
		"occupied program":     {"sfx", []string{archive, in}, nil, nil, contract.ConfirmationRequired},
		"change in place":      {"delete", []string{archive, "a.txt"}, nil, nil, contract.ConfirmationRequired},
		"delete absent":        {"delete", []string{archive, "nope"}, flags{"force": "true"}, nil, client.CodeEntryNotFound},
		"rename absent":        {"rename", []string{archive, "nope", "x"}, flags{"force": "true"}, nil, client.CodeEntryNotFound},
		"rename onto an entry": {"rename", []string{archive, "a.txt", "docs"}, flags{"force": "true"}, nil, client.CodeEntryExists},
		"rename outside":       {"rename", []string{archive, "a.txt", "../x"}, flags{"force": "true"}, nil, contract.UsageInvalid},
		"update missing":       {"update", []string{archive, at("nope")}, flags{"force": "true", "sync": "true"}, nil, client.CodeFileNotFound},
		"extract over a file":  {"extract", []string{archive, dir}, nil, nil, client.CodeOutputExists},
		"extract absent":       {"extract", []string{archive, at("new")}, nil, map[string][]string{"entry": {"nope"}}, client.CodeEntryNotFound},
		"extract to a star":    {"extract", []string{archive, at("*")}, nil, nil, contract.UsageInvalid},
		"folder as entry":      {"entry", []string{archive, "docs", at("o")}, nil, nil, client.CodeEntryNotFound},
		"occupied entry":       {"entry", []string{archive, "a.txt", in}, nil, nil, contract.ConfirmationRequired},
		"checksum name":        {"checksums", []string{at("o.txt"), in}, nil, nil, contract.UsageInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			call := provider.Call{Path: "sevenzip " + tc.path, Args: tc.args, Flags: tc.flags, Lists: tc.lists, Printer: printer(t)}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.want, Exit: contract.ExitUsage}, dir)
		})
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	file := put(t, filepath.Join(t.TempDir(), "x.7z"), "x")
	for path := range Provider.Handlers {
		for _, dry := range []string{"false", "true"} {
			got := verdict(t, provider.Call{Path: path, Args: []string{file, file, file}, Flags: flags{"dry-run": dry}, JSON: true})
			if got.Lead != contract.PrereqMissing || got.Exit != contract.ExitHuman {
				t.Errorf("%s: %+v", path, got)
			}
		}
	}
}

func TestWritesAndLocalizedText(t *testing.T) {
	dir := t.TempDir()
	in, archive := put(t, filepath.Join(dir, "in.txt"), "hello"), put(t, filepath.Join(dir, "x.7z"), "archive")
	tool(t, strings.Replace(extracts, "MORE", "", 1))
	for _, tc := range []struct {
		path string
		args []string
		dry  string
		want string
	}{
		{"create", []string{filepath.Join(dir, "o.7z"), in}, "true", "Would create"},
		{"create", []string{filepath.Join(dir, "o.7z"), in}, "false", "with 2 file(s)"},
		{"extract", []string{archive, filepath.Join(dir, "new")}, "true", "Would extract 2 file(s)"},
		{"extract", []string{archive, filepath.Join(dir, "new")}, "false", "Extracted 2 file(s)"},
		{"list", []string{archive}, "false", `"docs/c.txt"`},
	} {
		var stdout bytes.Buffer
		call := provider.Call{Path: "sevenzip " + tc.path, Args: tc.args, Flags: flags{"dry-run": tc.dry}, Stdout: &stdout, Printer: printer(t)}
		out := Provider.Handlers[call.Path](t.Context(), call)
		if len(out.Errors) != 0 || !strings.Contains(stdout.String(), tc.want) {
			t.Errorf("%s: %+v %q", tc.path, out.Errors, stdout.String())
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, "new", "docs", "c.txt")); err != nil || string(data) != "nested\n" {
		t.Errorf("extracted file: %q %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "o.7z")); err != nil || string(data) != "archive\n" {
		t.Errorf("created file: %q %v", data, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*", ".ncly-*")); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}
