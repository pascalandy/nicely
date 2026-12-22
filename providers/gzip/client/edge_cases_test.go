package client

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

const testManifest = `
format_version = 1
contract_version = 1
domain = "gzip"

[programs.gzip]
version = "1.15"
install = { brew = ["brew", "install", "gzip"] }

[[commands]]
path = "gzip"
summary = "s"

[[commands]]
path = "gzip compress"
summary = "s"
effects = { user_writes = true }
modes = { dry_run = true }
requires = { bins = ["gzip"] }
[commands.result.schema]
type = "object"
[commands.result.dry_run_schema]
type = "object"

[[commands]]
path = "gzip decompress"
summary = "s"
effects = { user_writes = true }
modes = { dry_run = true }
requires = { bins = ["gzip"] }
[commands.result.schema]
type = "object"
[commands.result.dry_run_schema]
type = "object"

[[commands]]
path = "gzip list"
summary = "s"
effects = { user_writes = false }
requires = { bins = ["gzip"] }
[commands.result.schema]
type = "object"
`

func writeFakeGzip(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gzip"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestListHandlesQuotedNamesAccentsAndEmptyArchiveRatio(t *testing.T) {
	dir := t.TempDir()
	spaced := filepath.Join(dir, "my  notes.txt.gz")
	accented := filepath.Join(dir, "été.txt.gz")
	empty := filepath.Join(dir, "empty.txt.gz")
	for _, p := range []string{spaced, accented, empty} {
		if err := os.WriteFile(p, []byte("stub"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	writeFakeGzip(t, `if [ "$1" = "--version" ]; then echo "gzip 1.15"; exit 0; fi
case "$3" in
  *empty.txt.gz)
    printf "         compressed        uncompressed  ratio uncompressed_name\n                 30                   0  -Inf%% /tmp/empty.txt\n" ;;
  *notes.txt.gz)
    printf "         compressed        uncompressed  ratio uncompressed_name\n                 46                  12 -16.7%% '/tmp/my  notes.txt'\n" ;;
  *)
    printf "         compressed        uncompressed  ratio uncompressed_name\n                 38                   8 -25.0%% '/tmp/'$'\\303\\251''t'$'\\303\\251''.txt'\n" ;;
esac
exit 0
`)
	c := Client{Manifest: []byte(testManifest)}
	call := provider.Call{Path: "gzip list", JSON: true}

	gotSpaced, err := c.List(t.Context(), call, spaced)
	if err != nil || gotSpaced.UncompressedName != "my  notes.txt" {
		t.Fatalf("spaced list = %+v, err=%v", gotSpaced, err)
	}
	gotAccented, err := c.List(t.Context(), call, accented)
	if err != nil || gotAccented.UncompressedName != "été.txt" {
		t.Fatalf("accented list = %+v, err=%v", gotAccented, err)
	}
	gotEmpty, err := c.List(t.Context(), call, empty)
	if err != nil || gotEmpty.UncompressedBytes != 0 || gotEmpty.RatioPercent != 0 || gotEmpty.UncompressedName != "empty.txt" {
		t.Fatalf("empty list = %+v, err=%v", gotEmpty, err)
	}
	if _, err := json.Marshal(gotEmpty); err != nil {
		t.Fatalf("empty list result failed JSON encoding: %v", err)
	}
}

func TestDecompressEmptyArchiveAndPublishErrorMapping(t *testing.T) {
	dir := t.TempDir()
	emptyGZ := filepath.Join(dir, "empty.txt.gz")
	f, err := os.Create(emptyGZ)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	writeFakeGzip(t, `if [ "$1" = "--version" ]; then echo "gzip 1.15"; exit 0; fi
exit 0
`)
	c := Client{Manifest: []byte(testManifest)}
	outPath := filepath.Join(dir, "empty.txt")
	_, err = c.Decompress(t.Context(), provider.Call{Path: "gzip decompress", JSON: true}, DecompressRequest{
		Input: emptyGZ, Output: outPath,
	})
	var emptyErr *EmptyOutputError
	if !errors.As(err, &emptyErr) {
		t.Fatalf("expected EmptyOutputError, got %T (%v)", err, err)
	}
	if _, statErr := os.Lstat(outPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("empty decompress left destination behind: %v", statErr)
	}

	var rtErr *RuntimeError
	if got := mapPublishError(outPath, syscall.ENOSPC); !errors.As(got, &rtErr) {
		t.Fatalf("ENOSPC publish error mapped to %T, want *RuntimeError", got)
	}
	if got := mapPublishError(outPath, fs.ErrInvalid); !errors.As(got, &rtErr) {
		t.Fatalf("ErrInvalid publish error mapped to %T, want *RuntimeError", got)
	}
}

func TestAppleGzipRejectedWithPrereqMissing(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(in, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeFakeGzip(t, `if [ "$1" = "--version" ]; then echo "Apple gzip 479.0.0.700.1"; exit 0; fi
exit 0
`)
	c := Client{Manifest: []byte(testManifest)}
	_, err := c.Compress(t.Context(), provider.Call{Path: "gzip compress", JSON: true}, CompressRequest{
		Input: in, Output: filepath.Join(dir, "notes.txt.gz"), Level: 6, DryRun: true,
	})
	var wrapped *WrapOutcomeError
	if !errors.As(err, &wrapped) || len(wrapped.Outcome.Errors) != 1 {
		t.Fatalf("expected WrapOutcomeError, got %T (%v)", err, err)
	}
	prob := wrapped.Outcome.Errors[0]
	if prob.Code != contract.PrereqMissing || !slices.Equal(prob.Next, []string{"brew", "install", "gzip"}) {
		t.Fatalf("unexpected Apple gzip problem: %+v", prob)
	}
}

func TestMapStderrStripsInputPathBeforeMatching(t *testing.T) {
	path := "/tmp/work/encrypted.txt"
	err := mapStderr(path, []byte("gzip: /tmp/work/encrypted.txt: No space left on device\n"))
	var rtErr *RuntimeError
	if !errors.As(err, &rtErr) {
		t.Fatalf("expected RuntimeError when filename contains 'encrypted', got %T (%v)", err, err)
	}
}
