package flac

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/flac/client"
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

func installFakeFLAC(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	path := filepath.Join(bin, "flac")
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
	installFakeFLAC(t, `if [ "$1" = "--version" ]; then echo "flac 1.5.0"; exit 0; fi; exit 1`)
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.wav")
	occupied := filepath.Join(dir, "existing.flac")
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
			call: provider.Call{Path: "flac encode", Args: []string{filepath.Join(dir, "nope.wav"), filepath.Join(dir, "out.flac")}, Printer: printer},
			want: contract.Verdict{Lead: client.CodeFileNotFound, Exit: contract.ExitUsage},
		},
		{
			name: "occupied output without force",
			call: provider.Call{Path: "flac encode", Args: []string{sample, occupied}, Printer: printer},
			want: contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage},
		},
		{
			name: "same input and output",
			call: provider.Call{Path: "flac encode", Args: []string{sample, sample}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "invalid level",
			call: provider.Call{Path: "flac encode", Args: []string{sample, filepath.Join(dir, "out.flac")}, Flags: map[string]string{"level": "9"}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "directory input",
			call: provider.Call{Path: "flac encode", Args: []string{sub, filepath.Join(dir, "out.flac")}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "decode occupied without force",
			call: provider.Call{Path: "flac decode", Args: []string{occupied, sample}, Printer: printer},
			want: contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage},
		},
		{
			name: "analyze occupied without force",
			call: provider.Call{Path: "flac analyze", Args: []string{occupied, sample}, Printer: printer},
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
	sample := filepath.Join(dir, "sample.flac")
	if err := os.WriteFile(sample, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	printer := testPrinter(t)
	for _, call := range []provider.Call{
		{Path: "flac encode", Args: []string{sample, filepath.Join(dir, "out.flac")}, Printer: printer},
		{Path: "flac decode", Args: []string{sample, filepath.Join(dir, "out.wav")}, Printer: printer},
		{Path: "flac analyze", Args: []string{sample, filepath.Join(dir, "out.ana")}, Printer: printer},
	} {
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	out := handleTest(t.Context(), provider.Call{Path: "flac test", Args: []string{sample}, JSON: true, Printer: printer})
	if v := m.Registry().Decide(out); v.Lead != contract.PrereqMissing || v.Exit != contract.ExitHuman {
		t.Fatalf("read-only missing prereq got %+v", v)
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
	sample := filepath.Join(dir, "eof")
	if err := os.WriteFile(sample, []byte("not-flac"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("invalid audio preserves diagnostic word matching basename", func(t *testing.T) {
		installFakeFLAC(t, `if [ "$1" = "--version" ]; then echo "flac 1.5.0"; exit 0; fi
echo "eof: ERROR: unexpected EOF" >&2; exit 1`)
		out := handleTest(t.Context(), provider.Call{Path: "flac test", Args: []string{sample}, JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != client.CodeInvalidAudio || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("permission denied", func(t *testing.T) {
		installFakeFLAC(t, `if [ "$1" = "--version" ]; then echo "flac 1.5.0"; exit 0; fi; echo "flac: Permission denied" >&2; exit 1`)
		out := handleTest(t.Context(), provider.Call{Path: "flac test", Args: []string{sample}, JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != client.CodePermissionDenied || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("unmatched failure maps to runtime", func(t *testing.T) {
		installFakeFLAC(t, `if [ "$1" = "--version" ]; then echo "flac 1.5.0"; exit 0; fi; echo "boom" >&2; exit 1`)
		out := handleTest(t.Context(), provider.Call{Path: "flac test", Args: []string{sample}, JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("output conflict maps to FLAC_OUTPUT_CONFLICT", func(t *testing.T) {
		out := mapError(provider.Call{Printer: printer}, &client.OutputConflictError{Path: sample})
		if v := reg.Decide(out); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("localized dry-run stdout", func(t *testing.T) {
		installFakeFLAC(t, `if [ "$1" = "--version" ]; then echo "flac 1.5.0"; exit 0; fi; exit 0`)
		var stdout bytes.Buffer
		out := handleEncode(t.Context(), provider.Call{
			Path: "flac encode", Args: []string{sample, filepath.Join(dir, "out.flac")},
			Flags: map[string]string{"dry-run": "true"}, Stdout: &stdout, Printer: printer,
		})
		if len(out.Errors) != 0 || !strings.Contains(stdout.String(), "Planned encoding") {
			t.Fatalf("unexpected dry run: %+v stdout=%q", out, stdout.String())
		}
	})
}
