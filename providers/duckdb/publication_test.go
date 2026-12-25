package duckdb

import (
	"context"
	"encoding/json"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/duckdb/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestCompetingWriter lets another program take or use the output.
func TestCompetingWriter(t *testing.T) {
	dir := folder(t)
	tool(t, `[ -e x ] || echo other > x`)
	if v, _ := run(t, find(t, "dump").call(t, dir)); v != refusal(contract.ConfirmationRequired) {
		t.Errorf("%+v", v)
	}
	if raw, _ := os.ReadFile("x"); string(raw) != "other\n" {
		t.Errorf("the other writer lost its file: %q", raw)
	}
	call := find(t, "dump").call(t, dir)
	call.Flags["force"] = "true"
	tool(t, `echo other > new; /bin/mv new x`)
	if v, _ := run(t, call); v != broken(client.CodeOutputConflict) {
		t.Errorf("%+v", v)
	}
	tool(t, "")
	if err := os.WriteFile("x.wal", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	refuses(t, call, refusal(client.CodeOutputInUse), dir)
}

func TestReadOnlyDatabase(t *testing.T) {
	tool(t, "")
	for _, path := range []string{"execute", "import"} {
		dir := folder(t)
		call := find(t, path).call(t, dir)
		call.Args[0] = dir + "/a.db"
		if err := os.Chmod("a.db", 0o400); err != nil {
			t.Fatal(err)
		}
		refuses(t, call, refusal(client.CodePermissionDenied), dir)
	}
}

func TestCancel(t *testing.T) {
	for sig, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		for _, path := range []string{"execute", "dump"} {
			dir, marker := folder(t), filepath.Join(t.TempDir(), "started")
			tool(t, `: > '`+marker+`'; exec /bin/sleep 60`)
			call := find(t, path).call(t, dir)
			c := providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{dir}}
			providertest.Cancels(t, registry(t), c, func(ctx context.Context) contract.Outcome { return Provider.Handlers[call.Path](ctx, call) })
		}
	}
}

// TestCancelledReload stops the check of a dump. The answer names the database, not the private script.
func TestCancelledReload(t *testing.T) {
	dir := folder(t)
	tool(t, `case "$all" in *' -f '*) kill -TERM $PPID; exec /bin/sleep 60;; esac`)
	ctx, stop := signal.NotifyContext(t.Context(), syscall.SIGTERM)
	defer stop()
	call := find(t, "dump").call(t, dir)
	raw, err := json.Marshal(Provider.Handlers[call.Path](ctx, call))
	if err != nil || !strings.Contains(string(raw), dir+"/a.db") || strings.Contains(string(raw), "result/x") {
		t.Errorf("%s %v", raw, err)
	}
}
