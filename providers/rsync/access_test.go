package rsync

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/rsync/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// rsync exits 0 on a file that it cannot read. It reports a change, or no change when it can read neither side.
func TestUnreadable(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for _, side := range []string{a, b} {
		if err := os.Chmod(put(t, filepath.Join(side, "f"), "x"), 0); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("f", filepath.Join(side, "l")); err != nil {
			t.Fatal(err)
		}
	}
	sync := newCall(t, "rsync sync", a, b)
	sync.Flags["checksum"] = "true"
	for _, line := range []string{">fc.T......|1|f", ".f         |1|f"} {
		fake(t, `echo "`+line+`"`)
		for _, call := range []provider.Call{newCall(t, "rsync compare", a, b), newCall(t, "rsync compare", a+"/f", b+"/f"), sync} {
			wantCode(t, call, client.CodePermissionDenied, 2)
		}
	}
	// A link is compared by its text, so its target may be closed.
	fake(t, `echo "cLc.T......|1|l"; echo ".d         |1|./"`)
	if data, v := run(t, newCall(t, "rsync compare", a, b)); v.Exit != 0 || data["changed"] != 1 {
		t.Fatalf("link: %+v %+v", data, v)
	}
}

// The counts cover each row, and the answer lists the first ones.
func TestManyChanges(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	put(t, filepath.Join(a, "f"), "x")
	put(t, filepath.Join(b, "f"), "x")
	fake(t, `i=0; while [ $i -lt 1001 ]; do echo ">f+++++++++|1|n$i"; i=$((i+1)); done`)
	dry := newCall(t, "rsync sync", a, b)
	dry.Flags["dry-run"] = "true"
	for call, count := range map[*provider.Call]string{ptr(newCall(t, "rsync compare", a, b)): "missing", &dry: "created"} {
		data, v := run(t, *call)
		if v.Exit != 0 || data[count] != 1001 || data["truncated"] != true || len(data["changes"].([]client.Change)) != client.ItemLimit {
			t.Fatalf("%s: %+v %+v", call.Path, data[count], v)
		}
	}
}

func ptr(call provider.Call) *provider.Call { return &call }

// A folder after a link and ".." is the one that the system opens, not the one that the text suggests.
func TestParentAfterLink(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	put(t, "far/inner/x", "x")
	put(t, "far/in", "content")
	put(t, "in", "wrong")
	if err := os.Symlink("far/inner", "link"); err != nil {
		t.Fatal(err)
	}
	fake(t, `[ "$5" = "./link/../in" ] || [ "$4" = "./link/../in" ] || [ "$3" = "./link/../in" ] || exit 9; printf content >"$last"`)
	call := newCall(t, "rsync copy", "link/../in", "link/../out")
	call.Flags["dry-run"] = "true"
	if _, v := run(t, call); v.Exit != 0 {
		t.Fatalf("dry run: %+v", v)
	}
	delete(call.Flags, "dry-run")
	if _, v := run(t, call); v.Exit != 0 || read(t, "far/out") != "content" {
		t.Fatalf("copy: %+v", v)
	}
	absent(t, "out")
	for path, args := range map[string][]string{"rsync copy": {"nope/../in", "o"}, "rsync sync": {"nope/../far", "o"}} {
		providertest.Refuses(t, Provider, provider.Call{Path: path, Args: args, Printer: testPrinter(t)}, contract.Verdict{Lead: client.CodeFileNotFound, Exit: contract.ExitUsage}, dir)
	}
}

// rsync ignores the umask with --perms, so the client removes the same rights with --chmod.
func TestUmask(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	put(t, filepath.Join(a, "f"), "x")
	for mask, want := range map[int]string{0o077: "--chmod=o-x,o-w,o-r,g-x,g-w,g-r", 0o022: "--chmod=o-w,g-w", 0: ""} {
		old := syscall.Umask(mask)
		fake(t, `for i in "$@"; do case "$i" in --chmod=*) got="$i";; esac; done; [ "$got" = "`+want+`" ] || exit 9`)
		_, v := run(t, newCall(t, "rsync sync", a, filepath.Join(dir, "b")))
		syscall.Umask(old)
		if v.Exit != 0 {
			t.Fatalf("%o: %+v", mask, v)
		}
	}
}
