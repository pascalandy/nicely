package client

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMetadataSite(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	check := func(want string) {
		t.Helper()
		if site, ok := metadataSite(root); site != want || ok != (want != "") {
			t.Fatalf("got %q, %t; want %q", site, ok, want)
		}
	}
	check(".")
	const site = "lib/python3.14/site-packages"
	if err := root.MkdirAll(site, 0o700); err != nil {
		t.Fatal(err)
	}
	check("")
	if err := root.WriteFile("pyvenv.cfg", []byte("home = /usr/bin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := root.Mkdir("bin", 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "python")
	if err := os.Symlink(target, filepath.Join(dir, "bin/python")); err != nil {
		t.Fatal(err)
	}
	check("")
	if err := os.WriteFile(target, []byte("#!/bin/sh\nexit 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	check("")
	if err := os.Chmod(target, 0o700); err != nil {
		t.Fatal(err)
	}
	check(site)
	if err := root.MkdirAll("lib/python3.13/site-packages", 0o700); err != nil {
		t.Fatal(err)
	}
	check("")
}

func TestReceiptLaunchers(t *testing.T) {
	state := t.TempDir()
	src := filepath.Join(state, "tools/demo")
	for _, dir := range []string{src + "/bin", state + "/bin"} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	receipt := src + "/uv-receipt.toml"
	if err := os.WriteFile(receipt, []byte("[tool]\nentrypoints=[{name='cmd',install-path='bin/cmd',from='demo'}]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := src + "/bin/cmd"
	if err := os.WriteFile(cmd, []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if launchers(src, receipt) {
		t.Fatal("accepted missing published command")
	}
	if err := os.Symlink(cmd, state+"/bin/cmd"); err != nil {
		t.Fatal(err)
	}
	if !launchers(src, receipt) {
		t.Fatal("rejected published command")
	}
	if err := os.Chmod(cmd, 0o600); err != nil {
		t.Fatal(err)
	}
	if launchers(src, receipt) {
		t.Fatal("accepted non-executable command")
	}
}
