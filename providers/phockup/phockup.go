// Package phockup exposes media organization through Nicely.
package phockup

import (
	"context"
	"embed"

	"github.com/pascalandy/nicely/providers/phockup/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the Phockup commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"phockup copy": handle, "phockup preview": handle,
}}

type fields = map[string]any

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	copies, problem := client.Run(ctx, call, manifest)
	if problem != nil {
		return *problem
	}
	data := fields{"count": len(copies), "copies": copies}
	if call.Flags["dry-run"] == "true" {
		data["dry_run"], data["overwrite"] = true, false
		data["pending_checks"] = []provider.PendingCheck{{ID: "publication.rename-noreplace", Message: call.Printer.T("phockup.pending")}}
	}
	for _, c := range copies {
		provider.PrintLine(call, call.Printer.T("phockup.line", fields{"From": provider.DisplayPath(c.Source), "To": provider.DisplayPath(c.Destination)}))
	}
	provider.PrintLine(call, call.Printer.T("phockup.count", fields{"Total": len(copies)}))
	return contract.Outcome{Data: data}
}
