package testdisk

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/testdisk/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestLogAnswers(t *testing.T) {
	fake(t, table+logs)
	dir := t.TempDir()
	disk := image(t, dir)
	output := filepath.Join(dir, "new.log")
	var text bytes.Buffer
	run := func(flags map[string]string) fields {
		t.Helper()
		text.Reset()
		out := handleLog(t.Context(), provider.Call{Path: "testdisk log", Args: []string{disk, output}, Flags: flags, Stdout: &text, Printer: printer(t)})
		data, ok := out.Data.(fields)
		if !ok || len(out.Errors) > 0 {
			t.Fatalf("got %+v", out)
		}
		return data
	}
	if data := run(map[string]string{"dry-run": "true"}); data["overwrite"] != false || !strings.Contains(text.String(), "Planned log") {
		t.Fatalf("dry run %+v, %q", data, text.String())
	}
	if _, err := os.Lstat(output); err == nil {
		t.Fatal("the dry run wrote the log")
	}
	old := syscall.Umask(0o077)
	data := run(nil)
	syscall.Umask(old)
	info, err := os.Stat(output)
	if err != nil || info.Mode().Perm() != 0o600 || data["bytes_written"] != info.Size() {
		t.Fatalf("saved %v, %v, %+v", info, err, data)
	}
	if data["table_type"] != "Intel" || data["table_detected"] != true || !strings.Contains(text.String(), "Partition table: Intel") {
		t.Fatalf("got %+v, %q", data, text.String())
	}
	write(t, output, []byte("old"))
	if data := run(map[string]string{"dry-run": "true", "force": "true"}); data["overwrite"] != true {
		t.Fatalf("dry run %+v", data)
	}
	run(map[string]string{"force": "true"})
	if got, err := os.ReadFile(output); err != nil || !strings.HasPrefix(string(got), "Partition table type") {
		t.Fatalf("replaced with %q, %v", got, err)
	}
	if left, err := filepath.Glob(filepath.Join(dir, ".ncly-*")); err != nil || len(left) > 0 {
		t.Fatalf("left %v, %v", left, err)
	}
}

// TestFailuresPublishNothing covers each failure of testdisk, also those with exit 0.
func TestFailuresPublishNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		script string
		force  bool
		want   contract.Verdict
	}{
		"no log":               {table, false, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		"empty log":            {table + `: > "$2"`, false, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		"cut log":              {table + `echo 'Partition table' > "$2"`, false, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		"cut table":            {logs + `echo 'Sector size:512'`, false, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		"unknown failure":      {`echo boom; exit 1`, false, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		"late missing file":    {`echo 'Unable to open file or device a: No such file or directory'; exit 1`, false, contract.Verdict{Lead: client.CodeFileNotFound, Exit: contract.ExitUsage}},
		"late permission":      {`echo 'Unable to open file or device a: Permission denied'; exit 1`, false, contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage}},
		"other writer":         {table + logs + `echo theirs > "$OUTPUT"`, false, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}},
		"other writer, forced": {table + logs + `echo theirs > "$OUTPUT"`, true, contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}},
	} {
		t.Run(name, func(t *testing.T) {
			fake(t, tc.script)
			dir := t.TempDir()
			disk := image(t, dir)
			output := filepath.Join(dir, "new.log")
			t.Setenv("OUTPUT", output)
			call := provider.Call{Path: "testdisk log", Args: []string{disk, output}, JSON: true, Printer: printer(t)}
			if tc.force {
				call.Flags = map[string]string{"force": "true"}
			}
			if got := registry(t).Decide(handleLog(t.Context(), call)); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			got, err := os.ReadFile(output)
			if strings.HasPrefix(name, "other writer") {
				if string(got) != "theirs\n" {
					t.Fatalf("the file of the other writer holds %q", got)
				}
			} else if err == nil {
				t.Fatalf("published %q", got)
			}
			if left, err := filepath.Glob(filepath.Join(dir, ".ncly-*")); err != nil || len(left) > 0 {
				t.Fatalf("left %v, %v", left, err)
			}
		})
	}
}

func TestSignalsStopTheLog(t *testing.T) {
	for name, tc := range map[string]struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		"interrupt": {syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		"terminate": {syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		t.Run(name, func(t *testing.T) {
			fake(t, `: > "$MARKER"; /bin/sleep 60`)
			dir := t.TempDir()
			disk := image(t, dir)
			marker := filepath.Join(t.TempDir(), "marker")
			t.Setenv("MARKER", marker)
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{disk}},
				func(ctx context.Context) contract.Outcome {
					return handleLog(ctx, provider.Call{Path: "testdisk log", Args: []string{disk, filepath.Join(dir, "new.log")}, JSON: true, Printer: printer(t)})
				})
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
				t.Fatalf("left %v, %v", entries, err)
			}
		})
	}
}
