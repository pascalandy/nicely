// Package detox exposes local filename cleanup through Nicely.
package detox

import (
	"context"
	"embed"

	"github.com/pascalandy/nicely/providers/detox/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the Detox commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"detox list": handle, "detox inspect": handle, "detox clean": handle, "detox rename": handle,
}}

type fields = map[string]any

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	r, problem := client.Run(ctx, call, manifest)
	if problem != nil {
		return *problem
	}
	if call.Path == "detox rename" {
		data := fields{"from": r.From, "to": r.To, "changed": r.From != r.To}
		if call.Flags["dry-run"] == "true" {
			data["dry_run"], data["overwrite"] = true, false
			data["pending_checks"] = provider.PendingWrite(call.Printer, false)
		}
		provider.PrintLine(call, call.Printer.T("detox.change", fields{"From": provider.Display(r.From), "To": provider.Display(r.To)}))
		return contract.Outcome{Data: data}
	}
	for _, line := range r.Lines {
		provider.PrintLine(call, call.Printer.T("detox.line", fields{"Value": provider.Display(line)}))
	}
	data := fields{"count": r.Count, "lines": r.Lines}
	if call.Path == "detox clean" {
		data["changed"] = r.Changed
	}
	return contract.Outcome{Data: data}
}
