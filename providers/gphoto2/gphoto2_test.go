package gphoto2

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

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func call(t *testing.T, path string, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	b, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "gphoto2 " + path, Args: args, Printer: b.Printer("en")}
}

func fake(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gphoto2"), []byte("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'gphoto2 2.5.32'; exit 0; fi\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, call(t, "folder create", dir, "new"), contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	fake(t, "echo //a.jpg")
	file := dir + "/a.jpg"
	if err := os.WriteFile(file, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []provider.Call{call(t, "folder create", dir, "../bad"), call(t, "file download", dir, "0", "out"), call(t, "file download", dir, "1", file), call(t, "folder create", dir+"/missing/..", "bad")} {
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	}
	providertest.Refuses(t, Provider, call(t, "file delete", dir, "1"), contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}, dir)
}

func TestReports(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	c := call(t, "camera list")
	for _, body := range []string{"exit 1", "echo 'Number of supported cameras: 5'"} {
		fake(t, body)
		if v := m.Registry().Decide(Provider.Handlers[c.Path](t.Context(), c)); v.Lead != contract.Runtime || v.Exit != 1 {
			t.Fatal(v)
		}
	}
	fake(t, "echo 'Number of supported cameras: 1'; echo 'Supported cameras:'; echo Example")
	var b bytes.Buffer
	c.Stdout = &b
	if out := Provider.Handlers[c.Path](t.Context(), c); len(out.Errors) > 0 || !strings.Contains(b.String(), "List supported camera models (1)") {
		t.Fatal(out, b.String())
	}
}

func TestCancellation(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for sig, want := range map[os.Signal]contract.Verdict{syscall.SIGINT: {Lead: contract.Interrupted, Exit: contract.ExitInterrupted}, syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated}} {
		marker := t.TempDir() + "/ready"
		fake(t, ": > '"+marker+"'; exec /bin/sleep 20")
		c := call(t, "camera list")
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: sig, Want: want}, func(ctx context.Context) contract.Outcome { return Provider.Handlers[c.Path](ctx, c) })
	}
}

func TestDownloadPublication(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	t.Chdir(t.TempDir())
	if err := os.Mkdir("cam", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("cam/a.jpg", []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("cam", "linked"); err != nil {
		t.Fatal(err)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	c := call(t, "file download", "linked/../cam", "1", "-out.jpg")
	const list = "case \"$*\" in *--list-files*) echo //a.jpg; exit 0;; esac\n"
	fake(t, list+"printf ab")
	if v := m.Registry().Decide(Provider.Handlers[c.Path](t.Context(), c)); v.Lead != contract.Runtime {
		t.Fatal(v)
	}
	if _, e := os.Stat("-out.jpg"); !os.IsNotExist(e) {
		t.Fatal("published truncated data")
	}
	fake(t, list+"printf abc")
	if out := Provider.Handlers[c.Path](t.Context(), c); len(out.Errors) > 0 {
		t.Fatal(out)
	}
	if data, e := os.ReadFile("-out.jpg"); e != nil || string(data) != "abc" {
		t.Fatal(data, e)
	}
	if info, err := os.Stat("-out.jpg"); err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatal(info, err)
	}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}, "cam", "-out.jpg")
	c.Args[2] = "late.jpg"
	fake(t, list+"printf other > late.jpg; printf abc")
	if out := Provider.Handlers[c.Path](t.Context(), c); len(out.Errors) == 0 {
		t.Fatal("accepted a competing writer")
	}
	if got, err := os.ReadFile("late.jpg"); err != nil || string(got) != "other" {
		t.Fatal(string(got), err)
	}
}

func TestCameraPreconditions(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, folder := range []string{"cam", "cam/full", "album"} {
		if err := os.Mkdir(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"cam/a.jpg", "a.jpg", "cam/full/note"} {
		if err := os.WriteFile(file, []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile("cam/zero.jpg", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, "echo //a.jpg; echo //zero.jpg")
	invalid := contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}
	for _, c := range []provider.Call{
		call(t, "file download", "cam", "2", "out.jpg"),
		call(t, "file import", "cam", "album"),
		call(t, "folder delete", "cam", "full"),
	} {
		providertest.Refuses(t, Provider, c, invalid, dir)
	}
	if err := os.Symlink("a.jpg", "cam/link.jpg"); err != nil {
		t.Fatal(err)
	}
	fake(t, "echo //link.jpg")
	providertest.Refuses(t, Provider, call(t, "file download", "cam", "1", "out.jpg"), invalid, dir)
}

func TestOccupiedCameraEntry(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("cam/full", 0o700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"a.jpg", "cam/a.jpg"} {
		if err := os.WriteFile(file, []byte(file), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fake(t, "exit 1")
	for _, c := range []provider.Call{call(t, "file upload", "cam", "a.jpg"), call(t, "folder create", "cam", "full")} {
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "GPHOTO2_OCCUPIED", Exit: 2}, dir)
	}
}
