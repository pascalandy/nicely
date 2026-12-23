package xz

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/xz/client"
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

func installFakeXZ(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	path := filepath.Join(bin, "xz")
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
	installFakeXZ(t, `if [ "$1" = "--version" ]; then echo "xz (XZ Utils) 5.8.4"; exit 0; fi; exit 1`)
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.txt")
	occupied := filepath.Join(dir, "existing.xz")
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
			call: provider.Call{Path: "xz compress", Args: []string{filepath.Join(dir, "nope.txt"), filepath.Join(dir, "out.xz")}, Printer: printer},
			want: contract.Verdict{Lead: client.CodeFileNotFound, Exit: contract.ExitUsage},
		},
		{
			name: "occupied output without force",
			call: provider.Call{Path: "xz compress", Args: []string{sample, occupied}, Printer: printer},
			want: contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage},
		},
		{
			name: "same input and output",
			call: provider.Call{Path: "xz compress", Args: []string{sample, sample}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "invalid level",
			call: provider.Call{Path: "xz compress", Args: []string{sample, filepath.Join(dir, "out.xz")}, Flags: map[string]string{"level": "10"}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "directory input",
			call: provider.Call{Path: "xz compress", Args: []string{sub, filepath.Join(dir, "out.xz")}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "decompress occupied without force",
			call: provider.Call{Path: "xz decompress", Args: []string{occupied, sample}, Printer: printer},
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
	for _, call := range []provider.Call{
		{Path: "xz compress", Args: []string{sample, filepath.Join(dir, "out.xz")}, Printer: printer},
		{Path: "xz decompress", Args: []string{sample, filepath.Join(dir, "out.txt")}, Printer: printer},
	} {
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	for _, out := range []contract.Outcome{
		handleTest(t.Context(), provider.Call{Path: "xz test", Args: []string{sample}, JSON: true, Printer: printer}),
		handleList(t.Context(), provider.Call{Path: "xz list", Args: []string{sample}, JSON: true, Printer: printer}),
	} {
		if v := reg.Decide(out); v.Lead != contract.PrereqMissing || v.Exit != contract.ExitHuman {
			t.Fatalf("read-only missing prereq got %+v", v)
		}
	}
}

func TestOwnCodesAndLocalizedOutput(t *testing.T) {
	printer := testPrinter(t)
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	dir := t.TempDir()
	sample := filepath.Join(dir, "end")
	if err := os.WriteFile(sample, []byte("not-xz"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("invalid archive preserves diagnostic word matching basename", func(t *testing.T) {
		installFakeXZ(t, `if [ "$1" = "--version" ]; then echo "xz (XZ Utils) 5.8.4"; exit 0; fi
echo "xz: $3: Unexpected end of input" >&2; exit 1`)
		out := handleTest(t.Context(), provider.Call{Path: "xz test", Args: []string{sample}, JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != client.CodeInvalidArchive || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("permission denied", func(t *testing.T) {
		installFakeXZ(t, `if [ "$1" = "--version" ]; then echo "xz (XZ Utils) 5.8.4"; exit 0; fi; echo "xz: Permission denied" >&2; exit 1`)
		out := handleTest(t.Context(), provider.Call{Path: "xz test", Args: []string{sample}, JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != client.CodePermissionDenied || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("unmatched failure maps to runtime", func(t *testing.T) {
		installFakeXZ(t, `if [ "$1" = "--version" ]; then echo "xz (XZ Utils) 5.8.4"; exit 0; fi; echo "boom" >&2; exit 1`)
		out := handleTest(t.Context(), provider.Call{Path: "xz test", Args: []string{sample}, JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("empty archive decompress maps to XZ_EMPTY_OUTPUT", func(t *testing.T) {
		installFakeXZ(t, `if [ "$1" = "--version" ]; then echo "xz (XZ Utils) 5.8.4"; exit 0; fi
if [ "$1" = "--robot" ]; then printf "name\t%s\nfile\t1\t0\t32\t0\t---\tCRC64\t0\ntotals\t1\t0\t32\t0\t---\tCRC64\t0\t1\n" "$4"; exit 0; fi
exit 0`)
		out := handleDecompress(t.Context(), provider.Call{
			Path: "xz decompress", Args: []string{sample, filepath.Join(dir, "empty.out")}, JSON: true, Printer: printer,
		})
		if v := reg.Decide(out); v.Lead != client.CodeEmptyOutput || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("output conflict maps to XZ_OUTPUT_CONFLICT", func(t *testing.T) {
		out := mapError(provider.Call{Printer: printer}, &client.OutputConflictError{Path: sample})
		if v := reg.Decide(out); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("list drift maps to runtime", func(t *testing.T) {
		installFakeXZ(t, `if [ "$1" = "--version" ]; then echo "xz (XZ Utils) 5.8.4"; exit 0; fi; echo "unexpected header"`)
		out := handleList(t.Context(), provider.Call{Path: "xz list", Args: []string{sample}, JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("localized dry-run stdout", func(t *testing.T) {
		installFakeXZ(t, `if [ "$1" = "--version" ]; then echo "xz (XZ Utils) 5.8.4"; exit 0; fi; exit 0`)
		var stdout bytes.Buffer
		out := handleCompress(t.Context(), provider.Call{
			Path: "xz compress", Args: []string{sample, filepath.Join(dir, "out.xz")},
			Flags: map[string]string{"dry-run": "true"}, Stdout: &stdout, Printer: printer,
		})
		if len(out.Errors) != 0 || !strings.Contains(stdout.String(), "Planned compression") {
			t.Fatalf("unexpected dry run: %+v stdout=%q", out, stdout.String())
		}
	})
}
