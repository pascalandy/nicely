package atool

import (
	"archive/tar"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/atool/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func makeTar(t *testing.T, name string, headers ...tar.Header) {
	t.Helper()
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	w := tar.NewWriter(f)
	for _, h := range headers {
		if h.Mode == 0 {
			h.Mode = 0o644
		}
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(make([]byte, h.Size)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

type flags = map[string]string

func TestRefusalsInBothModes(t *testing.T) {
	useFake(t, "")
	dir := inFolder(t, map[string]string{
		"a.txt": "a", "d/a.txt": "other", "e/a.txt": "e", "old.tar": "old", "old": "old", "old.tgz": "old", "bad.tar": "text", "note.txt": "n", "junk.rar": "junk", "junk.a": "junk",
		"solo.gz": "x", "empty.zip": "", ".tar": "x", "taken/a.txt": "mine", "back\\slash": "x",
	})
	for link, to := range map[string]string{"broken": "nowhere", "to-folder": "d", "in/link": "../d"} {
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, link); err != nil {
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
	done(t, "create good.tar a.txt", nil)
	done(t, "create same.tar.gz a.txt", nil)
	makeTar(t, "up.tar", tar.Header{Name: "../up"})
	makeTar(t, "abs.tar", tar.Header{Name: "/abs"})
	makeTar(t, "pipe.tar", tar.Header{Name: "p", Typeflag: tar.TypeFifo})
	makeTar(t, "below.tar", tar.Header{Name: "l", Typeflag: tar.TypeSymlink, Linkname: "/"}, tar.Header{Name: "l/x"})
	makeTar(t, "links.tar", tar.Header{Name: "l", Typeflag: tar.TypeSymlink, Linkname: "x"})
	hard := func(name, target string) tar.Header {
		return tar.Header{Name: name, Typeflag: tar.TypeLink, Linkname: target}
	}
	makeTar(t, "hard.tar", tar.Header{Name: "h/a"}, hard("h/b", "h/a"))
	makeTar(t, "hard-abs.tar", tar.Header{Name: "a"}, hard("b", "/etc/passwd"))
	makeTar(t, "hard-up.tar", tar.Header{Name: "a"}, hard("b", "../a"))
	makeTar(t, "hard-below.tar", tar.Header{Name: "l", Typeflag: tar.TypeSymlink, Linkname: "/etc"}, hard("b", "l/passwd"))
	makeTar(t, "hard-link.tar", tar.Header{Name: "l", Typeflag: tar.TypeSymlink, Linkname: "/etc"}, hard("b", "l"), tar.Header{Name: "b/x"})
	makeTar(t, "none.tar")
	for _, tc := range []struct {
		line  string
		flags flags
		code  contract.Code
	}{
		{"create out.tar nope", nil, client.CodeFileNotFound},
		{"extract nope.tar", nil, client.CodeFileNotFound},
		{"extract d", flags{"format": "tar"}, contract.UsageInvalid},
		{"create old.tar a.txt", nil, contract.ConfirmationRequired},
		{"create a.txt a.txt", flags{"format": "tar", "force": "true"}, contract.UsageInvalid},
		{"create out a.txt", nil, client.CodeUnsupportedFormat},
		{"create out.rar a.txt", nil, client.CodeUnsupported},
		{"create out.tar.Z a.txt", nil, client.CodeUnsupported},
		{"create out.tar a.txt", flags{"format": "zst"}, contract.UsageInvalid},
		{"create out.tar a.txt", flags{"level": "3"}, contract.UsageInvalid},
		{"create out.7z a.txt", flags{"level": "10"}, contract.UsageInvalid},
		{"create out.gz a.txt note.txt", nil, contract.UsageInvalid},
		{"create out.gz d", nil, contract.UsageInvalid},
		{"create gone/../out.tar a.txt", nil, contract.UsageInvalid},
		{"create out.tar a.txt a.txt", nil, contract.UsageInvalid},
		{"create out.a d/a.txt e/a.txt", nil, contract.UsageInvalid},
		{"create out.a d", nil, client.CodeUnsupported},
		{"create out.tar " + pipe, nil, client.CodeUnsupported},
		{"create out.tar to-folder", nil, client.CodeUnsupported},
		{"create out.zip in", nil, client.CodeUnsupported},
		{"create out.zip broken", nil, client.CodeUnsupported},
		{"create out.zip back\\slash", nil, client.CodeUnsupported},
		{"create out.tar name\xff", nil, contract.UsageInvalid},
		{"create out.tar ..", nil, contract.UsageInvalid},
		{"create-each a.txt", nil, contract.UsageInvalid},
		{"create-each a.txt d/a.txt", flags{"format": "zip"}, contract.UsageInvalid},
		{"create-each a.txt", flags{"format": "zip", "into": "gone"}, contract.UsageInvalid},
		{"create-each old", flags{"format": "tar"}, contract.ConfirmationRequired},
		{"repack-each old.tgz", flags{"format": "tar"}, contract.ConfirmationRequired},
		{"repack good.tar new.tar", nil, contract.UsageInvalid},
		{"repack good.tar new.gz", nil, contract.UsageInvalid},
		{"repack good.tar new.a", nil, client.CodeUnsupported},
		{"repack good.tar old.tar", nil, contract.ConfirmationRequired},
		{"repack good.tar a.txt", nil, client.CodeUnsupportedFormat},
		{"repack links.tar new.zip", nil, client.CodeUnsupported},
		{"repack bad.tar new.zip", nil, client.CodeInvalidArchive},
		{"repack-each good.tar good.tar", flags{"format": "zip"}, contract.UsageInvalid},
		{"repack-each up.tar", flags{"format": "zip"}, client.CodeUnsafeArchive},
		{"extract note.txt", nil, client.CodeUnsupportedFormat},
		{"extract .tar", nil, contract.UsageInvalid},
		{"extract name\xff", flags{"format": "tar"}, contract.UsageInvalid},
		{"extract bad.tar", nil, client.CodeInvalidArchive},
		{"extract junk.rar", nil, client.CodeInvalidArchive},
		{"extract junk.a", nil, client.CodeInvalidArchive},
		{"extract empty.zip", nil, client.CodeInvalidArchive},
		{"extract up.tar", nil, client.CodeUnsafeArchive},
		{"extract abs.tar", nil, client.CodeUnsafeArchive},
		{"extract pipe.tar", nil, client.CodeUnsafeArchive},
		{"extract-to out below.tar", nil, client.CodeUnsafeArchive},
		{"extract hard-abs.tar", nil, client.CodeUnsafeArchive},
		{"extract hard-up.tar", nil, client.CodeUnsafeArchive},
		{"extract-to out hard-below.tar", nil, client.CodeUnsafeArchive},
		{"extract-to out hard-link.tar", nil, client.CodeUnsafeArchive},
		{"extract hard.tar", flags{"member": "h/b"}, client.CodeUnsupported},
		{"extract none.tar", nil, client.CodeUnsupported},
		{"extract good.tar", nil, client.CodeOutputExists},
		{"extract-to taken good.tar", nil, client.CodeOutputExists},
		{"extract good.tar same.tar.gz", flags{"into": "out"}, contract.UsageInvalid},
		{"extract good.tar same.tar.gz", flags{"member": "a.txt"}, contract.UsageInvalid},
		{"extract good.tar", flags{"member": "b.txt"}, client.CodeMemberNotFound},
		{"extract good.tar", flags{"member": "--help"}, contract.UsageInvalid},
		{"extract good.tar", flags{"member": "@list"}, contract.UsageInvalid},
		{"extract solo.gz", flags{"member": "x"}, client.CodeUnsupported},
		{"extract-to a.txt good.tar", nil, contract.UsageInvalid},
		{"extract-to broken good.tar", nil, contract.UsageInvalid},
		{"extract-to gone/../out good.tar", nil, contract.UsageInvalid},
	} {
		t.Run(tc.line, func(t *testing.T) {
			call := newCall(t, tc.line, tc.flags)
			if call.Flags == nil {
				call.Flags = flags{}
			}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
	for _, tc := range []struct {
		line string
		code contract.Code
	}{
		{"list solo.gz", client.CodeUnsupported},
		{"list note.txt", client.CodeUnsupportedFormat},
		{"list bad.tar", client.CodeInvalidArchive},
		{"cat good.tar", contract.UsageInvalid},
		{"cat good.tar nope", client.CodeMemberNotFound},
		{"cat good.tar -x", contract.UsageInvalid},
		{"cat solo.gz x", client.CodeUnsupported},
		{"cat hard.tar h/b", client.CodeUnsupported},
		{"cat hard.tar h/a h/b", client.CodeUnsupported},
		{"diff good.tar", contract.UsageInvalid},
		{"diff good.tar up.tar", client.CodeUnsafeArchive},
	} {
		refuses(t, tc.line, nil, tc.code, contract.ExitUsage)
	}
	if err := os.WriteFile("x.cpio", []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	refuses(t, "cat x.cpio x", nil, client.CodeUnsupported, contract.ExitUsage)
}

func TestPermission(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	useFake(t, "")
	dir := inFolder(t, map[string]string{"a.txt": "a", "shut": "x", "closed/": ""})
	done(t, "create good.tar a.txt", nil)
	for path, mode := range map[string]os.FileMode{"shut": 0, "closed": 0o500} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	want := contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage}
	providertest.Refuses(t, Provider, newCall(t, "extract-to closed good.tar", flags{}), want, "good.tar", "a.txt")
	refuses(t, "create out.tar shut", nil, client.CodePermissionDenied, contract.ExitUsage)
	refuses(t, "create out.tar shut", flags{"dry-run": "true"}, client.CodePermissionDenied, contract.ExitUsage)
	_ = os.Chmod(dir+"/closed", 0o700)
}

func TestMissingProgram(t *testing.T) {
	dir := inFolder(t, map[string]string{"a.txt": "a", "a.tar": "text", "a.zip": "text", "a.rar": "Rar!\x1a\x07\x00"})
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	check := func(lines ...string) {
		t.Helper()
		for _, line := range lines {
			providertest.Refuses(t, Provider, newCall(t, line, flags{}), want, dir)
		}
	}
	t.Setenv("PATH", t.TempDir())
	check("create out.tar a.txt", "extract a.tar", "extract-to out a.tar", "repack a.tar b.zip")
	providertest.Refuses(t, Provider, newCall(t, "create-each a.txt", flags{"format": "zip"}), want, dir)
	providertest.Refuses(t, Provider, newCall(t, "repack-each a.tar", flags{"format": "zip"}), want, dir)
	for _, line := range []string{"list a.tar", "cat a.tar x", "diff a.tar a.zip"} {
		refuses(t, line, nil, contract.PrereqMissing, contract.ExitHuman)
	}
	// atool is there, and the helper of the format is not.
	useFake(t, "", "unzip", "unrar", "xz", "diff")
	check("extract a.zip", "extract a.rar", "create out.tar.xz a.txt", "create out.zip a.txt")
	refuses(t, "diff a.tar a.tar", nil, contract.PrereqMissing, contract.ExitHuman)
}
