package glances

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/glances/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const table = "timestamp,cpu.total,cpu.user\n2026-01-01 00:00:00,3,1\n2026-01-01 00:00:02,4,2\n2026-01-01 00:00:09,5,3"

// TestFailedExportSavesNothing runs exports that glances ends with exit 0.
func TestFailedExportSavesNothing(t *testing.T) {
	const head = "timestamp,cpu.total\n"
	for _, tc := range []struct {
		name, path, script string
		want               contract.Code
	}{
		{"empty CSV", "export-csv", `: > "$file"`, client.CodeNoData},
		{"empty JSON", "export-json", saves("{}"), client.CodeNoData},
		{"no file", "export-csv", "", contract.Runtime},
		{"failure", "export-csv", saves(head+"2026-01-01 00:00:00,1") + "exit 2", contract.Runtime},
		{"cut CSV", "export-csv", `printf 'timestamp,cpu.total\n2026-01-01 00:00:00,1' > "$file"`, contract.Runtime},
		{"short CSV row", "export-csv", saves(head + "2026-01-01 00:00:00"), contract.Runtime},
		{"header only", "export-csv", saves("timestamp,cpu.total"), contract.Runtime},
		{"bad time", "export-csv", saves(head + "soon,1"), contract.Runtime},
		{"plugin that nobody asked for", "export-csv", saves("timestamp,mem.total\n2026-01-01 00:00:00,1"), contract.Runtime},
		{"cut JSON", "export-json", saves(`{"cpu": {"total": 1`), contract.Runtime},
		{"trailing JSON", "export-json", saves(`{"cpu": {"total": 1}} x`), contract.Runtime},
		{"second file", "export-csv", saves(head+"2026-01-01 00:00:00,1") + `: > "${file%.csv}-001.csv"`, client.CodeColumnsChanged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.script)
			t.Setenv("TMPDIR", t.TempDir())
			dir := t.TempDir()
			call := newCall(t, tc.path, []string{filepath.Join(dir, "out")}, "plugin", "cpu")
			call.JSON = true
			if got := registry(t).Decide(Provider.Handlers[call.Path](t.Context(), call)); got != verdict(tc.want, contract.ExitRuntime) {
				t.Fatalf("got %+v", got)
			}
			for _, folder := range []string{dir, os.Getenv("TMPDIR")} {
				if entries, err := os.ReadDir(folder); err != nil || len(entries) != 0 {
					t.Fatalf("%s holds %v, %v", folder, entries, err)
				}
			}
		})
	}
}

func TestExportSavesTheFile(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	fake(t, saves(table))
	out := filepath.Join(t.TempDir(), "out.csv")
	planned, text := run(t, newCall(t, "export-csv", []string{out}, "plugin", "cpu", "plugin", "raid", "dry-run", "true"))
	if _, err := os.Lstat(out); err == nil || planned["dry_run"] != true || planned["overwrite"] != false || !strings.Contains(text, "Planned export") {
		t.Fatalf("got %+v, %q", planned, text)
	}
	got, text := run(t, newCall(t, "export-csv", []string{out}, "plugin", "cpu", "plugin", "raid"))
	holds(t, out, table+"\n")
	if info, err := os.Stat(out); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v", info, err)
	}
	if got["row_count"] != 3 || got["column_count"] != 3 || got["uneven_rows"] != 1 || got["without_data_count"] != 1 || !strings.Contains(text, "off the interval: 1") {
		t.Fatalf("got %+v, %q", got, text)
	}
	if got["complete"] != true {
		t.Fatalf("got %+v", got)
	}
	// Six cycles must give four rows at least, and this table has three.
	got, text = run(t, newCall(t, "export-csv", []string{out}, "plugin", "cpu", "cycles", "6", "force", "true"))
	if got["complete"] != false || !strings.Contains(text, "Some cycles gave no row") {
		t.Fatalf("got %+v, %q", got, text)
	}
	fake(t, saves(`{"cpu":{"total":1}}`))
	got, _ = run(t, newCall(t, "export-json", []string{out}, "plugin", "cpu", "force", "true"))
	holds(t, out, `{"cpu":{"total":1}}`+"\n")
	if got["bytes_written"] != int64(20) {
		t.Fatalf("got %+v", got)
	}
}

// TestProcessExport covers the plugin that glances adds to a list of processes.
func TestProcessExport(t *testing.T) {
	for _, name := range []string{"processlist", "programlist"} {
		fake(t, saves(`{"processcount":{"total":1},"`+name+`":{"1.pid":1}}`))
		out := filepath.Join(t.TempDir(), "out.json")
		for _, dry := range []string{"true", "false"} {
			got, _ := run(t, newCall(t, "export-json", []string{out}, "plugin", name, "dry-run", dry))
			if !slices.Equal(got["plugins"].([]string), []string{name, "processcount"}) {
				t.Fatalf("got %+v", got)
			}
		}
	}
}

// TestCompetingWriter changes the output while glances runs.
func TestCompetingWriter(t *testing.T) {
	for _, tc := range []struct {
		name, before string
		want         contract.Verdict
	}{
		{"new file", "", verdict(contract.ConfirmationRequired, contract.ExitUsage)},
		{"replaced file", "kept", verdict(client.CodeOutputConflict, contract.ExitRuntime)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out.csv")
			force := "false"
			if tc.before != "" {
				write(t, out, tc.before)
				force = "true"
			}
			fake(t, saves(table)+`/bin/rm -f "`+out+`"; printf other > "`+out+`"`)
			call := newCall(t, "export-csv", []string{out}, "plugin", "cpu", "force", force)
			call.JSON = true
			if got := registry(t).Decide(Provider.Handlers[call.Path](t.Context(), call)); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			holds(t, out, "other")
		})
	}
}

func TestCancelledExportSavesNothing(t *testing.T) {
	for _, stop := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, verdict(contract.Interrupted, contract.ExitInterrupted)},
		{syscall.SIGTERM, verdict(contract.Terminated, contract.ExitTerminated)},
	} {
		dir, marker := t.TempDir(), filepath.Join(t.TempDir(), "marker")
		fake(t, saves(table)+`: > "`+marker+`"; exec /bin/sleep 60`)
		call := newCall(t, "export-csv", []string{filepath.Join(dir, "out.csv")}, "plugin", "cpu")
		call.JSON = true
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: stop.signal, Want: stop.want, Paths: []string{dir}},
			func(ctx context.Context) contract.Outcome { return Provider.Handlers[call.Path](ctx, call) })
	}
}
