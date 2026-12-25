package ouch

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/ouch/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRefusalsInBothModes(t *testing.T) {
	useFake(t, "")
	dir := inFolder(t, map[string]string{
		"a.txt": "a", "d/a.txt": "other", "old.tar": "old", "empty": "", "in/x": "x", "in/old.tar": "x", "bad.tar": "text", "note.txt": "n",
		"pass": "secret", "two": "a\nb\n", "folder/a.txt/": "", "back\\slash": "x",
	})
	for link, target := range map[string]string{"broken": "nowhere", "to-folder": "d", "loop/self": ".", "leaves": "../x", "in-links/a": "../../x"} {
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	pipe := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("name\xff", []byte("x"), 0o600); err != nil {
		t.Skip("this file system refuses a name that is not UTF-8")
	}
	done(t, "compress good.tar a.txt", nil)
	for _, tc := range []struct {
		line  string
		flags map[string]string
		code  contract.Code
	}{
		{"compress out.tar nope", nil, client.CodeFileNotFound},
		{"decompress out nope.tar", nil, client.CodeFileNotFound},
		{"compress old.tar a.txt", nil, contract.ConfirmationRequired},
		{"compress a.txt a.txt", map[string]string{"format": "gz"}, contract.UsageInvalid},
		{"compress out a.txt", nil, client.CodeUnknownFormat},
		{"compress out.TAR a.txt", nil, client.CodeUnknownFormat},
		{"decompress out note.txt", nil, client.CodeUnknownFormat},
		{"compress out.rar a.txt", nil, contract.UsageInvalid},
		{"compress out.tar a.txt", map[string]string{"format": "tar.foo"}, contract.UsageInvalid},
		{"compress out.tar a.txt", map[string]string{"format": "gz.tar"}, contract.UsageInvalid},
		{"compress out.tar a.txt", map[string]string{"level": "3"}, contract.UsageInvalid},
		{"compress out.gz a.txt", map[string]string{"level": "10"}, contract.UsageInvalid},
		{"compress out.gz a.txt", map[string]string{"level": "3", "fast": "true"}, contract.UsageInvalid},
		{"compress out.gz a.txt note.txt", nil, contract.UsageInvalid},
		{"compress out.gz d", nil, contract.UsageInvalid},
		{"compress nope/out.tar a.txt", nil, contract.UsageInvalid},
		{"compress in/old.tar in", map[string]string{"force": "true"}, contract.UsageInvalid},
		{"compress out.tar a.txt d/a.txt", nil, client.CodeUnsupportedInput},
		{"compress out.tar " + pipe, nil, client.CodeUnsupportedInput},
		{"compress out.tar to-folder", nil, client.CodeUnsupportedInput},
		{"compress out.7z to-folder", nil, client.CodeUnsupportedInput},
		{"compress out.7z broken", nil, client.CodeUnsupportedInput},
		{"compress out.tar loop", map[string]string{"follow-symlinks": "true"}, client.CodeUnsupportedInput},
		{"compress out.zip name\xff", nil, client.CodeUnsupportedInput},
		{"compress out.sz empty", nil, client.CodeUnsupportedInput},
		{"compress out.tar leaves", nil, client.CodeUnsupportedInput},
		{"compress out.zip in-links", nil, client.CodeUnsupportedInput},
		{"compress out.zip back\\slash", nil, client.CodeUnsupportedInput},
		{"compress gone/../out.tar a.txt", nil, contract.UsageInvalid},
		{"decompress gone/../out good.tar", nil, contract.UsageInvalid},
		{"decompress out bad.tar", nil, client.CodeInvalidArchive},
		{"decompress out empty", map[string]string{"format": "gz"}, client.CodeInvalidArchive},
		{"decompress a.txt good.tar", nil, contract.UsageInvalid},
		{"decompress nope/out good.tar", nil, contract.UsageInvalid},
		{"decompress broken good.tar", nil, contract.UsageInvalid},
		{"decompress folder good.tar", nil, contract.UsageInvalid},
		{"decompress out good.tar good.tar", nil, contract.UsageInvalid},
		{"decompress . good.tar", nil, contract.ConfirmationRequired},
		{"decompress out good.tar", map[string]string{"password-file": "two"}, contract.UsageInvalid},
		{"decompress out good.tar", map[string]string{"password-file": "empty"}, contract.UsageInvalid},
		{"decompress out good.tar", map[string]string{"max-bytes": "0"}, contract.UsageInvalid},
	} {
		t.Run(tc.line, func(t *testing.T) {
			call := newCall(t, tc.line, tc.flags)
			if call.Flags == nil {
				call.Flags = map[string]string{}
			}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
	refuses(t, "list note.txt", nil, client.CodeUnknownFormat, contract.ExitUsage)
	refuses(t, "list a.gz", nil, client.CodeFileNotFound, contract.ExitUsage)
	refuses(t, "tree a.txt", map[string]string{"format": "gz"}, client.CodeNotListable, contract.ExitUsage)
}

func TestMissingProgram(t *testing.T) {
	dir := inFolder(t, map[string]string{"a.txt": "a", "a.tar": "text"})
	t.Setenv("PATH", t.TempDir())
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for _, line := range []string{"compress out.tar a.txt", "decompress out a.tar"} {
		providertest.Refuses(t, Provider, newCall(t, line, map[string]string{}), want, dir)
	}
	for _, line := range []string{"list a.tar", "tree a.tar"} {
		refuses(t, line, nil, contract.PrereqMissing, contract.ExitHuman)
	}
}
