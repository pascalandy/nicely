package normalize

import (
	"context"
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

func fixture(t *testing.T) (string, provider.Call) {
	t.Helper()
	d := t.TempDir()
	in := filepath.Join(d, "a.mp3")
	if err := os.WriteFile(in, []byte("test"), 0o600); err != nil {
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
	return d, provider.Call{Printer: b.Printer("en"), Path: "ffmpegnormalize ebu", Args: []string{in, filepath.Join(d, "out.wav")}, Flags: map[string]string{}}
}

func TestRefusals(t *testing.T) {
	d, c := fixture(t)
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, d)
	c.Path = "ffmpegnormalize peak"
	c.Flags["level"] = "1"
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, d)
	delete(c.Flags, "level")
	c.Args[1] = c.Args[0]
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, d)
}

func fake(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	for name, probe := range map[string]string{"ffmpeg": "ffmpeg version n9.1", "ffmpeg-normalize": "ffmpeg-normalize v1.47.2"} {
		script := "#!/bin/sh\ncase $1 in -version|--version) echo '" + probe + "'; exit 0;; esac\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
}

func TestBadResult(t *testing.T) {
	for _, body := range []string{"exit 7", "echo '[]'", "echo broken"} {
		_, c := fixture(t)
		fake(t, body)
		out := handle(context.Background(), c)
		if len(out.Errors) == 0 || out.Errors[0].Code != contract.Runtime {
			t.Fatalf("%+v", out)
		}
		if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func TestCancel(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		d, c := fixture(t)
		marker := filepath.Join(t.TempDir(), "started")
		fake(t, ": > '"+marker+"'\nexec /bin/sleep 10")
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{d}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}

func TestMissingEachProgram(t *testing.T) {
	for _, name := range []string{"ffmpeg", "ffmpeg-normalize"} {
		d, c := fixture(t)
		fake(t, "exit 9")
		if err := os.Remove(filepath.Join(os.Getenv("PATH"), name)); err != nil {
			t.Fatal(err)
		}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, d)
	}
}

func TestAliasAndMissingParent(t *testing.T) {
	d, c := fixture(t)
	if err := os.Link(c.Args[0], c.Args[1]); err != nil {
		t.Fatal(err)
	}
	c.Flags["force"] = "true"
	want := contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}
	providertest.Refuses(t, Provider, c, want, d)
	c.Args[1] = d + "/missing/../other.wav"
	providertest.Refuses(t, Provider, c, want, d)
}

func TestTruncatedSuccess(t *testing.T) {
	_, c := fixture(t)
	fake(t, `case "$0" in
 *ffmpeg-normalize)
 for last do :; done
 printf RIFF > "$last"
 echo '[{"status":"normalized","input_file":"test"}]' ;;
 *) exit 0 ;;
 esac`)
	out := handle(context.Background(), c)
	if len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
		t.Fatalf("%+v", out)
	}
	if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
