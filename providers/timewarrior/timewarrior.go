// Package timewarrior tracks and reports intervals in a caller-selected database.
package timewarrior

import (
	"context"
	"embed"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/tui"

	"github.com/pascalandy/nicely/providers/timewarrior/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: handlers()}

func handlers() map[string]provider.Handler {
	h := map[string]provider.Handler{}
	for _, job := range strings.Fields("export summary day week month gaps tags get") {
		h["timewarrior "+job] = handle(job, false)
	}
	for _, job := range strings.Fields("start stop track continue cancel tag untag retag annotate modify-start modify-end modify-range move lengthen shorten resize split fill join delete import undo") {
		h["timewarrior "+job] = handle(job, true)
	}
	return h
}

type fields = map[string]any

func handle(job string, write bool) provider.Handler {
	return func(ctx context.Context, c provider.Call) contract.Outcome {
		r := client.Request{Job: job, Folder: c.Flags["data"], Values: c.Args, Write: write, Manifest: manifest}
		if problem := r.Check(ctx, c); problem != nil {
			return *problem
		}
		if write && c.Flags["dry-run"] == "true" {
			provider.PrintLine(c, c.Printer.T("timewarrior.plan", fields{"Job": job, "Data": provider.Display(r.Folder)}))
			return contract.Outcome{Data: fields{"dry_run": true, "pending_checks": []provider.PendingCheck{{ID: "timewarrior.apply", Message: c.Printer.T("timewarrior.pending")}}}}
		}
		if write && c.Flags["force"] != "true" {
			if !confirm(ctx, c, job, r.Folder) {
				return provider.Fail(c, contract.ConfirmationRequired, "timewarrior.consent", "timewarrior.authorize", fields{"Job": job, "Data": provider.Display(r.Folder)})
			}
		}
		result, problem := r.Run(ctx, c)
		if problem != nil {
			return *problem
		}
		provider.PrintLine(c, c.Printer.T("timewarrior.done", fields{"Job": job, "Text": result.Text}))
		return contract.Outcome{Data: fields{"count": len(result.Intervals), "active": result.Active, "intervals": result.Intervals, "text": result.Text, "has_text": result.Text != ""}}
	}
}

func confirm(ctx context.Context, c provider.Call, job, folder string) bool {
	if c.Mode != contract.Interactive {
		return false
	}
	p := c.Printer
	yes, err := tui.Confirm(ctx, c.Stdin, c.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
		Question: p.T("timewarrior.ask", fields{"Job": job}),
		Facts:    []tui.Fact{{Label: p.T("timewarrior.data"), Value: provider.Display(folder)}},
		Choices:  p.T("confirm.choices"), Yes: p.T("confirm.yes"),
	})
	return err == nil && yes
}
