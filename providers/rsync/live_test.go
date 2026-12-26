package rsync

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pascalandy/nicely/providers/rsync/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// realFolders runs a test against the installed rsync, on names that a user has.
func realFolders(t *testing.T) (src, dst string) {
	t.Helper()
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		t.Skip("set NCLY_DISTILL_LIVE=1 to run the real rsync")
	}
	t.Chdir(t.TempDir())
	put(t, "-src/a:1", "one")
	put(t, "-src/été 2026/line\nfeed", "two")
	put(t, "-src/zero", "")
	put(t, "-src/big", strings.Repeat("0123456789", 100_000))
	for _, err := range []error{os.Mkdir("-src/vide", 0o500), os.Symlink("a:1", "-src/link")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	return "-src", "dst"
}

func ok(t *testing.T, want fields, path string, args ...string) {
	t.Helper()
	okWith(t, want, nil, path, args...)
}

func okWith(t *testing.T, want fields, flags map[string]string, path string, args ...string) {
	t.Helper()
	call := newCall(t, path, args...)
	call.Flags = flags
	data, v := run(t, call)
	if v.Exit != 0 {
		t.Fatalf("%s %q: %+v", path, args, v)
	}
	for key, value := range want {
		if data[key] != value {
			t.Fatalf("%s %q: %s is %v, want %v", path, args, key, data[key], value)
		}
	}
}

var force = map[string]string{"force": "true"}

func TestLiveSync(t *testing.T) {
	src, dst := realFolders(t)
	ok(t, fields{"created": 8, "updated": 0}, "rsync sync", src, dst)
	if read(t, "dst/été 2026/line\nfeed") != "two" {
		t.Fatal("the sync lost content")
	}
	ok(t, fields{"in_sync": true}, "rsync compare", src, dst)
	ok(t, fields{"created": 0, "updated": 0}, "rsync sync", src, dst)
	put(t, "-src/a:1", "changed")
	put(t, "-src/new", "new")
	put(t, "dst/extra", "kept")
	ok(t, fields{"changed": 1, "missing": 1, "extraneous": 1}, "rsync compare", src, dst)
	wantCode(t, newCall(t, "rsync sync", src, dst), contract.ConfirmationRequired, 2)
	absent(t, "dst/new")
	okWith(t, fields{"created": 1, "updated": 1}, force, "rsync sync", src, dst)
	if read(t, "dst/a:1") != "changed" || read(t, "dst/extra") != "kept" {
		t.Fatal("the forced sync did not update, or it deleted a file")
	}
}

// rsync alone deletes the entry of the other type, or stops on a folder with content.
func TestLiveSyncKeepsTypes(t *testing.T) {
	src, dst := realFolders(t)
	put(t, "-src/x/in", "x")
	put(t, "dst/x", "kept")
	put(t, "other/x", "file")
	for _, args := range [][]string{{src, dst}, {"other", src}} {
		call := newCall(t, "rsync sync", args...)
		call.Flags = force
		wantCode(t, call, client.CodeDestinationConflict, 2)
	}
	if read(t, "dst/x") != "kept" || read(t, "-src/x/in") != "x" {
		t.Fatal("the sync replaced an entry of another type")
	}
}

func TestLiveSnapshot(t *testing.T) {
	src, dst := realFolders(t)
	ok(t, nil, "rsync sync", src, dst)
	put(t, "-src/a:1", "changed")
	ok(t, fields{"linked": 3, "copied": 1, "bytes": int64(7)}, "rsync snapshot", src, dst, "next")
	ok(t, fields{"in_sync": true}, "rsync compare", src, "next")
	old, _ := os.Stat("dst/big")
	linked, err := os.Stat("next/big")
	if err != nil || !os.SameFile(old, linked) || read(t, "dst/a:1") != "one" {
		t.Fatal("the snapshot copied an unchanged file, or it changed the previous one")
	}
}

func TestLiveFolderBatch(t *testing.T) {
	src, dst := realFolders(t)
	ok(t, nil, "rsync sync", src, dst)
	put(t, "-src/big", strings.Repeat("0123456789", 100_000)+"end")
	put(t, "dst/gone", "gone")
	if err := os.Chmod("-src/été 2026", 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, dir := range []string{src, "rebuilt"} {
			_ = os.Chmod(dir+"/été 2026", 0o700)
		}
	})
	ok(t, nil, "rsync batch create", src, dst, "up.batch")
	ok(t, nil, "rsync batch apply", "up.batch", dst, "rebuilt")
	ok(t, fields{"in_sync": true}, "rsync compare", src, "rebuilt")
	if read(t, "dst/gone") != "gone" {
		t.Fatal("the batch changed the old folder")
	}
	wantCode(t, newCall(t, "rsync batch apply", "up.batch", "dst/a:1", "out"), client.CodeInvalidBatch, 2)
	ok(t, nil, "rsync batch create", "-src/a:1", "dst/zero", "file.batch")
	wantCode(t, newCall(t, "rsync batch apply", "file.batch", dst, "out"), client.CodeInvalidBatch, 2)
	put(t, "dst/big", strings.Repeat("9876543210", 100_000))
	wantCode(t, newCall(t, "rsync batch apply", "up.batch", dst, "out"), client.CodeBatchMismatch, 2)
	absent(t, "out")
	if left, _ := filepath.Glob(".ncly-*"); len(left) > 0 {
		t.Fatalf("private folders stay: %v", left)
	}
}

