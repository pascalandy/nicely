package todoman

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

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T, script, rule string) provider.Call {
	t.Helper()
	sub, _ := fs.Sub(locales, "locales")
	b, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	bin, dir := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	if err = os.WriteFile(bin+"/todo", []byte("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'todoman, version 4.7.0'; exit 0; fi\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(dir+"/tasks/A", 0o700); err != nil {
		t.Fatal(err)
	}
	body := "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VTODO\nUID:a\nSUMMARY:Tea\n" + rule + "END:VTODO\nEND:VCALENDAR\n"
	if err = os.WriteFile(dir+"/tasks/A/a.ics", []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "todoman done", Args: []string{dir + "/tasks", dir + "/out", "A/a.ics"}, JSON: true, Printer: b.Printer("en")}
}

func TestRefusals(t *testing.T) {
	c := fixture(t, "exit 1", "")
	out := c.Args[1]
	c.Args[1] = c.Args[0]
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "TODOMAN_OCCUPIED", Exit: 2}, c.Args[0])
	c.Args[1] = out
	c.Args[2] = "A/missing.ics"
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, c.Args[0])
	c.Args[2] = "A/a.ics"
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, c.Args[0])
}

func TestRecurring(t *testing.T) {
	for _, rule := range []string{"COUNT=1", "COUNT=3", "UNTIL=20261223", "UNTIL=20261223T120000Z"} {
		c := fixture(t, "exit 1", "RRULE:FREQ=DAILY;"+rule+"\n")
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "TODOMAN_RECURRING", Exit: 2}, c.Args[0])
	}
}

func TestRuntime(t *testing.T) {
	m, _ := contract.ParseManifest(manifest, "")
	for _, script := range []string{"exit 1", "echo '[{'", "echo '[{}]'", "echo '[]'"} {
		c := fixture(t, script, "")
		out := handle(t.Context(), c, "done")
		if v := m.Registry().Decide(out); v.Lead != contract.Runtime || v.Exit != 1 {
			t.Fatalf("%+v %+v", v, out)
		}
		if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func TestCancellation(t *testing.T) {
	m, _ := contract.ParseManifest(manifest, "")
	for _, tc := range []struct {
		sig  os.Signal
		code contract.Code
		exit contract.ExitCode
	}{{syscall.SIGINT, contract.Interrupted, 130}, {syscall.SIGTERM, contract.Terminated, 143}} {
		marker := t.TempDir() + "/start"
		c := fixture(t, ": > '"+marker+"'\nexec /bin/sleep 30", "")
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: tc.sig, Want: contract.Verdict{Lead: tc.code, Exit: tc.exit}, Paths: []string{c.Args[0]}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c, "done") })
	}
}
