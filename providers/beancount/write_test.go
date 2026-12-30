package beancount

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/beancount/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusalsAndPathSafety(t *testing.T) {
	dir := t.TempDir()
	other := t.TempDir()
	in, out := dir+"/ledger.bean", dir+"/out.bean"
	file(t, in, "Assets:Cash -5 USD\n")
	otherSub := other + "/sub"
	if err := os.Mkdir(otherSub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(otherSub, dir+"/link"); err != nil {
		t.Fatal(err)
	}
	otherIn := other + "/in.bean"
	file(t, otherIn, "Assets:Cash -5 USD\n")
	fakeSet(t, map[string]string{
		"format":  "exit 1",
		"example": "exit 1",
		"check":   "exit 1",
		"doctor":  "exit 1",
	})
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	for _, c := range []provider.Call{
		call(t, "format", in, in),
		call(t, "format", in, dir+"/absent/../out.bean"),
		call(t, "format", dir+"/absent/../ledger.bean", out),
		call(t, "format", dir+"/link/../ledger.bean", out),
		call(t, "format", otherIn, dir+"/link/../in.bean"),
		call(t, "example", "1", "2020-12-31", "2020-01-01", out),
		call(t, "example", "nope", "2020-01-01", "2020-12-31", out),
		call(t, "example", "1", "2020-01-01", "2020-12-31", dir+"/absent/../out.bean"),
		call(t, "example", "1", "2020-01-01", "2020-12-31", dir+"/link/../missing/out.bean"),
	} {
		providertest.Refuses(t, Provider, c, usage, dir)
	}
	for _, c := range []provider.Call{
		call(t, "check", dir+"/absent/../ledger.bean"),
		call(t, "check", dir+"/link/../ledger.bean"),
		call(t, "directories", in, dir+"/absent/../link"),
	} {
		if got := registry(t).Decide(read(t.Context(), c)); got.Lead != usage.Lead || got.Exit != usage.Exit {
			t.Fatalf("%s: got %+v", c.Path, got)
		}
	}
}

func TestLeadingDashFilenames(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	file(t, "-ledger", "Assets:Cash -5 USD\n")
	if err := os.Mkdir("-dir", 0o700); err != nil {
		t.Fatal(err)
	}
	fakeSet(t, map[string]string{
		"format":  `[ "$1" = ./-ledger ] || exit 1; echo 'Assets:Cash    -5 USD'`,
		"example": `printf ';; THIS FILE HAS BEEN AUTO-GENERATED.\n;; Dates: 2020-01-01 - 2020-12-31\n2020-01-02 * "Lunch"\n* Cash\n'`,
		"check":   `[ "$3" = ./-ledger ] || exit 1; echo '{"errors":[]}'`,
		"doctor":  `[ "$2" = ./-ledger ] || exit 1; [ "$1" != directories ] || [ "$3" = ./-dir ] || exit 1; case "$1" in directories|missing-open) exit 0;; esac`,
	})
	for _, c := range []provider.Call{
		call(t, "format", "-ledger", "-fmt"),
		call(t, "example", "1", "2020-01-01", "2020-12-31", "-ex"),
	} {
		dry := c
		dry.Flags = map[string]string{"dry-run": "true"}
		if got := registry(t).Decide(write(t.Context(), dry)); got.Exit != 0 {
			t.Fatalf("%s dry: %+v", c.Path, got)
		}
		if got := registry(t).Decide(write(t.Context(), c)); got.Exit != 0 {
			t.Fatalf("%s run: %+v", c.Path, got)
		}
	}
	for _, c := range []provider.Call{
		call(t, "check", "-ledger"),
		call(t, "missing-open", "-ledger"),
		call(t, "directories", "-ledger", "-dir"),
	} {
		if got := registry(t).Decide(read(t.Context(), c)); got.Exit != 0 {
			t.Fatalf("%s: %+v", c.Path, got)
		}
	}
}

func TestPublicationSafety(t *testing.T) {
	t.Run("umask-077-and-replace-mode", func(t *testing.T) {
		old := syscall.Umask(0o077)
		t.Cleanup(func() { syscall.Umask(old) })
		dir := t.TempDir()
		in, fmtOut, exOut := filepath.Join(dir, "in.bean"), filepath.Join(dir, "fmt.bean"), filepath.Join(dir, "ex.bean")
		if err := os.WriteFile(in, []byte("Assets:Cash -5 USD\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(in, 0o644); err != nil {
			t.Fatal(err)
		}
		fakeSet(t, map[string]string{
			"format":  `echo 'Assets:Cash -5 USD'`,
			"example": `printf ';; THIS FILE HAS BEEN AUTO-GENERATED.\n;; Dates: 2020-01-01 - 2020-12-31\n2020-01-02 * "Lunch"\n* Cash\n'`,
		})
		for _, pair := range []struct {
			c    provider.Call
			path string
		}{
			{call(t, "format", in, fmtOut), fmtOut},
			{call(t, "example", "1", "2020-01-01", "2020-12-31", exOut), exOut},
		} {
			if got := registry(t).Decide(write(t.Context(), pair.c)); got.Exit != 0 {
				t.Fatalf("%s: %+v", pair.c.Path, got)
			}
			info, err := os.Stat(pair.path)
			if err != nil || info.Mode().Perm()&0o077 != 0 {
				t.Fatalf("%s mode=%o err=%v", pair.path, info.Mode().Perm(), err)
			}
		}
		if err := os.Chmod(fmtOut, 0o640); err != nil {
			t.Fatal(err)
		}
		rep := call(t, "format", in, fmtOut)
		rep.Flags = map[string]string{"force": "true"}
		if got := registry(t).Decide(write(t.Context(), rep)); got.Exit != 0 {
			t.Fatalf("replace: %+v", got)
		}
		info, err := os.Stat(fmtOut)
		if err != nil || info.Mode().Perm() != 0o640 {
			t.Fatalf("replace mode=%o err=%v, want 0640", info.Mode().Perm(), err)
		}
	})

	t.Run("occupied-and-competing-writers", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)
		file(t, "input", "original\n")
		file(t, "existing", "keep\n")
		fakeSet(t, map[string]string{
			"format":  "echo original",
			"example": `printf ';; THIS FILE HAS BEEN AUTO-GENERATED.\n;; Dates: 2020-01-01 - 2020-12-31\n2020-01-02 * "Lunch"\n* Cash\n'`,
		})
		for _, c := range []provider.Call{
			call(t, "format", "input", "existing"),
			call(t, "example", "1", "2020-01-01", "2020-12-31", "existing"),
		} {
			c.JSON = true
			if got := registry(t).Decide(write(t.Context(), c)); got.Lead != contract.ConfirmationRequired || got.Exit != contract.ExitUsage {
				t.Fatalf("occupied %s: %+v", c.Path, got)
			}
		}
		fakeSet(t, map[string]string{
			"format":  "echo competing > raced-fmt\necho original",
			"example": "echo competing > raced-ex\n" + `printf ';; THIS FILE HAS BEEN AUTO-GENERATED.\n;; Dates: 2020-01-01 - 2020-12-31\n2020-01-02 * "Lunch"\n* Cash\n'`,
		})
		for _, tc := range []struct {
			c    provider.Call
			dest string
		}{
			{call(t, "format", "input", "raced-fmt"), "raced-fmt"},
			{call(t, "example", "1", "2020-01-01", "2020-12-31", "raced-ex"), "raced-ex"},
		} {
			got := registry(t).Decide(write(t.Context(), tc.c))
			data, err := os.ReadFile(tc.dest)
			if got.Lead != contract.ConfirmationRequired || got.Exit != contract.ExitUsage || err != nil || string(data) != "competing\n" {
				t.Fatalf("competing create %s: got=%+v err=%v data=%q", tc.c.Path, got, err, string(data))
			}
		}
		file(t, "target-fmt", "before\n")
		file(t, "target-ex", "before\n")
		fakeSet(t, map[string]string{
			"format":  "echo mutated-during-run > target-fmt\necho original",
			"example": "echo mutated-during-run > target-ex\n" + `printf ';; THIS FILE HAS BEEN AUTO-GENERATED.\n;; Dates: 2020-01-01 - 2020-12-31\n2020-01-02 * "Lunch"\n* Cash\n'`,
		})
		for _, tc := range []struct {
			c    provider.Call
			dest string
		}{
			{call(t, "format", "input", "target-fmt"), "target-fmt"},
			{call(t, "example", "1", "2020-01-01", "2020-12-31", "target-ex"), "target-ex"},
		} {
			tc.c.Flags = map[string]string{"force": "true"}
			got := registry(t).Decide(write(t.Context(), tc.c))
			data, err := os.ReadFile(tc.dest)
			if got.Lead != client.CodeOutputConflict || got.Exit != contract.ExitRuntime || err != nil || string(data) != "mutated-during-run\n" {
				t.Fatalf("competing replace %s: got=%+v err=%v data=%q", tc.c.Path, got, err, string(data))
			}
		}
	})
}

