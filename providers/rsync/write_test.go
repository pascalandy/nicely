package rsync

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/rsync/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func absent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s exists: %v", path, err)
	}
}

func TestCopy(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "-a:b", "content")
	fake(t, `[ "$RSYNC_RSH$CVSIGNORE" = "" ] && [ "$HOME" = /dev/null ] || exit 9
case "$*" in *"-- ./-a:b "*) printf content >"$last";; *) exit 1;; esac`)
	t.Setenv("RSYNC_RSH", "bad")
	t.Setenv("CVSIGNORE", "*")
	call := newCall(t, "rsync copy", "-a:b", "-out")
	data, v := run(t, call)
	if v.Exit != 0 || data["bytes_written"] != int64(7) || read(t, "-out") != "content" {
		t.Fatalf("copy: %+v %+v", data, v)
	}
	put(t, "-out", "old")
	call.Flags["force"] = "true"
	if _, v := run(t, call); v.Exit != 0 || read(t, "-out") != "content" {
		t.Fatalf("replace: %+v", v)
	}
	call.Args[1] = "planned"
	call.Flags["dry-run"] = "true"
	if data, v := run(t, call); v.Exit != 0 || data["dry_run"] != true || data["overwrite"] != false {
		t.Fatalf("dry run: %+v %+v", data, v)
	}
	absent(t, "planned")
}

// rsync can exit 0 without the promised bytes, so the client compares them.
func TestShortResultIsNoSuccess(t *testing.T) {
	dir := t.TempDir()
	a, out := put(t, filepath.Join(dir, "a"), "content"), filepath.Join(dir, "out")
	fake(t, `printf con >"$last"`)
	wantCode(t, newCall(t, "rsync copy", a, out), contract.Runtime, 1)
	absent(t, out)
	fake(t, `case "$*" in *--only-write-batch=*) for i in "$@"; do case "$i" in --only-write-batch=*) printf batch >"${i#*=}";; esac; done;; esac`)
	old := put(t, filepath.Join(dir, "old"), "other")
	wantCode(t, newCall(t, "rsync batch create", a, old, out), contract.Runtime, 1)
	absent(t, out)
}

func TestOutputConflict(t *testing.T) {
	dir := t.TempDir()
	a, out := put(t, filepath.Join(dir, "a"), "content"), put(t, filepath.Join(dir, "out"), "old")
	fake(t, `printf content >"$last"; printf other >"`+out+`.new"; /bin/mv "`+out+`.new" "`+out+`"`)
	call := newCall(t, "rsync copy", a, out)
	call.Flags["force"] = "true"
	wantCode(t, call, client.CodeOutputConflict, 1)
	if read(t, out) != "other" {
		t.Fatal("replaced the file of another writer")
	}
}

func TestBatchApply(t *testing.T) {
	dir := t.TempDir()
	batch, old := put(t, filepath.Join(dir, "batch"), "b"), put(t, filepath.Join(dir, "old"), "old")
	out := filepath.Join(dir, "out")
	call := newCall(t, "rsync batch apply", batch, old, out)
	for _, tc := range []struct {
		script string
		code   contract.Code
		exit   int
	}{
		{`echo "WARNING: new.csv failed verification -- update discarded (may try again)."`, client.CodeBatchMismatch, 2},
		{`echo "WARNING: big failed verification -- update discarded (may try again)." >&2; exit 30`, client.CodeBatchMismatch, 2},
		{`exit 1`, client.CodeInvalidBatch, 2},
		{`exit 2`, client.CodeInvalidBatch, 2},
		{`exit 4`, client.CodeInvalidBatch, 2},
		{`exit 12`, client.CodeInvalidBatch, 2},
		{`exit 30`, client.CodeInvalidBatch, 2},
		{`echo "Clearing the --recurse (-r) option to match the batchfile."`, client.CodeInvalidBatch, 2},
		{`exit 11`, contract.Runtime, 1},
	} {
		fake(t, tc.script)
		wantCode(t, call, tc.code, tc.exit)
		absent(t, out)
	}
	// A dry run reads the batch against the old file or folder, and changes neither.
	folder := filepath.Dir(put(t, filepath.Join(dir, "tree", "f"), "f"))
	for _, from := range []string{old, folder} {
		dry := newCall(t, "rsync batch apply", batch, from, out)
		dry.Flags["dry-run"] = "true"
		fake(t, `case "$*" in *--dry-run*) exit 12;; esac; exit 9`)
		wantCode(t, dry, client.CodeInvalidBatch, 2)
		fake(t, `case "$*" in *--dry-run*) exit 0;; esac; exit 9`)
		if _, v := run(t, dry); v.Exit != 0 {
			t.Fatalf("dry run on %s: %+v", from, v)
		}
		absent(t, out)
	}
	fake(t, `printf new >"$last"`)
	if data, v := run(t, call); v.Exit != 0 || data["bytes_written"] != int64(3) || read(t, out) != "new" || read(t, old) != "old" {
		t.Fatalf("apply: %+v %+v", data, v)
	}
}

