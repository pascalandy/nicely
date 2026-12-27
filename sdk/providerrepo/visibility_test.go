package providerrepo

import (
	"testing"

	"github.com/pascalandy/nicely/internal/markdowntest"
)

func TestReaderVisibility(t *testing.T) {
	markdowntest.Cases{
		"SpecLines": {Item: "## Limits\n\n| ID | State | Limit | Accepted |\n|---|---|---|---|\n| `demo` | limit | desc; Output: path | owner |", Sees: func(s string) bool {
			for _, l := range SpecLines(s) {
				if l.ID == "demo" {
					return SpecCheckOutputLimit(s, "demo", "path") == nil
				}
			}
			return false
		}},
		"withIntake": {Item: "## Intake\n\nDetails.", Sees: func(s string) bool { _, ok := withIntake(s, "new"); return ok }},
		"releaseInstallBlock": {Item: "## Install\n\n~~~sh\necho ok\n~~~", Sees: func(s string) bool {
			block, err := releaseInstallBlock([]byte(s))
			return err == nil && block == "echo ok"
		}},
		"countRules": {Item: "| Enforced by |\n|---|\n| Prose only |", Sees: func(s string) bool { n, _, _ := countRules(s); return n > 0 }},
	}.Check(t)
}
