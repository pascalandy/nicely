package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

var testManifest = []byte(`
format_version = 1
contract_version = 1
domain = "xz"

[programs.xz]
version = "5.8.4"
install = { brew = ["brew", "install", "xz"], pacman = ["sudo", "pacman", "-S", "xz"] }

[[commands]]
path = "xz"
summary = "xz.summary"

[[commands]]
path = "xz compress"
summary = "xz.command.compress"
effects = { user_writes = true, network = false, paid = false }
modes = { dry_run = true }
requires = { bins = ["xz"] }

[[commands]]
path = "xz decompress"
summary = "xz.command.decompress"
effects = { user_writes = true, network = false, paid = false }
modes = { dry_run = true }
requires = { bins = ["xz"] }

[[commands]]
path = "xz test"
summary = "xz.command.test"
effects = { user_writes = false, network = false, paid = false }
requires = { bins = ["xz"] }
`)

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	bundle, err := i18n.Load(i18n.Locales())
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func installFakeXZ(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "xz"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestParseRobotList(t *testing.T) {
	t.Run("valid archive", func(t *testing.T) {
		raw := "name\t/tmp/sample.txt.xz\nfile\t1\t1\t88\t22\t4.000\tCRC64\t0\ntotals\t1\t1\t88\t22\t4.000\tCRC64\t0\t1\n"
		got, err := ParseRobotList("/tmp/sample.txt.xz", []byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if got.Streams != 1 || got.Blocks != 1 || got.CompressedBytes != 88 || got.UncompressedBytes != 22 || got.Check != "CRC64" {
			t.Fatalf("unexpected result: %+v", got)
		}
	})

	t.Run("empty archive", func(t *testing.T) {
		raw := "name\t/tmp/empty.xz\nfile\t1\t0\t32\t0\t---\tCRC64\t0\ntotals\t1\t0\t32\t0\t---\tCRC64\t0\t1\n"
		got, err := ParseRobotList("/tmp/empty.xz", []byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if got.Streams != 1 || got.Blocks != 0 || got.CompressedBytes != 32 || got.UncompressedBytes != 0 {
			t.Fatalf("unexpected result: %+v", got)
		}
	})

	t.Run("malformed rejected", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			raw  string
		}{
			{"garbage", "garbage\n"},
			{"garbage totals", "name\t/tmp/a.xz\nfile\t1\t1\t88\t22\t4.000\tCRC64\t0\ntotals\tgarbage\n"},
			{"unknown intermediate row", "name\t/tmp/a.xz\nfile\t1\t1\t88\t22\t4.000\tCRC64\t0\nextra\tfoo\ntotals\t1\t1\t88\t22\t4.000\tCRC64\t0\t1\n"},
			{"extra file column", "name\t/tmp/a.xz\nfile\t1\t1\t88\t22\t4.000\tCRC64\t0\textra\ntotals\t1\t1\t88\t22\t4.000\tCRC64\t0\t1\n"},
			{"mismatched totals", "name\t/tmp/a.xz\nfile\t1\t1\t88\t22\t4.000\tCRC64\t0\ntotals\t1\t1\t88\t99\t4.000\tCRC64\t0\t1\n"},
			{"wrong file count", "name\t/tmp/a.xz\nfile\t1\t1\t88\t22\t4.000\tCRC64\t0\ntotals\t1\t1\t88\t22\t4.000\tCRC64\t0\t2\n"},
			{"invalid padding", "name\t/tmp/a.xz\nfile\t1\t1\t88\t22\t4.000\tCRC64\tnan\ntotals\t1\t1\t88\t22\t4.000\tCRC64\tnan\t1\n"},
			{"invalid ratio", "name\t/tmp/a.xz\nfile\t1\t1\t88\t22\tNaN\tCRC64\t0\ntotals\t1\t1\t88\t22\tNaN\tCRC64\t0\t1\n"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := ParseRobotList("/tmp/bad.xz", []byte(tc.raw)); err == nil {
					t.Fatalf("expected parse error for %s", tc.name)
				}
			})
		}
	})
}

func TestInheritedXZEnvNeutralized(t *testing.T) {
	t.Setenv("XZ_OPT", "--ignore-check")
	t.Setenv("XZ_DEFAULTS", "--ignore-check")
	installFakeXZ(t, `
if [ "$1" = "--version" ]; then echo "xz (XZ Utils) 5.8.4"; exit 0; fi
if [ "${XZ_OPT+x}" = "x" ] || [ "${XZ_DEFAULTS+x}" = "x" ]; then
  if [ "$1" = "--robot" ]; then
    printf "name\t%s\nfile\t1\t1\t88\t11\t8.000\tCRC64\t0\ntotals\t1\t1\t88\t11\t8.000\tCRC64\t0\t1\n" "$4"
  elif [ "$1" = "-d" ]; then
    printf "iello world"
  fi
  exit 0
fi
if [ "$1" = "--robot" ]; then
  printf "name\t%s\nfile\t1\t1\t88\t11\t8.000\tCRC64\t0\ntotals\t1\t1\t88\t11\t8.000\tCRC64\t0\t1\n" "$4"
  exit 0
fi
echo "xz: $3: Compressed data is corrupt" >&2
exit 1
`)
	dir := t.TempDir()
	corrupt := filepath.Join(dir, "corrupt.xz")
	outPath := filepath.Join(dir, "out.txt")
	if err := os.WriteFile(corrupt, []byte("corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := Client{Manifest: testManifest}
	if _, err := c.Test(t.Context(), provider.Call{Path: "xz test", JSON: true, Printer: testPrinter(t)}, corrupt); err == nil {
		t.Fatal("expected Test to fail when XZ_OPT/XZ_DEFAULTS are neutralized")
	} else {
		var invalid *InvalidArchiveError
		if !errors.As(err, &invalid) {
			t.Fatalf("expected InvalidArchiveError from Test, got %v", err)
		}
	}
	if _, err := c.Decompress(t.Context(), provider.Call{Path: "xz decompress", JSON: true, Printer: testPrinter(t)}, DecompressRequest{Input: corrupt, Output: outPath}); err == nil {
		t.Fatal("expected Decompress to fail when XZ_OPT/XZ_DEFAULTS are neutralized")
	} else {
		var invalid *InvalidArchiveError
		if !errors.As(err, &invalid) {
			t.Fatalf("expected InvalidArchiveError from Decompress, got %v", err)
		}
	}
	if _, err := os.Stat(outPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("corrupt archive created output file: %v", err)
	}
}

func TestMapStderrPreservesDiagnosticWordsMatchingFilename(t *testing.T) {
	err := mapStderr("end", []byte("xz: end: Unexpected end of input\n"), true)
	var invalid *InvalidArchiveError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected InvalidArchiveError for file named end, got %v", err)
	}
	err = mapStderr("-corrupt.xz", []byte("xz: ./-corrupt.xz: File format not recognized\n"), true)
	if !errors.As(err, &invalid) {
		t.Fatalf("expected InvalidArchiveError for leading-dash filename, got %v", err)
	}
	err = mapStderr("corrupt.txt", []byte("xz: corrupt.txt: Disk full\n"), false)
	var rt *RuntimeError
	if !errors.As(err, &rt) {
		t.Fatalf("expected RuntimeError for non-archive failure, got %v", err)
	}
}
