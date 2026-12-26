package unrar

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	file := put(t, filepath.Join(t.TempDir(), "x.rar"), whole)
	for path := range Provider.Handlers {
		for _, dry := range []string{"false", "true"} {
			fails(t, provider.Call{Path: path, Args: []string{file, file, file}, Flags: flags{"dry-run": dry}, JSON: true, Printer: printer(t)}, contract.PrereqMissing, contract.ExitHuman)
		}
	}
}

// The password goes to stdin, never to the arguments.
func TestPassword(t *testing.T) {
	dir := t.TempDir()
	archive, secret := put(t, filepath.Join(dir, "x.rar"), whole), put(t, filepath.Join(dir, "pw"), "open sesame\r\nmore\n")
	seen := filepath.Join(dir, "seen")
	tool(t, `[ "$1" != t ] || { read -r word; echo "$* / $word" > "`+seen+`"; exit 0; }`)
	done(t, call(t, "test", flags{"password-file": secret}, archive))
	args, word, _ := strings.Cut(read(t, seen), " / ")
	if word != "open sesame\n" || strings.Contains(args, "sesame") || !strings.Contains(args, " -p ") {
		t.Errorf("args %q, stdin %q", args, word)
	}
}

func TestHumanText(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	archive := put(t, filepath.Join(dir, "x.rar"), whole)
	for path, want := range map[string]string{"list": "3 entries, 13 B.", "test": "is intact: 2 files, 13 B.", "extract": "Extracted 2 files into"} {
		var out bytes.Buffer
		c := call(t, path, nil, archive, filepath.Join(dir, "o"))
		c.JSON, c.Stdout = false, &out
		done(t, c)
		if !strings.Contains(out.String(), want) {
			t.Errorf("%s: %q", path, out.String())
		}
	}
}

func TestCancels(t *testing.T) {
	for sig, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		t.Run(sig.String(), func(t *testing.T) {
			dir := t.TempDir()
			archive, marker := put(t, filepath.Join(dir, "x.rar"), whole), filepath.Join(t.TempDir(), "started")
			tool(t, `if [ "$1" = x ]; then : > "`+marker+`"; exec /bin/sleep 60; fi`)
			c := call(t, "extract", nil, archive, filepath.Join(dir, "new"))
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers[c.Path](ctx, c)
			})
		})
	}
}
