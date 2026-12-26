package age

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestCancellation(t *testing.T) {
	for signal, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		for _, line := range []string{"encrypt in out --identity k", "decrypt in out --identity k", "passphrase encrypt in out --passphrase-file k"} {
			marker := filepath.Join(t.TempDir(), "marker")
			useFake(t, "hang:"+marker)
			dir := inFolder(t, map[string]string{"in": "a", "k": "key"})
			call := newCall(t, line)
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}},
				func(ctx context.Context) contract.Outcome { return Provider.Handlers[call.Path](ctx, call) })
			noStage(t)
		}
	}
}

func TestEnvironment(t *testing.T) {
	inFolder(t, map[string]string{"in": "a", "k": "key", "p": " two words \r\n"})
	for _, name := range []string{"AGE_PASSPHRASE", "AGE_PASSPHRASE_FD", "AGE_PASSPHRASE_WORK_FACTOR", "AGE_PASSPHRASE_MAX_WORK_FACTOR", "AGE_PQC_WARNINGS", "AGEDEBUG"} {
		t.Setenv(name, "caller")
	}
	t.Setenv("AGE_PQC_REQUIRED", "YES")
	t.Setenv("AGENT_TOOLSDIRECTORY", "/x") // GitHub sets it, and it is no variable of age.
	marker := filepath.Join(t.TempDir(), "environment")
	useFake(t, "environment:"+marker)
	write(t, map[string]string{"sealed": "age-encryption.org/v1\n-> scrypt s 3\nb\n--- m\n" + fakeNonce + "text0123456789ABCDEF"})
	for line, want := range map[string][]string{
		"encrypt in a --identity k":                                            nil,
		"passphrase encrypt in b --passphrase-file p":                          {"AGE_PASSPHRASE= two words ", "AGE_PASSPHRASE_WORK_FACTOR=18"},
		"passphrase encrypt in c --passphrase-file p --work-factor 3 --armor":  {"AGE_PASSPHRASE= two words ", "AGE_PASSPHRASE_WORK_FACTOR=3"},
		"passphrase decrypt sealed d --passphrase-file p --max-work-factor 25": {"AGE_PASSPHRASE= two words ", "AGE_PASSPHRASE_MAX_WORK_FACTOR=25"},
	} {
		done(t, line, nil)
		text := "\n" + read(t, marker)
		for _, entry := range append(want, "AGE_PQC_REQUIRED=YES") {
			if !strings.Contains(text, "\n"+entry+"\n") {
				t.Errorf("%s: no %q", line, entry)
			}
		}
		if strings.Contains(text, "=caller\n") || strings.Count(text, "\nAGE_")+strings.Count(text, "\nAGEDEBUG") != len(want)+1 {
			t.Errorf("%s: a variable of the caller reaches age", line)
		}
	}
}

func TestPrintedText(t *testing.T) {
	inFolder(t, map[string]string{"in": "hello\n", "k": "key", "p": "a\n"})
	for _, tc := range []struct{ line, behavior, want string }{
		{"encrypt in a --identity k --dry-run", "", "The keys work. The run would encrypt \"in\" into \"a\".\n"},
		{"encrypt in a --identity k", "skips", "Encrypted \"in\" into \"a\" (97 B).\nage skipped 1 key that it does not support. Its owner cannot open the file.\n"},
		{"decrypt a b --identity k --dry-run", "", "The key opens \"a\". The run would write \"b\" (6 B).\n"},
		{"decrypt a b --identity k", "", "Decrypted \"a\" into \"b\" (6 B).\n"},
		{"passphrase encrypt in c --passphrase-file p --dry-run", "", "The keys work. The run would encrypt \"in\" into \"c\".\n"},
	} {
		useFake(t, tc.behavior)
		var stdout bytes.Buffer
		call := newCall(t, tc.line)
		call.JSON, call.Stdout = false, &stdout
		if out := Provider.Handlers[call.Path](t.Context(), call); len(out.Errors) != 0 || stdout.String() != tc.want {
			t.Errorf("%s: %+v %q", tc.line, out.Errors, stdout.String())
		}
	}
}

func TestMissingPrograms(t *testing.T) {
	inFolder(t, map[string]string{"in": "a", "k": "key"})
	useFake(t, "")
	only := t.TempDir()
	self, _ := os.Executable()
	if err := os.Symlink(self, filepath.Join(only, "age")); err != nil {
		t.Fatal(err)
	}
	lines := []string{"encrypt in out --identity k", "decrypt in out --identity k", "passphrase encrypt in out --passphrase-file k", "passphrase decrypt in out --passphrase-file k"}
	for path, missing := range map[string][]string{t.TempDir(): lines, only: lines[2:]} {
		t.Setenv("PATH", path)
		for _, line := range missing {
			for _, mode := range []string{"", " --dry-run"} {
				refuses(t, line+mode, contract.PrereqMissing, contract.ExitHuman)
			}
		}
	}
	absent(t, "out")
}

func TestEachCodeHasItsText(t *testing.T) {
	p := printer(t)
	for _, name := range slices.Sorted(maps.Keys(messages)) {
		for _, id := range []string{"age.error." + name, "age.hint." + name} {
			if text := p.T(id, map[string]any{"Path": "x"}); text == "" || text == id {
				t.Errorf("no text for %s", id)
			}
		}
	}
}
