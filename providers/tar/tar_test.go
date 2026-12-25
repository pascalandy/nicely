package tar

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/tar/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestCommands(t *testing.T) {
	old := []header{file("a.txt"), file("empty")}
	for _, tc := range []struct {
		line    string
		result  []header
		text    string
		changed int
	}{
		{"create out a.txt", []header{file("a.txt")}, "Entries: 1.", 1},
		{"create out a.txt --exclude=b* --format=pax", []header{file("a.txt")}, "Entries: 1.", 1},
		{"append a.tar out a.txt", append(old, file("a.txt")), "Added: 1.", 1},
		{"update a.tar out a.txt", old, "Newer files added: 0.", 0},
		{"concatenate a.tar a.tar out", append(old, old...), "second archive: 2.", 2},
		{"delete a.tar out empty", old[:1], "Removed: 1.", 1},
		{"extract-file a.tar a.txt out", nil, "Wrote \"out\"", -1},
	} {
		t.Run(tc.line, func(t *testing.T) {
			dir := folder(t)
			install(t, "")
			result(t, archive(t, "alpha", tc.result...))
			planned, _, text := run(t, tc.line+" --dry-run")
			if len(planned.Errors) != 0 || !strings.Contains(text, "would write") {
				t.Fatalf("%+v %q", planned, text)
			}
			if _, err := os.Lstat("out"); err == nil {
				t.Fatal("the dry run wrote the output")
			}
			before := syscall.Umask(0o077)
			out, _, text := run(t, tc.line)
			syscall.Umask(before)
			if len(out.Errors) != 0 || !strings.Contains(text, tc.text) {
				t.Fatalf("%+v %q", out, text)
			}
			if tc.changed >= 0 && data(out)["entries_changed"] != tc.changed {
				t.Errorf("%+v", out.Data)
			}
			if info, err := os.Stat("out"); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("%v %v", info, err)
			}
			private(t, dir)
		})
	}
}

func TestExtract(t *testing.T) {
	dir := folder(t)
	install(t, "")
	planned, _, text := run(t, "extract a.tar new --dry-run")
	if data(planned)["creates_directory"] != true || !strings.Contains(text, "would extract into") {
		t.Fatalf("%+v %q", planned, text)
	}
	if out, _, text := run(t, "extract a.tar new"); data(out)["bytes_written"] != int64(9) || !strings.Contains(text, "Entries: 3.") {
		t.Fatalf("%+v %q", out, text)
	}
	if raw, err := os.ReadFile("new/d/b.txt"); err != nil || string(raw) != "beta" {
		t.Errorf("%q %v", raw, err)
	}
	private(t, filepath.Join(dir, "new"))
	// A tar that exits 0 without all of the content leaves nothing behind.
	write(t, os.Getenv("FAKE")+"/tree/d/b.txt", "bet")
	if _, v, _ := run(t, "extract a.tar short"); v.Lead != contract.Runtime {
		t.Errorf("%+v", v)
	}
	if _, err := os.Lstat("short"); err == nil {
		t.Error("a failed extraction left its folder")
	}
}

func TestReads(t *testing.T) {
	folder(t)
	install(t, "")
	out, _, text := run(t, "list a.tar")
	if data(out)["entries"] != 3 || data(out)["content_bytes"] != int64(9) || !strings.Contains(text, "\"d/\"  directory") {
		t.Errorf("%+v %q", out, text)
	}
	out, _, text = run(t, "compare a.tar box")
	if data(out)["identical"] != false || data(out)["same_content"] != true || !strings.Contains(text, "The content matches") {
		t.Errorf("%+v %q", out, text)
	}
	write(t, os.Getenv("FAKE")+"/lost", "")
	if out, _, text = run(t, "compare a.tar box"); data(out)["same_content"] != false || !strings.Contains(text, "\"d\": missing") {
		t.Errorf("%+v %q", out, text)
	}
	write(t, os.Getenv("FAKE")+"/comparison", "\"a.txt\": Colour differs\n")
	if _, v, _ := run(t, "compare a.tar box"); v.Lead != contract.Runtime {
		t.Errorf("%+v", v)
	}
	write(t, os.Getenv("FAKE")+"/listing", "new layout\n")
	if _, v, _ := run(t, "list a.tar"); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
		t.Errorf("%+v", v)
	}
}

func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		line string
		code contract.Code
	}{
		{"create out absent", client.CodeFileNotFound},
		{"list-in-extract absent.tar new", client.CodeFileNotFound},
		{"extract secret new", client.CodePermissionDenied},
		{"append junk.tar out a.txt", client.CodeInvalidArchive},
		{"append cut.tar out a.txt", client.CodeInvalidArchive},
		{"extract cut.tar new", client.CodeInvalidArchive},
		{"concatenate a.tar a.tar.gz out", client.CodeCompressedArchive},
		{"extract a.tar.gz new", client.CodeCompressedArchive},
		{"delete a.tar out absent", client.CodeMemberNotFound},
		{"extract-file a.tar absent out", client.CodeMemberNotFound},
		{"delete linked.tar out a.txt", client.CodeMemberLinked},
		{"extract-file a.tar empty out", client.CodeEmptyOutput},
		{"extract a.tar box", client.CodeOutputExists},
		{"create out pipe", client.CodeUnsupportedFile},
		{"create kept a.txt", contract.ConfirmationRequired},
		{"append a.tar a.tar a.txt", contract.ConfirmationRequired},
		{"update a.tar kept a.txt", contract.ConfirmationRequired},
		{"delete a.tar kept a.txt", contract.ConfirmationRequired},
		{"concatenate a.tar a.tar kept", contract.ConfirmationRequired},
		{"extract-file a.tar a.txt kept", contract.ConfirmationRequired},
		{"create a.txt a.txt --force", contract.UsageInvalid},
		{"create box/out box", contract.UsageInvalid},
		{"create absent/out a.txt", contract.UsageInvalid},
		{"append box out a.txt", contract.UsageInvalid},
		{"append pipe out a.txt", contract.UsageInvalid},
		{"concatenate a.tar linked.tar linked.tar --force", contract.UsageInvalid},
		{"extract a.tar a.txt", contract.UsageInvalid},
		{"extract a.tar absent/new", contract.UsageInvalid},
		{"extract-file linked.tar h out", contract.UsageInvalid},
	} {
		t.Run(tc.line, func(t *testing.T) {
			dir := folder(t)
			install(t, "")
			// The folder snapshot reads each file.
			if !strings.Contains(tc.line, "secret") {
				if err := os.Remove("secret"); err != nil {
					t.Fatal(err)
				}
			}
			if !strings.Contains(tc.line, "pipe") {
				if err := os.Remove("pipe"); err != nil {
					t.Fatal(err)
				}
			}
			paths := []string{dir}
			if strings.Contains(tc.line, "secret") || strings.Contains(tc.line, "pipe") {
				paths = []string{filepath.Join(dir, "a.tar"), filepath.Join(dir, "box")}
			}
			call := callOf(t, strings.Replace(tc.line, "list-in-extract", "extract", 1))
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, paths...)
		})
	}
}
