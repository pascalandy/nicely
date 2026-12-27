package unrar

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/unrar/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// unrar exits 0 in most of these runs. No failure leaves a file.
func TestFailuresOfTheRun(t *testing.T) {
	dir := t.TempDir()
	archive := put(t, filepath.Join(dir, "x.rar"), whole)
	out := filepath.Join(dir, "o")
	single := one(`        Name: a.txt\n        Type: File\n        Size: 6`, "6")
	for name, tc := range map[string]struct {
		extra, path string
		args        []string
		want        contract.Code
		exit        contract.ExitCode
	}{
		"checksum":            {say("3", "a.txt                - checksum error"), "test", []string{archive}, client.CodeInvalidArchive, 2},
		"corrupt header":      {say("3", "Corrupt header is found"), "extract", []string{archive, out}, client.CodeInvalidArchive, 2},
		"corrupt file header": {say("3", "a.txt - the file header is corrupt"), "test", []string{archive}, client.CodeInvalidArchive, 2},
		"corrupt main header": {say("3", "Main archive header is corrupt"), "test", []string{archive}, client.CodeInvalidArchive, 2},
		"unknown method":      {say("3", "Unknown method in a.txt"), "test", []string{archive}, client.CodeInvalidArchive, 2},
		"corrupt comment":     {`case "$1 $*" in *-c-*) ;; "lt "*) echo 'ERROR: Corrupt CMT data block' >&2; exit 3;; esac`, "list", []string{archive}, client.CodeInvalidArchive, 2},
		"lost volume":         {say("6", "Cannot find volume x.part2.rar"), "test", []string{archive}, client.CodeVolumeMissing, 2},
		"skipped link":        {say("1", "Skipping the potentially unsafe up -> /etc link. For"), "extract", []string{archive, out}, client.CodeUnsafeEntry, 2},
		"needs a password":    {say("3", "Checksum error in the encrypted file a.txt. Corrupt file or wrong password."), "test", []string{archive}, client.CodePasswordRequired, 2},
		"unknown":             {say("9", "Cannot create x"), "extract", []string{archive, out}, contract.Runtime, 1},
		"drifted list":        {"echo; echo U; echo; echo unexpected; exit 0", "list", []string{archive}, contract.Runtime, 1},
		"forged entry":        {strings.Replace(single, " 6 1", " 6 2", 1), "list", []string{archive}, contract.Runtime, 1},
		"lost file":           {`[ "$1" != x ] || { echo hello > "$last/a.txt"; exit 0; }`, "extract", []string{archive, out}, client.CodeInvalidArchive, 2},
		"short file":          {`[ "$1" != x ] || { /bin/mkdir "$last/docs"; echo n > "$last/docs/c.txt"; echo hello > "$last/a.txt"; exit 0; }`, "extract", []string{archive, out}, client.CodeInvalidArchive, 2},
		"short entry":         {`[ "$1" != p ] || { echo hi; exit 0; }; ` + single, "entry", []string{archive, "a.txt", out}, client.CodeInvalidArchive, 2},
		"damaged entry":       {`[ "$1" != p ] || { echo hello; echo 'a.txt - checksum error' >&2; exit 3; }; ` + single, "entry", []string{archive, "a.txt", out}, client.CodeInvalidArchive, 2},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.extra)
			fails(t, call(t, tc.path, nil, tc.args...), tc.want, tc.exit)
			if tc.path == "extract" && tc.exit == contract.ExitUsage {
				fails(t, call(t, tc.path, flags{"dry-run": "true"}, tc.args...), tc.want, tc.exit)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || read(t, archive) != whole {
				t.Errorf("the failure left files: %v %v", entries, err)
			}
		})
	}
}

// A file that another program writes during the work is not the one that --force allows.
func TestLateWriterIsKept(t *testing.T) {
	dir := t.TempDir()
	archive := put(t, filepath.Join(dir, "x.rar"), whole)
	for name, before := range map[string]string{"new": "", "old": "older"} {
		folder := filepath.Join(dir, name)
		late := filepath.Join(folder, "a.txt")
		if before != "" {
			put(t, late, before)
		}
		tool(t, `[ "$1" != x ] || printf LATE > "`+late+`"`)
		fails(t, call(t, "extract", flags{"force": "true"}, archive, folder), client.CodeOutputConflict, contract.ExitRuntime)
		if got := read(t, late); got != "LATE" {
			t.Errorf("%s: the file holds %q", name, got)
		}
		clean(t, folder)
	}
	tool(t, `[ "$1" != p ] || printf LATE > "`+filepath.Join(dir, "e")+`"; `+one(`        Name: a.txt\n        Type: File\n        Size: 6`, "6"))
	fails(t, call(t, "entry", flags{"force": "true"}, archive, "a.txt", filepath.Join(dir, "e")), client.CodeOutputConflict, contract.ExitRuntime)
	if got := read(t, filepath.Join(dir, "e")); got != "LATE" {
		t.Errorf("the entry holds %q", got)
	}
}

