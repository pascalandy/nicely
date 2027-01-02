// Package duplicity exposes local backup operations.
package duplicity

import (
	"context"
	"embed"
	"errors"
	"os"
	"strconv"

	"github.com/pascalandy/nicely/providers/duplicity/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"duplicity backup": handle, "duplicity full": handle, "duplicity incremental": handle,
	"duplicity status": handle, "duplicity list": handle, "duplicity restore": handle, "duplicity verify": handle,
	"duplicity cleanup": handle, "duplicity prune": handle, "duplicity trim": handle, "duplicity expire": handle,
}}

type fields = map[string]any

func failure(c provider.Call, err error) contract.Outcome {
	var recovery *client.RecoveryError
	switch {
	case errors.As(err, &recovery):
		if recovery.Backup == "" {
			return provider.Fail(c, contract.Runtime, "duplicity.recovery_unknown", "duplicity.recovery_unknown_hint", nil)
		}
		return provider.Fail(c, contract.Runtime, "duplicity.recovery", "duplicity.recovery_hint", fields{"Backup": strconv.QuoteToGraphic(recovery.Backup)})
	case errors.Is(err, client.ErrInvalid):
		return provider.Fail(c, "DUPLICITY_INVALID", "duplicity.invalid", "duplicity.fix", nil)
	case errors.Is(err, client.ErrOccupied):
		return provider.Fail(c, "DUPLICITY_OCCUPIED", "duplicity.occupied", "duplicity.new", nil)
	default:
		return provider.Fail(c, contract.Runtime, "duplicity.failed", "duplicity.inspect", nil)
	}
}

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	tool := client.Client{Manifest: manifest}
	p, err := client.Prepare(c)
	if err != nil {
		return failure(c, err)
	}
	out := c.Args[len(c.Args)-1]
	if p.Output != "" {
		ctx, err = platform.PrepareOutputs(ctx, nil, out)
		if err != nil {
			return failure(c, client.ErrOccupied)
		}
	}
	if bad := tool.Check(ctx, c); bad != nil {
		return *bad
	}
	display := fields{"Output": strconv.QuoteToGraphic(out)}
	if c.Flags["dry-run"] == "true" {
		planKey, pendingKey := "duplicity.plan", "duplicity.pending"
		checkID := "duplicity.run"
		if p.Replace {
			planKey, pendingKey = "duplicity.plan_replace", "duplicity.pending_replace"
			checkID = "duplicity.replace"
		}
		provider.PrintLine(c, c.Printer.T(planKey, display))
		pending := []provider.PendingCheck{{ID: checkID, Message: c.Printer.T(pendingKey)}}
		return contract.Outcome{Data: fields{"dry_run": true, "output": out, "pending_checks": pending}}
	}
	if p.Retention && c.Flags["force"] != "true" {
		if c.Mode == contract.Interactive {
			question := "duplicity.ask_create"
			if p.Replace {
				question = "duplicity.ask_replace"
			}
			yes, err := tui.Confirm(ctx, c.Stdin, c.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
				Question: c.Printer.T(question),
				Facts:    []tui.Fact{{Label: c.Printer.T("confirm.output"), Value: strconv.QuoteToGraphic(p.Output)}},
				Choices:  c.Printer.T("confirm.choices"),
				Yes:      c.Printer.T("confirm.yes"),
			})
			if err != nil {
				if ctx.Err() != nil {
					return client.Stopped(ctx)
				}
				return failure(c, err)
			}
			if !yes {
				return provider.Fail(c, contract.ConfirmationRequired, "duplicity.declined", "duplicity.declined_hint", nil)
			}
		} else {
			if p.Replace {
				return provider.Fail(c, contract.ConfirmationRequired, "duplicity.confirm_replace", "duplicity.authorize_replace", display)
			}
			return provider.Fail(c, contract.ConfirmationRequired, "duplicity.confirm", "duplicity.authorize", nil)
		}
	}
	r, bad, err := tool.Run(ctx, c, p)
	if bad != nil {
		return *bad
	}
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			stopped := client.Stopped(ctx)
			var recovery *client.RecoveryError
			if errors.As(err, &recovery) {
				stopped.Errors = failure(c, err).Errors
			}
			return stopped
		}
		return failure(c, err)
	}
	if p.Output == "" {
		provider.PrintLine(c, c.Printer.T("duplicity.report", fields{"Report": provider.Display(r.Report)}))
		return contract.Outcome{Data: fields{"report": r.Report, "count": r.Count}}
	}
	doneKey := "duplicity.done"
	if p.Replace {
		doneKey = "duplicity.replaced"
	}
	provider.PrintLine(c, c.Printer.T(doneKey, display))
	data := fields{"output": out, "count": r.Count}
	if p.Source != "" {
		data["source_entries"] = r.SourceEntries
	}
	outcome := contract.Outcome{Data: data, Effect: contract.NonRepeatableEffect}
	if r.CleanupFailed {
		message := c.Printer.T("duplicity.cleanup_unknown")
		if r.Leftover != "" {
			message = c.Printer.T("provider.cleanup_failed", fields{"Path": strconv.QuoteToGraphic(r.Leftover)})
		}
		outcome.Warnings = []contract.Problem{{Code: "DUPLICITY_CLEANUP_FAILED", Message: message}}
	}
	return outcome
}
