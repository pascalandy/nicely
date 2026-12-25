package qalculate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/qalculate/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestRefusals(t *testing.T) {
	good := write(t, "good.qalc", "1 + 3\n")
	latin := write(t, "latin.qalc", "caf\xe9\n")
	blank := write(t, "blank.qalc", "# nothing\n\n")
	locked := write(t, "locked.qalc", "1\n")
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	usage, failed := contract.ExitUsage, contract.ExitRuntime
	block := func(body string) string { return body + "; echo '" + marker + "'" }
	for _, tc := range []struct {
		name, path, arg, full, terse string
		flags                        map[string]string
		code                         contract.Code
		exit                         contract.ExitCode
	}{
		{"error with exit 0", "calculate", "sin()", "echo 'error: You need an argument.'; echo 'sin() = sin()'", plain, nil, client.CodeInvalidExpression, usage},
		{"error with exit 1", "latex", "sin()", "echo 'error: bad'; exit 1", plain, nil, client.CodeInvalidExpression, usage},
		{"external program", "calculate", `command("id")`, "exit 9", "exit 9", nil, client.CodeFunctionRefused, usage},
		{"product with a program", "bases", `2command("id")`, "exit 9", "exit 9", nil, client.CodeFunctionRefused, usage},
		{"shadow", "calculate", "x()", "echo 'error: ncly refuses this function'", plain, nil, client.CodeFunctionRefused, usage},
		{"file writer", "bases", "EXPORT ([1]; a.csv)", "exit 9", "exit 9", nil, client.CodeFunctionRefused, usage},
		{"window", "latex", "plot(x)", "exit 9", "exit 9", nil, client.CodeFunctionRefused, usage},
		{"empty", "calculate", " ", "exit 9", "exit 9", nil, contract.UsageInvalid, usage},
		{"two lines", "calculate", "1\n2", "exit 9", "exit 9", nil, contract.UsageInvalid, usage},
		{"too long", "calculate", strings.Repeat("1", 100_001), "exit 9", "exit 9", nil, contract.UsageInvalid, usage},
		{"comment", "calculate", "# note", ":", ":", nil, contract.UsageInvalid, usage},
		{"base", "calculate", "1", "exit 9", "exit 9", map[string]string{"base": "37"}, contract.UsageInvalid, usage},
		{"input base", "bases", "1", "exit 9", "exit 9", map[string]string{"input-base": "x"}, contract.UsageInvalid, usage},
		{"precision", "calculate", "1", "exit 9", "exit 9", map[string]string{"precision": "0"}, contract.UsageInvalid, usage},
		{"approximation", "calculate", "1", "exit 9", "exit 9", map[string]string{"approximation": "rough"}, contract.UsageInvalid, usage},
		{"angle", "calculate", "1", "exit 9", "exit 9", map[string]string{"angle": "turns"}, contract.UsageInvalid, usage},
		{"time range", "calculate", "1", "exit 9", "exit 9", map[string]string{"time-limit": "0"}, contract.UsageInvalid, usage},
		{"time limit", "calculate", "1", "echo aborted", "echo aborted", nil, client.CodeTimeLimit, failed},
		{"unmatched exit", "calculate", "1 + 3", "exit 3", plain, nil, contract.Runtime, failed},
		{"no result", "calculate", "1 + 3", ":", ":", nil, contract.Runtime, failed},
		{"question without an end", "calculate", "1", "echo 'Please select interpretation of comma'", plain, nil, contract.Runtime, failed},
		{"drifted latex", "latex", "1 + 3", four, plain, nil, contract.Runtime, failed},
		{"comparison in bases", "bases", "3 > 2", "echo '3 > 2 = true = true = true = true'", "echo 'true = true = true = true'", nil, client.CodeNotANumber, usage},
		{"one form", "bases", "4", four, plain, nil, client.CodeNotANumber, usage},
		{"list without an end", "functions", "sin", "echo 'sin (Sine)'", plain, nil, contract.Runtime, failed},
		{"failed list", "units", "m", "exit 1", plain, nil, contract.Runtime, failed},
		{"flag as a term", "search", "--help", "exit 9", plain, nil, contract.UsageInvalid, usage},
		{"no term", "search", "", "exit 9", plain, nil, contract.UsageInvalid, usage},
		{"two names", "info", "sin\nexrates", "exit 9", plain, nil, contract.UsageInvalid, usage},
		{"flag as a name", "info", "-l", "exit 9", plain, nil, contract.UsageInvalid, usage},
		{"unknown name", "info", "zorg", "echo 'No function, variable, unit, or prefix with specified name exist.'", plain, nil, client.CodeNameNotFound, usage},
		{"drifted info", "info", "sin", "echo other", plain, nil, contract.Runtime, failed},
		{"missing script", "run", good + ".none", "exit 9", "exit 9", nil, client.CodeFileNotFound, usage},
		{"folder", "run", filepath.Dir(good), "exit 9", "exit 9", nil, contract.UsageInvalid, usage},
		{"locked script", "run", locked, "exit 9", "exit 9", nil, client.CodePermissionDenied, usage},
		{"latin script", "run", latin, "exit 9", "exit 9", nil, client.CodeInvalidText, usage},
		{"large script", "run", write(t, "large.qalc", strings.Repeat("# 45678\n", 125_001)), "exit 9", "exit 9", nil, contract.UsageInvalid, usage},
		{"long script", "run", write(t, "long.qalc", strings.Repeat("1\n", 1001)), "exit 9", "exit 9", nil, contract.UsageInvalid, usage},
		{"blank script", "run", blank, "exit 9", "exit 9", nil, contract.UsageInvalid, usage},
		{"network command", "run", write(t, "n.qalc", "1\nexrates\n"), "exit 9", "exit 9", nil, client.CodeCommandRefused, usage},
		{"unsafe script", "run", write(t, "u.qalc", "1\ncommand(\"id\")\n"), "exit 9", "exit 9", nil, client.CodeFunctionRefused, usage},
		{"failed line", "run", good, block("echo 'error: bad'"), block(plain), nil, client.CodeInvalidExpression, usage},
		{"failed command", "run", good, block("echo 'Illegal base.'"), block(plain), nil, client.CodeInvalidExpression, usage},
		{"empty stack", "run", good, block("echo 'The RPN stack is empty.'"), block(plain), nil, client.CodeInvalidExpression, usage},
		{"bad stack index", "run", good, block("echo 'The specified RPN stack index does not exist.'"), block(plain), nil, client.CodeInvalidExpression, usage},
		{"aborted script", "run", good, "echo aborted", "echo aborted", nil, client.CodeTimeLimit, failed},
		{"cut script", "run", good, four, plain, nil, contract.Runtime, failed},
		{"extra answer", "run", good, block(block(four)), block(plain), nil, contract.Runtime, failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, "5.13.1", tc.full, tc.terse)
			want := contract.Verdict{Lead: tc.code, Exit: tc.exit}
			if v := registry(t).Decide(run(t, tc.path, []string{tc.arg}, tc.flags)); v != want {
				t.Fatalf("got %+v", v)
			}
		})
	}
}
