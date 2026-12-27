// Package unison synchronizes two local folders.
package unison

import (
	"context"
	"embed"
	"os"

	"github.com/pascalandy/nicely/sdk/tui"

	"github.com/pascalandy/nicely/providers/unison/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider exposes three local synchronization operations.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"unison sync":   handle,
		"unison prefer": handle,
		"unison path":   handle,
	},
}

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	plan, bad := client.Prepare(ctx, call, manifest)
	if bad != nil {
		return *bad
	}
	a, b := call.Args[0], call.Args[1]
	if call.Flags["dry-run"] == "true" {
		message := call.Printer.T("unison.plan")
		provider.PrintLine(call, message)
		return contract.Outcome{Data: map[string]any{
			"left": a, "right": b, "dry_run": true, "overwrite": true,
			"pending_checks": []provider.PendingCheck{{ID: "sync.transfer", Message: message}},
		}}
	}
	if call.Flags["force"] != "true" {
		if refusal := confirm(ctx, call, a, b); refusal != nil {
			return *refusal
		}
	}
	items, bad := plan.Run(ctx, call)
	if bad != nil {
		return *bad
	}
	provider.PrintLine(call, call.Printer.T("unison.done", map[string]any{"Count": len(items)}))
	for _, s := range items {
		provider.PrintLine(call, call.Printer.T("unison.item", map[string]any{"Item": provider.Display(s)}))
	}
	return contract.Outcome{Data: map[string]any{"skipped": len(items), "items": items}}
}

func confirm(ctx context.Context, call provider.Call, a, b string) *contract.Outcome {
	p := call.Printer
	if call.Mode == contract.Interactive {
		yes, err := tui.Confirm(ctx, call.Stdin, call.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
			Question: p.T("unison.ask"),
			Facts:    []tui.Fact{{Label: p.T("unison.left"), Value: provider.Display(a)}, {Label: p.T("unison.right"), Value: provider.Display(b)}},
			Choices:  p.T("confirm.choices"), Yes: p.T("confirm.yes"),
		})
		if err != nil {
			out := provider.Fail(call, contract.Runtime, "unison.prompt-error", "unison.inspect", nil)
			return &out
		}
		if yes {
			return nil
		}
	}
	out := provider.Fail(call, contract.ConfirmationRequired, "unison.consent", "unison.authorize", map[string]any{"Left": provider.Display(a), "Right": provider.Display(b)})
	return &out
}
