package testdisk

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/testdisk/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const (
	probe = `[ "$1" = --version ] && { echo "TestDisk 7.2, Data Recovery Utility, February 2024"; exit 0; }
`
	// table prints one partition of 2 sectors, which starts at sector 2.
	table = `printf 'Sector size:512\n\n\nDisk a - 1 B\n     Partition\t\t\tStart        End    Size in sectors\n'
printf ' 1 * Linux                          2          3          2 [root \033[31m]\n\n'
`
	// logs writes the log as testdisk does, when the call asks for one.
	logs = `[ "$1" = /logname ] && printf 'Partition table type (auto): Intel\n\nAnalyse Disk a - 1 B\n' > "$2"
`
)

func printer(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// fake puts a testdisk that runs script first on an otherwise empty PATH.
func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "testdisk"), []byte("#!/bin/sh\n"+probe+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func write(t *testing.T, path string, data []byte) string {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func image(t *testing.T, dir string) string {
	t.Helper()
	return write(t, filepath.Join(dir, "disk.img"), make([]byte, 2048))
}

// refuses checks a refusal in each mode of the command. The helper of the SDK accepts only a command with a dry run.
func refuses(t *testing.T, call provider.Call, want contract.Verdict, protected ...string) {
	t.Helper()
	if call.Path == "testdisk log" {
		providertest.Refuses(t, Provider, call, want, protected...)
		return
	}
	call.JSON = true
	if got := registry(t).Decide(handleList(t.Context(), call)); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRefusals(t *testing.T) {
	fake(t, table+logs)
	dir := t.TempDir()
	disk := image(t, dir)
	kept := write(t, filepath.Join(dir, "kept.log"), []byte("kept"))
	short := write(t, filepath.Join(dir, "short.img"), make([]byte, 511))
	empty := write(t, filepath.Join(dir, "empty.img"), nil)
	qcow := write(t, filepath.Join(dir, "vm.qcow2"), append([]byte("QFI\xfb"), make([]byte, 1020)...))
	ewf := write(t, filepath.Join(dir, "case.e01"), append([]byte("EVF\t\r\n\xff\x00"), make([]byte, 1016)...))
	pipe := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	closed := write(t, filepath.Join(dir, "closed.img"), make([]byte, 1024))
	link := filepath.Join(dir, "link.log")
	if err := os.Symlink(disk, link); err != nil {
		t.Fatal(err)
	}
	usage := func(code contract.Code) contract.Verdict {
		return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
	}
	// The path "no/.." stays as written, because the system refuses it.
	images := map[string]struct {
		path string
		code contract.Code
	}{
		"missing":    {filepath.Join(dir, "none.img"), client.CodeFileNotFound},
		"no parent":  {dir + "/no/../disk.img", client.CodeFileNotFound},
		"short":      {short, client.CodeInvalidImage},
		"empty":      {empty, client.CodeInvalidImage},
		"qcow":       {qcow, client.CodeUnsupportedImage},
		"ewf":        {ewf, client.CodeUnsupportedImage},
		"folder":     {dir, contract.UsageInvalid},
		"named pipe": {pipe, contract.UsageInvalid},
		"empty path": {"", client.CodeFileNotFound},
		"unreadable": {closed, client.CodePermissionDenied},
	}
	for name, tc := range images {
		for _, path := range []string{"testdisk list", "testdisk log"} {
			t.Run(name+" "+path, func(t *testing.T) {
				if name == "unreadable" {
					if os.Geteuid() == 0 {
						t.Fatal("this case needs a user other than root")
					}
					if err := os.Chmod(closed, 0); err != nil {
						t.Fatal(err)
					}
					defer func() { _ = os.Chmod(closed, 0o600) }()
				}
				args := []string{tc.path}
				if path == "testdisk log" {
					args = append(args, filepath.Join(dir, "new.log"))
				}
				call := provider.Call{Path: path, Args: args, Printer: printer(t)}
				refuses(t, call, usage(tc.code), disk, kept)
			})
		}
	}
	for name, tc := range map[string]struct {
		output string
		code   contract.Code
	}{
		"occupied":           {kept, contract.ConfirmationRequired},
		"the image":          {disk, contract.UsageInvalid},
		"link to image":      {link, contract.UsageInvalid},
		"a folder":           {dir + "/", contract.UsageInvalid},
		"no such folder":     {filepath.Join(dir, "no", "new.log"), contract.UsageInvalid},
		"no folder, then ..": {dir + "/no/../new.log", contract.UsageInvalid},
	} {
		t.Run("output "+name, func(t *testing.T) {
			call := provider.Call{Path: "testdisk log", Args: []string{disk, tc.output}, Printer: printer(t)}
			providertest.Refuses(t, Provider, call, usage(tc.code), disk, kept)
		})
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	disk := image(t, dir)
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for _, call := range []provider.Call{
		{Path: "testdisk list", Args: []string{disk}},
		{Path: "testdisk log", Args: []string{disk, filepath.Join(dir, "new.log")}},
	} {
		call.Printer = printer(t)
		refuses(t, call, want, dir)
	}
}

func TestListAnswers(t *testing.T) {
	fake(t, table)
	dir := t.TempDir()
	disk := image(t, dir)
	var text bytes.Buffer
	call := provider.Call{Path: "testdisk list", Args: []string{disk}, Stdout: &text, Printer: printer(t)}
	out := handleList(t.Context(), call)
	data, ok := out.Data.(fields)
	if !ok || len(out.Errors) > 0 || data["partition_count"] != 1 || data["fits_image"] != true || data["size_bytes"] != int64(2048) {
		t.Fatalf("got %+v", out)
	}
	if got := text.String(); !strings.Contains(got, "1  boot  Linux  sectors 2 to 3 (2)") || strings.Contains(got, "\x1b") || strings.Contains(got, "ends after") {
		t.Fatalf("text %q", got)
	}
	// The same table in a shorter image.
	write(t, disk, make([]byte, 1536))
	text.Reset()
	data, _ = handleList(t.Context(), call).Data.(fields)
	if data["fits_image"] != false || !strings.Contains(text.String(), "ends after") {
		t.Fatalf("got %+v, text %q", data, text.String())
	}
}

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