func TestSync(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	put(t, filepath.Join(src, "a"), "a")
	call := newCall(t, "rsync sync", src, dst)
	// The fake reports one new file until the folder exists.
	fake(t, `case "$*" in *--dry-run*) [ -d "$last" ] || echo ">f+++++++++|1|a";;
*--ignore-existing*) /bin/mkdir "$last";; *) exit 1;; esac`)
	call.Flags["dry-run"] = "true"
	if data, v := run(t, call); v.Exit != 0 || data["created"] != 1 || data["overwrite"] != false {
		t.Fatalf("dry run: %+v %+v", data, v)
	}
	absent(t, dst)
	delete(call.Flags, "dry-run")
	if data, v := run(t, call); v.Exit != 0 || data["created"] != 1 || data["bytes"] != int64(1) {
		t.Fatalf("sync: %+v %+v", data, v)
	}
	call.Args[1] = filepath.Join(dir, "other")
	fake(t, `echo ">f+++++++++|1|a"`)
	wantCode(t, call, client.CodeSyncIncomplete, 1)
	fake(t, `case "$*" in *--dry-run*) echo ">f+++++++++|1|a";; *) exit 23;; esac`)
	wantCode(t, call, client.CodeSyncIncomplete, 1)
}

// The fake fills the private folder. The output appears whole, or not at all.
func TestSnapshot(t *testing.T) {
	dir := t.TempDir()
	src, old, out := filepath.Join(dir, "src"), filepath.Join(dir, "old"), filepath.Join(dir, "out")
	put(t, filepath.Join(src, "a"), "a")
	put(t, filepath.Join(old, "same"), "same")
	const plan = `case "$*" in *--dry-run*--itemize-changes*--link-dest*) echo "hf         |4|same"; echo ">f+++++++++|1|a"; exit 0;; *--dry-run*) exit 0;; esac
`
	call := newCall(t, "rsync snapshot", src, old, out)
	fake(t, plan)
	call.Flags["dry-run"] = "true"
	if data, v := run(t, call); v.Exit != 0 || data["linked"] != 1 || data["copied"] != 1 || data["bytes"] != int64(1) {
		t.Fatalf("dry run: %+v %+v", data, v)
	}
	absent(t, out)
	delete(call.Flags, "dry-run")
	fake(t, plan+`echo 'rsync: write failed on "a": No space left on device (28)' >&2; exit 11`)
	wantCode(t, call, client.CodeSyncIncomplete, 1)
	absent(t, out)
	fill := plan + `/bin/ln "` + old + `/same" "$last/same"; printf a >"$last/a"; `
	fake(t, fill+`/bin/mkdir "`+out+`"; echo other >"`+out+`/kept"`)
	wantCode(t, call, client.CodeOutputConflict, 1)
	if read(t, filepath.Join(out, "kept")) != "other\n" {
		t.Fatal("the snapshot replaced the folder of another program")
	}
	call.Args[2] = filepath.Join(dir, "next")
	fake(t, fill)
	if data, v := run(t, call); v.Exit != 0 || data["linked"] != 1 || data["copied"] != 1 || read(t, filepath.Join(dir, "next", "a")) != "a" {
		t.Fatalf("snapshot: %+v %+v", data, v)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".ncly-*")); len(left) > 0 {
		t.Fatalf("private folders stay: %v", left)
	}
}

func TestCancellation(t *testing.T) {
	dir := t.TempDir()
	a, marker := put(t, filepath.Join(dir, "a"), "a"), filepath.Join(dir, "started")
	fake(t, `: >"`+marker+`"; exec /bin/sleep 10`)
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for sig, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		_ = os.Remove(marker)
		out := filepath.Join(dir, "out-"+sig.String())
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{a}},
			func(ctx context.Context) contract.Outcome { return handleCopy(ctx, newCall(t, "rsync copy", a, out)) })
		absent(t, out)
	}
}
