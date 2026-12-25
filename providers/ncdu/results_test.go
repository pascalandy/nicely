package ncdu

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/ncdu/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func run(t *testing.T, call provider.Call) (fields, string) {
	t.Helper()
	var stdout bytes.Buffer
	call.Printer, call.Stdout = testPrinter(t), &stdout
	out := Provider.Handlers[call.Path](t.Context(), call)
	if len(out.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", out.Errors)
	}
	return out.Data.(fields), stdout.String()
}

func TestExportSavesTheScan(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	fake(t, reads(prints(plain)))
	dir := t.TempDir()
	out := filepath.Join(dir, "out.json")
	call := provider.Call{Path: "ncdu export", Args: []string{dir, out}, Flags: map[string]string{"dry-run": "true"}}
	got, text := run(t, call)
	if entries, _ := os.ReadDir(dir); len(entries) != 0 || got["dry_run"] != true || got["overwrite"] != false || !strings.Contains(text, "Planned export") {
		t.Fatalf("got %+v, %q, %v", got, text, entries)
	}
	call.Flags = nil
	got, text = run(t, call)
	onlyFile(t, out, plain+"\n")
	info, err := os.Stat(out)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v", info.Mode(), err)
	}
	if got["root"] != "/x" || got["files"] != int64(1) || got["disk_bytes"] != int64(4096) || got["file_bytes"] != int64(5) || got["excluded"] != int64(1) || got["complete"] != true || got["bytes_written"] != info.Size() {
		t.Fatalf("got %+v", got)
	}
	for _, want := range []string{"Saved the usage", "files: 1, folders: 1", "Left out by a pattern: 1"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in %q", want, text)
		}
	}
}

func TestIncompleteScanIsReported(t *testing.T) {
	fake(t, reads(prints(`[1,2,{},[{"name":"/x"},[{"name":"closed","read_error":true}],{"name":"m","excluded":"otherfs"},{"name":"caf`+"\xe9"+`"}]]`)))
	dir := t.TempDir()
	got, text := run(t, provider.Call{Path: "ncdu export", Args: []string{dir, filepath.Join(dir, "out")}})
	if got["complete"] != false || got["read_errors"] != int64(1) || got["other_filesystems"] != int64(1) || got["non_utf8"] != int64(1) {
		t.Fatalf("got %+v", got)
	}
	for _, want := range []string{"The export is incomplete", "other filesystems, not scanned: 1", "not UTF-8: 1"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in %q", want, text)
		}
	}
}

func TestConvertReportsDroppedDetails(t *testing.T) {
	// Without --extended, this ncdu drops the owner, as the real one does.
	fake(t, `case "$*" in *--extended*) `+strings.TrimSuffix(reads(""), "\n")+";; esac\n"+prints(plain))
	dir := t.TempDir()
	source, out := write(t, filepath.Join(dir, "in.json"), extended), filepath.Join(dir, "out.json")
	call := provider.Call{Path: "ncdu convert", Args: []string{source, out}, Flags: map[string]string{"dry-run": "true"}}
	got, text := run(t, call)
	if _, err := os.Stat(out); err == nil || got["details_dropped"] != true || got["files"] != int64(1) || !strings.Contains(text, "--extended") {
		t.Fatalf("got %+v, %q", got, text)
	}
	call.Flags = nil
	if got, _ = run(t, call); got["details_dropped"] != true || got["extended"] != false {
		t.Fatalf("got %+v", got)
	}
	call.Flags = map[string]string{"extended": "true", "force": "true"}
	if got, _ = run(t, call); got["details_dropped"] != false || got["extended"] != true {
		t.Fatalf("got %+v", got)
	}
	saved, err := os.ReadFile(out)
	if err != nil || string(saved) != extended {
		t.Fatalf("saved %q, %v", saved, err)
	}
}

