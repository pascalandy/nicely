package atomicparsley

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T, script string) provider.Call {
	t.Helper()
	dir := t.TempDir()
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	if err := os.WriteFile(filepath.Join(bin, "atomicparsley"), []byte("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'AtomicParsley version: 20240608.083822.0'; exit 0; fi\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "a.mp4")
	if err := os.WriteFile(f, []byte("\x00\x00\x00\x18\x66\x74\x79\x70\x4d\x34\x41\x20\x00\x00\x00\x00\x69\x73\x6f\x6d\x6d\x70\x34\x32\x00\x00\x00\x98\x6d\x6f\x6f\x76\x00\x00\x00\x6c\x6d\x76\x68\x64\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x24\x75\x64\x74\x61\x00\x00\x00\x1c\x66\x72\x65\x65\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x0c\x6d\x64\x61\x74\x31\x32\x33\x34"), 0o600); err != nil {
		t.Fatal(err)
	}
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	b, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "atomicparsley set", Args: []string{f, filepath.Join(dir, "out.mp4")}, Flags: map[string]string{"title": "Hello"}, Printer: b.Printer("en")}
}

func TestRefusals(t *testing.T) {
	c := setup(t, "exit 1")
	d := filepath.Dir(c.Args[0])
	c.Args[1] = c.Args[0]
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, d)
	c.Args[1] = filepath.Join(d, "out.mp4")
	if err := os.WriteFile(c.Args[1], []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}, d)
	t.Setenv("PATH", t.TempDir())
	c.Args[1] = filepath.Join(d, "new.mp4")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, d)
}

func TestDrift(t *testing.T) {
	for _, script := range []string{"exit 9", "echo drift", "echo broken > \"$5\""} {
		c := setup(t, script)
		o := handle(t.Context(), c)
		if len(o.Errors) != 1 || o.Errors[0].Code != contract.Runtime {
			t.Fatal(o)
		}
		if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
			t.Fatal("published malformed output")
		}
	}
}

func TestPlan(t *testing.T) {
	c := setup(t, "exit 9")
	var buf bytes.Buffer
	c.Stdout = &buf
	c.Flags["dry-run"] = "true"
	if o := handle(t.Context(), c); len(o.Errors) != 0 || !bytes.Contains(buf.Bytes(), []byte("Would save")) {
		t.Fatal(o, buf.String())
	}
}

func TestCancellation(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		marker := filepath.Join(t.TempDir(), "start")
		c := setup(t, ": > \""+marker+"\"\nexec /bin/sleep 10")
		want := contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}
		if sig == syscall.SIGTERM {
			want = contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}
		}
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{filepath.Dir(c.Args[0])}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}

func TestInvalidMovies(t *testing.T) {
	c := setup(t, "exit 9")
	d := filepath.Dir(c.Args[0])
	b, err := os.ReadFile(c.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	inner := bytes.Clone(b)
	inner[34] = 9
	outer := bytes.Clone(b)
	outer[27] = 200
	for _, bad := range [][]byte{[]byte("not a movie"), b[:12], b[:48], b[:len(b)-1], inner, outer} {
		if err = os.WriteFile(c.Args[0], bad, 0o600); err != nil {
			t.Fatal(err)
		}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, d)
		for _, op := range []string{"tree", "show"} {
			read := c
			read.Path = "atomicparsley " + op
			read.Args = c.Args[:1]
			read.Flags = nil
			if got := handle(t.Context(), read); len(got.Errors) != 1 || got.Errors[0].Code != contract.UsageInvalid {
				t.Fatal(got)
			}
		}
	}
}

func TestPaths(t *testing.T) {
	c := setup(t, "exit 9")
	d := filepath.Dir(c.Args[0])
	t.Chdir(d)
	if err := os.Symlink(t.TempDir(), "link"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"link/../a.mp4", "missing/../a.mp4"} {
		c.Args[0] = path
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, d)
	}
	if err := os.Rename("a.mp4", "-in:put.mp4"); err != nil {
		t.Fatal(err)
	}
	c.Args = []string{"-in:put.mp4", "-out:put.bin"}
	c.Path = "atomicparsley dump"
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for _, dry := range []string{"true", "false"} {
		c.Flags = map[string]string{"dry-run": dry}
		if o := handle(t.Context(), c); len(o.Errors) > 0 {
			t.Fatal(o)
		}
	}
	info, err := os.Stat(c.Args[1])
	if err != nil || info.Mode().Perm() != 0o600 || info.Size() != 36 {
		t.Fatal(info, err)
	}
}

func TestConflict(t *testing.T) {
	for _, occupied := range []bool{false, true} {
		c := setup(t, `echo other > "${1%/*}/out.mp4"
 /bin/cp "$1.copy" "$5"`)
		c.Path = "atomicparsley compact"
		c.Flags = map[string]string{"force": "true"}
		if occupied {
			if err := os.WriteFile(c.Args[1], []byte("old"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		b, e := os.ReadFile(c.Args[0])
		if e != nil {
			t.Fatal(e)
		}
		b[27] -= 28
		b[143] -= 28
		b = append(b[:148], b[176:]...)
		if e = os.WriteFile(c.Args[0]+".copy", b, 0o600); e != nil {
			t.Fatal(e)
		}
		o := handle(t.Context(), c)
		if len(o.Errors) != 1 || o.Errors[0].Code != "ATOMICPARSLEY_OUTPUT_CONFLICT" {
			t.Fatal(o)
		}
		got, e := os.ReadFile(c.Args[1])
		if e != nil || string(got) != "other\n" {
			t.Fatal(e, string(got))
		}
	}
}

func TestDeleteConfirmation(t *testing.T) {
	c := setup(t, "exit 1")
	d := filepath.Dir(c.Args[0])
	var live struct{ Fixtures map[string][]byte }
	data, err := os.ReadFile("live.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &live); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(c.Args[0], live.Fixtures["tagged.mp4"], 0o600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(c.Args[1], []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Path = "atomicparsley delete"
	c.Flags = nil
	c.Lists = map[string][]string{"tag": {"artist"}}
	want := contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}
	providertest.Refuses(t, Provider, c, want, d)
	c.Path = "atomicparsley remove"
	c.Lists = nil
	c.Args = append(c.Args, "moov.udta.meta.ilst.©nam.data")
	providertest.Refuses(t, Provider, c, want, d)
}
