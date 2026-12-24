package jq

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/jq/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestReadingVerdicts(t *testing.T) {
	const summary = "echo '%d of 3 tests passed (1 malformed, 0 skipped)'"
	for _, tc := range []struct {
		name, fake, command string
		inputs              []string
		code                contract.Code
		exit                contract.ExitCode
	}{
		{"parse error", `echo "jq: parse error: x" >&2; exit 5`, "query", []string{"a"}, client.CodeInvalidInput, contract.ExitUsage},
		{"files that join", "echo 12", "query", []string{"one", "a"}, client.CodeInvalidInput, contract.ExitUsage},
		{"one damaged file of two", `[ "$2" = empty ] && [ "$3" = b ] && { echo "jq: parse error: x" >&2; exit 5; }; exit 0`, "query", []string{"a", "b"}, client.CodeInvalidInput, contract.ExitUsage},
		{"truncated value", `printf '{"a":'`, "query", []string{"a"}, contract.Runtime, contract.ExitRuntime},
		{"truncated line break", `printf 1`, "query", []string{"a"}, contract.Runtime, contract.ExitRuntime},
		{"unknown exit", "echo boom >&2; exit 75", "query", []string{"a"}, contract.Runtime, contract.ExitRuntime},
		{"check that halts", "echo false; exit 0", "check", []string{"a"}, client.CodeFilterFailed, contract.ExitUsage},
		{"check without a value that halts", "exit 1", "check", []string{"a"}, client.CodeFilterFailed, contract.ExitUsage},
		{"check with a filter error", "echo true; exit 5", "check", []string{"a"}, client.CodeFilterFailed, contract.ExitUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeJQ(t, tc.fake)
			dir := t.TempDir()
			put(t, dir, "a", "1\n")
			put(t, dir, "b", "{\"b\":2}\n")
			put(t, dir, "one", "1")
			t.Chdir(dir)
			path := "jq " + tc.command
			out := Provider.Handlers[path](t.Context(), provider.Call{Path: path, Args: append([]string{"."}, tc.inputs...), JSON: true, Printer: testPrinter(t)})
			if got := registry(t).Decide(out); got != (contract.Verdict{Lead: tc.code, Exit: tc.exit}) {
				t.Fatalf("got %+v: %+v", got, out.Errors)
			}
		})
	}
	for _, tc := range []struct {
		name, fake string
		code       contract.Code
		exit       contract.ExitCode
	}{
		{"no summary", "echo hello", contract.Runtime, contract.ExitRuntime},
		{"summary against exit 0", strings.Replace(summary, "%d", "2", 1), contract.Runtime, contract.ExitRuntime},
		{"no test", "echo '0 of 0 tests passed (0 malformed, 0 skipped)'", client.CodeInvalidInput, contract.ExitUsage},
	} {
		t.Run("test file with "+tc.name, func(t *testing.T) {
			fakeJQ(t, tc.fake)
			in := put(t, t.TempDir(), "a.test", ".\n1\n1\n\n")
			out := test(t.Context(), provider.Call{Path: "jq test", Args: []string{in}, JSON: true, Printer: testPrinter(t)})
			if got := registry(t).Decide(out); got != (contract.Verdict{Lead: tc.code, Exit: tc.exit}) {
				t.Fatalf("got %+v: %+v", got, out.Errors)
			}
		})
	}
}

func TestHumanText(t *testing.T) {
	dir := t.TempDir()
	in := put(t, dir, "in", "1\n")
	for _, tc := range []struct {
		name, fake, path string
		args             []string
		flags            map[string]string
		want             string
	}{
		{"values", `printf '"\302\233\303\251"\n12345678901234567890\n'`, "jq query", []string{".", in}, nil, "\"\\u009bé\"\n12345678901234567890\n"},
		{"no value", "exit 0", "jq query", []string{".", in}, nil, "The filter gave no value.\n"},
		{"write", "echo 1", "jq build", []string{"1", filepath.Join(dir, "new")}, nil, "Wrote "},
		{"dry run", "echo 1", "jq build", []string{"1", filepath.Join(dir, "dry")}, map[string]string{"dry-run": "true"}, "Planned output "},
		{"true", "echo 1", "jq check", []string{".", in}, nil, "The check passed.\n"},
		{"false", "echo null; exit 1", "jq check", []string{".", in}, nil, "The check did not pass.\n"},
		{"tests", "echo '1 of 2 tests passed (0 malformed, 0 skipped)'; exit 1", "jq test", []string{in}, nil, "1 of 2 tests succeeded."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeJQ(t, tc.fake)
			var stdout bytes.Buffer
			out := Provider.Handlers[tc.path](t.Context(), provider.Call{Path: tc.path, Args: tc.args, Flags: tc.flags, Stdout: &stdout, Printer: testPrinter(t)})
			if len(out.Errors) != 0 || !strings.Contains(stdout.String(), tc.want) {
				t.Fatalf("errors %+v, stdout %q", out.Errors, stdout.String())
			}
		})
	}
}
