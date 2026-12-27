// Package todotxtcli exposes local task lists through todo.sh.
package todotxtcli

import (
	"context"
	"embed"

	"github.com/pascalandy/nicely/providers/todotxtcli/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider serves the task operations in the manifest.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: handlers()}

func handlers() map[string]provider.Handler {
	h := map[string]provider.Handler{}
	for name, action := range client.Actions {
		h["todotxtcli "+name] = func(ctx context.Context, c provider.Call) contract.Outcome { return handle(ctx, c, action) }
	}
	return h
}

type fields = map[string]any

func handle(ctx context.Context, c provider.Call, action string) contract.Outcome {
	r, failure := client.Run(ctx, c, manifest, action)
	if failure != nil {
		return *failure
	}
	if r.Output == "" {
		provider.PrintLine(c, c.Printer.T("todotxtcli.shown", fields{"Count": len(r.Entries)}))
		for _, line := range r.Entries {
			provider.PrintLine(c, provider.Display(line))
		}
		return contract.Outcome{Data: fields{"count": len(r.Entries), "entries": r.Entries}}
	}
	msg := fields{"Output": provider.Display(r.Output)}
	if c.Flags["dry-run"] == "true" {
		provider.PrintLine(c, c.Printer.T("todotxtcli.plan", msg))
		return contract.Outcome{Data: fields{"dry_run": true, "output": r.Output, "overwrite": false, "pending_checks": []fields{{"id": "publication.rename-noreplace", "message": c.Printer.T("todotxtcli.plan", msg)}}}}
	}
	provider.PrintLine(c, c.Printer.T("todotxtcli.saved", msg))
	return contract.Outcome{Data: fields{"output": r.Output, "count": r.Count, "done": r.Done}}
}
