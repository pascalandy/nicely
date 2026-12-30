package ffsubsync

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

const cue = "1\n00:00:01,000 --> 00:00:02,000\nCafé"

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

func put(t *testing.T, path string, data []byte) string {
	t.Helper()
	if err := os.WriteFile(path, data, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	put(t, bin+"/ffmpeg", []byte("#!/bin/sh\necho 'ffmpeg version n9.1'\necho progress=end\n"))
	put(t, bin+"/ffsubsync", []byte("#!/bin/sh\nif [ \"$1\" = -v ]; then echo 'ffsubsync 0.5.1'; exit 0; fi\n"+script))
	t.Setenv("PATH", bin)
}

func shift(t *testing.T, dir string) provider.Call {
	t.Helper()
	return provider.Call{Path: "ffsubsync offset", Args: []string{put(t, dir+"/input.srt", []byte(cue)), dir + "/output.srt"}, Flags: map[string]string{"seconds": "1"}, Printer: printer(t), JSON: true}
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	c := shift(t, dir)
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
	put(t, c.Args[0], []byte("broken"))
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "FFSUBSYNC_INVALID_INPUT", Exit: 2}, dir)
}

func TestCancel(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	c := shift(t, dir)
	marker := t.TempDir() + "/started"
	fake(t, ": > \""+marker+"\"\nexec /bin/sleep 10\n")
	providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: syscall.SIGINT, Want: contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
}