func TestCancellation(t *testing.T) {
	for sig, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		marker := t.TempDir() + "/started"
		fake(t, "format", "touch_marker='"+marker+"'\n: > \"$touch_marker\"\nexec /bin/sleep 30")
		dir := t.TempDir()
		file(t, dir+"/in", "ledger")
		c := call(t, "format", dir+"/in", dir+"/out")
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return write(ctx, c) })
	}
}

func TestExampleLongLineAndFormatNoNewline(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "long.bean")
	payload := filepath.Join(dir, "payload.bean")
	longComment := ";; " + strings.Repeat("a", 70*1024) + "\n"
	content := ";; THIS FILE HAS BEEN AUTO-GENERATED.\n;; Dates: 2020-01-01 - 2020-12-31\n" + longComment + "2020-01-02 * \"Lunch\"\n* Cash\n"
	file(t, payload, content)
	fake(t, "example", `/bin/cat '`+payload+`'`)
	if got := registry(t).Decide(write(t.Context(), call(t, "example", "1", "2020-01-01", "2020-12-31", out))); got.Exit != 0 {
		t.Fatalf("long example line rejected: %+v", got)
	}
	data, err := os.ReadFile(out)
	if err != nil || string(data) != content {
		t.Fatalf("unexpected written bytes: err=%v len=%d", err, len(data))
	}
	file(t, dir+"/in", "Assets:Cash -5 USD")
	fake(t, "format", "echo 'Assets:Cash    -5 USD'")
	if got := registry(t).Decide(write(t.Context(), call(t, "format", dir+"/in", dir+"/fmt"))); got.Exit != 0 {
		t.Fatal(got)
	}
}
