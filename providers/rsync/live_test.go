package rsync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
