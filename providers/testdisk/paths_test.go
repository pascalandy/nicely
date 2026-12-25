package testdisk

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/testdisk/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// TestPathsReachTestdisk proves the exact last argument of odd relative paths.
func TestPathsReachTestdisk(t *testing.T) {
	fake(t, table+`for last; do :; done; printf '%s' "$last" > "$SEEN"`)
	dir := t.TempDir()
	t.Chdir(dir)
	seen := filepath.Join(t.TempDir(), "seen")
	t.Setenv("SEEN", seen)
	write(t, "-list", make([]byte, 1024))
	if err := os.MkdirAll("real/inner", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/inner", "jump"); err != nil {
		t.Fatal(err)
	}
	write(t, "real/a b.img", make([]byte, 1024))
	for path, want := range map[string]string{"-list": "./-list", "jump/../a b.img": "jump/../a b.img"} {
		out := handleList(t.Context(), provider.Call{Path: "testdisk list", Args: []string{path}, JSON: true, Printer: printer(t)})
		got, err := os.ReadFile(seen)
		if err != nil || len(out.Errors) > 0 || string(got) != want {
			t.Errorf("%s: %q, %v, %+v", path, got, err, out.Errors)
		}
	}
}

// TestPathsOfTheLog proves the same paths for an image and a log, in both modes.
func TestPathsOfTheLog(t *testing.T) {
	for input, output := range map[string]string{"-list": "-out.log", "jump/../a b.img": "jump/../out.log"} {
		fake(t, table+logs)
		t.Chdir(t.TempDir())
		if err := os.MkdirAll("real/inner", 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("real/inner", "jump"); err != nil {
			t.Fatal(err)
		}
		write(t, "-list", make([]byte, 1024))
		write(t, "real/a b.img", make([]byte, 1024))
		call := provider.Call{Path: "testdisk log", Args: []string{input, output}, Flags: map[string]string{"dry-run": "true"}, JSON: true, Printer: printer(t)}
		if out := handleLog(t.Context(), call); len(out.Errors) > 0 {
			t.Fatalf("%s: dry run: %+v", input, out)
		}
		if _, err := os.Lstat(output); err == nil {
			t.Fatalf("%s: the dry run wrote", input)
		}
		call.Flags = nil
		if out := handleLog(t.Context(), call); len(out.Errors) > 0 {
			t.Fatalf("%s: %+v", input, out)
		}
		saved := output
		if strings.HasPrefix(output, "jump") {
			saved = "real/out.log"
		}
		if _, err := os.Stat(saved); err != nil {
			t.Errorf("%s: %v", input, err)
		}
	}
}

// TestFormats refuses each promised form of an image that is not raw, before testdisk runs.
func TestFormats(t *testing.T) {
	fake(t, "exit 9")
	dir := t.TempDir()
	for name, start := range map[string]string{
		"e01": "EVF\t\r\n\xff\x00", "ex01": "EVF2\r\n\x81\x00", "qcow": "QFI\xfb", "vmdk": "KDMV", "vmdk text": "# Disk DescriptorFile\n",
		"vhdx": "vhdxfile", "vhd": "conectix", "vdi": "<<< Oracle VM VirtualBox Disk Image >>>\n" + strings.Repeat("\x00", 24) + "\x7f\x10\xda\xbe",
		"gz": "\x1f\x8b\x08", "xz": "\xfd7zXZ\x00", "zst": "\x28\xb5\x2f\xfd", "bz2": "BZh9", "zip": "PK\x03\x04", "7z": "7z\xbc\xaf\x27\x1c",
	} {
		// A small compressed image and a text VMDK are shorter than one sector.
		for _, rest := range []int{0, 1024} {
			path := write(t, filepath.Join(dir, "disk."+name), append([]byte(start), make([]byte, rest)...))
			for _, command := range []string{"testdisk list", "testdisk log"} {
				args := []string{path}
				if command == "testdisk log" {
					args = append(args, filepath.Join(dir, "new.log"))
				}
				want := contract.Verdict{Lead: client.CodeUnsupportedImage, Exit: contract.ExitUsage}
				refuses(t, provider.Call{Path: command, Args: args, Printer: printer(t)}, want, dir)
			}
		}
	}
}

// TestProtectiveEntry shows a GPT without a partition as testdisk 7.2 prints it.
func TestProtectiveEntry(t *testing.T) {
	fake(t, strings.Replace(strings.Replace(table, " 1 * Linux  ", " 1 P EFI GPT", 1), " [root \\033[31m]", "", 1))
	out := handleList(t.Context(), provider.Call{Path: "testdisk list", Args: []string{image(t, t.TempDir())}, JSON: true, Printer: printer(t)})
	data, ok := out.Data.(fields)
	if !ok || data["partition_count"] != 0 || data["partitions"].([]fields)[0]["status"] != "protective" {
		t.Fatalf("%+v", out)
	}
}
