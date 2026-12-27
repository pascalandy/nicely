// Package zk exposes local Markdown notebooks to Nicely.
package zk

import (
	"context"
	"embed"
	"encoding/json"
	"strings"

	"github.com/pascalandy/nicely/providers/zk/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the notebook commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"zk init": run, "zk new": run, "zk preview": run, "zk list": run, "zk graph": run, "zk tags": run, "zk index": run, "zk config": run,
}}

func run(ctx context.Context, c provider.Call) contract.Outcome {
	r := client.Request{Command: strings.TrimPrefix(c.Path, "zk "), Notebook: c.Args[0], Title: c.Flags["title"], Match: c.Flags["match"], Dry: c.Flags["dry-run"] == "true"}
	if len(c.Args) > 1 {
		r.Section = c.Args[1]
	}
	result, failed := r.Run(ctx, c, manifest)
	if failed != nil {
		return *failed
	}
	key := "zk.done"
	if r.Dry {
		key = "zk.plan"
		result = map[string]any{"notebook": r.Notebook, "dry_run": true, "pending_checks": provider.PendingWrite(c.Printer, false)}
	}
	provider.PrintLine(c, c.Printer.T(key, map[string]any{"Path": provider.Display(r.Notebook)}))
	if !c.JSON && !r.Dry {
		text, _ := json.MarshalIndent(result, "", "  ")
		provider.PrintLine(c, string(text))
	}
	return contract.Outcome{Data: result}
}
