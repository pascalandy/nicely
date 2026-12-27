package khal

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDiagnosticGuard(t *testing.T) {
	providertest.Diagnostic(t, Provider, "khal import", providertest.ToolError{
		Message: "icalendar.error.BrokenCalendarProperty: broken DURATION",
		Want:    contract.Verdict{Lead: contract.UsageInvalid, Exit: 2},
	}, func(t *testing.T, message string) providertest.FileCase {
		dir := t.TempDir()
		c := testCall(t, dir)
		c.Path, c.Args = "khal import", []string{dir, dir + "/input"}
		put(t, c.Args[1], strings.Replace(sample, "END:VEVENT", "DURATION:NOTADURATION\nEND:VEVENT", 1))
		fake(t, "echo '"+message+"' >&2; exit 1")
		return providertest.FileCase{Call: c, Protected: []string{dir}}
	})
}
