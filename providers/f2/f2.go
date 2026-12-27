// Package f2 offers checked local batch renames.
package f2

import (
	"context"
	"embed"

	"github.com/pascalandy/nicely/providers/f2/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the batch operations.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"f2 preview": handle, "f2 rename": handle, "f2 csv": handle, "f2 directories": handle,
	"f2 pair": handle, "f2 move": handle, "f2 clean": handle, "f2 resolve": handle, "f2 undo": handle,
}}

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	changes, bad := client.Run(ctx, call, manifest)
	if bad != nil {
		return *bad
	}
	for _, c := range changes {
		provider.PrintLine(call, call.Printer.T("f2.change", map[string]any{"From": provider.Display(c.From), "To": provider.Display(c.To)}))
	}
	provider.PrintLine(call, call.Printer.T("f2.count", map[string]any{"Total": len(changes)}))
	data := map[string]any{"count": len(changes), "changes": changes}
	if call.Flags["dry-run"] == "true" {
		data["dry_run"], data["overwrite"] = true, false
		data["pending_checks"] = provider.PendingWrite(call.Printer, false)
	}
	return contract.Outcome{Data: data}
}
