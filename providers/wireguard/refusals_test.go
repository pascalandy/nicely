package wireguard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/wireguard/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestInputRefusals(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	fake(t, "1.0.20260223", good(t))
	dir, key := t.TempDir(), line(t, madeHex)
	locked := write(t, filepath.Join(dir, "locked"), key)
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	// Refuses reads the folder, so the locked file goes first and then away.
	if v, _ := run(t, newCall(t, "pubkey", locked, filepath.Join(dir, "new"))); v.Lead != client.CodePermissionDenied || v.Exit != contract.ExitUsage {
		t.Errorf("locked: %+v", v)
	}
	if err := os.Remove(locked); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"empty": "", "short": key[:40], "no-padding": strings.TrimRight(key, "=\n"), "long": key[:43] + "A", "twice": key + key,
		"text-after": key + "x", "blank-first": "\n" + key, "nul": key + "\x00", "spare-bits": strings.Repeat("/", 43) + "=",
		"config": "[Interface]\nPrivateKey = " + key, "large": key + strings.Repeat("\n", 5000), "url-alphabet": strings.Repeat("_", 42) + "8=",
	} {
		input := write(t, filepath.Join(dir, name), text)
		for _, dry := range []string{"true", "false"} {
			call := newCall(t, "pubkey", input, filepath.Join(dir, "new"))
			if dry == "true" {
				call.Flags["dry-run"] = "true"
				if v, _ := run(t, call); v.Lead != client.CodeInvalidKey || v.Exit != contract.ExitUsage {
					t.Errorf("dry run of %s: %+v", name, v)
				}
				continue
			}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: client.CodeInvalidKey, Exit: contract.ExitUsage}, dir)
		}
	}
	for name, tc := range map[string]struct {
		input string
		code  contract.Code
	}{
		"missing file":   {"none", client.CodeFileNotFound},
		"missing parent": {"none/../short", client.CodeFileNotFound},
		"folder":         {"", contract.UsageInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			call := newCall(t, "pubkey", dir+"/"+tc.input, filepath.Join(dir, "new"))
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
	call := newCall(t, "pubkey", "", filepath.Join(dir, "new"))
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
}

func TestOutputRefusals(t *testing.T) {
	fake(t, "1.0.20260223", good(t))
	dir := t.TempDir()
	input := write(t, filepath.Join(dir, "in"), line(t, madeHex))
	if err := os.Symlink("nowhere", filepath.Join(dir, "dangling")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("loop", filepath.Join(dir, "loop")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	for output, code := range map[string]contract.Code{
		"/in": client.CodeOutputExists, "/sub": contract.UsageInvalid, "/dangling": contract.UsageInvalid,
		"/none/x": contract.UsageInvalid, "/none/../x": contract.UsageInvalid, "/": contract.UsageInvalid,
		"/in/x": contract.UsageInvalid, "/loop/x": contract.UsageInvalid, "/" + strings.Repeat("n", 256): contract.UsageInvalid,
	} {
		for _, args := range [][]string{{"genkey"}, {"genpsk"}, {"pubkey", input}} {
			call := newCall(t, args[0], append(args[1:], dir+output)...)
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: code, Exit: contract.ExitUsage}, dir)
			call.Flags["dry-run"] = "true"
			if v, _ := run(t, call); v.Lead != code || v.Exit != contract.ExitUsage {
				t.Errorf("dry run of %s to %s: %+v", args[0], output, v)
			}
		}
	}
	closed := filepath.Join(t.TempDir(), "closed")
	if err := os.Mkdir(closed, 0o500); err != nil {
		t.Fatal(err)
	}
	failsClean(t, newCall(t, "genkey", filepath.Join(closed, "x")), contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, closed)
}

// TestBadAnswers proves that a wrong key of wg is never saved.
func TestBadAnswers(t *testing.T) {
	dir := t.TempDir()
	input := write(t, filepath.Join(dir, "in"), line(t, madeHex))
	private, raw := strings.TrimSpace(line(t, madeHex)), strings.TrimSpace(line(t, rawHex))
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	invalid := contract.Verdict{Lead: client.CodeInvalidKey, Exit: contract.ExitUsage}
	for name, tc := range map[string]struct {
		body  string
		verbs []string
		want  contract.Verdict
	}{
		"silent":            {":", []string{"genkey", "genpsk", "pubkey"}, failed},
		"cut":               {"echo '" + private[:40] + "'", []string{"genkey", "genpsk", "pubkey"}, failed},
		"no line end":       {"printf %s '" + private + "'", []string{"genkey", "genpsk"}, failed},
		"two lines":         {"echo '" + private + "'; echo '" + private + "'", []string{"genkey", "genpsk", "pubkey"}, failed},
		"loud":              {"/usr/bin/head -c 5000 /dev/zero", []string{"genkey"}, failed},
		"zero key":          {"echo '" + strings.Repeat("A", 43) + "='", []string{"genkey", "genpsk", "pubkey"}, failed},
		"unclamped private": {"echo '" + raw + "'", []string{"genkey"}, failed},
		"other public key":  {"echo '" + private + "'", []string{"pubkey"}, failed},
		"unknown failure":   {"echo odd >&2; exit 1", []string{"genkey", "genpsk", "pubkey"}, failed},
		"refused format":    {"echo 'wg: Key is not the correct length or format' >&2; exit 1", []string{"pubkey"}, invalid},
		"refused rest":      {"echo 'wg: Trailing characters found after key' >&2; exit 1", []string{"pubkey"}, invalid},
		"known text of new": {"echo 'wg: Trailing characters found after key' >&2; exit 1", []string{"genkey"}, failed},
		"known text, other": {"echo 'wg: Trailing characters found after key' >&2; exit 2", []string{"pubkey"}, failed},
	} {
		t.Run(name, func(t *testing.T) {
			fake(t, "1.0.20260223", tc.body)
			for _, verb := range tc.verbs {
				call := newCall(t, verb, filepath.Join(dir, "new"))
				if verb == "pubkey" {
					call.Args = []string{input, filepath.Join(dir, "new")}
				}
				failsClean(t, call, tc.want, dir)
			}
		})
	}
}

// failsClean runs a call whose failure only the run can meet, and expects the same folder afterwards.
func failsClean(t *testing.T, call provider.Call, want contract.Verdict, dir string) {
	t.Helper()
	before := names(t, dir)
	if v, _ := run(t, call); v != want || names(t, dir) != before {
		t.Errorf("%s: %+v, then %s", call.Path, v, names(t, dir))
	}
}
