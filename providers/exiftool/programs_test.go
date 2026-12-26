package exiftool

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestMissingProgramInBothModes(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	photo := write(t, filepath.Join(dir, "photo.jpg"), "photo")
	for path, args := range map[string][]string{
		"read": {photo}, "strip": {photo, filepath.Join(dir, "out.jpg")}, "list": nil,
		"rename": {photo, dir}, "sidecar": {photo, filepath.Join(dir, "out.xmp")}, "database": {filepath.Join(dir, "out.xml")}, "dump": {photo, filepath.Join(dir, "out.html")},
	} {
		call := provider.Call{Path: "exiftool " + path, Args: args, Printer: testPrinter(t)}
		refuses(t, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	}
}

// TestMissingPerl gives the answer of env when perl is absent. ExifTool cannot even print its version then.
func TestMissingPerl(t *testing.T) {
	dir := t.TempDir()
	photo := write(t, filepath.Join(dir, "photo.jpg"), "photo")
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "exiftool"), []byte("#!/bin/sh\necho \"env: 'perl': No such file or directory\" >&2\nexit 127\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	call := provider.Call{Path: "exiftool strip", Args: []string{photo, filepath.Join(dir, "out.jpg")}, Printer: testPrinter(t)}
	refuses(t, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
}
