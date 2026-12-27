package bun

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func call(t *testing.T, op string, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	b, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "bun " + op, Args: args, Printer: b.Printer("en"), JSON: true}
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func put(t *testing.T, name, data string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(data), 0o700); err != nil {
		t.Fatal(err)
	}
}

func fake(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	put(t, filepath.Join(dir, "bun"), "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 1.4.5; exit 0; fi\n"+body)
	t.Setenv("PATH", dir)
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	put(t, "-entry.ts", "export const n = 42;")
	put(t, "package.json", "{}")
	put(t, "bun.lock", "{}")
	t.Setenv("PATH", t.TempDir())
	for _, op := range []string{"build", "compile", "pack"} {
		args := []string{"-entry.ts", "out"}
		if op == "pack" {
			args = args[1:]
		}
		providertest.Refuses(t, Provider, call(t, op, args...), contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
		args[len(args)-1] = "package.json"
		if op != "pack" {
			providertest.Refuses(t, Provider, call(t, op, args...), contract.Verdict{Lead: "BUN_OUTPUT_EXISTS", Exit: 2}, dir)
		}
	}
	if v := registry(t).Decide(list(t.Context(), call(t, "list"))); v.Lead != contract.PrereqMissing || v.Exit != 78 {
		t.Fatal(v)
	}
	for _, args := range [][]string{{"missing.ts", "out"}, {"-entry.ts", "-entry.ts"}, {"-entry.ts", "missing/../out"}} {
		providertest.Refuses(t, Provider, call(t, "build", args...), contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
	}
}

const save = `while [ "$1" != --outfile ]; do shift || exit 2; done
printf 'export {};\n// end of Bun bundle\n' > "$2"
`

func TestFailures(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "entry.ts", "export {};")
	for _, script := range []string{"exit 9", "while [ \"$1\" != --outfile ]; do shift || exit 2; done\necho truncated > \"$2\""} {
		fake(t, script)
		v := registry(t).Decide(write("build")(t.Context(), call(t, "build", "entry.ts", "out")))
		if v.Lead != contract.Runtime || v.Exit != 1 {
			t.Fatal(v)
		}
		if files, err := os.ReadDir("."); err != nil || len(files) != 1 {
			t.Fatal(files, err)
		}
	}
	fake(t, "echo kept > out\n"+save)
	v := registry(t).Decide(write("build")(t.Context(), call(t, "build", "entry.ts", "out")))
	b, err := os.ReadFile("out")
	if v.Lead != "BUN_OUTPUT_EXISTS" || err != nil || string(b) != "kept\n" {
		t.Fatal(v, err)
	}
}

func TestPublish(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	put(t, "-entry.ts", "export {};")
	fake(t, `case "$*" in *"./-entry.ts"*) ;; *) exit 2;; esac
`+save)
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for _, dry := range []string{"true", "false"} {
		c := call(t, "build", "-entry.ts", "link/../out.js")
		c.Flags = map[string]string{"dry-run": dry}
		var stdout bytes.Buffer
		c.JSON = false
		c.Stdout = &stdout
		v := registry(t).Decide(write("build")(t.Context(), c))
		if v.Exit != 0 || stdout.Len() == 0 {
			t.Fatal(v, stdout.String())
		}
	}
	st, err := os.Stat("real/out.js")
	if err != nil || st.Mode().Perm()&0o077 != 0 {
		t.Fatal(st, err)
	}
}

func TestCancels(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "entry.ts", "export {};")
	for sig, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT: {Lead: contract.Interrupted, Exit: 130}, syscall.SIGTERM: {Lead: contract.Terminated, Exit: 143},
	} {
		marker := filepath.Join(t.TempDir(), "started")
		fake(t, ": > '"+marker+"'\nexec /bin/sleep 10")
		c := call(t, "build", "entry.ts", "out")
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{"entry.ts"}}, func(ctx context.Context) contract.Outcome { return write("build")(ctx, c) })
	}
}

func TestLocalPackages(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	c := call(t, "list")
	fake(t, "echo unexpected")
	for _, file := range []string{"package.json", "bun.lock"} {
		if got := registry(t).Decide(list(t.Context(), c)); got.Lead != contract.UsageInvalid || got.Exit != 2 {
			t.Fatal(got)
		}
		put(t, file, "{}")
	}
	if got := registry(t).Decide(list(t.Context(), c)); got.Lead != contract.Runtime || got.Exit != 1 {
		t.Fatal(got)
	}
	fake(t, "exit 0")
	check := func(want ...string) {
		t.Helper()
		out := list(t.Context(), c)
		if len(out.Errors) != 0 {
			t.Fatal(out.Errors)
		}
		got := out.Data.(fields)["packages"].([]string)
		if got == nil || !slices.Equal(got, want) {
			t.Fatalf("packages %v, want %v", got, want)
		}
	}
	check()
	fake(t, `printf '/project node_modules (1 installed)\n└── @team/demo@1.0.0\n'`)
	check()
	if err := os.MkdirAll("node_modules/@team/demo", 0o700); err != nil {
		t.Fatal(err)
	}
	put(t, "node_modules/@team/demo/package.json", `{"name":"@team/demo","version":"2.0.0"}`)
	check("@team/demo@2.0.0")
	put(t, "node_modules/@team/demo/package.json", "{")
	if got := registry(t).Decide(list(t.Context(), c)); got.Lead != contract.Runtime {
		t.Fatal(got)
	}
}

func TestWriteArguments(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	fake(t, "exit 1")
	invalid := contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}
	providertest.Refuses(t, Provider, call(t, "pack", "out.tgz"), invalid, dir)
	put(t, "package.json", "{}")
	put(t, "taken", "old")
	providertest.Refuses(t, Provider, call(t, "pack", "package.json"), invalid, dir)
	providertest.Refuses(t, Provider, call(t, "pack", "taken"), contract.Verdict{Lead: "BUN_OUTPUT_EXISTS", Exit: 2}, dir)
	put(t, "bad.txt", "data")
	put(t, "index.ts", "export {};")
	for _, op := range []string{"build", "compile"} {
		providertest.Refuses(t, Provider, call(t, op, "bad.txt", "out.js"), invalid, dir)
		providertest.Refuses(t, Provider, call(t, op, "index.ts", "-"), invalid, dir)
	}
}

func TestSafeFlags(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "index.ts", "export {};")
	put(t, "package.json", "{}")
	fake(t, `printf '%s\n' "$@" > flags; exit 1`)
	for _, op := range []string{"build", "compile", "pack"} {
		args := []string{"index.ts", "out"}
		want := []string{"--no-install", "--no-macros"}
		if op == "pack" {
			args = args[1:]
			want = []string{"--ignore-scripts"}
		}
		if out := write(op)(t.Context(), call(t, op, args...)); len(out.Errors) != 1 {
			t.Fatal(out)
		}
		flags, err := os.ReadFile("flags")
		if err != nil {
			t.Fatal(err)
		}
		for _, flag := range want {
			if !slices.Contains(strings.Fields(string(flags)), flag) {
				t.Fatalf("%s lacks %s", op, flag)
			}
		}
	}
}
