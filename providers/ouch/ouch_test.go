package ouch

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/ouch/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestSilentDamage covers a tool that exits 0 with a wrong result. Nothing is published then.
func TestSilentDamage(t *testing.T) {
	useFake(t, "")
	inFolder(t, map[string]string{"d/a.txt": "a", "d/b.txt": "b", "kept.tar": "kept"})
	done(t, "compress good.tar d", nil)
	useFake(t, "skip")
	refuses(t, "decompress out good.tar", nil, client.CodeUnsafeArchive, contract.ExitUsage)
	refuses(t, "decompress out good.tar", map[string]string{"dry-run": "true"}, client.CodeUnsafeArchive, contract.ExitUsage)
	useFake(t, "alter")
	refuses(t, "compress out.tar d", nil, contract.Runtime, contract.ExitRuntime)
	refuses(t, "compress kept.tar d", map[string]string{"force": "true"}, contract.Runtime, contract.ExitRuntime)
	useFake(t, "fail-compress:Something new")
	refuses(t, "compress out.tar d", nil, contract.Runtime, contract.ExitRuntime)
	if _, err := os.Lstat("out"); err == nil || read(t, "kept.tar") != "kept" {
		t.Fatal("a failed run changed the folder")
	}
}

func TestConflictCode(t *testing.T) {
	out := mapError(newCall(t, "compress", nil), &client.CodeError{Code: client.CodeOutputConflict, Text: "output_conflict", Path: "a"})
	if got := registry(t).Decide(out); got != (contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}) {
		t.Fatalf("got %+v", got)
	}
}

func TestCancellation(t *testing.T) {
	for signal, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		for _, line := range []string{"compress out.tar a.txt", "decompress out a.zip"} {
			marker := filepath.Join(t.TempDir(), "marker")
			useFake(t, "hang:"+marker)
			dir := inFolder(t, map[string]string{"a.txt": "a", "a.zip": "text"})
			call := newCall(t, line, nil)
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}},
				func(ctx context.Context) contract.Outcome { return Provider.Handlers[call.Path](ctx, call) })
			noStage(t)
		}
	}
}

func TestCallerEnvironmentStaysOut(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "environment")
	useFake(t, "environment:"+marker)
	inFolder(t, map[string]string{"a.zip": "text", "pass": "from the file\n"})
	for _, name := range []string{"OUCH_PASSWORD", "ACCESSIBLE", "OUCH_MAX_DECOMPRESSED_BYTES"} {
		t.Setenv(name, "caller")
	}
	run(t, "list a.zip", map[string]string{"password-file": "pass", "max-bytes": "77"})
	text := read(t, marker)
	if strings.Contains(text, "=caller") || !strings.Contains(text, "OUCH_PASSWORD=from the file\n") && !strings.HasSuffix(text, "OUCH_PASSWORD=from the file") ||
		!strings.Contains(text, "OUCH_MAX_DECOMPRESSED_BYTES=77") {
		t.Fatalf("environment: %s", text)
	}
}

func TestPrintedText(t *testing.T) {
	useFake(t, "")
	inFolder(t, map[string]string{"d/a.txt": "a"})
	for _, tc := range []struct {
		line, want string
		flags      map[string]string
	}{
		{"compress plan.tar d", "Planned \"plan.tar\" (tar) with 1 file.\n", map[string]string{"dry-run": "true"}},
		{"compress d.tar d", "Packed 1 file into \"d.tar\"", nil},
		{"decompress out d.tar", "Checked 1 file for \"out\"", map[string]string{"dry-run": "true"}},
		{"decompress out d.tar", "Unpacked 1 file into \"out\"", nil},
		{"list d.tar", "d/\nd/a.txt\n2 members.\n", nil},
	} {
		var stdout bytes.Buffer
		call := newCall(t, tc.line, maps.Clone(tc.flags))
		call.JSON, call.Stdout = false, &stdout
		if out := Provider.Handlers[call.Path](t.Context(), call); len(out.Errors) != 0 || !strings.HasPrefix(stdout.String(), tc.want) {
			t.Errorf("%s: %+v %q", tc.line, out.Errors, stdout.String())
		}
	}
}
