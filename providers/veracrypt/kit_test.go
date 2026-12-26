package veracrypt

import (
	"bufio"
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

type flags = map[string]string

// TestMain turns the test binary into a small veracrypt when a link of that name starts it.
// It writes files of the right size, so the offline tests need no program.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) != "veracrypt" {
		os.Exit(m.Run())
	}
	if err := fakeVeraCrypt(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s\n", err)
		os.Exit(1)
	}
}

// useFake puts only the fake on PATH. The behavior names one way to fail.
func useFake(t *testing.T, behavior string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(self, filepath.Join(bin, "veracrypt")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("FAKE_VERACRYPT", behavior)
}

func fakeVeraCrypt(args []string) error {
	behavior, detail, _ := strings.Cut(os.Getenv("FAKE_VERACRYPT"), ":")
	if len(args) < 3 || args[0] != "-t" || args[1] != "--non-interactive" {
		return fmt.Errorf("a window would open: %q", args)
	}
	if args[2] == "--version" {
		if behavior == "slow-version" {
			time.Sleep(time.Minute)
		}
		if behavior == "version" {
			fmt.Println(detail)
			return nil
		}
		fmt.Println("VeraCrypt 1.26.31")
		return nil
	}
	switch behavior {
	case "fail":
		return fmt.Errorf("%s", detail)
	case "hang":
		_ = os.WriteFile(detail, nil, 0o600)
		time.Sleep(time.Minute)
	case "late":
		if err := os.WriteFile(detail, []byte("LATE"), 0o600); err != nil {
			return err
		}
	}
	size, password := 128, ""
	switch args[2] {
	case "--test":
		if behavior == "test" {
			fmt.Println(detail)
			return nil
		}
		fmt.Println("Self-tests of all algorithms passed")
		return nil
	case "--create":
		password, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		for _, arg := range args {
			if text, ok := strings.CutPrefix(arg, "--size="); ok {
				size, _ = strconv.Atoi(text)
			}
		}
	}
	if behavior == "seen" {
		record := strings.Join(args, "\n") + "\nSTDIN " + password + strings.Join(os.Environ(), "\n") + "\n"
		if err := os.WriteFile(detail, []byte(record), 0o600); err != nil {
			return err
		}
	}
	content := bytes.Repeat([]byte("x"), size)
	switch behavior {
	case "short":
		content = content[:size-1]
	case "long":
		content = append(content, 'x')
	case "hole":
		clear(content[size/512/2*512:][:min(512, size)])
	case "nothing":
		return nil
	}
	return os.WriteFile(args[3], content, 0o666)
}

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

// inFolder starts the test in a new folder that holds a password file.
func inFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	write(t, "pw", "a throwaway password\n")
	return dir
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func volumeFlags(more flags) flags {
	all := flags{"size": "299008", "password-file": "pw"}
	for name, value := range more {
		all[name] = value
	}
	return all
}

func newCall(t *testing.T, path, arg string, f flags) provider.Call {
	t.Helper()
	call := provider.Call{Path: "veracrypt " + path, Flags: f, JSON: true, Printer: printer(t)}
	if arg != "" {
		call.Args = []string{arg}
	}
	if call.Flags == nil {
		call.Flags = flags{}
	}
	return call
}

func run(t *testing.T, path, arg string, f flags) contract.Outcome {
	t.Helper()
	call := newCall(t, path, arg, f)
	return Provider.Handlers[call.Path](t.Context(), call)
}

func done(t *testing.T, path, arg string, f flags) fields {
	t.Helper()
	out := run(t, path, arg, f)
	if len(out.Errors) != 0 {
		t.Fatalf("%s %s %v: %+v", path, arg, f, out.Errors)
	}
	return out.Data.(fields)
}

func refuses(t *testing.T, path, arg string, f flags, code contract.Code, exit contract.ExitCode) {
	t.Helper()
	out := run(t, path, arg, f)
	if got := registry(t).Decide(out); got != (contract.Verdict{Lead: code, Exit: exit}) {
		t.Errorf("%s %s %v: %+v %+v, want %s", path, arg, f, got, out.Errors, code)
	}
	if left, _ := filepath.Glob(".ncly-*"); len(left) != 0 {
		t.Errorf("private folders stay: %v", left)
	}
}
