package refresh

import (
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/live"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

// Evidence supplies the current attempt's plan and one candidate receipt per required assertion.
type Evidence struct {
	Attempt   string
	Workspace *workspace.Workspace
	Plan      live.Plan
	Receipts  []live.Receipt
}

type Diagnostic struct {
	Assertion, Field, Fix string
}

func (d *Decision) resolve(e Evidence, b live.Binding, job string) {
	refs := map[string]string{}
	for _, id := range b.Required[job] {
		var a live.Assertion
		var r live.Receipt
		var planned, receipts int
		var skipped bool
		for _, c := range e.Plan.Cases {
			for _, candidate := range c.Assertions {
				if candidate.Job == job && candidate.ID == id {
					planned++
					a, skipped = candidate, c.Skip
				}
			}
		}
		for _, receipt := range e.Receipts {
			if receipt.Job == job && receipt.Assertion == id {
				receipts++
				r = receipt
			}
		}
		fail := func(reason, field, fix string) {
			d.Reason = reason
			d.Diagnostic = &Diagnostic{id, field, fix}
		}
		const retry = "Execute the assertion again."
		switch {
		case receipts > 1:
			fail("duplicate-receipt", "receipt", "Supply one candidate receipt for this assertion.")
		case receipts == 0:
			fail("missing-evidence", "receipt", retry)
		case planned > 1:
			fail("duplicate-assertion", "assertion", "Keep one plan entry for this assertion.")
		case planned == 0 || skipped:
			fail("missing-assertion", "assertion", "Restore and execute the required assertion.")
		case e.Workspace == nil:
			fail("missing-workspace", "workspace", "Reopen the owned attempt.")
		case r.ToolVersion != b.Version:
			fail("tool-version-changed", "tool version", retry)
		case e.Plan.Build.Revision == "" || r.Revision != e.Plan.Build.Revision:
			fail("invalid-evidence", "source revision", retry)
		default:
			if err := live.Resolve(e.Workspace, b, e.Plan, a, r); err != nil {
				fail("invalid-evidence", rejectedField(err), retry)
			}
		}
		if d.Diagnostic != nil {
			return
		}
		refs[id] = r.Audit
	}
	d.Assertions = refs
}

// Resolve can include arbitrary coverage text. Forward only known refusal fields.
func rejectedField(err error) string {
	_, rest, _ := strings.Cut(err.Error(), ": invalid or stale ")
	field, _ := strings.CutSuffix(rest, "; execute the assertion again")
	switch field {
	case "source revision", "build", "version", "attempt or target", "selection", "revision or binary", "sidecars",
		"tool", "tool permissions", "assertion", "audit", "inputs", "outcome or cleanup":
		return field
	}
	return "assertion"
}
