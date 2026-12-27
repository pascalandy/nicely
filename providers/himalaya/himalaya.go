// Package himalaya manages local mail through the shared Himalaya commands.
package himalaya

import (
	"context"
	"embed"
	"encoding/json"
	"strings"

	"github.com/pascalandy/nicely/providers/himalaya/client"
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
	for group, verbs := range map[string]string{"account": "list check", "mailbox": "list", "envelope": "list search", "attachment": "list download", "flag": "add set remove", "message": "add copy move delete read compose reply forward"} {
		for _, verb := range strings.Fields(verbs) {
			h["himalaya "+group+" "+verb] = handle
		}
	}
	return h
}

type fields = map[string]any

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	r, problem := client.Prepare(ctx, c, manifest)
	if problem != nil {
		return *problem
	}
	if c.Flags["dry-run"] == "true" {
		pending := []provider.PendingCheck{{ID: "mail.operation", Message: c.Printer.T("himalaya.pending")}}
		if r.Extract {
			pending = provider.PendingWrite(c.Printer, false)
		}
		provider.PrintLine(c, c.Printer.T("himalaya.plan", fields{"Command": c.Path, "Root": provider.Display(c.Args[1])}))
		return contract.Outcome{Data: fields{"dry_run": true, "pending_checks": pending}}
	}
	if r.Change && c.Flags["force"] != "true" {
		if ok, out := provider.ConfirmOverwrite(ctx, c, c.Args[1]+"/"+r.Mailbox); !ok {
			return out
		}
	}
	result, count, problem := r.Run(ctx, c)
	if problem != nil {
		return *problem
	}
	data, _ := json.Marshal(result)
	provider.PrintLine(c, c.Printer.T("himalaya.result", fields{"Result": provider.Display(string(data))}))
	return contract.Outcome{Data: fields{"count": count, "result": result}}
}
