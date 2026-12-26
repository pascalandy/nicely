// Package ripgrepall searches extracted local text.
package ripgrepall

import (
	"context"
	"embed"
	"strconv"

	"github.com/pascalandy/nicely/providers/ripgrepall/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"ripgrepall search":      handle,
	"ripgrepall adapters":    handle,
	"ripgrepall schema":      handle,
	"ripgrepall count":       handle,
	"ripgrepall occurrences": handle,
	"ripgrepall matching":    handle,
	"ripgrepall unmatched":   handle,
	"ripgrepall files":       handle,
	"ripgrepall types":       handle,
	"ripgrepall exists":      handle,
	"ripgrepall stats":       handle,
}}

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	r, problem := client.Run(ctx, call, manifest)
	if problem != nil {
		return *problem
	}
	data := map[string]any{"count": r.Count, "entries": r.Entries}
	for _, entry := range r.Entries {
		if call.Path != "ripgrepall schema" {
			quoted := strconv.QuoteToGraphic(entry)
			entry = quoted[1 : len(quoted)-1]
		}
		provider.PrintLine(call, entry)
	}
	if call.Path == "ripgrepall stats" || call.Path == "ripgrepall search" {
		data["matches"], data["files"], data["bytes"] = r.Matches, r.Files, r.Bytes
		provider.PrintLine(call, call.Printer.T("ripgrepall.details", map[string]any{"Matches": r.Matches, "Files": r.Files, "Bytes": r.Bytes}))
	}
	provider.PrintLine(call, call.Printer.T("ripgrepall.total", map[string]any{"Count": r.Count}))
	return contract.Outcome{Data: data}
}