// Each side holds other content behind the same size and time.
func TestLiveContentOnly(t *testing.T) {
	src, dst := realFolders(t)
	ok(t, nil, "rsync sync", src, dst)
	stamp := time.Now().Add(-time.Hour)
	for path, text := range map[string]string{"-src/a:1": "new", "dst/a:1": "old"} {
		put(t, path, text)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	ok(t, fields{"changed": 1}, "rsync compare", src, dst)
	ok(t, fields{"updated": 0}, "rsync sync", src, dst)
	sum := map[string]string{"force": "true", "checksum": "true"}
	okWith(t, fields{"updated": 1}, map[string]string{"force": "true", "checksum": "true", "dry-run": "true"}, "rsync sync", src, dst)
	okWith(t, fields{"updated": 1}, sum, "rsync sync", src, dst)
	if read(t, "dst/a:1") != "new" {
		t.Fatal("--checksum kept the old content")
	}
	put(t, "dst/a:1", "a newer one")
	okWith(t, fields{"updated": 1}, force, "rsync sync", src, dst)
	if read(t, "dst/a:1") != "new" {
		t.Fatal("a forced sync kept the newer file")
	}
	put(t, "dst/a:1", "old")
	for _, path := range []string{"-src/a:1", "dst/a:1"} {
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
	}
	wantCode(t, newCall(t, "rsync compare", src, dst), client.CodePermissionDenied, 2)
	wantCode(t, newCall(t, "rsync compare", "-src/a:1", "dst/a:1"), client.CodePermissionDenied, 2)
	call := newCall(t, "rsync sync", src, dst)
	call.Flags = sum
	wantCode(t, call, client.CodePermissionDenied, 2)
	call = newCall(t, "rsync compare", src, dst)
	call.Lists = map[string][]string{"exclude": {"a:1"}}
	if data, v := run(t, call); v.Exit != 0 || data["in_sync"] != true {
		t.Fatalf("an excluded file is read: %+v %+v", data, v)
	}
}

func TestLiveUmask(t *testing.T) {
	src, dst := realFolders(t)
	for _, path := range []string{"-src/a:1", "-src/big"} {
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	defer syscall.Umask(syscall.Umask(0o077))
	ok(t, nil, "rsync sync", src, dst)
	ok(t, fields{"updated": 0, "created": 0}, "rsync sync", src, dst)
	ok(t, fields{"linked": 4, "copied": 0}, "rsync snapshot", src, dst, "next")
	put(t, "old/a:1", "old")
	ok(t, nil, "rsync batch create", src, "old", "up.batch")
	ok(t, nil, "rsync batch apply", "up.batch", "old", "rebuilt")
	for _, root := range []string{dst, "next", "rebuilt"} {
		err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err == nil && info.Mode()&os.ModeSymlink == 0 && info.Mode().Perm()&0o077 != 0 {
				t.Errorf("%s has the mode %o", path, info.Mode().Perm())
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// Each bad batch gets the same answer from the plan and from the run, and changes nothing.
func TestLiveBadBatch(t *testing.T) {
	src, dst := realFolders(t)
	put(t, "old/z", "z")
	put(t, "new/aaaaaaaaaaaaa", "x")
	ok(t, nil, "rsync batch create", "new", "old", "good.batch")
	good := read(t, "good.batch")
	put(t, "hostile.batch", strings.Replace(good, "aaaaaaaaaaaaa", "../../pwn.txt", 1))
	put(t, "absolute.batch", strings.Replace(good, "aaaaaaaaaaaaa", "/tmp/pwn0.txt", 1))
	put(t, "text.batch", "not a batch at all\n")
	put(t, "empty.batch", "")
	put(t, "short.batch", good[:16])
	for _, name := range []string{"hostile", "absolute", "text", "empty", "short"} {
		for _, dry := range []string{"true", "false"} {
			call := newCall(t, "rsync batch apply", name+".batch", "old", "out")
			call.Flags["dry-run"] = dry
			if _, v := run(t, call); v.Lead != client.CodeInvalidBatch || v.Exit != 2 {
				t.Errorf("%s, dry run %s: %+v", name, dry, v)
			}
			absent(t, "out")
		}
	}
	okWith(t, nil, map[string]string{"dry-run": "true"}, "rsync batch apply", "good.batch", "old", "out")
	absent(t, "old/aaaaaaaaaaaaa")
	if read(t, "old/z") != "z" {
		t.Fatal("a dry run changed the old folder")
	}
	_, _ = src, dst
}
