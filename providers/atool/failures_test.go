package atool

import (
	"archive/tar"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/atool/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestMessages follows one message of each kind to the exit, in both modes, also when atool exits 0.
// TestFailureTable of the client covers every other message.
func TestMessages(t *testing.T) {
	for message, code := range map[string]contract.Code{
		"   skipping: s.txt                   unable to get password": client.CodeEncrypted,
		"xz: a.tar.xz: Unexpected end of input":                       client.CodeInvalidArchive,
	} {
		dir := inFolder(t, map[string]string{"a.zip": "text"})
		for _, behavior := range []string{"fail:", "warn:"} {
			useFake(t, behavior+message)
			want := contract.Verdict{Lead: code, Exit: contract.ExitUsage}
			providertest.Refuses(t, Provider, newCall(t, "extract-to out a.zip", flags{}), want, dir)
			refuses(t, "list a.zip", nil, code, contract.ExitUsage)
		}
	}
	for _, behavior := range []string{"fail:Something new", "warn:Something new", "fail:", "fail:tar: x: No space left on device\ntar: Unexpected EOF in archive"} {
		inFolder(t, map[string]string{"in.txt": "x"})
		makeTar(t, "a.tar", tar.Header{Name: "a"})
		useFake(t, behavior)
		refuses(t, "extract a.tar", nil, contract.Runtime, contract.ExitRuntime)
		refuses(t, "create out.tar in.txt", nil, contract.Runtime, contract.ExitRuntime)
	}
	// The caller gave no archive to create, so a damaged one is a failure of the run.
	useFake(t, "fail-list:tar: Unexpected EOF in archive")
	refuses(t, "create out.tar in.txt", nil, contract.Runtime, contract.ExitRuntime)
}

// TestSilentDamage covers an atool that exits 0 with a wrong result. Nothing is published then.
func TestSilentDamage(t *testing.T) {
	useFake(t, "")
	inFolder(t, map[string]string{"d/a.txt": "a", "d/b.txt": "b", "kept.tar": "kept"})
	done(t, "create good.tar d", nil)
	for _, behavior := range []string{"skip", "alter"} {
		useFake(t, behavior)
		refuses(t, "create out.tar d", nil, contract.Runtime, contract.ExitRuntime)
		refuses(t, "create kept.tar d", flags{"force": "true"}, contract.Runtime, contract.ExitRuntime)
	}
	useFake(t, "skip")
	refuses(t, "extract good.tar", flags{"into": "out"}, contract.Runtime, contract.ExitRuntime)
	refuses(t, "extract-to out good.tar", nil, contract.Runtime, contract.ExitRuntime)
	useFake(t, "text-list:no listing at all")
	refuses(t, "list good.tar", nil, contract.Runtime, contract.ExitRuntime)
	useFake(t, "text-diff:")
	refuses(t, "diff good.tar good.tar", nil, contract.Runtime, contract.ExitRuntime)
	for _, text := range []string{"bin\x00ary", "\xff\xfe", strings.Repeat("x", 1_000_001)} {
		useFake(t, "")
		write(t, map[string]string{"big": text})
		done(t, "create big.tar big", flags{"force": "true"})
		refuses(t, "cat big.tar big", nil, client.CodeNotPrintable, contract.ExitUsage)
	}
	if _, err := os.Lstat("out"); err == nil || read(t, "kept.tar") != "kept" {
		t.Fatal("a failed run changed the folder")
	}
}

// A file that another program writes during the work stays.
func TestLateWriterIsKept(t *testing.T) {
	inFolder(t, map[string]string{"a.txt": "a", "b.txt": "b"})
	useFake(t, "")
	done(t, "create in.tar a.txt b.txt", nil)
	for line, late := range map[string]string{"create new.tar a.txt": "new.tar", "extract-to fresh in.tar": "fresh"} {
		verb := "extract-to"
		if strings.HasPrefix(line, "create") {
			verb = "add"
		}
		path, err := filepath.Abs(late)
		if err != nil {
			t.Fatal(err)
		}
		useFake(t, "late-"+verb+":"+path)
		refuses(t, line, nil, client.CodeOutputConflict, contract.ExitRuntime)
		if read(t, late) != "LATE" {
			t.Errorf("%s: the late file changed", line)
		}
	}
}

// --force allows the replacement of the file that was there before the work, and of no later one.
func TestLateWriterIsKeptWithForce(t *testing.T) {
	inFolder(t, map[string]string{"a.txt": "a", "old.tar": "old", "a.txt.tar": "old"})
	useFake(t, "")
	done(t, "create in.tgz a.txt", flags{"force": "true"})
	for line, late := range map[string]string{
		"create old.tar a.txt": "old.tar", "create-each a.txt": "a.txt.tar", "repack in.tgz old.tar": "old.tar", "create fresh.tar a.txt": "fresh.tar",
	} {
		verb, _, _ := strings.Cut(strings.Replace(strings.Fields(line)[0], "create", "add", 1), "-")
		path, err := filepath.Abs(late)
		if err != nil {
			t.Fatal(err)
		}
		options := flags{"force": "true"}
		if strings.Contains(line, "-each") {
			options["format"] = "tar"
		}
		useFake(t, "late-"+verb+":"+path)
		refuses(t, line, options, client.CodeOutputConflict, contract.ExitRuntime)
		if read(t, late) != "LATE" {
			t.Errorf("%s: the late file changed", line)
		}
		useFake(t, "")
		done(t, line, options)
	}
}

// The names of an archive never meet a name that the client uses for itself.
func TestMemberNames(t *testing.T) {
	inFolder(t, nil)
	useFake(t, "")
	hard := tar.Header{Name: "d/h", Typeflag: tar.TypeLink, Linkname: "d/a"}
	makeTar(t, "names.tar", tar.Header{Name: ".umask", Mode: 0o600}, tar.Header{Name: "d/", Typeflag: tar.TypeDir, Mode: 0o700}, tar.Header{Name: "d/a", Mode: 0o600}, hard)
	wants(t, done(t, "extract-to out names.tar", nil), map[string]any{"files": 3})
	wants(t, done(t, "extract names.tar", flags{"into": "both", "member": "d"}), map[string]any{"files": 2})
	for _, name := range []string{"out/.umask", "out/d/h", "both/d/h"} {
		read(t, name)
	}
}

func TestCancellation(t *testing.T) {
	for signal, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		for _, line := range []string{"create out.tar a.txt", "extract a.zip"} {
			marker := filepath.Join(t.TempDir(), "marker")
			useFake(t, "hang:"+marker)
			dir := inFolder(t, map[string]string{"a.txt": "a", "a.zip": "text"})
			call := newCall(t, line, nil)
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}},
				func(ctx context.Context) contract.Outcome { return Provider.Handlers[call.Path](ctx, call) })
			noStage(t)
		}
	}
}

