package clamav

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/clamav/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	bad := write(t, filepath.Join(dir, "bad.txt"), "bad")
	kept := write(t, filepath.Join(dir, "kept"), "kept")
	rules := write(t, filepath.Join(dir, "rules.hsb"), "rules")
	blank := write(t, filepath.Join(dir, "blank.txt"), "\n\r\n")
	zero := write(t, filepath.Join(dir, "zero.txt"), "")
	empty := filepath.Join(dir, "empty")
	if err := os.Mkdir(empty, 0o700); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	out, absent := filepath.Join(dir, "out"), filepath.Join(dir, "absent")
	db := map[string]string{"database": rules}
	stops := func(message string) string { return "echo '" + message + "' >&2; total 0; exit 2" }
	const usage, human = contract.ExitUsage, contract.ExitHuman
	for _, tc := range []struct {
		name, path, body string
		flags            map[string]string
		args             []string
		code             contract.Code
		exit             contract.ExitCode
	}{
		{"missing", "clamav scan", "exit 9", nil, []string{bad, absent}, client.CodeFileNotFound, usage},
		{"missing parent", "clamav scan", "exit 9", nil, []string{dir + "/absent/../bad.txt"}, client.CodeFileNotFound, usage},
		{"fifo", "clamav scan", "exit 9", nil, []string{fifo}, contract.UsageInvalid, usage},
		{"no file", "clamav scan", "exit 9", nil, []string{empty}, client.CodeNoFiles, usage},
		{"blank list", "clamav scan-list", "exit 9", nil, []string{blank}, client.CodeNoFiles, usage},
		{"missing list", "clamav scan-list", "exit 9", nil, []string{absent}, client.CodeFileNotFound, usage},
		{"folder as list", "clamav scan-list", "exit 9", nil, []string{empty}, contract.UsageInvalid, usage},
		{"size limit of zero", "clamav scan", "exit 9", map[string]string{"max-bytes": "0"}, []string{bad}, contract.UsageInvalid, usage},
		{"size limit too high", "clamav scan", "exit 9", map[string]string{"max-bytes": "2147483648"}, []string{bad}, contract.UsageInvalid, usage},
		{"missing database", "clamav scan", "exit 9", map[string]string{"database": absent}, []string{bad}, client.CodeFileNotFound, usage},
		{"fifo database", "clamav scan", "exit 9", map[string]string{"database": fifo}, []string{bad}, contract.UsageInvalid, usage},
		{"not installed", "clamav scan", stops("LibClamAV Error: cli_loaddbdir: No supported database files found in /x"), nil, []string{bad}, client.CodeDatabaseMissing, human},
		{"no folder", "clamav scan", stops("ERROR: Can'\"'\"'t get file status"), nil, []string{bad}, client.CodeDatabaseMissing, human},
		{"installed without signatures", "clamav scan", "say OK; total 0", nil, []string{bad}, client.CodeDatabaseMissing, human},
		{"no certificates", "clamav scan", "echo 'ERROR: ClamAV CA certificates directory is missing: x' >&2; exit 2", nil, []string{bad}, client.CodeCertificatesMissing, human},
		{"invalid certificates", "clamav scan", "echo 'Invalid certs directory x' >&2; " + stops("ERROR: Broken or not a CVD file"), db, []string{bad}, client.CodeCertificatesMissing, human},
		{"malformed", "clamav scan", stops("ERROR: Malformed database"), db, []string{bad}, client.CodeInvalidDatabase, usage},
		{"broken cvd", "clamav scan", stops("ERROR: Broken or not a CVD file"), db, []string{bad}, client.CodeInvalidDatabase, usage},
		{"unsupported folder", "clamav scan", stops("No supported database files found in x"), db, []string{bad}, client.CodeInvalidDatabase, usage},
		{"unknown extension", "clamav scan", "echo 'cli_load: unknown extension - skipping x' >&2; say OK; total 0", db, []string{bad}, client.CodeInvalidDatabase, usage},
		{"partial yara", "clamav scan", "echo 'cli_loadyara: failed to parse or load 1 yara rules' >&2; say OK; total 1", db, []string{bad}, client.CodeInvalidDatabase, usage},
		{"no signature", "clamav scan", "say OK; total 0", db, []string{bad}, client.CodeInvalidDatabase, usage},
		{"unmatched", "clamav scan", stops("boom"), db, []string{bad}, contract.Runtime, contract.ExitRuntime},
		{"no summary", "clamav scan", "say OK", db, []string{bad}, contract.Runtime, contract.ExitRuntime},
		{"silent infection", "clamav scan", "say 'Test.Alpha FOUND'; total 1", db, []string{bad}, contract.Runtime, contract.ExitRuntime},
		{"empty input", "clamav inspect", "exit 9", nil, []string{zero}, contract.UsageInvalid, usage},
		{"folder", "clamav inspect", "exit 9", nil, []string{empty}, contract.UsageInvalid, usage},
		{"over the limit", "clamav inspect", "say 'Heuristics.Limits.Exceeded.MaxFileSize FOUND'; say 'Virus(es) detected ERROR'; total 1; exit 2", nil, []string{bad}, client.CodeScanLimit, usage},
		{"locked", "clamav inspect", "say 'Access denied'; total 1; exit 2", nil, []string{bad}, client.CodePermissionDenied, usage},
		{"no metadata", "clamav inspect", infected, nil, []string{bad}, contract.Runtime, contract.ExitRuntime},
		{"cut metadata", "clamav inspect", `/bin/mkdir "$temp/a"; echo '{"FileSize":3' > "$temp/a/metadata.json"; ` + infected, nil, []string{bad}, contract.Runtime, contract.ExitRuntime},
		{"untyped metadata", "clamav inspect", `/bin/mkdir "$temp/a"; echo '{"FileSize":3}' > "$temp/a/metadata.json"; ` + infected, nil, []string{bad}, contract.Runtime, contract.ExitRuntime},
		{"clean", "clamav copy", "say OK; total 1", nil, []string{bad, out}, client.CodeNotInfected, usage},
		{"occupied", "clamav copy", infected, nil, []string{bad, kept}, contract.ConfirmationRequired, usage},
		{"same file", "clamav copy", infected, nil, []string{bad, bad}, contract.UsageInvalid, usage},
		{"missing folder", "clamav copy", infected, nil, []string{bad, absent + "/out"}, contract.UsageInvalid, usage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.body)
			if tc.path == "clamav copy" {
				call := provider.Call{Path: tc.path, Args: tc.args, Flags: tc.flags, Printer: testPrinter(t)}
				providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: tc.exit}, bad, kept, out)
				return
			}
			if v := registry(t).Decide(run(t, tc.path, tc.flags, tc.args...)); v.Lead != tc.code || v.Exit != tc.exit {
				t.Fatalf("got %+v", v)
			}
		})
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	bad := write(t, filepath.Join(dir, "bad.txt"), "bad")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for _, path := range []string{"clamav scan", "clamav scan-list", "clamav inspect"} {
		if v := registry(t).Decide(run(t, path, nil, bad)); v != want {
			t.Errorf("%s: got %+v", path, v)
		}
	}
	call := provider.Call{Path: "clamav copy", Args: []string{bad, filepath.Join(dir, "out")}, Printer: testPrinter(t)}
	providertest.Refuses(t, Provider, call, want, dir)
}
