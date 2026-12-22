package zstd

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/zstd/client"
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

func installFakeZstd(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	path := filepath.Join(bin, "zstd")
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
	installFakeZstd(t, `if [ "$1" = "--version" ]; then echo "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***"; exit 0; fi; exit 1`)
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.txt")
	occupied := filepath.Join(dir, "existing.zst")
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
			call: provider.Call{Path: "zstd compress", Args: []string{filepath.Join(dir, "nope.txt"), filepath.Join(dir, "out.zst")}, Printer: printer},
			want: contract.Verdict{Lead: client.CodeFileNotFound, Exit: contract.ExitUsage},
		},
		{
			name: "occupied output without force",
			call: provider.Call{Path: "zstd compress", Args: []string{sample, occupied}, Printer: printer},
			want: contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage},
		},
		{
			name: "same input and output",
			call: provider.Call{Path: "zstd compress", Args: []string{sample, sample}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "invalid level",
			call: provider.Call{Path: "zstd compress", Args: []string{sample, filepath.Join(dir, "out.zst")}, Flags: map[string]string{"level": "25"}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "directory input",
			call: provider.Call{Path: "zstd compress", Args: []string{sub, filepath.Join(dir, "out.zst")}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "decompress occupied without force",
			call: provider.Call{Path: "zstd decompress", Args: []string{occupied, sample}, Printer: printer},
			want: contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage},
		},
		{
			name: "train occupied without force",
			call: provider.Call{Path: "zstd train", Args: []string{occupied, sample}, Printer: printer},
			want: contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage},
		},
		{
			name: "train invalid maxdict",
			call: provider.Call{Path: "zstd train", Args: []string{filepath.Join(dir, "out.dict"), sample}, Flags: map[string]string{"maxdict": "10"}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "train output matches sample",
			call: provider.Call{Path: "zstd train", Args: []string{sample, sample}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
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
		{Path: "zstd compress", Args: []string{sample, filepath.Join(dir, "out.zst")}, Printer: printer},
		{Path: "zstd decompress", Args: []string{sample, filepath.Join(dir, "out.txt")}, Printer: printer},
		{Path: "zstd train", Args: []string{filepath.Join(dir, "out.dict"), sample}, Printer: printer},
	} {
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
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
	if err := os.WriteFile(sample, []byte("not-zstd"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("invalid archive preserves diagnostic word matching basename", func(t *testing.T) {
		installFakeZstd(t, `if [ "$1" = "--version" ]; then echo "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***"; exit 0; fi
echo "$4 : Read error (39) : premature end" >&2; exit 1`)
		out := handleTest(t.Context(), provider.Call{Path: "zstd test", Args: []string{sample}, JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != client.CodeInvalidArchive || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("permission denied", func(t *testing.T) {
		installFakeZstd(t, `if [ "$1" = "--version" ]; then echo "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***"; exit 0; fi; echo "zstd: Permission denied" >&2; exit 1`)
		out := handleTest(t.Context(), provider.Call{Path: "zstd test", Args: []string{sample}, JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != client.CodePermissionDenied || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("unmatched failure maps to runtime", func(t *testing.T) {
		installFakeZstd(t, `if [ "$1" = "--version" ]; then echo "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***"; exit 0; fi; echo "boom" >&2; exit 1`)
		out := handleTest(t.Context(), provider.Call{Path: "zstd test", Args: []string{sample}, JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("empty archive decompress maps to ZSTD_EMPTY_OUTPUT", func(t *testing.T) {
		installFakeZstd(t, `if [ "$1" = "--version" ]; then echo "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***"; exit 0; fi
if [ "$2" = "--test" ]; then printf "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***\n%s: 0 bytes \n" "$4" >&2; exit 0; fi
exit 0`)
		out := handleDecompress(t.Context(), provider.Call{
			Path: "zstd decompress", Args: []string{sample, filepath.Join(dir, "empty.out")}, JSON: true, Printer: printer,
		})
		if v := reg.Decide(out); v.Lead != client.CodeEmptyOutput || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("too few training samples maps to ZSTD_INVALID_TRAINING", func(t *testing.T) {
		installFakeZstd(t, `if [ "$1" = "--version" ]; then echo "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***"; exit 0; fi
echo "Error 14 : nb of samples too low" >&2; exit 14`)
		out := handleTrain(t.Context(), provider.Call{
			Path: "zstd train", Args: []string{filepath.Join(dir, "out.dict"), sample}, JSON: true, Printer: printer,
		})
		if v := reg.Decide(out); v.Lead != client.CodeInvalidTraining || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("output conflict maps to ZSTD_OUTPUT_CONFLICT", func(t *testing.T) {
		out := mapError(provider.Call{Printer: printer}, &client.OutputConflictError{Path: sample})
		if v := reg.Decide(out); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("list drift maps to runtime", func(t *testing.T) {
		installFakeZstd(t, `if [ "$1" = "--version" ]; then echo "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***"; exit 0; fi; echo "unexpected header"`)
		out := handleList(t.Context(), provider.Call{Path: "zstd list", Args: []string{sample}, JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("localized dry-run stdout for compress and train", func(t *testing.T) {
		installFakeZstd(t, `if [ "$1" = "--version" ]; then echo "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***"; exit 0; fi; exit 0`)
		var compOut, trainOut bytes.Buffer
		out1 := handleCompress(t.Context(), provider.Call{
			Path: "zstd compress", Args: []string{sample, filepath.Join(dir, "out.zst")},
			Flags: map[string]string{"dry-run": "true"}, Stdout: &compOut, Printer: printer,
		})
		if len(out1.Errors) != 0 || !strings.Contains(compOut.String(), "Planned compression") {
			t.Fatalf("unexpected compress dry run: %+v stdout=%q", out1, compOut.String())
		}
		out2 := handleTrain(t.Context(), provider.Call{
			Path: "zstd train", Args: []string{filepath.Join(dir, "out.dict"), sample},
			Flags: map[string]string{"dry-run": "true"}, Stdout: &trainOut, Printer: printer,
		})
		if len(out2.Errors) != 0 || !strings.Contains(trainOut.String(), "Planned dictionary training") {
			t.Fatalf("unexpected train dry run: %+v stdout=%q", out2, trainOut.String())
		}
	})
}