// The settings of the caller could make atool delete its input or run another program.
func TestCallerSettingsStayOut(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "environment")
	useFake(t, "environment:"+marker)
	inFolder(t, map[string]string{"a.zip": "text"})
	for _, name := range []string{"TAR_OPTIONS", "PERL5OPT", "XZ_OPT", "ZIPOPT", "UNZIP", "HOME"} {
		t.Setenv(name, "caller")
	}
	run(t, "list a.zip", nil)
	if text := read(t, marker); strings.Contains(text, "=caller") || !strings.Contains(text, "--config=/dev/null") {
		t.Fatalf("environment: %s", text)
	}
}

func TestPrintedText(t *testing.T) {
	useFake(t, "")
	inFolder(t, map[string]string{"d/a.txt": "alpha\n"})
	for _, tc := range []struct {
		line, want string
		flags      flags
	}{
		{"create plan.tar d", "Checked 1 file for \"plan.tar\" (tar, 2.6 kB)", flags{"dry-run": "true"}},
		{"create d.tar d", "Packed 1 file into \"d.tar\"", nil},
		{"create-each d", "\"d.tar.xz\"\nMade 1 archive", flags{"format": "tar.xz"}},
		{"repack d.tar d.tar.gz", "Converted \"d.tar\" into \"d.tar.gz\" with 1 file", nil},
		{"repack-each d.tar", "\"d.tgz\"\nChecked 1 archive", flags{"format": "tgz", "dry-run": "true"}},
		{"extract d.tar", "\"out/d\"\nChecked 1 file for \"out\"", flags{"dry-run": "true", "into": "out"}},
		{"extract-to out d.tar", "\"out/d\"\nUnpacked 1 file into \"out\"", nil},
		{"list d.tar", "\"d/\"\n\"d/a.txt\"\n2 members, 6 B.\n", nil},
		{"cat d.tar d/a.txt", "alpha\n", nil},
		{"diff d.tar d.tar", "Both archives hold the same content.\n", nil},
	} {
		var stdout bytes.Buffer
		call := newCall(t, tc.line, tc.flags)
		call.JSON, call.Stdout = false, &stdout
		if out := Provider.Handlers[call.Path](t.Context(), call); len(out.Errors) != 0 || !strings.HasPrefix(stdout.String(), tc.want) {
			t.Errorf("%s: %+v %q", tc.line, out.Errors, stdout.String())
		}
	}
}