func TestConvertRefusesOtherTotals(t *testing.T) {
	fake(t, `case "$*" in *--extended*) `+strings.TrimSuffix(reads(""), "\n")+";; esac\n"+prints(`[1,2,{},[{"name":"/x"}]]`))
	source, out := write(t, filepath.Join(t.TempDir(), "in.json"), plain), write(t, filepath.Join(t.TempDir(), "out.json"), "kept")
	call := provider.Call{Path: "ncdu convert", Args: []string{source, out}, Flags: map[string]string{"force": "true"}, Printer: testPrinter(t), JSON: true}
	want := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	if got := registry(t).Decide(handleConvert(t.Context(), call)); got != want {
		t.Fatalf("got %+v", got)
	}
	onlyFile(t, out, "kept")
}

// TestCompetingWriter changes the output while the scan runs.
func TestCompetingWriter(t *testing.T) {
	for _, tc := range []struct {
		name, force, before string
		want                contract.Verdict
	}{
		{"new file", "false", "", own(contract.ConfirmationRequired)},
		{"replaced file", "true", "kept", contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			out := filepath.Join(dir, "out.json")
			if tc.before != "" {
				write(t, out, tc.before)
			}
			// The second call reads the staged copy, after the first check of the output.
			fake(t, `case "$*" in *" -f "*) /bin/rm -f "`+out+`"; printf other > "`+out+`" ;; esac`+"\n"+reads(prints(plain)))
			call := provider.Call{Path: "ncdu export", Args: []string{dir, out}, Flags: map[string]string{"force": tc.force}, Printer: testPrinter(t), JSON: true}
			if got := registry(t).Decide(handleExport(t.Context(), call)); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			onlyFile(t, out, "other")
		})
	}
}

// TestInputNeverBecomesAnOption reads the words that ncdu receives.
func TestInputNeverBecomesAnOption(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	fake(t, `printf '%s|' "$@" >> "`+seen+`"; echo >> "`+seen+`"`+"\n"+reads(prints(plain)))
	t.Chdir(t.TempDir())
	for _, dir := range []string{"-dir", "real/sub"} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	write(t, "-list", "a")
	run(t, provider.Call{
		Path: "ncdu export", Args: []string{"-dir", "-out"}, Lists: map[string][]string{"exclude": {"-x", "*.log"}},
		Flags: map[string]string{"exclude-from": "-list", "extended": "true", "compress": "true", "compress-level": "7"},
	})
	run(t, provider.Call{Path: "ncdu convert", Args: []string{"-out", "link/../beside.json"}})
	run(t, provider.Call{Path: "ncdu export", Args: []string{"link/..", "new"}, Flags: map[string]string{"compress": "true"}})
	got, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"--ignore-config|-0|-o|-|--extended|--compress|--compress-level=7|--one-file-system|--exclude=-x|--exclude=*.log|--exclude-from=./-list|--|-dir|\n",
		"--ignore-config|-0|-o|-|-f|./-out|\n",
		"--ignore-config|-0|-o|-|--compress|--compress-level=4|--one-file-system|--|link/..|\n",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	// The parent of link/.. is real, not the current folder.
	if _, err := os.Stat("real/beside.json"); err != nil {
		t.Error(err)
	}
}

func TestCancellation(t *testing.T) {
	dir := t.TempDir()
	kept := write(t, filepath.Join(dir, "kept.json"), "kept")
	marker := filepath.Join(t.TempDir(), "started")
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		// The scan and the reading of the staged copy can both be interrupted.
		for stage, scan := range map[string]string{"scan": "", "stage": `case "$*" in *" -f "*) ;; *) ` + prints(plain) + "exit 0;; esac\n"} {
			t.Run(tc.signal.String()+" "+stage, func(t *testing.T) {
				_ = os.Remove(marker)
				fake(t, scan+`: > "`+marker+`"
exec /bin/sleep 10
`)
				providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{kept}}, func(ctx context.Context) contract.Outcome {
					return handleExport(ctx, provider.Call{Path: "ncdu export", Args: []string{dir, kept}, Flags: map[string]string{"force": "true"}, JSON: true, Printer: testPrinter(t)})
				})
				onlyFile(t, kept, "kept")
			})
		}
	}
}
