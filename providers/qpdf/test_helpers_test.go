package qpdf

import (
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

func localFiles(t *testing.T) testFiles {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "qpdf"), []byte("#!/bin/sh\necho 'qpdf version 12.4.2'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	dir := t.TempDir()
	f := testFiles{filepath.Join(dir, "input.pdf"), filepath.Join(dir, "source.pdf"), filepath.Join(dir, "output.pdf")}
	writeSample(t, f.input)
	writeSample(t, f.source)
	return f
}

func writeSample(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("sample"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertUnchanged(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "sample" {
		t.Fatalf("%s changed: %q, %v", path, data, err)
	}
}

func fieldsOf(name, value string) map[string]string {
	return map[string]string{name: value}
}

func applyWriteCase(call *provider.Call, tc writeCase) {
	maps.Copy(call.Flags, tc.flags)
	call.Lists = tc.lists
}

func testCall(t *testing.T, path string, args ...string) provider.Call {
	t.Helper()
	catalogs, err := fs.Sub(Provider.Locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	l, err := i18n.Load(i18n.Locales(), catalogs)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{
		Path: "qpdf " + path, Args: args, Flags: map[string]string{},
		Mode: contract.NonInteractive, JSON: true, Stdout: io.Discard, Printer: l.Printer("en"),
	}
}

func runTestCall(t *testing.T, call provider.Call) contract.Outcome {
	t.Helper()
	handler := Provider.Handlers[call.Path]
	if handler == nil {
		t.Fatalf("no handler for %q", call.Path)
	}
	return handler(t.Context(), call)
}

func assertPlan(t *testing.T, o contract.Outcome, output string) fields {
	t.Helper()
	assertCore(t, o, "", 0)
	plan, ok := o.Data.(fields)
	if !ok || plan["dry_run"] != true || plan["output"] != output {
		t.Fatalf("unexpected dry-run plan: %#v", o.Data)
	}
	checks, ok := plan["pending_checks"].([]pendingCheck)
	if !ok || len(checks) == 0 || checks[0].ID != "qpdf.execute" || checks[0].Message == "" {
		t.Fatalf("unexpected pending checks: %#v", plan["pending_checks"])
	}
	return plan
}

func assertCore(t *testing.T, o contract.Outcome, code contract.Code, exit int) {
	t.Helper()
	if got := contract.Core.Decide(o); got.Lead != code || int(got.Exit) != exit {
		t.Fatalf("verdict = %#v, want code %q and exit %d. Errors: %v", got, code, exit, o.Errors)
	}
}
