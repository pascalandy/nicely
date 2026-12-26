package rsync

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/rsync/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRefusalsBothModes(t *testing.T) {
	fake(t, `case "$*" in *--dry-run*) echo ">f.s.......|4|a.txt";; esac; exit 0`)
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	put(t, at("a.txt"), "new")
	put(t, at("empty"), "")
	put(t, at("kept"), "kept")
	put(t, at("src/a.txt"), "new")
	put(t, at("dst/a.txt"), "old")
	put(t, at("clash/a.txt/x"), "x")
	put(t, at("locked/x"), "x")
	if err := os.Symlink(at("src"), at("alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(at("closed"), 0o500); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		path string
		args []string
		code contract.Code
	}{
		{"copy a missing file", "rsync copy", []string{at("nope"), at("out")}, client.CodeFileNotFound},
		{"copy an empty file", "rsync copy", []string{at("empty"), at("out")}, client.CodeEmptyInput},
		{"copy a folder", "rsync copy", []string{at("src"), at("out")}, contract.UsageInvalid},
		{"copy onto itself", "rsync copy", []string{at("a.txt"), at("a.txt")}, contract.UsageInvalid},
		{"copy onto a file", "rsync copy", []string{at("a.txt"), at("kept")}, contract.ConfirmationRequired},
		{"create from a missing old file", "rsync batch create", []string{at("a.txt"), at("nope"), at("out")}, client.CodeFileNotFound},
		{"create onto a file", "rsync batch create", []string{at("a.txt"), at("empty"), at("kept")}, contract.ConfirmationRequired},
		{"apply onto the old file", "rsync batch apply", []string{at("a.txt"), at("kept"), at("kept")}, contract.UsageInvalid},
		{"apply onto a file", "rsync batch apply", []string{at("a.txt"), at("empty"), at("kept")}, contract.ConfirmationRequired},
		{"copy into a missing parent", "rsync copy", []string{at("a.txt"), at("nope/out")}, client.CodeFileNotFound},
		{"create from a file and a folder", "rsync batch create", []string{at("a.txt"), at("src"), at("out")}, contract.UsageInvalid},
		{"create inside the new folder", "rsync batch create", []string{at("src"), at("dst"), at("src/out")}, contract.UsageInvalid},
		{"apply onto a folder", "rsync batch apply", []string{at("a.txt"), at("src"), at("dst")}, client.CodeOutputExists},
		{"apply inside the old folder", "rsync batch apply", []string{at("a.txt"), at("src"), at("src/out")}, contract.UsageInvalid},
		{"snapshot onto a folder", "rsync snapshot", []string{at("src"), at("dst"), at("locked")}, client.CodeOutputExists},
		{"snapshot inside the source", "rsync snapshot", []string{at("src"), at("dst"), at("src/out")}, contract.UsageInvalid},
		{"snapshot against an alias of the source", "rsync snapshot", []string{at("src"), at("alias"), at("out")}, contract.UsageInvalid},
		{"snapshot without a previous one", "rsync snapshot", []string{at("src"), at("nope"), at("out")}, client.CodeFileNotFound},
		{"snapshot into a read-only folder", "rsync snapshot", []string{at("src"), at("dst"), at("closed/out")}, client.CodePermissionDenied},
		{"sync into a read-only folder", "rsync sync", []string{at("src"), at("closed")}, client.CodePermissionDenied},
		{"sync a missing folder", "rsync sync", []string{at("nope"), at("out")}, client.CodeFileNotFound},
		{"sync a file", "rsync sync", []string{at("a.txt"), at("out")}, contract.UsageInvalid},
		{"sync into a missing parent", "rsync sync", []string{at("src"), at("nope/out")}, client.CodeFileNotFound},
		{"sync onto a file", "rsync sync", []string{at("src"), at("kept")}, client.CodeDestinationConflict},
		{"sync into itself", "rsync sync", []string{at("src"), at("src/in")}, contract.UsageInvalid},
		{"sync into an alias of itself", "rsync sync", []string{at("src"), at("alias")}, contract.UsageInvalid},
		{"sync over a parent", "rsync sync", []string{at("src"), dir}, contract.UsageInvalid},
		{"sync over changed files", "rsync sync", []string{at("src"), at("dst")}, contract.ConfirmationRequired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call := provider.Call{Path: tc.path, Args: tc.args, Printer: testPrinter(t)}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
	t.Run("sync a file over a folder", func(t *testing.T) {
		fake(t, `echo ">f+++++++++|4|a.txt"`)
		call := provider.Call{Path: "rsync sync", Args: []string{at("src"), at("clash")}, Flags: map[string]string{"force": "true"}, Printer: testPrinter(t)}
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: client.CodeDestinationConflict, Exit: contract.ExitUsage}, dir)
	})
	t.Run("sync a file over a full folder", func(t *testing.T) {
		fake(t, `echo "cannot delete non-empty directory: a.txt"; echo "could not make way for new regular file: a.txt" >&2; exit 23`)
		call := provider.Call{Path: "rsync sync", Args: []string{at("src"), at("clash")}, Printer: testPrinter(t)}
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: client.CodeDestinationConflict, Exit: contract.ExitUsage}, dir)
	})
}

