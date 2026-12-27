// Package tmsu provides local file tagging and database maintenance.
package tmsu

import (
	"context"
	"embed"
	"os"

	"github.com/pascalandy/nicely/sdk/tui"

	"github.com/pascalandy/nicely/providers/tmsu/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the TMSU commands and their catalogs.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"tmsu init":     handle,
	"tmsu tag":      handle,
	"tmsu untag":    handle,
	"tmsu files":    handle,
	"tmsu tags":     handle,
	"tmsu values":   handle,
	"tmsu untagged": handle,
	"tmsu dupes":    handle,
	"tmsu rename":   handle,
	"tmsu merge":    handle,
	"tmsu copy":     handle,
	"tmsu delete":   handle,
	"tmsu imply":    handle,
	"tmsu status":   handle,
	"tmsu repair":   handle,
	"tmsu info":     handle,
}}

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	r, problem := client.Prepare(ctx, c, manifest)
	if problem != nil {
		return *problem
	}
	text := map[string]any{"Action": r.Action, "Database": provider.Display(r.Database)}
	if c.Flags["dry-run"] == "true" {
		provider.PrintLine(c, c.Printer.T("tmsu.plan", text))
		return contract.Outcome{Data: map[string]any{"dry_run": true, "database": r.Database, "pending_checks": []provider.PendingCheck{{ID: "tmsu.database", Message: c.Printer.T("tmsu.pending")}}}}
	}
	if r.Confirm && c.Flags["force"] != "true" {
		if !confirm(ctx, c, text) {
			return provider.Fail(c, contract.ConfirmationRequired, "tmsu.consent", "tmsu.authorize", text)
		}
	}
	report, problem := r.Run(ctx, c)
	if problem != nil {
		return *problem
	}
	if r.Write {
		provider.PrintLine(c, c.Printer.T("tmsu.done", text))
		return contract.Outcome{Data: map[string]any{"completed": true, "database": r.Database}}
	}
	if r.Action == "info" {
		provider.PrintLine(c, c.Printer.T("tmsu.size", map[string]any{"Bytes": report.Bytes}))
		return contract.Outcome{Data: map[string]any{"database": r.Database, "bytes": report.Bytes}}
	}
	provider.PrintLine(c, c.Printer.T("tmsu.rows", map[string]any{"Count": len(report.Items)}))
	for _, item := range report.Items {
		provider.PrintLine(c, provider.Display(item))
	}
	return contract.Outcome{Data: map[string]any{"count": len(report.Items), "items": report.Items}}
}

func confirm(ctx context.Context, c provider.Call, text map[string]any) bool {
	if c.Mode != contract.Interactive {
		return false
	}
	p := c.Printer
	yes, err := tui.Confirm(ctx, c.Stdin, c.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
		Question: p.T("tmsu.ask", text),
		Facts:    []tui.Fact{{Label: p.T("tmsu.database"), Value: provider.Display(".tmsu/db")}},
		Choices:  p.T("confirm.choices"), Yes: p.T("confirm.yes"),
	})
	return err == nil && yes
}
