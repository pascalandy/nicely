package unar

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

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

func put(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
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

func tool(t *testing.T, body string) {
	bin := t.TempDir()
	file := put(t, filepath.Join(bin, "unar"), "#!/bin/sh\nif [ \"$1\" = -version ]; then echo v1.10.7; exit 0; fi\n"+body)
	if err := os.Chmod(file, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	file := put(t, filepath.Join(dir, "x.zip"), "archive")
	c := provider.Call{Path: "unar extract", Args: []string{file, file}, Printer: printer(t)}
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
	tool(t, "exit 0")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "UNAR_OCCUPIED", Exit: 2}, dir)
	c.Args[1] = filepath.Join(dir, "out")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "UNAR_INVALID", Exit: 2}, dir)
}

func TestCancels(t *testing.T) {
	for sig, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		t.Run(sig.String(), func(t *testing.T) {
			dir := t.TempDir()
			archive, marker := put(t, filepath.Join(dir, "x.zip"), "archive"), filepath.Join(t.TempDir(), "started")
			tool(t, `: > "`+marker+`"; exec /bin/sleep 60`)
			c := provider.Call{Path: "unar extract", Args: []string{archive, filepath.Join(dir, "new")}, Printer: printer(t)}
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers[c.Path](ctx, c)
			})
		})
	}
}

func TestStaging(t *testing.T) {
	dir := t.TempDir()
	archive := put(t, filepath.Join(dir, "-notes.zip"), "archive")
	out := filepath.Join(dir, "out")
	kept := put(t, filepath.Join(out, "a.txt"), "original")
	tool(t, `printf hello > "$5/a.txt"`)
	c := provider.Call{Path: "unar extract", Args: []string{archive, out}, Printer: printer(t), JSON: true}
	for _, flag := range []string{"dry-run", "rename", "skip", "", "overwrite"} {
		c.Flags = map[string]string{flag: "true"}
		if flag == "overwrite" {
			if got := registry(t).Decide(run(t.Context(), c)); got.Lead != contract.ConfirmationRequired || got.Exit != 2 {
				t.Fatal(got)
			}
			if data, err := os.ReadFile(kept); err != nil || string(data) != "original" {
				t.Fatal("changed without confirmation")
			}
			c.Flags["force"] = "true"
		}
		got := run(t.Context(), c)
		if len(got.Errors) != 0 {
			t.Fatal(got.Errors)
		}
		want := "original"
		if flag == "overwrite" {
			want = "hello"
		}
		if b, err := os.ReadFile(kept); err != nil || string(b) != want {
			t.Fatalf("%s: got %q, %v", flag, b, err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(out, "a-1.txt")); err != nil || string(b) != "hello" {
		t.Fatalf("renamed file: got %q, %v", b, err)
	}
}

func TestMalformedEncodings(t *testing.T) {
	tool(t, "echo unexpected")
	c := provider.Call{Path: "unar encodings", Printer: printer(t)}
	if got := registry(t).Decide(run(t.Context(), c)); got.Lead != contract.Runtime || got.Exit != 1 {
		t.Fatal(got)
	}
}

func TestArchiveRefusals(t *testing.T) {
	dir := t.TempDir()
	archive := put(t, dir+"/input", "archive")
	c := provider.Call{Path: "unar extract", Args: []string{archive, dir + "/out"}, Printer: printer(t), JSON: true}
	invalid := contract.Verdict{Lead: "UNAR_INVALID", Exit: 2}
	for _, script := range []string{`/bin/ln -s missing "$5/link"`, `/usr/bin/mkfifo "$5/pipe"`, "exit 1"} {
		tool(t, script)
		providertest.Refuses(t, Provider, c, invalid, dir)
	}
	tool(t, `printf hello > "$5/input"`)
	for _, flags := range []map[string]string{
		{"rename": "true", "skip": "true"},
		{"overwrite": "true", "rename": "true"},
		{"forks": "bad"},
		{"encoding": "-e"},
		{"password-encoding": "list"},
		{"encoding": "help"},
		{"password-file": put(t, dir+"/empty", "")},
		{"password-file": put(t, dir+"/bad", "a\nb")},
		{"index": "true"},
	} {
		c.Flags = flags
		c.Lists = map[string][]string{"entry": {"x"}}
		providertest.Refuses(t, Provider, c, invalid, dir)
	}
	c.Flags = nil
	c.Lists = nil
	c.Args[1] = ""
	providertest.Refuses(t, Provider, c, invalid, dir)
	c.Args[1] = dir
	c.Flags = map[string]string{"overwrite": "true", "force": "true"}
	occupied := contract.Verdict{Lead: "UNAR_OCCUPIED", Exit: 2}
	providertest.Refuses(t, Provider, c, occupied, dir)
	c.Args[0] = put(t, dir+"/other", "archive")
	c.Flags["password-file"] = archive
	providertest.Refuses(t, Provider, c, occupied, dir)
}

func TestReadBytes(t *testing.T) {
	c := provider.Call{Path: "unar read", Args: []string{put(t, t.TempDir()+"/input", "archive")}, Printer: printer(t), Lists: map[string][]string{"entry": {"a", "b"}}}
	tool(t, "exit 0")
	if got := registry(t).Decide(run(t.Context(), c)); got.Lead != "UNAR_INVALID" || got.Exit != 2 {
		t.Fatal(got)
	}
	tool(t, `[ "$7" = a ] && [ "$8" = b ] || exit 1
printf 'hello\n'; printf 'world\000'`)
	var buf bytes.Buffer
	c.Stdout = &buf
	for _, jsonMode := range []bool{false, true} {
		c.JSON = jsonMode
		buf.Reset()
		got := run(t.Context(), c)
		if len(got.Errors) > 0 || got.Data.(map[string]any)["base64"] != "aGVsbG8Kd29ybGQA" {
			t.Fatalf("%+v", got)
		}
		if jsonMode && buf.Len() != 0 || !jsonMode && buf.String() != "hello\nworld\x00" {
			t.Fatalf("%q", buf.Bytes())
		}
	}
}

func TestDirectoryTime(t *testing.T) {
	dir := t.TempDir()
	archive := put(t, dir+"/input", "archive")
	stamp := time.Unix(1000000000, 0)
	if err := os.Chtimes(archive, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	tool(t, `/bin/mkdir -p "$5/demo/empty"; printf hello > "$5/demo/note"`)
	c := provider.Call{Path: "unar extract", Args: []string{archive, dir + "/out"}, Flags: map[string]string{"directory": "true", "copy-time": "true"}, Printer: printer(t), JSON: true}
	if out := run(t.Context(), c); len(out.Errors) > 0 {
		t.Fatal(out.Errors)
	}
	if st, err := os.Stat(dir + "/out/demo"); err != nil || !st.ModTime().Equal(stamp) {
		t.Fatal(st, err)
	}
	if _, err := os.Stat(dir + "/out/demo/empty"); !os.IsNotExist(err) {
		t.Fatal("empty directory published")
	}
}
