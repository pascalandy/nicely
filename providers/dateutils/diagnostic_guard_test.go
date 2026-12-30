package dateutils

import (
	"testing"

	"github.com/pascalandy/nicely/providers/dateutils/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDiagnosticGuard(t *testing.T) {
	providertest.Diagnostic(t, Provider, "dateutils add", providertest.ToolError{
		Message: "dadd: Error: cannot find zone specified in --zone: No/Where",
		Want:    contract.Verdict{Lead: client.CodeUnknownZone, Exit: contract.ExitUsage},
	}, func(t *testing.T, message string) providertest.FileCase {
		dir := t.TempDir()
		msg := writeBytes(t, t.TempDir(), "stderr", []byte(message+"\n"))
		fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; /bin/cat '`+msg+`' >&2; exit 1`)
		return providertest.FileCase{
			Call:      guardCall(t, "dateutils add", []string{"2026-01-31T10:00:00", "1h"}, map[string]string{"zone": "No/Where"}),
			Protected: []string{dir},
		}
	})
}
