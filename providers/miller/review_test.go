package miller

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/miller/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestReviewRefusals holds the refusals that the first review asked for.
func TestReviewRefusals(t *testing.T) {
	checkRefusals(t, []refusal{
		{"missing parent", table, "cat", flags{"output": "out.csv"}, []string{"nope/../in.csv"}, client.CodeFileNotFound},
		{"options as a value", table, "fill-empty", flags{"value": "-xI", "output": "out.csv"}, []string{"in.csv"}, contract.UsageInvalid},
		{"options as a field", table, "cut", flags{"fields": "-xI", "output": "out.csv"}, []string{"in.csv"}, contract.UsageInvalid},
		{"options as a sort field", table, "sort", flags{"by": "-xI", "output": "out.csv"}, []string{"in.csv"}, contract.UsageInvalid},
		{"number and letter as a value", table, "fill-empty", flags{"value": "-9x", "output": "out.csv"}, []string{"in.csv"}, contract.UsageInvalid},
		{"repeated key", table, "cat", flags{"output": "out.csv"}, []string{"twice.json"}, client.CodeInvalidInput},
		{"repeated key on the left", table, "join", flags{"left": "twice.json", "on": "a", "output": "out.csv"}, []string{"in.csv"}, client.CodeInvalidInput},
		{"separator in a value", "echo bad=1", "cat", flags{"output": "out.dkvp"}, []string{"in.csv"}, client.CodeUnsupportedValue},
		{"separator in a value of tee", "echo bad=1", "tee", flags{"output": "out.dkvp"}, []string{"in.csv"}, client.CodeUnsupportedValue},
		{"separator in a value of split", "echo bad=1", "split", flags{"size": "1", "output-dir": "sub", "to": "dkvp"}, []string{"in.csv"}, client.CodeUnsupportedValue},
		{"two characters between columns", breaks("mlr: for CSV, IFS can only be a single character"), "cat", flags{"delimiter": "||", "output": "out.csv"}, []string{"in.csv"}, contract.UsageInvalid},
		{"separator that the format ignores", table, "cat", flags{"to": "tsv", "output-delimiter": "pipe", "output": "out.tsv"}, []string{"in.csv"}, contract.UsageInvalid},
		{"line ending that the format ignores", table, "cat", flags{"to": "asv", "line-ending": "crlf", "output": "out.asv"}, []string{"in.csv"}, contract.UsageInvalid},
		{"wrong number format", breaks(`mlr: unhandled format string "x": no leading "%"`), "cat", flags{"number-format": "x", "output": "out.csv"}, []string{"in.csv"}, contract.UsageInvalid},
		{"cut JSON name", breaks("mlr: unexpected EOF"), "cat", flags{"output": "out.json"}, []string{"in.json"}, client.CodeInvalidInput},
		{"YAML without records", breaks("mlr: valid but unmillerable YAML: expected map (object); got string"), "cat", flags{"output": "out.csv"}, []string{"in.yaml"}, client.CodeInvalidInput},
		{"one byte without its ending", table, "termcvt", flags{"mode": "crlf2lf", "output": "out.txt"}, []string{"byte"}, client.CodeInvalidInput},
	})
}

func TestPermissionDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	fake(t, table)
	want := contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage}
	dir, closed := t.TempDir(), t.TempDir()
	in := put(t, dir, "in.csv", "a\n1\n")
	if err := os.Chmod(closed, 0o500); err != nil {
		t.Fatal(err)
	}
	if got, _ := run(t, newCall(t, "cat", flags{"output": filepath.Join(closed, "out.csv")}, in)); got != want {
		t.Errorf("closed folder: got %+v", got)
	}
	if err := os.Chmod(in, 0); err != nil {
		t.Fatal(err)
	}
	for _, dry := range []string{"false", "true"} {
		if got, _ := run(t, newCall(t, "cat", flags{"output": filepath.Join(dir, "out.csv"), "dry-run": dry}, in)); got != want {
			t.Errorf("dry %s: got %+v", dry, got)
		}
	}
}
