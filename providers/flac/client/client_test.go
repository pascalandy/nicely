package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/i18n"
)

var testManifest = []byte(`
format_version = 1
contract_version = 1
domain = "flac"

[programs.flac]
version = "1.5.0"
install = { brew = ["brew", "install", "flac"], pacman = ["sudo", "pacman", "-S", "flac"] }

[[commands]]
path = "flac"
summary = "flac.summary"

[[commands]]
path = "flac encode"
summary = "flac.command.encode"
effects = { user_writes = true, network = false, paid = false }
modes = { dry_run = true }
requires = { bins = ["flac"] }

[[commands]]
path = "flac decode"
summary = "flac.command.decode"
effects = { user_writes = true, network = false, paid = false }
modes = { dry_run = true }
requires = { bins = ["flac"] }

[[commands]]
path = "flac test"
summary = "flac.command.test"
effects = { user_writes = false, network = false, paid = false }
requires = { bins = ["flac"] }

[[commands]]
path = "flac analyze"
summary = "flac.command.analyze"
effects = { user_writes = true, network = false, paid = false }
modes = { dry_run = true }
requires = { bins = ["flac"] }
`)

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	bundle, err := i18n.Load(i18n.Locales())
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func installFakeFLAC(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "flac"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestMapStderrPreservesDiagnosticWords(t *testing.T) {
	err := mapStderr("/tmp/eof", []byte("eof: ERROR: unexpected EOF\n"))
	var invalid *InvalidAudioError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected InvalidAudioError for basename eof, got %v", err)
	}
	err = mapStderr("-corrupt.flac", []byte("./-corrupt.flac: ERROR while decoding metadata\n"))
	if !errors.As(err, &invalid) {
		t.Fatalf("expected InvalidAudioError for leading-dash file, got %v", err)
	}
	err = mapStderr("/tmp/sample.wav", []byte("sample.wav: Disk full\n"))
	var rt *RuntimeError
	if !errors.As(err, &rt) {
		t.Fatalf("expected RuntimeError for unmatched stderr, got %v", err)
	}
}
