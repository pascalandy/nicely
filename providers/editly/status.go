package editly

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/pascalandy/nicely/providers/editly/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

type statusFinding struct {
	ID        string        `json:"id"`
	Component string        `json:"component"`
	Status    string        `json:"status"`
	Code      contract.Code `json:"code,omitempty"`
	Message   string        `json:"message"`
	Hint      string        `json:"hint,omitempty"`
	Next      []string      `json:"next,omitempty"`
}

type statusReport struct {
	Checks []statusFinding `json:"checks"`
}

func runStatus(ctx context.Context, call provider.Call) contract.Outcome {
	p := call.Printer
	c := client.New(call, manifest)
	check, err := c.CheckDisplayStatus(ctx)
	if err != nil {
		var wrapped *client.WrapOutcomeError
		if errors.As(err, &wrapped) {
			return wrapped.Outcome
		}
		return contract.Outcome{Errors: []contract.Problem{{
			Code:    contract.Runtime,
			Message: p.T("editly.error.runtime"),
			Hint:    p.T("editly.hint.runtime"),
		}}}
	}
	finding := statusFinding{
		ID:        "editly.display",
		Component: "editly",
		Status:    "pass",
		Message:   p.T(check.MsgKey),
	}
	humanNeeded := false
	if !check.OK {
		humanNeeded = true
		finding.Status = "fail"
		finding.Code = check.Code
		if len(check.Install) > 0 {
			finding.Hint = strings.Join(check.Install, " ")
			finding.Next = check.Install
		} else {
			finding.Hint = p.T(check.HintKey)
		}
	}
	checks := []statusFinding{finding}
	if !call.JSON {
		writeStatusChecks(call.Stdout, p, checks)
	}
	return contract.Outcome{Data: statusReport{Checks: checks}, HumanNeeded: humanNeeded}
}

func writeStatusChecks(w io.Writer, p *i18n.Printer, checks []statusFinding) {
	labels := map[string]string{
		"pass": p.T("editly.status.pass"),
		"fail": p.T("editly.status.fail"),
	}
	rows := make([]tui.Check, len(checks))
	for i, c := range checks {
		rows[i] = tui.Check{
			Status:  c.Status,
			Label:   labels[c.Status],
			ID:      c.ID,
			Message: c.Message,
			Code:    string(c.Code),
			Hint:    c.Hint,
		}
	}
	_, _ = io.WriteString(tui.Output(w, os.Getenv("NO_COLOR") != ""), tui.Checks(rows, p.T("error.hint")))
}