func TestMissingProgramBothModes(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	a, folder := put(t, filepath.Join(dir, "a"), "a"), filepath.Join(dir, "folder")
	put(t, filepath.Join(folder, "b"), "b")
	out := filepath.Join(dir, "out")
	for path, args := range map[string][]string{
		"rsync copy": {a, out}, "rsync sync": {folder, out},
		"rsync snapshot":     {folder, folder, out},
		"rsync batch create": {a, a, out}, "rsync batch apply": {a, a, out},
	} {
		call := provider.Call{Path: path, Args: args, Printer: testPrinter(t)}
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	}
	wantCode(t, newCall(t, "rsync list", folder), contract.PrereqMissing, 78)
	wantCode(t, newCall(t, "rsync compare", a, a), contract.PrereqMissing, 78)
}

func TestReads(t *testing.T) {
	dir := t.TempDir()
	a := put(t, filepath.Join(dir, "a"), "a")
	list := newCall(t, "rsync list", dir)
	compare := newCall(t, "rsync compare", dir, dir)

	fake(t, `cat() { while IFS= read -r l; do printf '%s\n' "$l"; done; }
case "$*" in *--list-only*) cat <<'END'
drwxr-xr-x             92 2026/12/25 14:07:18 .
-rw-r--r--      5000000000 2026/12/25 14:07:18 we ird\#012name
lrwxrwxrwx              5 2026/12/25 14:07:18 link
prw-r--r--              0 2026/12/25 14:07:18 fifo
drwxr-xr-x             10 2026/12/25 14:07:18 sub
END
;; *) cat <<'END'
*deleting  |0|extra
skipping non-regular file "fifo"
>fcsT......|6|a.txt
cd+++++++++|10|sub/
END
;; esac`)
	data, v := run(t, list)
	if v.Exit != 0 || data["total"] != 4 || data["files"] != 1 || data["folders"] != 1 || data["links"] != 1 || data["others"] != 1 || data["total_bytes"] != int64(5000000000) {
		t.Fatalf("list: %+v %+v", data, v)
	}
	if first := data["entries"].([]client.Entry)[0]; first.Path != "we ird\nname" || first.Modified != "2026-12-25T14:07:18Z" {
		t.Fatalf("entry: %+v", first)
	}
	data, v = run(t, compare)
	if v.Exit != 0 || data["missing"] != 1 || data["changed"] != 1 || data["extraneous"] != 1 || data["skipped"] != 1 || data["in_sync"] != false {
		t.Fatalf("compare: %+v %+v", data, v)
	}
	var stdout bytes.Buffer
	list.JSON, list.Stdout = false, &stdout
	run(t, list)
	if !strings.Contains(stdout.String(), "Entries: 4, shown: 4") {
		t.Fatalf("human text: %q", stdout.String())
	}
	list.JSON = true

	wantCode(t, newCall(t, "rsync compare", a, dir), contract.UsageInvalid, 2)
	wantCode(t, newCall(t, "rsync list", filepath.Join(dir, "nope")), client.CodeFileNotFound, 2)
	list.Lists = map[string][]string{"exclude": {""}}
	wantCode(t, list, contract.UsageInvalid, 2)
	list.Lists = nil

	fake(t, `echo "rsync: [sender] opendir \"/x\" failed: Permission denied (13)" >&2; exit 23`)
	wantCode(t, list, client.CodePermissionDenied, 2)
	if out := handleList(t.Context(), list); !strings.Contains(out.Errors[0].Message, `"/x"`) {
		t.Fatalf("the message hides the closed folder: %+v", out.Errors)
	}
	fake(t, `echo "a new kind of line"`)
	wantCode(t, list, contract.Runtime, 1)
	wantCode(t, compare, contract.Runtime, 1)
	fake(t, `echo boom >&2; exit 11`)
	wantCode(t, compare, contract.Runtime, 1)
}

// rsync exits 0 on a file that it cannot read, and reports a change of its content.
func TestCompareUnreadable(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a", "f"), "x")
	closed := put(t, filepath.Join(dir, "b", "f"), "x")
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	fake(t, `echo ">fc.T......|1|f"`)
	wantCode(t, newCall(t, "rsync compare", filepath.Join(dir, "a"), filepath.Join(dir, "b")), client.CodePermissionDenied, 2)
}

func TestTransferFlags(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	put(t, filepath.Join(a, "f"), "x")
	put(t, filepath.Join(b, "f"), "y")
	fake(t, `case "$*" in *"--filter=- *.tmp"*) ;; *) exit 9;; esac
case "$*" in *--delete*|*--checksum*) ;; *) exit 9;; esac`)
	for _, path := range []string{"rsync compare", "rsync sync"} {
		call := newCall(t, path, a, b)
		call.Lists = map[string][]string{"exclude": {"*.tmp"}}
		call.Flags["checksum"] = "true"
		if _, v := run(t, call); v.Exit != 0 {
			t.Fatalf("%s: %+v", path, v)
		}
	}
}
