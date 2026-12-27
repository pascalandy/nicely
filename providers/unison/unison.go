// Package unison synchronizes two local folders.
package unison

import (
	"context"
	"embed"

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
		if ok, out := provider.ConfirmOverwrite(ctx, call, a+" ↔ "+b); !ok {
			return out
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
