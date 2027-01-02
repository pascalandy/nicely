// Package mise runs explicit local inputs in disposable mise projects.
package mise

import (
	"context"
	"embed"

	"github.com/pascalandy/nicely/providers/mise/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider connects mise commands to their checked client.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"mise version":        handle,
	"mise manual":         handle,
	"mise backends":       handle,
	"mise registry":       handle,
	"mise format":         handle,
	"mise check":          handle,
	"mise tasks list":     handle,
	"mise tasks info":     handle,
	"mise tasks deps":     handle,
	"mise tasks plan":     handle,
	"mise tasks validate": handle,
	"mise tasks docs":     handle,
	"mise run":            handle,
	"mise list":           handle,
	"mise where":          handle,
	"mise exec":           handle,
	"mise install-into":   handle,
}}

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	plan, issue := client.Prepare(ctx, c, manifest)
	if issue != nil {
		return *issue
	}
	defer plan.Close()
	if plan.Output != "" {
		if c.Flags["dry-run"] == "true" {
			provider.PrintLine(c, c.Printer.T("mise.preview", map[string]any{"Operation": c.Path}))
			execution := provider.PendingCheck{ID: "execution", Message: c.Printer.T("mise.pending")}
			checks := provider.PendingWriteWith(c.Printer, false, execution)
			if c.Path == "mise install-into" {
				checks[0] = provider.PendingCheck{ID: "publication.rename-noreplace", Message: c.Printer.T("mise.publish_directory")}
			}
			return contract.Outcome{Data: map[string]any{
				"operation": c.Path, "dry_run": true, "output": plan.Output,
				"overwrite": false, "pending_checks": checks,
			}}
		}
		if c.Flags["force"] != "true" {
			return provider.Fail(c, contract.ConfirmationRequired, "mise.need", "mise.allow", nil)
		}
	}
	result, count, issue := plan.Run(ctx, c)
	if issue != nil {
		return *issue
	}
	provider.PrintLine(c, c.Printer.T("mise.answer", map[string]any{"Result": result}))
	data := map[string]any{"result": result, "count": count}
	if plan.Output != "" {
		data["output"] = plan.Output
	}
	return contract.Outcome{Data: data}
}
