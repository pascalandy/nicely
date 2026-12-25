package miller

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/miller/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const table = "echo a; echo 1"

func breaks(message string) string { return "echo '" + message + "' >&2; exit 1" }

// TestRefusals checks that a run and its dry run give one verdict and change no file.
func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, fake, verb string
		flags            flags
		args             []string
		code             contract.Code
	}{
		{"missing input", table, "cat", flags{"output": "out.csv"}, []string{"nope.csv"}, client.CodeFileNotFound},
		{"folder input", table, "cat", flags{"output": "out.csv", "from": "csv"}, []string{"sub"}, contract.UsageInvalid},
		{"unknown format", table, "cat", flags{"output": "out.csv"}, []string{"in.data"}, contract.UsageInvalid},
		{"two input formats", table, "cat", flags{"output": "out.csv"}, []string{"in.csv", "in.json"}, contract.UsageInvalid},
		{"wrong --from", table, "head", flags{"output": "out.csv", "from": "zork"}, []string{"in.csv"}, contract.UsageInvalid},
		{"occupied", table, "cat", flags{"output": "kept.csv"}, []string{"in.csv"}, contract.ConfirmationRequired},
		{"output is input", table, "cat", flags{"output": "in.csv", "force": "true"}, []string{"in.csv"}, contract.UsageInvalid},
		{"output is a link to input", table, "cat", flags{"output": "alias.csv", "force": "true"}, []string{"in.csv"}, contract.UsageInvalid},
		{"output is the left file", table, "join", flags{"left": "kept.csv", "on": "a", "output": "kept.csv", "force": "true"}, []string{"in.csv"}, contract.UsageInvalid},
		{"no output folder", table, "cat", flags{"output": "nope/out.csv"}, []string{"in.csv"}, contract.UsageInvalid},
		{"missing left file", table, "join", flags{"left": "nope.csv", "on": "a", "output": "out.csv"}, []string{"in.csv"}, client.CodeFileNotFound},
		{"cut gzip", table, "cat", flags{"output": "out.csv"}, []string{"cut.csv.gz"}, client.CodeInvalidInput},
		{"cut bzip2", table, "cat", flags{"output": "out.csv"}, []string{"cut.csv.bz2"}, client.CodeInvalidInput},
		{"cut zlib", table, "cat", flags{"output": "out.csv", "decompress": "zlib"}, []string{"in.csv"}, client.CodeInvalidInput},
		{"zstd", table, "cat", flags{"output": "out.csv"}, []string{"in.csv.zst"}, contract.UsageInvalid},
		{"uneven lines", breaks("mlr: CSV header/data length mismatch 2 != 3 at filename in.csv row 2"), "cat", flags{"output": "out.csv"}, []string{"in.csv"}, client.CodeInvalidInput},
		{"cut JSON", "echo '['; " + breaks("mlr: JSON parser: unexpected premature EOF"), "cat", flags{"output": "out.json"}, []string{"in.json"}, client.CodeInvalidInput},
		{"mixed fields", "echo a; " + breaks("mlr: CSV schema change: first keys \"a\"; current keys \"b\"\nmlr: exiting due to data error"), "cat", flags{"output": "out.csv"}, []string{"in.json"}, client.CodeMixedFields},
		{"data error", breaks("mlr: data error at NR=1 FNR=1 FILENAME=in.csv"), "step", flags{"steppers": "delta", "fields": "a", "output": "out.csv"}, []string{"in.csv"}, client.CodeDataError},
		{"wrong option", breaks(`mlr grep: invalid regex "["`), "grep", flags{"output": "out.csv"}, []string{"[", "in.csv"}, contract.UsageInvalid},
		{"wrong expression", breaks("mlr: function name not found: f"), "put", flags{"output": "out.csv"}, []string{"f(1)", "in.csv"}, client.CodeInvalidExpression},
		{"wrong statement", breaks("mlr: unlashed-emit node types must be local variables, field names, oosvars, or maps; got int_literal"), "put", flags{"output": "out.csv"}, []string{"emit 3", "in.csv"}, client.CodeInvalidExpression},
		{"no result", "exit 0", "filter", flags{"output": "out.csv"}, []string{"false", "in.csv"}, client.CodeEmptyOutput},
		{"Latin-1 as JSON", `printf '[{"a":"\351"}]\n'`, "cat", flags{"output": "out.json"}, []string{"in.csv"}, client.CodeNotUTF8},
		{"wrong order", table, "sort", flags{"by": "a:zork", "output": "out.csv"}, []string{"in.csv"}, contract.UsageInvalid},
		{"wrong variable", table, "put", flags{"define": "a", "output": "out.csv"}, []string{"$b = @a", "in.csv"}, contract.UsageInvalid},
		{"name like an option", table, "group-by", flags{"fields": "-h", "output": "out.csv"}, []string{"in.csv"}, contract.UsageInvalid},
		{"last line without its ending", table, "termcvt", flags{"mode": "crlf2lf", "output": "out.txt"}, []string{"in.csv"}, client.CodeInvalidInput},
		{"no hexadecimal", table, "unhex", flags{"output": "out.txt"}, []string{"in.csv.zst"}, contract.UsageInvalid},
		{"wrong hexadecimal", table, "unhex", flags{"output": "out.txt"}, []string{"in.json"}, client.CodeInvalidInput},
		{"split without a folder", table, "split", flags{"size": "1", "output-dir": "nope"}, []string{"in.csv"}, contract.UsageInvalid},
		{"split prefix with a folder", table, "split", flags{"size": "1", "output-dir": "sub", "prefix": "../x"}, []string{"in.csv"}, contract.UsageInvalid},
		{"split without a file", "exit 0", "split", flags{"size": "1", "output-dir": "sub"}, []string{"in.csv"}, client.CodeEmptyOutput},
		{"large answer", "while :; do echo '{\"a\":\"0123456789012345678901234567890123456789\"}'; done", "cat", nil, []string{"in.csv"}, client.CodeAnswerTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.fake)
			dir := t.TempDir()
			for name, text := range map[string]string{
				"in.csv": "a\n1\n", "in.json": "{\"a\":1}\n", "in.data": "a\n", "kept.csv": "mine\n", "in.csv.zst": "x",
				"cut.csv.gz": "\x1f\x8b\x08\x00\x00\x00\x00\x00\x00\x03\x4b", "cut.csv.bz2": "BZh91AY&SY",
			} {
				put(t, dir, name, text)
			}
			if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("in.csv", filepath.Join(dir, "alias.csv")); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			call := newCall(t, tc.verb, tc.flags, tc.args...)
			for _, name := range []string{"by", "define"} {
				if value, ok := tc.flags[name]; ok {
					call.Lists = map[string][]string{name: {value}}
					delete(call.Flags, name)
				}
			}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}

