package gzip

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/gzip/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func installFakeGzip(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	path := filepath.Join(bin, "gzip")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return path
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRefusalsBothModes(t *testing.T) {
	installFakeGzip(t, `if [ "$1" = "--version" ]; then echo "gzip 1.15"; exit 0; fi; exit 1`)
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.txt")
	occupied := filepath.Join(dir, "existing.gz")
	if err := os.WriteFile(sample, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(occupied, []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "subdir")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	printer := testPrinter(t)

	for _, tc := range []struct {
		name string
		call provider.Call
		want contract.Verdict
	}{
		{
			name: "missing input",
			call: provider.Call{Path: "gzip compress", Args: []string{filepath.Join(dir, "nope.txt"), filepath.Join(dir, "out.gz")}, Printer: printer},
			want: contract.Verdict{Lead: client.CodeFileNotFound, Exit: contract.ExitUsage},
		},
		{
			name: "occupied output without force",
			call: provider.Call{Path: "gzip compress", Args: []string{sample, occupied}, Printer: printer},
			want: contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage},
		},
		{
			name: "same input and output",
			call: provider.Call{Path: "gzip compress", Args: []string{sample, sample}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "invalid level",
			call: provider.Call{Path: "gzip compress", Args: []string{sample, filepath.Join(dir, "out.gz")}, Flags: map[string]string{"level": "10"}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "directory input",
			call: provider.Call{Path: "gzip compress", Args: []string{sub, filepath.Join(dir, "out.gz")}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "decompress occupied without force",
			call: provider.Call{Path: "gzip decompress", Args: []string{occupied, sample}, Printer: printer},
			want: contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			providertest.Refuses(t, Provider, tc.call, tc.want, dir)
		})
	}
}

func TestMissingPrereqBothModes(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(sample, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	printer := testPrinter(t)
	call := provider.Call{
		Path:    "gzip compress",
		Args:    []string{sample, filepath.Join(dir, "out.gz")},
		Printer: printer,
	}
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
}

func TestOwnCodesAndLocalizedOutput(t *testing.T) {
	printer := testPrinter(t)
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.gz")
	if err := os.WriteFile(sample, []byte("not-gzip"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("invalid archive", func(t *testing.T) {
		installFakeGzip(t, `if [ "$1" = "--version" ]; then echo "gzip 1.15"; exit 0; fi; echo "gzip: sample.gz: not in gzip format" >&2; exit 1`)
		out := handleTest(t.Context(), provider.Call{Path: "gzip test", Args: []string{sample}, JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != client.CodeInvalidArchive || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("permission denied", func(t *testing.T) {
		installFakeGzip(t, `if [ "$1" = "--version" ]; then echo "gzip 1.15"; exit 0; fi; echo "gzip: sample.gz: Permission denied" >&2; exit 1`)
		out := handleTest(t.Context(), provider.Call{Path: "gzip test", Args: []string{sample}, JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != client.CodePermissionDenied || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("unmatched failure maps to runtime", func(t *testing.T) {
		installFakeGzip(t, `if [ "$1" = "--version" ]; then echo "gzip 1.15"; exit 0; fi; echo "boom" >&2; exit 1`)
		out := handleTest(t.Context(), provider.Call{Path: "gzip test", Args: []string{sample}, JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("output conflict maps to GZIP_OUTPUT_CONFLICT", func(t *testing.T) {
		out := mapError(provider.Call{Printer: printer}, &client.OutputConflictError{Path: sample})
		if v := reg.Decide(out); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("localized dry-run stdout", func(t *testing.T) {
		installFakeGzip(t, `if [ "$1" = "--version" ]; then echo "gzip 1.15"; exit 0; fi; exit 0`)
		var stdout bytes.Buffer
		out := handleCompress(t.Context(), provider.Call{
			Path: "gzip compress", Args: []string{sample, filepath.Join(dir, "out.gz")},
			Flags: map[string]string{"dry-run": "true"}, Stdout: &stdout, Printer: printer,
		})
		if len(out.Errors) != 0 || !strings.Contains(stdout.String(), "Planned compression") {
			t.Fatalf("unexpected dry run: %+v stdout=%q", out, stdout.String())
		}
	})

	t.Run("list drift maps to runtime", func(t *testing.T) {
		installFakeGzip(t, `if [ "$1" = "--version" ]; then echo "gzip 1.15"; exit 0; fi; echo "unexpected header"`)
		out := handleList(t.Context(), provider.Call{Path: "gzip list", Args: []string{sample}, JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("empty archive list produces valid JSON", func(t *testing.T) {
		installFakeGzip(t, `if [ "$1" = "--version" ]; then echo "gzip 1.15"; exit 0; fi
printf "compressed uncompressed ratio uncompressed_name\n30 0 -Inf%% empty.txt\n"`)
		out := handleList(t.Context(), provider.Call{Path: "gzip list", Args: []string{sample}, JSON: true, Printer: printer})
		if len(out.Errors) != 0 {
			t.Fatalf("unexpected errors: %+v", out.Errors)
		}
		if _, err := json.Marshal(out.Data); err != nil {
			t.Fatalf("handleList data failed JSON encoding: %v", err)
		}
	})

	t.Run("empty archive decompress maps to GZIP_EMPTY_OUTPUT", func(t *testing.T) {
		installFakeGzip(t, `if [ "$1" = "--version" ]; then echo "gzip 1.15"; exit 0; fi; exit 0`)
		out := handleDecompress(t.Context(), provider.Call{
			Path: "gzip decompress", Args: []string{sample, filepath.Join(dir, "empty.out")}, JSON: true, Printer: printer,
		})
		if v := reg.Decide(out); v.Lead != client.CodeEmptyOutput || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("Apple gzip rejected in both run and dry-run", func(t *testing.T) {
		installFakeGzip(t, `if [ "$1" = "--version" ]; then echo "Apple gzip 479.0.0.700.1"; exit 0; fi; exit 0`)
		call := provider.Call{
			Path:    "gzip compress",
			Args:    []string{sample, filepath.Join(dir, "apple.gz")},
			Printer: printer,
		}
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	})
}
