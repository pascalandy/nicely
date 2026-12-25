package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/sqlite/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestCompetingWriter lets another program take or use the output.
func TestCompetingWriter(t *testing.T) {
	dir := folder(t)
	tool(t, `[ -e x ] || echo other > x`)
	if v, _ := run(t, find(t, "backup").call(t, dir)); v != refusal(contract.ConfirmationRequired) {
		t.Errorf("%+v", v)
	}
	if raw, _ := os.ReadFile("x"); string(raw) != "other\n" {
		t.Errorf("the other writer lost its file: %q", raw)
	}
	call := find(t, "backup").call(t, dir)
	call.Flags["force"] = "true"
	tool(t, `echo other > new; /bin/mv new x`)
	if v, _ := run(t, call); v != broken(client.CodeOutputConflict) {
		t.Errorf("%+v", v)
	}
	tool(t, "")
	if err := os.WriteFile("x-wal", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	refuses(t, call, broken(client.CodeOutputConflict), dir)
}

func TestReadOnlyDatabase(t *testing.T) {
	dir := folder(t)
	call := find(t, "execute").call(t, dir)
	tool(t, `case "$all" in *-readonly*) ;; *" $PWD/a.db "*) echo 'Error in 9th command line argument: attempt to write a readonly database' >&2; exit 1;; esac`)
	if v, _ := run(t, call); v != refusal(client.CodePermissionDenied) {
		t.Errorf("%+v", v)
	}
}

func TestCancel(t *testing.T) {
	for signal, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		for _, path := range []string{"execute", "backup"} {
			dir, marker := folder(t), filepath.Join(t.TempDir(), "started")
			tool(t, `: > '`+marker+`'; exec /bin/sleep 60`)
			call := find(t, path).call(t, dir)
			c := providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}}
			providertest.Cancels(t, registry(t), c, func(ctx context.Context) contract.Outcome { return Provider.Handlers[call.Path](ctx, call) })
		}
	}
}
