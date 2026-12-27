package providertest

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// ToolError pairs a known diagnostic with the code and exit it should produce.
type ToolError struct {
	Message string
	Want    contract.Verdict
}

// Diagnostic checks that an unrelated line cannot hide a known error or trigger it on its own.
func Diagnostic(t *testing.T, p provider.Provider, command string, failure ToolError, setup func(*testing.T, string) FileCase) {
	t.Helper()
	if strings.TrimSpace(failure.Message) == "" || failure.Want.Lead == "" || failure.Want.Lead == contract.Runtime || failure.Want.Exit == 0 {
		t.Fatal("supply a diagnostic and a specific failure verdict")
	}
	const other = "unrecognized tool message"
	for _, tc := range []struct {
		name, text string
		want       contract.Verdict
	}{
		{"control", other, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		{"known", failure.Message, failure.Want},
		{"prefixed", other + "\n" + failure.Message, failure.Want},
	} {
		t.Run(command+"/"+tc.name, func(t *testing.T) {
			c := setup(t, tc.text)
			if err := checkFile(t, p, command, c, false, tc.want); err != nil {
				t.Fatal(err)
			}
		})
	}
}