// The message names the entry, and not the archive.
func TestUnsafeEntryIsNamed(t *testing.T) {
	dir := t.TempDir()
	tool(t, say("1", "Skipping the potentially unsafe docs/l -> ../a.txt link. For"))
	c := call(t, "extract", flags{"flat": "true"}, put(t, filepath.Join(dir, "x.rar"), whole), filepath.Join(dir, "o"))
	if out := Provider.Handlers[c.Path](t.Context(), c); len(out.Errors) != 1 || !strings.Contains(out.Errors[0].Message, "docs/l") {
		t.Errorf("%+v", out.Errors)
	}
}

// --existing never skips a file because of a pipe in its place, or because of a file behind a link.
func TestInTheWayOfExisting(t *testing.T) {
	dir := t.TempDir()
	archive := put(t, filepath.Join(dir, "x.rar"), whole)
	pipe, link := filepath.Join(dir, "pipe"), filepath.Join(dir, "link")
	put(t, filepath.Join(pipe, "x"), "")
	put(t, filepath.Join(link, "x"), "")
	put(t, filepath.Join(dir, "outside/c.txt"), "newer")
	if err := errors.Join(syscall.Mkfifo(filepath.Join(pipe, "a.txt"), 0o600), os.Symlink("../outside", filepath.Join(link, "docs"))); err != nil {
		t.Fatal(err)
	}
	tool(t, `[ "$1" != x ] || exit 10`)
	for _, existing := range []string{"skip", "update", "freshen"} {
		for _, dry := range []string{"false", "true"} {
			for _, folder := range []string{pipe, link} {
				fails(t, call(t, "extract", flags{"existing": existing, "dry-run": dry}, archive, folder), client.CodeOutputExists, contract.ExitUsage)
			}
		}
	}
}

func TestPublication(t *testing.T) {
	defer syscall.Umask(syscall.Umask(0o077))
	dir := t.TempDir()
	t.Chdir(dir)
	put(t, "-x.rar", whole)
	put(t, "real/x.rar", whole)
	if err := os.Mkdir("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	tool(t, `[ "$1" != x ] || /bin/chmod 644 "$last" 2>/dev/null; [ "$1" != x ] || /bin/chmod 755 "$last"`)
	done(t, call(t, "extract", nil, "-x.rar", "-new"))
	done(t, call(t, "extract", nil, "link/../x.rar", "link/../new"))
	for _, name := range []string{"-new/a.txt", "real/new/docs/c.txt"} {
		if info, err := os.Stat(name); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", name, info, err)
		}
	}
	if err := os.Chmod("-new/a.txt", 0o640); err != nil { //nolint:gosec // The test needs a mode that the umask forbids.
		t.Fatal(err)
	}
	if got := done(t, call(t, "extract", flags{"force": "true"}, "-x.rar", "-new")); got["replaced"] != 2.0 {
		t.Errorf("replaced: %v", got["replaced"])
	}
	if info, err := os.Stat("-new/a.txt"); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("a replaced file keeps its mode: %v %v", info, err)
	}
	clean(t, "-new")
	clean(t, "real/new")
}

func TestWriterDuringListing(t *testing.T) {
	d := t.TempDir()
	archive := put(t, d+"/x.rar", whole)
	path := put(t, d+"/out/a.txt", "old")
	tool(t, `[ "$1" != lt ] || printf other > "`+path+`"`)
	fails(t, call(t, "extract", flags{"force": "true"}, archive, d+"/out"), client.CodeOutputConflict, contract.ExitRuntime)
	if got := read(t, path); got != "other" {
		t.Fatal(got)
	}
}

func TestEntryWriterDuringListing(t *testing.T) {
	dir := t.TempDir()
	archive := put(t, dir+"/x.rar", whole)
	dest := put(t, dir+"/out", "original")
	tool(t, `[ "$1" != lt ] || printf LATE > "`+dest+`"; `+one(`        Name: a.txt\n        Type: File\n        Size: 6`, "6"))
	fails(t, call(t, "entry", flags{"force": "true"}, archive, "a.txt", dest), client.CodeOutputConflict, contract.ExitRuntime)
	if got := read(t, dest); got != "LATE" {
		t.Fatal(got)
	}
}