// TestUnsafeExpressions gives the client the node of each statement that acts outside the records.
func TestUnsafeExpressions(t *testing.T) {
	want := contract.Verdict{Lead: client.CodeUnsafeExpression, Exit: contract.ExitUsage}
	for _, node := range []string{
		"[nt:TeeStatement]", "[nt:PrintStatement]", "[nt:PrintnStatement]", "[nt:EprintStatement]", "[nt:EprintnStatement]", "[nt:DumpStatement]", "[nt:EdumpStatement]",
		"[nt:RedirectWrite]", "[nt:RedirectAppend]", "[nt:RedirectPipe]", `"system" [tt:non_sigil_name] [nt:FunctionCallsite]`, `"exec" [tt:non_sigil_name] [nt:FunctionCallsite]`,
	} {
		t.Run(node, func(t *testing.T) {
			fake(t, table)
			t.Setenv("FAKE_TREE", `printf 'DSL EXPRESSION:\nx\n\nAST:\n    %s\n' '`+node+"'")
			dir := t.TempDir()
			in := put(t, dir, "in.csv", "a\n1\n")
			for _, verb := range []string{"put", "filter"} {
				providertest.Refuses(t, Provider, newCall(t, verb, flags{"output": filepath.Join(dir, "out.csv")}, "x", in), want, dir)
			}
		})
	}
	t.Run("syntax error with exit 0", func(t *testing.T) {
		fake(t, table)
		t.Setenv("FAKE_TREE", "echo 'mlr: cannot parse DSL expression.' >&2")
		dir := t.TempDir()
		in := put(t, dir, "in.csv", "a\n1\n")
		providertest.Refuses(t, Provider, newCall(t, "put", flags{"output": filepath.Join(dir, "out.csv")}, "$x = ", in), contract.Verdict{Lead: client.CodeInvalidExpression, Exit: contract.ExitUsage}, dir)
	})
}

// TestDrift checks that an unknown or cut output is a failure that publishes nothing.
func TestDrift(t *testing.T) {
	for name, tc := range map[string]struct {
		fake, verb, output string
	}{
		"unknown failure":     {breaks("mlr: something new"), "cat", "out.csv"},
		"message with exit 0": {"echo a; echo 'mlr: something new' >&2", "cat", "out.csv"},
		"cut table":           {"printf 'a\\n1'", "cat", "out.csv"},
		"cut JSON list":       {`printf '[\n{"a":1}\n'`, "cat", "out.json"},
		"cut JSON line":       {`printf '{"a":1}\n{"a"'`, "cat", "out.jsonl"},
		"answer without JSON": {"echo a", "cat", ""},
		"check with exit 0":   {"echo 'mlr: something new' >&2", "check", ""},
	} {
		t.Run(name, func(t *testing.T) {
			fake(t, tc.fake)
			dir := t.TempDir()
			in := put(t, dir, "in.csv", "a\n1\n")
			f := flags{}
			if tc.output != "" {
				f["output"] = filepath.Join(dir, tc.output)
			}
			if got, _ := run(t, newCall(t, tc.verb, f, in)); got != (contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}) {
				t.Errorf("got %+v", got)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
				t.Errorf("the folder holds %v, %v", entries, err)
			}
		})
	}
}

func TestPermissionDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	fake(t, table)
	in := put(t, t.TempDir(), "in.csv", "a\n1\n")
	if err := os.Chmod(in, 0); err != nil {
		t.Fatal(err)
	}
	if got, _ := run(t, newCall(t, "cat", nil, in)); got != (contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage}) {
		t.Fatalf("got %+v", got)
	}
}
