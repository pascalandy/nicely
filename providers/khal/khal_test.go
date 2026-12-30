package khal

import (
	"context"
	"io/fs"
	"os"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func testCall(t *testing.T, dir string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	b, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "khal new", Printer: b.Printer("en"), JSON: true, Args: []string{dir, "meeting", "2026-12-25 10:00", "2026-12-25 11:00", "Workshop"}}
}

func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(bin+"/khal", []byte("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'khal 0.14.1'; exit 0; fi\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestRefusals(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	c := testCall(t, dir)
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
	fake(t, copyEvent)
	c.Args[1] = "../escape"
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
	c.Args[1] = "meeting"
	if err := os.WriteFile(dir+"/meeting.ics", []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}, dir)
}

func TestMalformed(t *testing.T) {
	reg := registry(t)
	for _, script := range []string{"exit 0", "exit 9"} {
		fake(t, script)
		dir := t.TempDir()
		o := handle(t.Context(), testCall(t, dir))
		if got := reg.Decide(o); got.Lead != contract.Runtime || got.Exit != 1 {
			t.Fatalf("%s: got %+v, want RUNTIME/1", script, got)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
			t.Fatal(files, err)
		}
	}
}

func TestCancel(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sig  syscall.Signal
		code contract.Code
		exit contract.ExitCode
	}{{syscall.SIGINT, contract.Interrupted, 130}, {syscall.SIGTERM, contract.Terminated, 143}} {
		dir := t.TempDir()
		marker := t.TempDir() + "/start"
		fake(t, ": > \""+marker+"\"\nexec /bin/sleep 10")
		c := testCall(t, dir)
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: tc.sig, Want: contract.Verdict{Lead: tc.code, Exit: tc.exit}, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}

func TestExistingUID(t *testing.T) {
	dir := t.TempDir()
	c := testCall(t, dir)
	fake(t, copyEvent)
	data := []byte("BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT\nUID;VALUE=TEXT:meeting\nDTSTART:20261225T100000Z\nEND:VEVENT\nEND:VCALENDAR\n")
	if err := os.WriteFile(dir+"/legacy.ics", data, 0o600); err != nil {
		t.Fatal(err)
	}
	c.Flags = map[string]string{"force": "true"}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "KHAL_DUPLICATE_UID", Exit: 2}, dir)
}
