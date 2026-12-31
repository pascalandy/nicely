// Package organize exposes local rule-based file organization.
package organize

import (
	"context"
	"embed"
	"strings"

	"github.com/pascalandy/nicely/providers/organize/client"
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
	"organize check": handle, "organize sim": handle, "organize run": handle, "organize show": handle, "organize list": handle,
}}

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	r := client.Request{Verb: strings.TrimPrefix(call.Path, "organize "), Tags: call.Flags["tags"], Dry: call.Flags["dry-run"] == "true"}
	if len(call.Args) > 0 {
		r.Config = call.Args[0]
	}
	if len(call.Args) > 1 {
		r.Directory = call.Args[1]
	}
	result, problem := client.Execute(ctx, call, manifest, r)
	if problem != nil {
		return *problem
	}
	if r.Dry {
		provider.PrintLine(call, call.Printer.T("organize.preview", map[string]any{"Directory": provider.Display(r.Directory)}))
		return contract.Outcome{Data: map[string]any{"dry_run": true, "directory": r.Directory, "pending_checks": []provider.PendingCheck{{ID: "organize.changes", Message: call.Printer.T("organize.pending")}}}}
	}
	msg := call.Printer.N("organize.done", result.Count, map[string]any{"Count": result.Count})
	if len(result.Lines) > 0 {
		msg = call.Printer.N("organize.done_details", result.Count, map[string]any{"Count": result.Count, "Details": strings.Join(result.Lines, "\n")})
	}
	provider.PrintLine(call, msg)
	return contract.Outcome{Data: map[string]any{"count": result.Count, "lines": result.Lines}}
}
