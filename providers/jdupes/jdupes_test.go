package jdupes

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func invocation(t *testing.T, verb string, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "jdupes " + verb, Args: args, Printer: bundle.Printer("en"), Flags: map[string]string{}}
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func fake(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	text := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'jdupes 1.31.3'; exit 0; fi\n" + script
	if err := os.WriteFile(filepath.Join(dir, "jdupes"), []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestMissing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for path := range Provider.Handlers {
		call := invocation(t, strings.TrimPrefix(path, "jdupes "), dir)
		switch path {
		case "jdupes index", "jdupes dedupe", "jdupes clean", "jdupes backup", "jdupes split", "jdupes symlink", "jdupes hardlink":
			if path == "jdupes index" || path == "jdupes clean" || path == "jdupes backup" {
				call.Args = append(call.Args, filepath.Join(t.TempDir(), "out"))
			}
			if path == "jdupes clean" || path == "jdupes backup" {
				call.Args = append(call.Args, "other")
			}
			providertest.Refuses(t, Provider, call, want, dir)
		default:
			if got := registry(t).Decide(handle(t.Context(), call)); got != want {
				t.Fatal(got)
			}
		}
	}
}

func TestRefusal(t *testing.T) {
	fake(t, "exit 1")
	dir := t.TempDir()
	file(t, dir+"/file", "x")
	output := filepath.Join(t.TempDir(), "existing")
	if err := os.WriteFile(output, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	occupied := contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}
	providertest.Refuses(t, Provider, invocation(t, "index", dir, output), occupied, dir, output)
	invalid := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	providertest.Refuses(t, Provider, invocation(t, "index", dir+"/missing/..", output), invalid, dir, output)
	providertest.Refuses(t, Provider, invocation(t, "clean", dir, output, output), invalid, dir, output)
}

func TestMalformed(t *testing.T) {
	for _, script := range []string{"exit 9", "echo '{'", "echo '{}'", "echo '{\"exitStatus\":0,\"matchSets\":[{}]}'"} {
		fake(t, script)
		out := handle(t.Context(), invocation(t, "find", t.TempDir()))
		if got := registry(t).Decide(out); got.Lead != contract.Runtime || got.Exit != 1 {
			t.Fatal(got)
		}
	}
}

func TestReport(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"a", "b", "c"} {
		file(t, name, "hello")
	}
	fake(t, `printf './a\0./b\0./c\0\n'`)
	call := invocation(t, "report", ".")
	var buf bytes.Buffer
	call.Stdout = &buf
	out := handle(t.Context(), call)
	if len(out.Errors) > 0 || out.Data.(fields)["bytes"] != int64(10) || !strings.Contains(buf.String(), "extra copies: 2") {
		t.Fatalf("%+v %s", out, buf.String())
	}
}

func TestCancellation(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		marker := filepath.Join(t.TempDir(), "started")
		fake(t, ": > '"+marker+"'\nexec /bin/sleep 10")
		call := invocation(t, "find", t.TempDir())
		want := contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}
		if sig == syscall.SIGTERM {
			want = contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}
		}
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: call.Args}, func(ctx context.Context) contract.Outcome { return handle(ctx, call) })
	}
}

func TestDatabasePublication(t *testing.T) {
	dir := t.TempDir()
	file(t, dir+"/file", "x")
	out := t.TempDir() + "/index.db"
	call := invocation(t, "index", dir, out)
	// Simulate a truncated record despite a zero exit.
	fake(t, `echo 'notice: hashdb is experimental.' >&2
printf 'jdupes hashdb:2,0,1234\n2,deadbeef' > "$4"`)
	if got := registry(t).Decide(handle(t.Context(), call)); got.Lead != contract.Runtime {
		t.Fatal(got)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("published a partial database")
	}
	fake(t, `echo 'notice: hashdb is experimental.' >&2
printf 'jdupes hashdb:2,0,1234\n2,0000000000000001,0000000000000001,0000000000000001,0000000000000001,0000000000000001,%s/file\n' "$6" > "$4"
echo keep > '`+out+`'`)
	if got := registry(t).Decide(handle(t.Context(), call)); got.Lead != contract.ConfirmationRequired {
		t.Fatal(got)
	}
	data, err := os.ReadFile(out)
	if err != nil || string(data) != "keep\n" {
		t.Fatal("competing write lost")
	}
}

func TestFolderSpelling(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	if err := os.MkdirAll("real/child", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/child", "alias"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("-folder", 0o700); err != nil {
		t.Fatal(err)
	}
	fake(t, `case "$4" in ./-folder|alias/..) echo 'No duplicates found.' ;; *) exit 1 ;; esac`)
	for _, folder := range []string{"-folder", "alias/.."} {
		if got := handle(t.Context(), invocation(t, "find", folder)); len(got.Errors) != 0 {
			t.Fatal(got)
		}
	}
}
