package m4btool

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestManifest(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, provider.Call{Path: "m4btool tag", Args: []string{"out.m4b", "book.m4b", "Title", "Artist"}}, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, t.TempDir())
}

func TestCancel(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	marker := filepath.Join(t.TempDir(), "started")
	t.Setenv("MARKER", marker)
	for name, version := range map[string]string{"m4b-tool": "0.5.2", "php": "8.5.14", "ffmpeg": "9.1", "mp4art": "2.1.4", "mp4info": "2.1.4", "mp4chaps": "2.1.4", "mp4tags": "2.1.4"} {
		script := "#!/bin/sh\ncase $1 in --version|-version) echo " + version + "; exit 0;; esac\n: > \"$MARKER\"\nexec /bin/sleep 20\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "book.m4b")
	if err = os.WriteFile(in, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := provider.Call{Path: "m4btool tag", Args: []string{filepath.Join(dir, "out.m4b"), in, "Title", "Artist"}, JSON: true}
	providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: syscall.SIGINT, Want: contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
}

func TestRefusals(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	for name, version := range map[string]string{"m4b-tool": "0.5.2", "php": "8.5.14", "ffmpeg": "9.1", "mp4art": "2.1.4", "mp4info": "2.1.4", "mp4chaps": "2.1.4", "mp4tags": "2.1.4"} {
		script := "#!/bin/sh\ncase $1 in --version|-version) echo " + version + ";; *) echo out_time_us=10000000;; esac\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "in.m4b")
	out := filepath.Join(dir, "out.m4b")
	bad := filepath.Join(dir, "bad")
	if err := os.WriteFile(in, []byte("\x00\x00\x00\x08ftyp\x00\x00\x00\x08moov\x00\x00\x00\x08mdat"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("00:00:00.000 First\ncorrupt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"tag", bad, in, "title", "reader"},
		{"remove", out, in, "notatag"},
		{"remove", out, in, "ARTIST"},
		{"split-fixed", out, in, "1.5"},
		{"import-chapters", out, in, bad},
		{"merge-tags", out, "name", "artist", bad, in},
		{"merge", out, bad, in},
	} {
		code := contract.UsageInvalid
		if args[1] == bad {
			code = "M4BTOOL_OCCUPIED"
		}
		providertest.Refuses(t, Provider, provider.Call{Path: "m4btool " + args[0], Args: args[1:]}, contract.Verdict{Lead: code, Exit: contract.ExitUsage}, dir)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"meta", in}, {"merge", out, in}} {
		result := handle(t.Context(), provider.Call{Path: "m4btool " + args[0], Args: args[1:], JSON: true})
		if got := m.Registry().Decide(result); got.Lead != contract.Runtime || got.Exit != contract.ExitRuntime {
			t.Fatalf("%s: %v", args[0], got)
		}
		if _, err = os.Lstat(out); !os.IsNotExist(err) {
			t.Fatal("published invalid output")
		}
	}
}
