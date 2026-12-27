package whispercpp

import (
	"bytes"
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

func setup(t *testing.T, script string) (provider.Call, string) {
	t.Helper()
	dir, bin := t.TempDir(), t.TempDir()
	for _, name := range []string{"audio", "model"} {
		if err := os.WriteFile(dir+"/"+name, []byte("input"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if script != "" {
		tool := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'whisper.cpp version: 1.9.5-dev'; exit 0; fi\n" + script
		if err := os.WriteFile(bin+"/whisper-cli", []byte(tool), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	b, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "whispercpp text", Args: []string{dir + "/audio", dir + "/model", dir + "/out"}, Printer: b.Printer("en"), JSON: true}, dir
}

func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		input, output string
		code          contract.Code
		exit          contract.ExitCode
	}{
		{"missing", "out", "WHISPERCPP_INPUT_INVALID", 2},
		{"audio", "audio", contract.UsageInvalid, 2},
		{"audio", "model", contract.UsageInvalid, 2},
		{"audio", "missing/../out", contract.UsageInvalid, 2},
		{"audio", "taken", "WHISPERCPP_OUTPUT_EXISTS", 2},
	} {
		c, dir := setup(t, "exit 42")
		if err := os.WriteFile(dir+"/taken", []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		c.Args[0], c.Args[2] = dir+"/"+tc.input, dir+"/"+tc.output
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.code, Exit: tc.exit}, dir)
	}
	c, dir := setup(t, "")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
}

const reply = `while [ "$1" != -of ] && [ "$#" -gt 0 ]; do shift; done
echo '{"model":{"multilingual":true},"params":{"translate":false},"result":{"language":"fr"},"transcription":[{"timestamps":{"from":"00:00:00,000","to":"00:00:01,000"},"offsets":{"from":0,"to":1000},"text":" Salut"}]}' > "$2.json"
`

func TestFailures(t *testing.T) {
	for _, tc := range []struct {
		script string
		code   contract.Code
		exit   contract.ExitCode
	}{
		{"echo 'error: failed to initialize whisper context' >&2; exit 3", "WHISPERCPP_INPUT_INVALID", 2},
		{"echo 'error: failed to read audio file' >&2; exit 11", "WHISPERCPP_INPUT_INVALID", 2},
		{"exit 42", contract.Runtime, 1},
		{"exit 0", contract.Runtime, 1},
		{reply + `echo Sal > "$2.txt"`, contract.Runtime, 1},
	} {
		c, dir := setup(t, tc.script)
		out := handle(t.Context(), c)
		m, err := contract.ParseManifest(manifest, "")
		if err != nil {
			t.Fatal(err)
		}
		if v := m.Registry().Decide(out); v.Lead != tc.code || v.Exit != tc.exit {
			t.Fatalf("%+v", v)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 2 {
			t.Fatal(files, err)
		}
	}
}

func TestWrite(t *testing.T) {
	c, _ := setup(t, reply+`echo Salut > "$2.txt"`)
	var stdout bytes.Buffer
	c.Stdout = &stdout
	c.JSON = false
	out := handle(t.Context(), c)
	b, err := os.ReadFile(c.Args[2])
	if err != nil || string(b) != "Salut\n" || stdout.Len() == 0 {
		t.Fatal(out, err, stdout.String())
	}
}

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		signal os.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: 130}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: 143}},
	} {
		marker := t.TempDir() + "/start"
		c, dir := setup(t, ": > '"+marker+"'\nexec /bin/sleep 60")
		m, err := contract.ParseManifest(manifest, "")
		if err != nil {
			t.Fatal(err)
		}
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}

func TestCompetingWriter(t *testing.T) {
	c, dir := setup(t, reply+`echo Salut > "$2.txt"
echo winner > "$DEST"`)
	t.Setenv("DEST", dir+"/out")
	out := handle(t.Context(), c)
	b, err := os.ReadFile(c.Args[2])
	if err != nil || string(b) != "winner\n" || len(out.Errors) != 1 || out.Errors[0].Code != "WHISPERCPP_OUTPUT_EXISTS" {
		t.Fatal(out, err)
	}
}

func TestPhysicalPaths(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	c, dir := setup(t, reply+`echo Salut > "$2.txt"`)
	t.Chdir(dir)
	if err := os.MkdirAll("real/child", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/child", "link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename("audio", "-voice"); err != nil {
		t.Fatal(err)
	}
	c.Args = []string{"-voice", "model", "link/../out"}
	for _, dry := range []string{"true", "false"} {
		c.Flags = map[string]string{"dry-run": dry}
		if out := handle(t.Context(), c); len(out.Errors) != 0 {
			t.Fatal(out)
		}
	}
	if info, err := os.Stat("real/out"); err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatal(info, err)
	}
}
